// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// A copy walks a tree with both sides pinned: every folder it is inside is open
// as a source descriptor and a destination descriptor, and its children are
// reached by openat below those, never by a path that could be swapped for a
// symlink while we work (OB-004, OB-005). One worker today; the disk rules and
// the extra workers come next.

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

// copier carries the state of one tree copy.
type copier struct {
	ctx      context.Context
	log      *copyLog
	far      *progress
	cloneOff bool // a reflink was refused: do not ask again this job
	reflink  bool // the last file shared all its data with one reflink
}

// copyPathAt copies one entry, which may be a whole tree, into root under the
// name relative, from name inside the pinned directory dirFd. The boolean says
// whether the entry itself was made here, so a failed top-level copy is not
// taken for one that found the name already taken. It follows no link and writes
// nothing outside root.
func copyPathAt(ctx context.Context, dirFd int, name string, root *os.Root, relative string, log *copyLog) (bool, error) {
	if err := waitWhilePaused(ctx); err != nil {
		return false, err
	}
	var st unix.Stat_t
	if err := unix.Fstatat(dirFd, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return false, err
	}
	j := &copier{ctx: ctx, log: log, far: progressOf(ctx)}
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
		defer unix.Close(src)
		dst, err := openBeneath(rfd, relative)
		if err != nil {
			return true, err
		}
		defer unix.Close(dst)
		return true, j.copyInto(src, dst, relative)
	default:
		return false, errors.New("not a regular file")
	}
}

// copyInto lays out the children of a folder whose sides are both pinned. A
// parent is logged before its children, so applyDirModes can undo that order.
func (j *copier) copyInto(src, dst int, rel string) error {
	children, err := dirNames(src)
	if err != nil {
		return err
	}
	for _, child := range children {
		if err := waitWhilePaused(j.ctx); err != nil {
			return err
		}
		var cst unix.Stat_t
		if err := unix.Fstatat(src, child, &cst, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			return err
		}
		j.note(rel+"/"+child, &cst)
		cperm := os.FileMode(cst.Mode & 0o777)
		switch cst.Mode & unix.S_IFMT {
		case unix.S_IFLNK:
			target, err := readLink(src, child)
			if err != nil {
				return err
			}
			if !safeLinkTarget(rel+"/"+child, target) {
				return apiError(errBadTarget, msgUnsafeLink)
			}
			if err := unix.Symlinkat(target, dst, child); err != nil {
				return err
			}
		case unix.S_IFDIR:
			if err := unix.Mkdirat(dst, child, uint32(cperm|0o700)); err != nil {
				return err
			}
			j.addDir(rel+"/"+child, cperm, cst.Mtim)
			cs, err := openFolder(src, child)
			if err != nil {
				return err
			}
			cd, err := openBeneath(dst, child)
			if err != nil {
				unix.Close(cs)
				return err
			}
			err = j.copyInto(cs, cd, rel+"/"+child)
			unix.Close(cs)
			unix.Close(cd)
			if err != nil {
				return err
			}
		case unix.S_IFREG:
			if _, err := j.copyFile(dst, child, src, child, &cst, cperm); err != nil {
				return err
			}
		default:
			return errors.New("not a regular file")
		}
	}
	return nil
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
	src, err := unix.Openat2(srcFd, srcName, &unix.OpenHow{
		Flags:   uint64(unix.O_RDONLY | unix.O_CLOEXEC),
		Resolve: unix.RESOLVE_NO_SYMLINKS,
	})
	if err != nil {
		return false, err
	}
	defer unix.Close(src)

	dst, err := unix.Openat(dstFd, dstName,
		unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, uint32(perm))
	if err != nil {
		return false, err
	}
	if err := j.transfer(src, dst, st); err != nil {
		unix.Close(dst)
		return true, err
	}
	if err := unix.Close(dst); err != nil {
		return true, err
	}
	// A copy keeps its date to the nanosecond, or sorting by date stops meaning
	// anything. A filesystem that cannot store it keeps the copy anyway.
	_ = unix.UtimesNanoAt(dstFd, dstName, []unix.Timespec{st.Mtim, st.Mtim}, unix.AT_SYMLINK_NOFOLLOW)
	return true, nil
}

// transfer moves the bytes. Order matters: one reflink shares a whole file, holes
// included, so a sparse image on btrfs stays one clone instead of being laid out
// extent by extent. Where a reflink is refused, a file with holes is copied a
// region at a time, and the rest is read to the end of the file.
func (j *copier) transfer(src, dst int, st *unix.Stat_t) error {
	size := st.Size
	if size > smallCopyMax && !j.cloneOff {
		if cerr := unix.IoctlFileClone(dst, src); cerr == nil {
			j.reflink = true
			j.far.add(size)
			return nil
		} else if errors.Is(cerr, unix.EOPNOTSUPP) || errors.Is(cerr, unix.ENOTTY) || errors.Is(cerr, unix.EXDEV) {
			j.cloneOff = true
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
			j.far.add(size - off) // all hollow up to the size that was read
			break
		}
		if err := j.copyRun(src, dst, data, hole-data, false, false); err != nil {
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
