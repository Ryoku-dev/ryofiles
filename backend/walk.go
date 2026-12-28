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
	"strings"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/unix"
)

// walkWorkers is how many folders the walk reads at once. Up to sixteen each
// one still made a search faster; past that the workers wait for each other. A
// disk that takes one reader gets one, wherever it lies below the start: a lane.
const walkWorkers = 16

// walkBuffer holds a few hundred directory records. getdents answers with at
// most one buffer of them, and a bigger buffer only costs a copy of names that
// fit anyway.
const walkBuffer = 64 << 10

// walkHeader is where a directory record's fields stand: inode and offset first,
// then the length, the type, and the name to the end of the record.
const walkHeader = 19

// walkReaders is how many workers a walk gets on this PC.
func walkReaders() int { return min(walkWorkers, max(2, runtime.GOMAXPROCS(0))) }

// under names a thing inside a folder, and keeps one slash at the top.
func under(dir, name string) string {
	if dir == "/" {
		return "/" + name
	}
	return dir + "/" + name
}

// fileBatchMax is how many names of one folder go on one list. A folder of ten
// thousand texts is then shared by every worker instead of read by the one who
// found it, and the lists stay small enough for a stop to be felt inside one.
const fileBatchMax = 32

// folderFD is one folder's descriptor as the lists of its files share it. Every
// list stands on a count of its own, and the last one given back closes it.
type folderFD struct {
	fd   int
	left atomic.Int32
}

func (h *folderFD) release() {
	if h.left.Add(-1) == 0 {
		unix.Close(h.fd)
	}
}

// fileBatch is one list handed back: up to fileBatchMax regular files of one
// folder, to be read through the folder's descriptor.
type fileBatch struct {
	dir   string
	held  *folderFD
	names []string
}

// fileSink gathers the regular files of one folder into lists, while its pass
// over the folder is running.
type fileSink struct {
	dir   string
	held  *folderFD // the folder's descriptor, once it holds a file
	cur   *fileBatch
	lists []*fileBatch
}

// take holds the descriptor for the pass itself. Lists get a count of their own
// as they start, so the descriptor lives until the last list is done.
func (s *fileSink) take(fd int) {
	s.held = &folderFD{fd: fd}
	s.held.left.Add(1)
}

func (s *fileSink) add(name string) {
	if s.cur == nil || len(s.cur.names) == fileBatchMax {
		s.cur = &fileBatch{dir: s.dir, held: s.held}
		s.held.left.Add(1)
		s.lists = append(s.lists, s.cur)
	}
	s.cur.names = append(s.cur.names, name)
}

// passLeft gives back the count the pass itself held, once the stack has taken
// the lists.
func (s *fileSink) passLeft() {
	if s.held != nil {
		s.held.release()
	}
}

// giveUp ends a walk that stopped in the middle: nobody will read these lists.
func (s *fileSink) giveUp() {
	for _, list := range s.lists {
		list.held.release()
	}
	s.lists, s.cur = nil, nil
	s.passLeft()
}

// lane is the folders of one disk that takes one reader at a time. More of them
// would only move its head back and forth, and a folder that is opened meanwhile
// would wait behind them all.
type lane struct {
	paths []string
	lists []*fileBatch // the files of this disk's folders, waiting to be read
	busy  bool
}

// folderStack is the walk's work: paths of folders still to read, the last one
// pushed taken first. It is over when nothing is left and nobody is reading.
type folderStack struct {
	mu      sync.Mutex
	cond    sync.Cond
	open    lane             // folders any number may read at once
	lanes   []*lane          // one for each disk that takes one reader
	starts  map[string]*lane // where a disk begins
	reading int
	dead    bool
}

// newFolderStack looks once where disks begin below root. One that is plugged in
// during the walk is read like the folder it lies in.
func newFolderStack(root string) *folderStack {
	s := &folderStack{starts: map[string]*lane{}}
	s.cond.L = &s.mu
	named := map[string]*lane{"": &s.open}
	for point, disk := range disks.oneReader(root) {
		if named[disk] == nil {
			named[disk] = &lane{}
			s.lanes = append(s.lanes, named[disk])
		}
		s.starts[point] = named[disk]
	}
	s.push(root, &s.open)
	return s
}

// push adds a folder that was found in one of the lane from.
func (s *folderStack) push(path string, from *lane) {
	if own := s.starts[path]; own != nil {
		from = own
	}
	from.paths = append(from.paths, path)
}

// next finds a lane with work that may be read now. A slow disk goes first: it
// has the longest way to go. Lists come before paths in a lane, so the
// descriptors they stand on are held for as little of the walk as the sharing
// needs.
func (s *folderStack) next() *lane {
	for _, one := range s.lanes {
		if !one.busy && (len(one.paths) > 0 || len(one.lists) > 0) {
			return one
		}
	}
	if len(s.open.lists) > 0 || len(s.open.paths) > 0 {
		return &s.open
	}
	return nil
}

// take waits for a list of files or a folder to read. The end wakes everyone: a
// stack empty of both with nobody reading is the walk being done, and a cancel
// makes it dead at once.
func (s *folderStack) take() (string, *lane, *fileBatch, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for {
		if s.dead {
			return "", nil, nil, false
		}
		if from := s.next(); from != nil {
			from.busy = true
			s.reading++
			if n := len(from.lists); n > 0 {
				last := from.lists[n-1]
				from.lists[n-1] = nil
				from.lists = from.lists[:n-1]
				return "", from, last, true
			}
			n := len(from.paths)
			last := from.paths[n-1]
			from.paths[n-1] = ""
			from.paths = from.paths[:n-1]
			return last, from, nil, true
		}
		if s.reading == 0 {
			s.dead = true
			s.cond.Broadcast()
			return "", nil, nil, false
		}
		s.cond.Wait()
	}
}

// done returns the list just read. It asks for nothing: the folder it stands on
// may hold more lists still.
func (s *folderStack) done(from *lane) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reading--
	from.busy = false
	if s.reading == 0 && s.next() == nil {
		s.dead = true
	}
	s.cond.Broadcast()
}

// giveBack returns the folder just read and adds the ones inside it, along with
// the lists of its files. All of it happens under one lock, or the last reader
// could end the walk between them with work still in its hand.
func (s *folderStack) giveBack(from *lane, subs []string, sink *fileSink) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reading--
	from.busy = false
	if s.dead {
		if sink != nil {
			sink.giveUp()
		}
		return
	}
	for i := len(subs) - 1; i >= 0; i-- {
		s.push(subs[i], from)
	}
	if sink != nil {
		from.lists = append(from.lists, sink.lists...)
		sink.passLeft()
	}
	if s.reading == 0 && s.next() == nil {
		s.dead = true
	}
	s.cond.Broadcast()
}

// finish stops the walk and gives back every descriptor a left list stands on,
// so a stop in the middle leaves no open file behind.
func (s *folderStack) finish() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dead = true
	left := s.open.lists
	s.open.lists = nil
	for _, one := range s.lanes {
		left = append(left, one.lists...)
		one.lists = nil
	}
	for _, list := range left {
		list.held.release()
	}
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
// nil, is asked again right before a folder is opened. When files is not nil,
// the regular files of a folder are no longer brought to each: they go onto
// lists the workers share, and files gets one list at a time, on the worker's
// own number, reading them through the folder's descriptor. A list belongs to
// the lane of its folder, so a disk that takes one reader is never shared by a
// file beside a folder.
func walkFolders(ctx context.Context, root string, workers int,
	each func(worker int, dir string, fd int, name []byte, kind fs.FileMode) bool,
	files func(ctx context.Context, worker int, dir string, fd int, names []string),
	skip func(dir string) bool) error {
	if workers < 1 {
		workers = 1
	}
	top, err := openThere(unix.AT_FDCWD, root, &unix.OpenHow{
		Flags: unix.O_PATH | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC,
	})
	if err != nil {
		return err
	}
	defer unix.Close(top)
	walkCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	stack := newFolderStack(root)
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
				dir, from, list, ok := stack.take()
				if !ok {
					return
				}
				if list != nil {
					files(walkCtx, worker, list.dir, list.held.fd, list.names)
					stack.done(from)
					list.held.release()
					continue
				}
				subs = subs[:0]
				var sink *fileSink
				if files != nil {
					sink = &fileSink{dir: dir}
				}
				err := readFolder(walkCtx, top, root, dir, worker, &buf, &subs, sink, each, skip)
				if len(subs) > 1 {
					sort.Strings(subs)
				}
				stack.giveBack(from, subs, sink)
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
	stack.finish()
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
// says so with an error. It is opened below rootFd and through no link, so a
// folder on the way that is swapped for a link meanwhile never leads out.
func readFolder(ctx context.Context, rootFd int, root, dir string, worker int, buf *[]byte, subs *[]string,
	sink *fileSink,
	each func(worker int, dir string, fd int, name []byte, kind fs.FileMode) bool,
	skip func(dir string) bool) error {
	top := dir == root
	if skip != nil && !top && skip(dir) {
		return nil
	}
	rel := "."
	if !top {
		rel = strings.TrimPrefix(dir, above(root))
	}
	fd, err := openThere(rootFd, rel, &unix.OpenHow{
		Flags:   unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC,
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS,
	})
	if err != nil {
		if top {
			return err
		}
		return nil
	}
	if sink != nil {
		// the lists hold the descriptor now, not this pass
		sink.take(fd)
	} else {
		defer unix.Close(fd)
	}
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
			if ctx.Err() != nil {
				return
			}
			if sink != nil && kind.IsRegular() {
				sink.add(string(name))
				return
			}
			if each(worker, dir, fd, name, kind) && kind.IsDir() {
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
	if err := lookAt(fd, string(name), &st); err != nil {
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

// a var so a test can play a drive that is interrupted
var (
	askEntry, askOpen   = unix.Fstatat, unix.Openat
	askFolder, askStamp = unix.Openat2, unix.Fstat
)

// lookAt asks again when a network or FUSE drive says it was interrupted, as os.Lstat does
func lookAt(fd int, name string, st *unix.Stat_t) error {
	for {
		if err := askEntry(fd, name, st, unix.AT_SYMLINK_NOFOLLOW); err != unix.EINTR {
			return err
		}
	}
}

// openToRead does the same for opening a file
func openToRead(fd int, name string) (int, error) {
	for {
		file, err := askOpen(fd, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
		if err != unix.EINTR {
			return file, err
		}
	}
}

// openThere and askOpened do it for a folder and for what is open already
func openThere(fd int, name string, how *unix.OpenHow) (int, error) {
	for {
		folder, err := askFolder(fd, name, how)
		if err != unix.EINTR {
			return folder, err
		}
	}
}

func askOpened(fd int, st *unix.Stat_t) error {
	for {
		if err := askStamp(fd, st); err != unix.EINTR {
			return err
		}
	}
}
