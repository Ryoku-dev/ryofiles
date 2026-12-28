// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io/fs"
	"runtime"
	"sort"
	"sync"

	"golang.org/x/sys/unix"
)

// walkWorkers is how many folders the walk reads at once. Up to sixteen each
// one still made a search faster; past that the workers wait for each other. A
// disk with one head is kept at one by walkersFor.
const walkWorkers = 16

// walkBuffer holds a few hundred directory records. getdents answers with at
// most one buffer of them, and a bigger buffer only costs a copy of names that
// fit anyway.
const walkBuffer = 64 << 10

// walkHeader is where a directory record's fields stand: inode and offset first,
// then the length, the type, and the name to the end of the record.
const walkHeader = 19

// walkersFor says how many folders to read at once below path. A disk with one
// head answers reads one at a time whatever asks, so several workers only make
// the head move back and forth.
func walkersFor(path string) int {
	if spindleFor(path) != nil {
		return 1
	}
	return min(walkWorkers, max(2, runtime.GOMAXPROCS(0)))
}

// under names a thing inside a folder, and keeps one slash at the top.
func under(dir, name string) string {
	if dir == "/" {
		return "/" + name
	}
	return dir + "/" + name
}

// folderStack is the walk's work: paths of folders still to read, the last one
// pushed taken first. It is over when nothing is left and nobody is reading.
type folderStack struct {
	mu      sync.Mutex
	cond    sync.Cond
	paths   []string
	reading int
	dead    bool
}

// take waits for a folder to read. The end wakes everyone: an empty stack with
// nobody reading is the walk being done, and a cancel makes it dead at once.
func (s *folderStack) take() (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for {
		if s.dead {
			return "", false
		}
		if n := len(s.paths); n > 0 {
			last := s.paths[n-1]
			s.paths[n-1] = ""
			s.paths = s.paths[:n-1]
			s.reading++
			return last, true
		}
		if s.reading == 0 {
			s.dead = true
			s.cond.Broadcast()
			return "", false
		}
		s.cond.Wait()
	}
}

// giveBack returns the folder just read and adds the ones inside it. Both happen
// under one lock, or the last reader could end the walk between them with
// folders still in its hand.
func (s *folderStack) giveBack(subs []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reading--
	if s.dead {
		return
	}
	for i := len(subs) - 1; i >= 0; i-- {
		s.paths = append(s.paths, subs[i])
	}
	if s.reading == 0 && len(s.paths) == 0 {
		s.dead = true
	}
	s.cond.Broadcast()
}

// halt ends the walk for everyone, so a worker that waits wakes and leaves.
func (s *folderStack) halt() {
	s.mu.Lock()
	s.dead = true
	s.mu.Unlock()
	s.cond.Broadcast()
}

// walkFolders reads every folder below root, several at once. each gets every
// entry; it runs on several goroutines, one per worker number, and name is only
// good during the call. It answers whether to go into a folder. skip, when not
// nil, is asked again right before a folder is opened.
func walkFolders(ctx context.Context, root string, workers int,
	each func(worker int, dir string, fd int, name []byte, kind fs.FileMode) bool,
	skip func(dir string) bool) error {
	if workers < 1 {
		workers = 1
	}
	walkCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	stack := &folderStack{paths: []string{root}}
	stack.cond.L = &stack.mu
	stop := context.AfterFunc(walkCtx, stack.halt)
	defer stop()

	var failed error
	var mark sync.Mutex
	var done sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		done.Add(1)
		go func(worker int) {
			defer done.Done()
			var buf []byte
			var subs []string
			for {
				dir, ok := stack.take()
				if !ok {
					return
				}
				subs = subs[:0]
				err := readFolder(walkCtx, root, dir, worker, &buf, &subs, each, skip)
				if len(subs) > 1 {
					sort.Strings(subs)
				}
				stack.giveBack(subs)
				if err != nil {
					mark.Lock()
					if failed == nil {
						failed = err
					}
					mark.Unlock()
					cancel()
					return
				}
			}
		}(worker)
	}
	done.Wait()
	if err := ctx.Err(); err != nil {
		return err
	}
	mark.Lock()
	defer mark.Unlock()
	return failed
}

// readFolder hands every entry of dir to each and collects the folders inside it
// that are gone into. The records are cut out of the buffer as the kernel laid
// them out, so an entry costs no allocation and only a folder that is gone into
// costs a string. A folder that cannot be read is left out, and only the root
// says so with an error.
func readFolder(ctx context.Context, root, dir string, worker int, buf *[]byte, subs *[]string,
	each func(worker int, dir string, fd int, name []byte, kind fs.FileMode) bool,
	skip func(dir string) bool) error {
	top := dir == root
	if skip != nil && !top && skip(dir) {
		return nil
	}
	fd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		if top {
			return err
		}
		return nil
	}
	defer unix.Close(fd)
	if *buf == nil {
		*buf = make([]byte, walkBuffer)
	}
	scratch := *buf
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := unix.Getdents(fd, scratch)
		if err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}
			if top {
				return err
			}
			return nil
		}
		if n == 0 {
			return nil
		}
		if !cutRecords(fd, scratch[:n], func(name []byte, kind fs.FileMode) {
			// a stop is asked for at every name: with contents each one is a file read
			if ctx.Err() == nil && each(worker, dir, fd, name, kind) && kind.IsDir() {
				*subs = append(*subs, under(dir, string(name)))
			}
		}) {
			if top {
				return unix.EIO
			}
			return nil
		}
	}
}

// cutRecords walks one buffer of directory records, checking every length
// against what is there before using it. It says whether the buffer was whole:
// a record that does not fit leaves nothing after it to trust.
func cutRecords(fd int, buf []byte, each func(name []byte, kind fs.FileMode)) bool {
	for len(buf) > 0 {
		if len(buf) < walkHeader {
			return false
		}
		rec := int(binary.LittleEndian.Uint16(buf[16:18]))
		if rec < walkHeader || rec > len(buf) {
			return false
		}
		raw := buf[walkHeader:rec]
		at := bytes.IndexByte(raw, 0)
		if at == 0 {
			return false
		}
		if at < 0 {
			at = len(raw)
		}
		name := raw[:at]
		if !selfNamed(name) {
			each(name, direntKind(buf[18], fd, name))
		}
		buf = buf[rec:]
	}
	return true
}

// selfNamed tells the two names every folder holds of itself and its parent.
func selfNamed(name []byte) bool {
	return name[0] == '.' && (len(name) == 1 || (len(name) == 2 && name[1] == '.'))
}

// direntKind is what a folder entry is: the type the kernel gave, or, when the
// file system never tells, one metadata call that follows no link.
func direntKind(dt uint8, fd int, name []byte) fs.FileMode {
	switch dt {
	case unix.DT_DIR:
		return fs.ModeDir
	case unix.DT_LNK:
		return fs.ModeSymlink
	case unix.DT_REG:
		return 0
	case unix.DT_FIFO, unix.DT_CHR, unix.DT_BLK, unix.DT_SOCK:
		return fs.ModeIrregular
	}
	var st unix.Stat_t
	if err := unix.Fstatat(fd, string(name), &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return fs.ModeIrregular
	}
	switch st.Mode & unix.S_IFMT {
	case unix.S_IFDIR:
		return fs.ModeDir
	case unix.S_IFLNK:
		return fs.ModeSymlink
	case unix.S_IFREG:
		return 0
	}
	return fs.ModeIrregular
}
