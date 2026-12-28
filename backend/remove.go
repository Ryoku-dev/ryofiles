// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/unix"
)

// folders are only opened below their parent's descriptor, so a swapped link leads nowhere
const manyRemovers = 8

var errChangedSinceCopy = errors.New("changed since it was copied")

var testRemoveWorkers atomic.Int32

// a var so a test can change the original meanwhile
var lookAtCopy = unix.Fstatat

// for tests, run before each entry; quiet says no other worker has work
var testRemoveHook atomic.Pointer[func(dirFd int, rel string, quiet func() bool)]

// only the one who counts left down to zero may close the folder, or a reused
// descriptor number could name somebody else's
type leaving struct {
	parent    *leaving
	name, rel string // rel is the entry's key in the move's log
	src, dst  int    // dst is the copy's folder, -1 in a delete for good
	left      atomic.Int32
}

type remover struct {
	copied map[string]copiedStamp // nil for a delete for good

	mu      sync.Mutex
	cond    *sync.Cond
	stack   []*leaving
	live    int // folders queued or being listed
	waiting int
	workers int
	err     error
}

// the walk goes on past an error, one entry that stays must not keep the others
func (r *remover) fail(err error) {
	if err == nil || r.copied == nil && errors.Is(err, unix.ENOENT) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err == nil {
		r.err = err
	}
}

func removeTree(parentFd, dstFd int, name, relative string, copied map[string]copiedStamp, workers int) error {
	r := &remover{copied: copied, workers: workers}
	r.cond = sync.NewCond(&r.mu)
	// the folder above the tree has no parent, so it is never closed or removed here
	r.entry(&leaving{src: parentFd, dst: dstFd}, name, relative, false)
	if r.live == 0 {
		return r.err
	}
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.work()
		}()
	}
	wg.Wait()
	return r.err
}

func (r *remover) work() {
	buf := make([]byte, walkBuffer)
	r.mu.Lock()
	defer r.mu.Unlock()
	for {
		for r.live > 0 && len(r.stack) == 0 {
			r.waiting++
			r.cond.Wait()
			r.waiting--
		}
		if r.live == 0 {
			return
		}
		f := r.stack[len(r.stack)-1]
		r.stack = r.stack[:len(r.stack)-1]
		r.mu.Unlock()
		r.folder(f, buf)
		r.mu.Lock()
		if r.live--; r.live == 0 {
			r.cond.Broadcast()
		}
	}
}

func (r *remover) folder(f *leaving, buf []byte) {
	err := r.open(f)
	if err != nil && errors.Is(err, unix.EACCES) && r.opensByName(f.parent, f.name) {
		err = r.open(f)
	}
	if err != nil {
		// an empty folder that may not be read still goes in a delete for good
		// and what took its name since it was listed goes as a file
		if r.copied != nil || unix.Unlinkat(f.parent.src, f.name, unix.AT_REMOVEDIR) != nil && unix.Unlinkat(f.parent.src, f.name, 0) != nil {
			r.fail(err)
		}
		r.release(f.parent)
		return
	}
	names, err := dirNamesWith(f.src, buf)
	r.fail(err)
	for _, one := range names {
		r.entry(f, one.name, f.rel+"/"+one.name, one.kind.IsDir())
	}
	r.release(f)
}

func (r *remover) open(f *leaving) error {
	src, err := openFolder(f.parent.src, f.name)
	if err != nil {
		return err
	}
	f.src, f.dst = src, -1
	if r.copied == nil {
		return nil
	}
	var st unix.Stat_t
	if err = askOpened(src, &st); err == nil {
		// the name may have gone to another folder since it was looked at
		if !r.unchanged(f.rel, &st) {
			err = errChangedSinceCopy
		} else {
			f.dst, err = openBeneath(f.parent.dst, path.Base(f.rel))
		}
	}
	if err != nil {
		unix.Close(src)
	}
	return err
}

func (r *remover) release(f *leaving) {
	for ; f.parent != nil && f.left.Add(-1) == 0; f = f.parent {
		unix.Close(f.src)
		if f.dst >= 0 {
			unix.Close(f.dst)
		}
		if r.copied != nil {
			var st unix.Stat_t
			if err := lookAt(f.parent.src, f.name, &st); err != nil {
				r.fail(err)
				continue
			}
			if !r.unchanged(f.rel, &st) {
				r.fail(errChangedSinceCopy)
				continue
			}
		}
		err := unix.Unlinkat(f.parent.src, f.name, unix.AT_REMOVEDIR)
		if err != nil && errors.Is(err, unix.EACCES) && r.opens(f.parent) {
			err = unix.Unlinkat(f.parent.src, f.name, unix.AT_REMOVEDIR)
		}
		r.fail(err)
	}
}

// opens gives the owner rwx to a folder of the item that may not be written, the
// way Go's module cache makes them, so what is inside can be taken out. A move
// leaves the originals as they are, and the folder above the item is not the item.
func (r *remover) opens(f *leaving) bool {
	if r.copied != nil || f.parent == nil {
		return false
	}
	var st unix.Stat_t
	if unix.Fstat(f.src, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFDIR {
		return false
	}
	return unix.Fchmod(f.src, st.Mode&0o0777|0o700) == nil
}

// opensByName is for a folder that cannot even be opened: it is pinned without
// following a link and changed through /proc/self/fd, as permissions.go does
func (r *remover) opensByName(d *leaving, name string) bool {
	if r.copied != nil {
		return false
	}
	const pin = unix.O_PATH | unix.O_NOFOLLOW | unix.O_CLOEXEC
	fd, err := unix.Openat(d.src, name, pin, 0)
	if errors.Is(err, unix.EACCES) && r.opens(d) {
		fd, err = unix.Openat(d.src, name, pin, 0) // the folder around it may not be searched
	}
	if err != nil {
		return false
	}
	defer unix.Close(fd)
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFDIR {
		return false
	}
	return unix.Chmod(fmt.Sprintf("/proc/self/fd/%d", fd), st.Mode&0o0777|0o700) == nil
}

func (r *remover) unchanged(rel string, st *unix.Stat_t) bool {
	was, ok := r.copied[rel]
	now := stampOf(st)
	was.length = 0 // the source stamp never carries it; it is checked on the copy
	if now.mode == unix.S_IFDIR {
		// a folder's own size and date follow its contents
		was.size, was.mtime = now.size, now.mtime
	}
	return ok && was == now
}

func (r *remover) entry(d *leaving, name, rel string, folder bool) {
	if hook := testRemoveHook.Load(); hook != nil {
		(*hook)(d.src, rel, func() bool {
			r.mu.Lock()
			defer r.mu.Unlock()
			return r.workers == 1 || len(r.stack) == 0 && r.waiting == r.workers-1
		})
	}
	var st unix.Stat_t
	if r.copied == nil && folder {
		st.Mode = unix.S_IFDIR // as listed, folder() sees when it is none any more
	} else if r.copied == nil {
		err := unix.Unlinkat(d.src, name, 0)
		if err != nil && errors.Is(err, unix.EACCES) && r.opens(d) {
			err = unix.Unlinkat(d.src, name, 0)
		}
		if err == nil {
			return
		}
		// Linux says EACCES for a folder too when its parent may not be written
		if lookAt(d.src, name, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFDIR {
			r.fail(err)
			return
		}
	} else {
		// first, the original has to be looked at right before it goes
		if err := r.copyIsThere(d, rel); err != nil {
			r.fail(err)
			return
		}
		if err := lookAt(d.src, name, &st); err != nil {
			r.fail(err)
			return
		}
		if !r.unchanged(rel, &st) {
			r.fail(errChangedSinceCopy)
			return
		}
	}
	if st.Mode&unix.S_IFMT == unix.S_IFDIR {
		f := &leaving{parent: d, name: name, rel: rel}
		f.left.Store(1)
		d.left.Add(1)
		r.mu.Lock()
		r.stack = append(r.stack, f)
		r.live++
		r.cond.Signal()
		r.mu.Unlock()
		return
	}
	r.fail(unix.Unlinkat(d.src, name, 0))
}

func (r *remover) copyIsThere(d *leaving, rel string) error {
	was, ok := r.copied[rel]
	if !ok || was.mode == unix.S_IFDIR {
		return nil // unchanged and open look at these
	}
	var st unix.Stat_t
	err := lookAtCopy(d.dst, path.Base(rel), &st, unix.AT_SYMLINK_NOFOLLOW)
	for err == unix.EINTR {
		err = lookAtCopy(d.dst, path.Base(rel), &st, unix.AT_SYMLINK_NOFOLLOW)
	}
	if err != nil {
		return err
	}
	if st.Mode&unix.S_IFMT != was.mode || was.mode == unix.S_IFREG && st.Size != was.length {
		return errChangedSinceCopy
	}
	return nil
}

// more workers are no faster on btrfs, and a turning disk takes one reader.
// at is only compared as text: a statfs by name would follow a link to a dead share
func removeWorkers(fd int, at string) int {
	if n := int(testRemoveWorkers.Load()); n > 0 {
		return n
	}
	for _, disk := range disks.oneReader(at) {
		if disk != "" {
			return 1
		}
	}
	var st unix.Statfs_t
	if unix.Fstatfs(fd, &st) == nil && st.Type == unix.BTRFS_SUPER_MAGIC {
		return 1
	}
	return manyRemovers
}

// name is the original in parentFd, relative its copy below root
func removeCopiedAt(parentFd int, name, relative string, copied map[string]copiedStamp, root *os.Root) error {
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	dstFd := int(dir.Fd())
	workers := min(removeWorkers(parentFd, filepath.Join(fdPath(parentFd), name)), removeWorkers(dstFd, root.Name()))
	return removeTree(parentFd, dstFd, name, relative, copied, workers)
}

func removeAllAt(rootFd int, relative string) error {
	parent := rootFd
	if above := filepath.Dir(relative); above != "." {
		fd, err := openDeep(rootFd, above)
		if errors.Is(err, unix.ENOENT) {
			return nil
		}
		if err != nil {
			return err
		}
		defer unix.Close(fd)
		parent = fd
	}
	name := filepath.Base(relative)
	return removeTree(parent, -1, name, name, nil, removeWorkers(parent, filepath.Join(fdPath(parent), name)))
}

// the kernel takes no more than PathMax bytes of path in one call
func openDeep(root int, rel string) (int, error) {
	at := root
	for {
		step, rest := rel, ""
		if len(rel) >= unix.PathMax {
			cut := strings.LastIndexByte(rel[:unix.PathMax], '/')
			if cut < 0 {
				cut = len(rel)
			}
			step, rest = rel[:cut], strings.TrimPrefix(rel[cut:], "/")
		}
		next, err := openBeneath(at, step)
		if at != root {
			unix.Close(at)
		}
		if err != nil || rest == "" {
			return next, err
		}
		at, rel = next, rest
	}
}

// copiesAreWhole makes sure a move copied every regular file as long as it read,
// before any original is taken away. A copy that came out short, cut after it was
// written, keeps every original and the move says so with the change it uses today.
func copiesAreWhole(root *os.Root, copied map[string]copiedStamp) error {
	folders := map[string][]string{}
	for rel, cs := range copied {
		if cs.mode == unix.S_IFREG {
			folders[path.Dir(rel)] = append(folders[path.Dir(rel)], rel)
		}
	}
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	rootFd := int(dir.Fd())

	look := func(folder string, files []string) error {
		at := rootFd
		if folder != "." {
			fd, err := openDeep(rootFd, folder)
			if err != nil {
				return err
			}
			defer unix.Close(fd)
			at = fd
		}
		for _, rel := range files {
			var st unix.Stat_t
			if err := lookAt(at, path.Base(rel), &st); err != nil {
				return err
			}
			if st.Mode&unix.S_IFMT != unix.S_IFREG || st.Size != copied[rel].length {
				return errChangedSinceCopy
			}
		}
		return nil
	}
	queue := make(chan string, len(folders))
	for folder := range folders {
		queue <- folder
	}
	close(queue)
	var wg sync.WaitGroup
	var bad atomic.Pointer[error]
	for range removeWorkers(rootFd, root.Name()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for folder := range queue {
				if bad.Load() != nil {
					return
				}
				if err := look(folder, folders[folder]); err != nil {
					bad.CompareAndSwap(nil, &err)
				}
			}
		}()
	}
	wg.Wait()
	if err := bad.Load(); err != nil {
		return *err
	}
	return nil
}
