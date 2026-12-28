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
	// smaller ones are read, asking for a reflink mostly costs a call that fails
	smallCopyMax = 64 << 10
	// cfrChunk is how much copy_file_range is asked for at a time.
	cfrChunk = 4 << 20
	// rwChunk is the buffer the bytes go through when both a reflink and
	// copy_file_range are refused.
	rwChunk = 1 << 20
)

// btrfs has written a small file out by then, a reflink before that waits for the disk
var settleTime = time.Minute

// copier carries the state of one tree copy, shared by its workers.
type copier struct {
	ctx      context.Context
	log      *copyLog
	far      *progress
	tr       *treeJob           // set while a tree fans out, nil for a single entry
	cancel   context.CancelFunc // stops every worker at the first error
	cloneOff atomic.Bool        // a reflink was refused: do not ask again this job
	noNotes  atomic.Bool        // the same for user attributes
	hollows  bool               // the destination's filesystem keeps holes
	reserves bool               // ext4 is quicker when the space is set aside first
	settled  int64              // btrfs: a small file unchanged since then is reflinked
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
	// finish is what a folder still gets once all below it is done: its rights and its
	// date, set through its own descriptor just before that closes.
	finish bool
	rights rights
	mtim   unix.Timespec
	umask  uint32 // what the files copied into this folder lose of their bits
}

// batchFiles is how many files ride the stack as one job. A flat folder of many
// photos still fans out, but the stack holds lists, not one entry per file. A folder
// with fewer files is one worker's own, for two in one folder wait for each other,
// unless its files are big.
const (
	batchFiles = 64
	shareSize  = 256 << 10
)

func (n *node) release(j *copier) {
	if n.refs.Add(-1) == 0 {
		// before the rights, which may shut the folder
		if n.src >= 0 && n.dst >= 0 {
			j.keepNotes(n.src, n.dst)
		}
		if n.src >= 0 {
			unix.Close(n.src)
		}
		if n.dst >= 0 {
			if n.finish {
				n.rights.give(n.dst)
				setTime(n.dst, n.mtim)
			}
			unix.Close(n.dst)
		}
		if n.parent != nil {
			n.parent.release(j)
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
	idle  atomic.Int32 // workers with nothing to do right now
}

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
	if err := lookAt(dirFd, name, &st); err != nil {
		return false, err
	}
	jctx, cancel := context.WithCancel(ctx)
	defer cancel()
	j := &copier{ctx: jctx, log: log, far: progressOf(ctx), cancel: cancel}
	j.note(relative, &st)

	rf, err := root.Open(".")
	if err != nil {
		return false, err
	}
	defer rf.Close()
	rfd := int(rf.Fd())
	j.hollows = keepsHoles(rfd)
	var fs unix.Statfs_t
	if unix.Fstatfs(rfd, &fs) == nil {
		j.reserves = fs.Type == unix.EXT4_SUPER_MAGIC
		if fs.Type == unix.BTRFS_SUPER_MAGIC {
			j.settled = time.Now().Add(-settleTime).Unix()
		}
	}

	switch st.Mode & unix.S_IFMT {
	case unix.S_IFLNK:
		if err := layLink(dirFd, name, rfd, relative, st.Mtim); err != nil {
			return false, err
		}
		return true, nil
	case unix.S_IFREG:
		return j.copyFile(rfd, relative, dirFd, name, &st)
	case unix.S_IFDIR:
		// The real rights wait for the end (applyDirModes) so a read-only source
		// folder can still be filled, and so a failed copy stays removable
		// (OB-029). A name already taken is reported, never written over.
		if err := unix.Mkdirat(rfd, relative, 0o700); err != nil {
			return false, err
		}
		src, err := openFolder(dirFd, name)
		if err != nil {
			return true, unreadable(err, msgCouldNotOpenFolder)
		}
		dst, err := openBeneath(rfd, relative)
		if err != nil {
			unix.Close(src)
			return true, err
		}
		if err := askOpened(src, &st); err != nil {
			unix.Close(src)
			unix.Close(dst)
			return true, err
		}
		j.addDir(relative, rightsOf(src, &st, 0), st.Mtim)
		w := workers
		isFat := fat
		if w <= 0 {
			w, isFat = copyWorkers(fdPath(src), fdPath(dst), dst)
		}
		top := &node{src: src, dst: dst, rel: relative, umask: umaskIn(dst)}
		top.refs.Store(1)
		return true, j.runTree(top, w, isFat)
	default:
		if err := laySpecial(rfd, relative, st.Mode, st.Mtim); err != nil {
			return false, err
		}
		return true, nil
	}
}

// vars so a test can play a drive that has no links or pipes, such as FAT
var (
	symlinkAt  = unix.Symlinkat
	makeNodeAt = unix.Mknodat
)

// layLink lays a shortcut as it reads and never follows it
func layLink(dirFd int, name string, rfd int, relative string, to unix.Timespec) error {
	target, err := readLink(dirFd, name)
	if err != nil {
		return err
	}
	if err := symlinkAt(target, rfd, relative); err != nil {
		return unsupportedHere(err)
	}
	setLinkTime(rfd, relative, to)
	return nil
}

// laySpecial makes a pipe or socket anew. A device stays refused.
func laySpecial(rfd int, relative string, mode uint32, to unix.Timespec) error {
	kind := mode & unix.S_IFMT
	if kind != unix.S_IFIFO && kind != unix.S_IFSOCK {
		return errors.New("not a regular file")
	}
	if err := makeNodeAt(rfd, relative, kind|mode&0o777&^umaskIn(rfd), 0); err != nil {
		return unsupportedHere(err)
	}
	setLinkTime(rfd, relative, to)
	return nil
}

// FAT says EPERM, which would read as a folder one may not write
func unsupportedHere(err error) error {
	if errors.Is(err, unix.EPERM) || errors.Is(err, unix.ENOTSUP) {
		return apiError(errUnsupported, msgLinkUnsupported)
	}
	return err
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

// work drains the stack until the whole tree is laid out. A node is counted in
// live before it is opened and released after it is done, so the workers stop on
// their own. Each worker keeps one scratch buffer for the life of the job.
func (t *treeJob) work(wg *sync.WaitGroup) {
	defer wg.Done()
	var scratch []byte // one buffer per worker, kept for the whole job
	for {
		t.mu.Lock()
		for t.live > 0 && len(t.stack) == 0 {
			t.idle.Add(1)
			t.cond.Wait()
			t.idle.Add(-1)
		}
		if t.live == 0 {
			t.mu.Unlock()
			return
		}
		n := t.stack[len(t.stack)-1]
		t.stack = t.stack[:len(t.stack)-1]
		t.mu.Unlock()
		if err := t.job(n, &scratch); err != nil {
			t.noteFirst(err)
		}
		n.release(t.copier)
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
func (t *treeJob) job(n *node, buf *[]byte) error {
	if t.dead() {
		return t.ctx.Err()
	}
	if n.files != nil {
		return t.copyFiles(n, buf)
	}
	if n.src < 0 {
		if err := n.open(); err != nil {
			return err
		}
		if !n.finish {
			// closed to its owner only at the very end: a copy that fails must
			// still be able to clear it away
			t.addDir(n.rel, n.rights, n.mtim)
		}
	}
	return t.process(n, buf)
}

// open pins a folder on both sides below its parent, which the parent's live
// count keeps open until this happens. Nothing is read or written outside the
// two descriptors the parent already holds.
func (n *node) open() error {
	src, err := openFolder(n.parent.src, n.name)
	if err != nil {
		return unreadable(err, msgCouldNotOpenFolder)
	}
	dst, err := openBeneath(n.parent.dst, n.name)
	if err != nil {
		unix.Close(src)
		return err
	}
	n.src, n.dst = src, dst
	var st unix.Stat_t
	if err := askOpened(src, &st); err != nil {
		return err
	}
	n.rights, n.mtim = rightsOf(src, &st, 0), st.Mtim
	n.finish = st.Mode&0o700 == 0o700
	n.umask = umaskIn(dst)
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
// The last list is copied here and now.
func (t *treeJob) process(n *node, buf *[]byte) error {
	children, err := dirNames(n.src)
	if err != nil {
		return err
	}
	var files []string
	list := func() *node {
		kid := &node{parent: n, src: -1, dst: -1, rel: n.rel, files: files}
		kid.refs.Store(1)
		n.refs.Add(1)
		files = nil
		return kid
	}
	for _, entry := range children {
		child := entry.name
		if err := waitWhilePaused(t.ctx); err != nil {
			return err
		}
		if t.dead() {
			return t.ctx.Err()
		}
		if entry.kind.IsRegular() {
			// its stamp is taken when its turn comes
			if files = append(files, child); len(files) == batchFiles {
				t.push(list())
			}
			continue
		}
		var cst unix.Stat_t
		if err := lookAt(n.src, child, &cst); err != nil {
			return err
		}
		rel := n.rel + "/" + child
		switch cst.Mode & unix.S_IFMT {
		case unix.S_IFLNK:
			t.note(rel, &cst)
			if err := layLink(n.src, child, n.dst, child, cst.Mtim); err != nil {
				return err
			}
		case unix.S_IFDIR:
			t.note(rel, &cst)
			if err := unix.Mkdirat(n.dst, child, 0o700); err != nil {
				return err
			}
			kid := &node{parent: n, src: -1, dst: -1, rel: rel, name: child}
			kid.refs.Store(1)
			n.refs.Add(1)
			t.push(kid)
		default:
			t.note(rel, &cst)
			if err := laySpecial(n.dst, child, cst.Mode, cst.Mtim); err != nil {
				return err
			}
		}
	}
	if len(files) == 0 {
		return nil
	}
	last := list()
	defer last.release(t.copier)
	return t.copyFiles(last, buf)
}

// copyFiles lays one list of regular files, each opened and written below the
// folder they live in. The stamp is that of the opened file, so a move takes no
// other file away that got the name meanwhile.
func (t *treeJob) copyFiles(n *node, buf *[]byte) error {
	parent := n.parent
	files := n.files
	// a big file hands half of the rest to a worker that has nothing to do
	share := func(size int64) {
		if size < shareSize || len(files) == 0 || t.idle.Load() == 0 {
			return
		}
		half := &node{parent: parent, src: -1, dst: -1, rel: n.rel, files: files[len(files)/2:]}
		half.refs.Store(1)
		parent.refs.Add(1)
		files = files[:len(files)/2]
		t.push(half)
	}
	for len(files) > 0 {
		child := files[0]
		files = files[1:]
		if err := waitWhilePaused(t.ctx); err != nil {
			return err
		}
		if t.dead() {
			return t.ctx.Err()
		}
		var cst unix.Stat_t
		rel := n.rel + "/" + child
		created, written, end, err := t.copyFileCore(parent.dst, child, parent.src, child, &cst, parent.umask, buf, share)
		if err != nil {
			return err
		}
		t.note(rel, &cst)
		if created {
			// A move keeps its own check: never let the original go for a copy
			// that came out shorter than what this read.
			t.setLength(rel, written)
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
		dir.release(t.copier)
		list.release(t.copier)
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

// testCopyCount, when a test sets it, makes every file copy record how many are
// running at once, so a test can prove a flat folder still fans out to workers.
var testCopyCount atomic.Bool
var testCopyBusy, testCopyPeak atomic.Int32

// testCopyHold, when a test sets it, runs inside the counted window of each file,
// so a test can hold several files mid-copy at once and see the fan-out.
var testCopyHold atomic.Pointer[func()]

// watchEnter notes one more file is being copied and keeps the high water mark.
func watchEnter() {
	n := testCopyBusy.Add(1)
	for {
		p := testCopyPeak.Load()
		if n <= p || testCopyPeak.CompareAndSwap(p, n) {
			return
		}
	}
}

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

// testNoHoles, when a test sets it, makes every destination one that keeps no holes.
var testNoHoles atomic.Bool

// keepsHoles says whether a hole costs nothing on the filesystem fd stands on. FAT,
// exFAT and NTFS fill one with zeros inside a single call that no stop and no pause
// can reach, minutes for a big image, so only the ones known to keep holes get them.
func keepsHoles(fd int) bool {
	var st unix.Statfs_t
	if testNoHoles.Load() || unix.Fstatfs(fd, &st) != nil {
		return false
	}
	switch uint32(st.Type) {
	case unix.EXT4_SUPER_MAGIC, unix.BTRFS_SUPER_MAGIC, unix.XFS_SUPER_MAGIC, unix.F2FS_SUPER_MAGIC,
		unix.BCACHEFS_SUPER_MAGIC, unix.TMPFS_MAGIC, unix.OVERLAYFS_SUPER_MAGIC, unix.NFS_SUPER_MAGIC, zfsMagic:
		return true
	}
	return false
}

// zfsMagic is what ZFS calls itself; the kernel's own headers do not name it.
const zfsMagic = 0x2fc12fc1

// fdPath names the folder an open descriptor stands on, so the disk rules can
// be asked without threading a path through the copy.
func fdPath(fd int) string {
	p, err := os.Readlink(fmt.Sprintf("/proc/self/fd/%d", fd))
	if err != nil {
		return ""
	}
	return p
}

// unreadable says it is the source that is locked, the rest would blame the destination
func unreadable(err error, says string) error {
	if errors.Is(err, unix.EACCES) {
		return apiError(errReadFailed, says)
	}
	return err
}

// openFolder pins a source directory without following its last link.
func openFolder(parent int, name string) (int, error) {
	return openThere(parent, name, &unix.OpenHow{
		Flags:   uint64(unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC),
		Resolve: unix.RESOLVE_NO_SYMLINKS,
	})
}

// openBeneath pins a destination directory, and RESOLVE_BENEATH keeps it inside
// the root we opened, so no swap can lead a write out of the chosen folder.
func openBeneath(parent int, name string) (int, error) {
	return openThere(parent, name, &unix.OpenHow{
		Flags:   uint64(unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC),
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS,
	})
}

// copyFile writes one regular file and keeps its date. The boolean says whether
// the file was made here, false when the name was taken.
func (j *copier) copyFile(dstFd int, dstName string, srcFd int, srcName string, st *unix.Stat_t) (bool, error) {
	var buf []byte
	created, written, end, err := j.copyFileCore(dstFd, dstName, srcFd, srcName, st, umaskIn(dstFd), &buf, nil)
	if created && err == nil {
		j.note(dstName, st) // the file we opened, not the one that had the name before
		j.setLength(dstName, written)
	}
	if end != nil {
		if e := end(); e != nil {
			return true, e
		}
	}
	return created, err
}

// setTime sets the date of an open file or folder. A filesystem that cannot store it
// keeps the copy anyway.
func setTime(fd int, to unix.Timespec) {
	_ = unix.UtimesNanoAt(fd, "", []unix.Timespec{to, to}, unix.AT_EMPTY_PATH)
}

func setLinkTime(dir int, name string, to unix.Timespec) {
	_ = unix.UtimesNanoAt(dir, name, []unix.Timespec{to, to}, unix.AT_SYMLINK_NOFOLLOW)
}

// copyFileCore lays the bytes and hands back the file's end (its date, then the
// close) instead of running it, so a tree on a FAT drive can move that slow work
// off its worker. It also hands back the length the copy came to. The caller runs
// end, or the tree files it away. end is nil when no file was made or the copy
// failed. st becomes what the opened file is, and opened hears its size.
func (j *copier) copyFileCore(dstFd int, dstName string, srcFd int, srcName string, st *unix.Stat_t, umask uint32, buf *[]byte, opened func(size int64)) (bool, int64, func() error, error) {
	fireCopyTrap(dstFd, srcFd, dstName)
	src, err := openToRead(srcFd, srcName)
	if err != nil {
		return false, 0, nil, unreadable(err, msgCouldNotRead)
	}
	defer unix.Close(src)
	if err := askOpened(src, st); err != nil {
		return false, 0, nil, err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return false, 0, nil, errors.New("not a regular file")
	}
	r := rightsOf(src, st, umask)

	if opened != nil {
		opened(st.Size)
	}
	dst, err := unix.Openat(dstFd, dstName,
		unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return false, 0, nil, err
	}
	if testCopyCount.Load() {
		watchEnter()
		defer testCopyBusy.Add(-1)
		if h := testCopyHold.Load(); h != nil {
			(*h)()
		}
	}
	written, err := j.transfer(src, dst, st, buf)
	if err != nil {
		unix.Close(dst)
		return true, 0, nil, err
	}
	j.keepNotes(src, dst)
	end := func() error {
		// A copy keeps its date to the nanosecond, or sorting by date stops meaning
		// anything. A filesystem that cannot store it keeps the copy anyway.
		r.give(dst)
		setTime(dst, st.Mtim)
		return unix.Close(dst)
	}
	return true, written, end, nil
}

// transfer moves the bytes and says how long the copy came to. A clone is asked
// for first, then the holes are kept, then the rest is read to its real end.
func (j *copier) transfer(src, dst int, st *unix.Stat_t, buf *[]byte) (int64, error) {
	size := st.Size
	// One reflink shares a whole file, holes included, so a sparse image stays one
	// clone instead of being laid out extent by extent. A file too small to be worth
	// a reflink is read instead. The length of the copy is what the disk says it
	// is, not what the source claimed.
	small := size <= smallCopyMax && st.Ctim.Sec >= j.settled
	if size > 0 && !small && !j.cloneOff.Load() && !testCopyNoClone.Load() {
		if cerr := unix.IoctlFileClone(dst, src); cerr == nil {
			j.far.add(size)
			var cs unix.Stat_t
			if serr := askOpened(dst, &cs); serr != nil {
				return 0, serr
			}
			return cs.Size, nil
		} else if errors.Is(cerr, unix.EOPNOTSUPP) || errors.Is(cerr, unix.ENOTTY) || errors.Is(cerr, unix.EXDEV) {
			j.cloneOff.Store(true)
		}
	}
	// A file with holes is copied a region at a time so the hollow stays hollow,
	// whether or not it is small, where the destination can keep it so.
	if j.hollows && size > 0 && int64(st.Blocks)*512 < size {
		end, holes, err := j.copySparse(src, dst, size, buf)
		if err != nil {
			return 0, err
		}
		if holes {
			// The size was a hint. What grew past it still belongs to the file.
			return j.copyStream(src, dst, end, buf, true)
		}
	}
	// A small file is read straight into the worker's buffer and written back: no
	// copy_file_range, and one more read at the spot says where the file ends.
	if size <= smallCopyMax {
		return j.copyStream(src, dst, 0, buf, true)
	}
	// A known length: copy_file_range fills it, then one read at that place decides
	// whether anything lies past it. There is no second copy_file_range that only
	// answers zero at the end of the file.
	if j.reserves {
		_ = unix.Fallocate(dst, unix.FALLOC_FL_KEEP_SIZE, 0, size)
	}
	end, err := j.copyRun(src, dst, 0, size, true, buf)
	if err != nil {
		return 0, err
	}
	if j.reserves && end < size {
		// the file ended early, so give back what was set aside behind it
		if err := unix.Ftruncate(dst, end); err != nil {
			return end, err
		}
	}
	return j.copyStream(src, dst, end, buf, true)
}

// copyStream carries bytes by hand from off to a real end of the read, through the
// worker's buffer, which is made once and kept. One read that brings nothing is the
// end, so a file that reports no size (every file under /proc) or that grew while it
// was read arrives whole. count adds the bytes to the progress.
func (j *copier) copyStream(src, dst int, off int64, buf *[]byte, count bool) (int64, error) {
	for {
		if err := waitWhilePaused(j.ctx); err != nil {
			return off, err
		}
		if *buf == nil {
			*buf = make([]byte, rwChunk)
		}
		m, err := unix.Pread(src, *buf, off)
		if err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}
			return off, err
		}
		if m == 0 {
			return off, nil
		}
		if err := writeAll(dst, (*buf)[:m], off); err != nil {
			return off, err
		}
		if count {
			j.far.add(int64(m))
		}
		off += int64(m)
	}
}

// writeAll puts a whole buffer at a place, again and again until it is all there.
func writeAll(fd int, b []byte, off int64) error {
	w := 0
	for w < len(b) {
		k, err := unix.Pwrite(fd, b[w:], off+int64(w))
		if err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}
			return err
		}
		w += k
	}
	return nil
}

// copyRun moves the bytes of [off, to) with copy_file_range in pieces of at most
// cfrChunk. A call refused before the first byte means this pair cannot use it, and
// the rest goes by hand through the worker's buffer. Every pass asks the pause gate
// first, so a cancel is returned and never taken for the end of the region. It says
// how far it came: short of to means the file ended there, whatever its size claims.
func (j *copier) copyRun(src, dst int, off, to int64, count bool, buf *[]byte) (int64, error) {
	useRW := false
	cur := off
	for cur < to {
		if err := waitWhilePaused(j.ctx); err != nil {
			return cur, err
		}
		if !useRW {
			want := cfrChunk
			if to-cur < int64(want) {
				want = int(to - cur)
			}
			so, do := cur, cur
			got, err := unix.CopyFileRange(src, &so, dst, &do, want, 0)
			if err == nil {
				if got == 0 {
					// A zero before the known end: the read decides if words remain.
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
				return cur, err
			}
			useRW = true
		}
		if *buf == nil {
			*buf = make([]byte, rwChunk)
		}
		read := int64(len(*buf))
		if to-cur < read {
			read = to - cur
		}
		m, err := unix.Pread(src, (*buf)[:read], cur)
		if err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}
			return cur, err
		}
		if m == 0 {
			return cur, nil
		}
		if err := writeAll(dst, (*buf)[:m], cur); err != nil {
			return cur, err
		}
		if count {
			j.far.add(int64(m))
		}
		cur += int64(m)
	}
	return cur, nil
}

// copySparse copies only the data of a file that has holes, then sets its length
// so the holes stay, and says where the file ended. That can be short of size: a
// file under /sys claims 4096 bytes and holds eighteen, and another may be cut
// while it is read. A filesystem that will not report holes says EINVAL on the
// first seek, and the whole file is read instead. Progress moves as each region
// and each hollow is passed, so a large image fills the bar while it runs.
func (j *copier) copySparse(src, dst int, size int64, buf *[]byte) (end int64, holes bool, err error) {
	// hollow counts what is empty up to a place, or up to where the file ends by now.
	hollow := func(to int64) error {
		var now unix.Stat_t
		if err := askOpened(src, &now); err != nil {
			return err
		}
		if to = min(to, now.Size); to > end {
			j.far.add(to - end)
			end = to
		}
		return nil
	}
	for end < size {
		data, err := seekHole(src, end, unix.SEEK_DATA)
		if errors.Is(err, unix.ENXIO) {
			if err := hollow(size); err != nil {
				return end, true, err
			}
			break
		}
		if errors.Is(err, unix.EINVAL) {
			return 0, false, nil
		}
		if err != nil {
			return end, true, err
		}
		hole, err := seekHole(src, data, unix.SEEK_HOLE)
		if err != nil && !errors.Is(err, unix.ENXIO) {
			return end, true, err
		}
		if errors.Is(err, unix.ENXIO) || hole > size {
			hole = size
		}
		if hole <= data {
			// The kernel gave a hole that does not lie past its data. That is not read
			// as "the rest is hollow": the whole rest is copied by reading, so no region
			// is ever skipped.
			data, hole = end, size
		}
		came, err := j.copyRun(src, dst, data, hole, false, buf)
		if err != nil {
			return end, true, err
		}
		if came == data {
			// Not one byte where there was data: the file was cut at or before it.
			if err := hollow(data); err != nil {
				return end, true, err
			}
			break
		}
		j.far.add(came - end) // the data copied and the hollow skipped
		end = came
		if came < hole {
			break // the file ended inside this region
		}
	}
	if err := unix.Ftruncate(dst, end); err != nil {
		return end, true, err
	}
	return end, true, nil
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
	for err == unix.EINTR {
		n, err = unix.Readlinkat(dirFd, name, buf)
	}
	if err != nil {
		return "", err
	}
	return string(buf[:n]), nil
}

// inFolder is one entry of a folder: its name and what the folder says it is.
type inFolder struct {
	name string
	kind fs.FileMode
}

// dirNames lists the entries of a pinned directory, self names left out.
func dirNames(fd int) ([]inFolder, error) {
	return dirNamesWith(fd, make([]byte, walkBuffer))
}

func dirNamesWith(fd int, buf []byte) ([]inFolder, error) {
	var out []inFolder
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
		if !cutRecords(fd, buf[:n], func(name []byte, kind fs.FileMode) {
			out = append(out, inFolder{string(name), kind})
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

// setLength records how long the copy of a regular file came to, so a move can
// leave the original when the copy on the disk is shorter than what it read. Only
// a move keeps the log, so a copy pays nothing here.
func (j *copier) setLength(rel string, n int64) {
	if !j.log.record {
		return
	}
	j.log.mu.Lock()
	if cs, ok := j.log.copied[rel]; ok {
		cs.length = n
		j.log.copied[rel] = cs
	}
	j.log.mu.Unlock()
}

// addDir keeps a folder's final rights until the whole tree has landed.
func (j *copier) addDir(rel string, r rights, ts unix.Timespec) {
	j.log.mu.Lock()
	j.log.dirs = append(j.log.dirs, pendingDirMode{path: rel, rights: r, mtime: time.Unix(ts.Unix())})
	j.log.mu.Unlock()
}
