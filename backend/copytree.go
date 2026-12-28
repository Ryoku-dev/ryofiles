// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"
)

// A copy walks a tree with both sides pinned: every folder it is inside is open
// as a source descriptor and a destination descriptor, and its children are
// reached by openat below those, never by a path that could be swapped for a
// symlink while we work (OB-004, OB-005). Several workers share one stack of
// folders; a folder node keeps its own two descriptors and the last one that
// still needs it closes both, so a copy on any number of workers lays down the
// same tree.

const (
	// smallCopyMax is a file that never asks for a reflink: reading it back is
	// cheap, and asking the filesystem only costs a call that fails.
	smallCopyMax = 64 << 10
	// cfrChunk is how much copy_file_range is asked for at a time.
	cfrChunk = 4 << 20
	// rwChunk is the buffer the bytes go through when both a reflink and
	// copy_file_range are refused.
	rwChunk = 1 << 20
)

// copier carries the state of one tree copy, shared by its workers.
type copier struct {
	ctx      context.Context
	log      *copyLog
	far      *progress
	tr       *treeJob           // set while a tree fans out, nil for a single entry
	cancel   context.CancelFunc // stops every worker at the first error
	cloneOff atomic.Bool        // a reflink was refused: do not ask again this job
}

// node is one job on the stack: a folder to lay out, or a list of at most
// batchFiles regular files to copy inside a folder. A folder node holds both of
// its own descriptors; a file list holds none and borrows its folder's through
// parent. refs counts who still needs the node open, and the last of them closes
// the folder and hands its own hold back to its parent, so a folder stays open
// exactly as long as one of its children or file lists is still working.
type node struct {
	parent *node
	name   string // folder node only: its own name under the parent, to open
	src    int
	dst    int
	rel    string   // folder's path under the root, for the stamp log
	files  []string // a file list only: names to copy under parent's descriptors
	refs   atomic.Int32
}

// batchFiles is how many files ride the stack as one job. A flat folder of many
// photos still fans out, but the stack holds lists, not one entry per file.
const batchFiles = 16

func (n *node) release() {
	if n.refs.Add(-1) == 0 {
		if n.src >= 0 {
			unix.Close(n.src)
		}
		if n.dst >= 0 {
			unix.Close(n.dst)
		}
		if n.parent != nil {
			n.parent.release()
		}
	}
}

// tree is the stack of folder nodes that a group of workers drains. A folder
// node is counted in live from the moment it is made until it is laid out, so
// live reaches zero only once the whole tree is done, which is when the workers
// may stop.
type treeJob struct {
	*copier
	fat   bool
	stack []*node
	live  int
	mu    sync.Mutex
	cond  *sync.Cond
	ends  sync.WaitGroup
	sem   chan struct{}
	err   error
	stop  bool
}

// copyPathAt copies one entry, which may be a whole tree, into root under the
// copyPathAt copies one entry, which may be a whole tree, into root under the
// name relative, and picks how many workers the disk on each side allows.
func copyPathAt(ctx context.Context, dirFd int, name string, root *os.Root, relative string, log *copyLog) (bool, error) {
	return copyPathAtWorkers(ctx, dirFd, name, root, relative, log, 0, false)
}

// copyPathAtWorkers does the same with the worker count and the FAT flag fixed,
// so a test can prove one worker and several lay down the same tree. A worker
// count of zero asks the disks.
func copyPathAtWorkers(ctx context.Context, dirFd int, name string, root *os.Root, relative string, log *copyLog, workers int, fat bool) (bool, error) {
	if err := waitWhilePaused(ctx); err != nil {
		return false, err
	}
	var st unix.Stat_t
	if err := unix.Fstatat(dirFd, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return false, err
	}
	jctx, cancel := context.WithCancel(ctx)
	defer cancel()
	j := &copier{ctx: jctx, log: log, far: progressOf(ctx), cancel: cancel}
	j.note(relative, &st)
	perm := os.FileMode(st.Mode & 0o777)

	rf, err := root.Open(".")
	if err != nil {
		return false, err
	}
	defer rf.Close()
	rfd := int(rf.Fd())

	switch st.Mode & unix.S_IFMT {
	case unix.S_IFLNK:
		target, err := readLink(dirFd, name)
		if err != nil {
			return false, err
		}
		if !safeLinkTarget(relative, target) {
			return false, apiError(errBadTarget, msgUnsafeLink)
		}
		if err := unix.Symlinkat(target, rfd, relative); err != nil {
			return false, err
		}
		return true, nil
	case unix.S_IFREG:
		return j.copyFile(rfd, relative, dirFd, name, &st, perm)
	case unix.S_IFDIR:
		// The real mode waits for the end (applyDirModes) so a read-only source
		// folder can still be filled, and so a failed copy stays removable
		// (OB-029). A name already taken is reported, never written over.
		if err := unix.Mkdirat(rfd, relative, uint32(perm|0o700)); err != nil {
			return false, err
		}
		j.addDir(relative, perm, st.Mtim)
		src, err := openFolder(dirFd, name)
		if err != nil {
			return true, err
		}
		dst, err := openBeneath(rfd, relative)
		if err != nil {
			unix.Close(src)
			return true, err
		}
		w := workers
		isFat := fat
		if w <= 0 {
			w, isFat = copyWorkers(fdPath(src), fdPath(dst), dst)
		}
		top := &node{src: src, dst: dst, rel: relative}
		top.refs.Store(1)
		return true, j.runTree(top, w, isFat)
	default:
		return false, errors.New("not a regular file")
	}
}

// runTree lays a folder tree with a group of workers over one stack. It returns
// once every folder is laid out, every file end has run, and every descriptor
// is closed, whether or not the tree came whole.
func (j *copier) runTree(top *node, workers int, fat bool) error {
	if workers < 1 {
		workers = 1
	}
	if workers > maxCopyWorkers {
		workers = maxCopyWorkers
	}
	t := &treeJob{copier: j, fat: fat, sem: make(chan struct{}, fatEnds)}
	t.cond = sync.NewCond(&t.mu)
	j.tr = t
	err := t.run(top, workers)
	j.tr = nil
	return err
}

// work drains the stack until the whole tree is laid out. A folder is counted in
// live before it is opened and released after it is done, so the workers stop on
// their own. Each worker keeps one scratch buffer for the life of the job.
func (t *treeJob) run(top *node, workers int) error {
	t.stack = []*node{top}
	t.live = 1
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go t.work(&wg)
	}
	wg.Wait()
	t.ends.Wait()
	return t.err
}

func (t *treeJob) work(wg *sync.WaitGroup) {
	defer wg.Done()
	for {
		t.mu.Lock()
		for t.live > 0 && len(t.stack) == 0 {
			t.cond.Wait()
		}
		if t.live == 0 {
			t.mu.Unlock()
			return
		}
		n := t.stack[len(t.stack)-1]
		t.stack = t.stack[:len(t.stack)-1]
		t.mu.Unlock()
		if err := t.job(n); err != nil {
			t.noteFirst(err)
		}
		n.release()
		t.mu.Lock()
		t.live--
		if t.live == 0 {
			t.cond.Broadcast()
		}
		t.mu.Unlock()
	}
}

// job does one node's work: open a folder below its parent and lay out its
// children, or copy a list of files below the folder they live in.
func (t *treeJob) job(n *node) error {
	if t.dead() {
		return t.ctx.Err()
	}
	if n.files != nil {
		return t.copyFiles(n)
	}
	if n.src < 0 {
		if err := n.open(); err != nil {
			return err
		}
	}
	return t.process(n)
}

// open pins a folder on both sides below its parent, which the parent's live
// count keeps open until this happens. Nothing is read or written outside the
// two descriptors the parent already holds.
func (n *node) open() error {
	src, err := openFolder(n.parent.src, n.name)
	if err != nil {
		return err
	}
	dst, err := openBeneath(n.parent.dst, n.name)
	if err != nil {
		unix.Close(src)
		return err
	}
	n.src, n.dst = src, dst
	return nil
}

func (t *treeJob) push(n *node) {
	t.mu.Lock()
	t.stack = append(t.stack, n)
	t.live++
	t.cond.Signal()
	t.mu.Unlock()
}

func (t *treeJob) dead() bool {
	t.mu.Lock()
	s := t.stop
	t.mu.Unlock()
	return s
}

func (t *treeJob) noteFirst(err error) {
	t.mu.Lock()
	if t.err == nil {
		t.err = err
		t.stop = true
		t.cancel()
	}
	t.mu.Unlock()
}

// process lays out the children of one folder whose sides are both pinned. A
// folder is logged before its children, so applyDirModes can undo that order. A
// child folder is queued unopened and stays held open by this one until it is
// taken; its files ride the stack in lists of batchFiles, so a wide folder still
// fans out and this one's descriptors are not held by thousands of pending opens.
func (t *treeJob) process(n *node) error {
	children, err := dirNames(n.src)
	if err != nil {
		return err
	}
	var files []string
	flush := func() error {
		if len(files) == 0 {
			return nil
		}
		list := files
		files = nil
		kid := &node{parent: n, src: -1, dst: -1, rel: n.rel, files: list}
		kid.refs.Store(1)
		n.refs.Add(1)
		t.push(kid)
		return nil
	}
	for _, child := range children {
		if err := waitWhilePaused(t.ctx); err != nil {
			return err
		}
		if t.dead() {
			return t.ctx.Err()
		}
		var cst unix.Stat_t
		if err := unix.Fstatat(n.src, child, &cst, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			return err
		}
		rel := n.rel + "/" + child
		cperm := os.FileMode(cst.Mode & 0o777)
		switch cst.Mode & unix.S_IFMT {
		case unix.S_IFLNK:
			if err := flush(); err != nil {
				return err
			}
			t.note(rel, &cst)
			target, err := readLink(n.src, child)
			if err != nil {
				return err
			}
			if !safeLinkTarget(rel, target) {
				return apiError(errBadTarget, msgUnsafeLink)
			}
			if err := unix.Symlinkat(target, n.dst, child); err != nil {
				return err
			}
		case unix.S_IFDIR:
			if err := flush(); err != nil {
				return err
			}
			t.note(rel, &cst)
			if err := unix.Mkdirat(n.dst, child, uint32(cperm|0o700)); err != nil {
				return err
			}
			t.addDir(rel, cperm, cst.Mtim)
			kid := &node{parent: n, src: -1, dst: -1, rel: rel, name: child}
			kid.refs.Store(1)
			n.refs.Add(1)
			t.push(kid)
		case unix.S_IFREG:
			files = append(files, child)
			if len(files) == batchFiles {
				if err := flush(); err != nil {
					return err
				}
			}
		default:
			return errors.New("not a regular file")
		}
	}
	return flush()
}

// copyFiles lays one list of regular files, each opened and written below the
// folder they live in. The stamp is taken here, on the name before the bytes,
// so a swapped entry is caught by the held source descriptor and not followed.
func (t *treeJob) copyFiles(n *node) error {
	parent := n.parent
	for _, child := range n.files {
		if err := waitWhilePaused(t.ctx); err != nil {
			return err
		}
		if t.dead() {
			return t.ctx.Err()
		}
		var cst unix.Stat_t
		if err := unix.Fstatat(parent.src, child, &cst, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			return err
		}
		rel := n.rel + "/" + child
		t.note(rel, &cst)
		if cst.Mode&unix.S_IFMT != unix.S_IFREG {
			return errors.New("not a regular file")
		}
		created, end, err := t.copyFileCore(parent.dst, child, parent.src, child, &cst, os.FileMode(cst.Mode&0o777))
		if err != nil {
			return err
		}
		if created && end != nil {
			if t.fat {
				t.endFile(parent, end, n)
			} else if err := end(); err != nil {
				return err
			}
		}
	}
	return nil
}

// endFile runs a finished file's close and its date. On a FAT drive the slow
// close goes to its own goroutine, one place in a fixed pool taken before it
// starts, and it holds both the folder and its file list open until it is done,
// so the job ends only after every file reached the disk.
func (t *treeJob) endFile(dir *node, end func() error, list *node) {
	if !t.fat {
		if err := end(); err != nil {
			t.noteFirst(err)
		}
		return
	}
	select {
	case t.sem <- struct{}{}:
	case <-t.ctx.Done():
		<-t.sem
		if err := end(); err != nil {
			t.noteFirst(err)
		}
		return
	}
	dir.refs.Add(1)
	list.refs.Add(1)
	t.ends.Add(1)
	go func() {
		err := end()
		<-t.sem
		if err != nil {
			t.noteFirst(err)
		}
		dir.release()
		list.release()
		t.ends.Done()
	}()
}

const (
	// maxCopyWorkers is the fan-out ceiling; the disks usually ask for less.
	maxCopyWorkers = 32
	// fatEnds is how many file ends may be closing on a FAT drive at once.
	fatEnds = 32
)

// testCopyWorkers, when a test sets it above zero, fixes the worker count the
// tree copy uses, so one test can prove a single worker and several agree.
var testCopyWorkers atomic.Int32

// testCopyNoClone, when a test sets it, stops transfer from reflinking, so a test
// can watch the region walk that only runs where a clone is refused.
var testCopyNoClone atomic.Bool

// testCopyTrap, when a test sets it, runs once just before a file is opened on
// either side, so the test can plant a destination name or swap a source entry
// mid-copy. It clears itself after the first call. Nil in normal use.
var testCopyTrap atomic.Pointer[func(dstFd, srcFd int, name string)]

func fireCopyTrap(dstFd, srcFd int, name string) {
	p := testCopyTrap.Swap(nil)
	if p != nil {
		(*p)(dstFd, srcFd, name)
	}
}

// copyDisk reports whether a destination is a FAT (vfat) drive, where the kernel
// sleeps about 100 ms in every close of a written file, so the file's end moves
// off its worker. exFAT has no such sleep and is not treated as FAT here.
func copyDisk(dstFd int) bool {
	var st unix.Statfs_t
	return unix.Fstatfs(dstFd, &st) == nil && st.Type == unix.MSDOS_SUPER_MAGIC
}

// copyWorkers picks how many workers a tree copy runs with, and whether its
// destination wants the slow close moved off the worker. One spinning or untold
// disk (a network share, FUSE) is read by a single head, so the whole copy stays
// on one worker; a btrfs destination shares a tree lock that more workers only
// queue behind. The disk rule comes from spindle.go, the same one walk.go uses.
func copyWorkers(srcPath, dstPath string, dstFd int) (int, bool) {
	var st unix.Statfs_t
	known := unix.Fstatfs(dstFd, &st) == nil
	fat := known && st.Type == unix.MSDOS_SUPER_MAGIC
	if n := int(testCopyWorkers.Load()); n > 0 {
		return n, fat
	}
	if disks.oneReader(dstPath)[dstPath] != "" {
		return 1, fat
	}
	for _, disk := range disks.oneReader(srcPath) {
		if disk != "" {
			return 1, fat
		}
	}
	if known && st.Type == unix.BTRFS_SUPER_MAGIC {
		return 4, fat
	}
	return 8, fat
}

// fdPath names the folder an open descriptor stands on, so the disk rules can
// be asked without threading a path through the copy.
func fdPath(fd int) string {
	p, err := os.Readlink(fmt.Sprintf("/proc/self/fd/%d", fd))
	if err != nil {
		return ""
	}
	return p
}

// openFolder pins a source directory without following its last link.
func openFolder(parent int, name string) (int, error) {
	return unix.Openat2(parent, name, &unix.OpenHow{
		Flags:   uint64(unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC),
		Resolve: unix.RESOLVE_NO_SYMLINKS,
	})
}

// openBeneath pins a destination directory, and RESOLVE_BENEATH keeps it inside
// the root we opened, so no swap can lead a write out of the chosen folder.
func openBeneath(parent int, name string) (int, error) {
	return unix.Openat2(parent, name, &unix.OpenHow{
		Flags:   uint64(unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC),
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS,
	})
}

// copyFile writes one regular file and keeps its date. The stamp was taken by
// the caller before the bytes were read; an fstat of the open descriptor would
// describe a different file if the name was swapped, so it is not used here. The
// boolean says whether the file was made here, false when the name was taken.
func (j *copier) copyFile(dstFd int, dstName string, srcFd int, srcName string, st *unix.Stat_t, perm os.FileMode) (bool, error) {
	created, end, err := j.copyFileCore(dstFd, dstName, srcFd, srcName, st, perm)
	if end != nil {
		if e := end(); e != nil {
			return true, e
		}
	}
	return created, err
}

// copyFileCore lays the bytes and hands back the file's end (close, then its
// date) instead of running it, so a tree on a FAT drive can move that slow work
// off its worker. The caller runs end, or the tree files it away. end is nil when
// no file was made or the copy failed.
func (j *copier) copyFileCore(dstFd int, dstName string, srcFd int, srcName string, st *unix.Stat_t, perm os.FileMode) (bool, func() error, error) {
	fireCopyTrap(dstFd, srcFd, dstName)
	src, err := unix.Openat2(srcFd, srcName, &unix.OpenHow{
		Flags:   uint64(unix.O_RDONLY | unix.O_CLOEXEC),
		Resolve: unix.RESOLVE_NO_SYMLINKS,
	})
	if err != nil {
		return false, nil, err
	}
	defer unix.Close(src)

	dst, err := unix.Openat(dstFd, dstName,
		unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, uint32(perm))
	if err != nil {
		return false, nil, err
	}
	if err := j.transfer(src, dst, st); err != nil {
		unix.Close(dst)
		return true, nil, err
	}
	end := func() error {
		cerr := unix.Close(dst)
		// A copy keeps its date to the nanosecond, or sorting by date stops meaning
		// anything. A filesystem that cannot store it keeps the copy anyway.
		_ = unix.UtimesNanoAt(dstFd, dstName, []unix.Timespec{st.Mtim, st.Mtim}, unix.AT_SYMLINK_NOFOLLOW)
		return cerr
	}
	return true, end, nil
}

// transfer moves the bytes. Order matters: one reflink shares a whole file, holes
// included, so a sparse image on btrfs stays one clone instead of being laid out
// extent by extent. Where a reflink is refused, a file with holes is copied a
// region at a time, and the rest is read to the end of the file.
func (j *copier) transfer(src, dst int, st *unix.Stat_t) error {
	size := st.Size
	if size > smallCopyMax && !j.cloneOff.Load() && !testCopyNoClone.Load() {
		if cerr := unix.IoctlFileClone(dst, src); cerr == nil {
			j.far.add(size)
			return nil
		} else if errors.Is(cerr, unix.EOPNOTSUPP) || errors.Is(cerr, unix.ENOTTY) || errors.Is(cerr, unix.EXDEV) {
			j.cloneOff.Store(true)
		}
	}
	if size > 0 && int64(st.Blocks)*512 < size {
		holes, err := j.copySparse(src, dst, size)
		if err != nil {
			return err
		}
		if holes {
			// The size was a hint. What grew past it still belongs to the file.
			return j.copyRun(src, dst, size, 0, true, true)
		}
	}
	return j.copyRun(src, dst, 0, size, true, true)
}

// copyRun moves bytes from src to dst. copy_file_range does the work where it is
// allowed; a call refused before the first byte means this pair cannot use it, and
// the bytes go through a buffer instead. When untilEOF the size was only a hint and
// the copy runs to a real end of the read, so a file that reports no size (every
// file under /proc) or that grew while it was read arrives whole. A zero from
// copy_file_range is not the end: some files answer that way and still have words,
// so one read at the spot decides. Every pass asks the pause gate first, so a
// cancel is returned and never taken for the end of the file.
func (j *copier) copyRun(src, dst int, off, to int64, count, untilEOF bool) error {
	var buf []byte
	useRW := false
	cur := off
	for untilEOF || cur < to {
		if err := waitWhilePaused(j.ctx); err != nil {
			return err
		}
		if !useRW {
			want := cfrChunk
			if !untilEOF && to-cur < int64(want) {
				want = int(to - cur)
			}
			so, do := cur, cur
			got, err := unix.CopyFileRange(src, &so, dst, &do, want, 0)
			if err == nil {
				if got == 0 {
					// Some files answer zero and still hold words. Ask with one read.
					if buf == nil {
						buf = make([]byte, rwChunk)
					}
					m, rerr := unix.Pread(src, buf[:1], cur)
					if rerr != nil {
						return rerr
					}
					if m == 0 {
						return nil // a real end of the read is the end
					}
					useRW = true
					continue
				}
				if count {
					j.far.add(int64(got))
				}
				cur = so
				continue
			}
			if errors.Is(err, unix.EINTR) {
				continue
			}
			// A refusal only swaps to read/write before any byte landed; after
			// that a failure is real.
			if cur != off || !copyByHand(err) {
				return err
			}
			useRW = true
		}
		if buf == nil {
			buf = make([]byte, rwChunk)
		}
		read := rwChunk
		if !untilEOF && to-cur < int64(read) {
			read = int(to - cur)
		}
		m, err := unix.Pread(src, buf[:read], cur)
		if err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}
			return err
		}
		if m == 0 {
			return nil
		}
		w := 0
		for w < m {
			k, werr := unix.Pwrite(dst, buf[w:m], cur+int64(w))
			if werr != nil {
				return werr
			}
			w += k
		}
		if count {
			j.far.add(int64(m))
		}
		cur += int64(m)
	}
	return nil
}

// copySparse copies only the data of a file that has holes, then sets its length
// so the holes stay. A filesystem that will not report holes says EINVAL on the
// first seek, and the whole file is read instead. Progress moves as each region
// and each hollow is passed, so a large image fills the bar while it runs.
func (j *copier) copySparse(src, dst int, size int64) (bool, error) {
	for off := int64(0); off < size; {
		data, err := seekHole(src, off, unix.SEEK_DATA)
		if errors.Is(err, unix.ENXIO) {
			j.far.add(size - off) // the rest is hollow, count it as passed
			break
		}
		if errors.Is(err, unix.EINVAL) {
			return false, nil
		}
		if err != nil {
			return true, err
		}
		hole, err := seekHole(src, data, unix.SEEK_HOLE)
		if err != nil && !errors.Is(err, unix.ENXIO) {
			return true, err
		}
		if errors.Is(err, unix.ENXIO) || hole > size {
			hole = size
		}
		if hole <= data {
			// The known data ran up to the size the disk told; what lies past it is
			// read to the real end, so a file grown after the size was taken still
			// arrives whole, and a region is never cut short.
			j.far.add(size - off)
			break
		}
		if err := j.copyRun(src, dst, data, hole, false, false); err != nil {
			return true, err
		}
		j.far.add(hole - off) // the data copied and the hollow skipped
		off = hole
	}
	if err := unix.Ftruncate(dst, size); err != nil {
		return true, err
	}
	return true, nil
}

// copyByHand is copy_file_range saying no for a reason that means the bytes must
// be carried by hand: not the file's fault, the pair's or the kernel's.
func copyByHand(err error) bool {
	return errors.Is(err, unix.EXDEV) || errors.Is(err, unix.EINVAL) ||
		errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EOPNOTSUPP) ||
		errors.Is(err, unix.EPERM)
}

// seekHole is Seek with the two names the kernel gives it, retried on a signal.
func seekHole(fd int, off int64, whence int) (int64, error) {
	for {
		n, err := unix.Seek(fd, off, whence)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		return n, err
	}
}

// readLink reads a shortcut's target without following it or any name on the way.
func readLink(dirFd int, name string) (string, error) {
	buf := make([]byte, readlinkBufBytes)
	n, err := unix.Readlinkat(dirFd, name, buf)
	if err != nil {
		return "", err
	}
	return string(buf[:n]), nil
}

// dirNames lists the entries of a pinned directory, self names left out.
func dirNames(fd int) ([]string, error) {
	var out []string
	buf := make([]byte, walkBuffer)
	for {
		n, err := unix.Getdents(fd, buf)
		if err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}
			return nil, err
		}
		if n == 0 {
			return out, nil
		}
		if !cutRecords(fd, buf[:n], func(name []byte, _ fs.FileMode) {
			out = append(out, string(name))
		}) {
			return nil, unix.EIO
		}
	}
}

// note keeps the stamp a move needs, under the copy's own lock. A copy never
// reads it, so a copy leaves it empty.
func (j *copier) note(rel string, st *unix.Stat_t) {
	if !j.log.record {
		return
	}
	j.log.mu.Lock()
	j.log.copied[rel] = stampOf(st)
	j.log.mu.Unlock()
}

// addDir keeps a folder's final mode until the whole tree has landed.
func (j *copier) addDir(rel string, perm os.FileMode, ts unix.Timespec) {
	j.log.mu.Lock()
	j.log.dirs = append(j.log.dirs, pendingDirMode{path: rel, perm: perm, mtime: time.Unix(ts.Unix())})
	j.log.mu.Unlock()
}
