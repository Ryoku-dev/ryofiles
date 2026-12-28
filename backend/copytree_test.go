// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// The tree copy is judged against the folder it came from: same names, same
// bytes, same modes, same dates to the nanosecond, same links. These run the
// engine directly; the ones that check what a failure leaves behind run the
// whole operation, because cleaning up is the operation's job.

// snapshot lists everything under base with what must survive a copy: kind, mode,
// date to the nanosecond, bytes, and a link's target. It never follows a link.
func snapshot(t *testing.T, base string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == base {
			return nil
		}
		rel, err := filepath.Rel(base, path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			out[rel] = fmt.Sprintf("d %04o %d", info.Mode().Perm(), info.ModTime().UnixNano())
		case info.Mode()&os.ModeSymlink != 0:
			to, err := os.Readlink(path)
			if err != nil {
				return err
			}
			out[rel] = "l " + to
		case info.Mode().IsRegular():
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			out[rel] = fmt.Sprintf("f %04o %d %d %x", info.Mode().Perm(),
				info.ModTime().UnixNano(), len(body), sha256.Sum256(body))
		default:
			// not read, a pipe would hang
			out[rel] = "special " + info.Mode().String()
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func sameSnapshot(t *testing.T, src, dst string) {
	t.Helper()
	got, want := snapshot(t, dst), snapshot(t, src)
	if len(want) != len(got) {
		t.Fatalf("the copy holds %d names, the source %d", len(got), len(want))
	}
	for rel, w := range want {
		if got[rel] != w {
			t.Fatalf("%q: copied %q, want %q", rel, got[rel], w)
		}
	}
}

// copyTree runs the engine on one entry into name inside dst with a fixed number
// of workers, and applies the folder modes the way the operation does when the
// copy ends well.
func copyTree(t *testing.T, src, dst, name string, workers int) (bool, error) {
	t.Helper()
	parent, err := openDirNoSymlinks(filepath.Dir(src))
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(parent)
	root, err := os.OpenRoot(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	log := &copyLog{copied: map[string]copiedStamp{}}
	created, err := copyPathAtWorkers(testCtx, parent, filepath.Base(src), root, name, log, workers, false)
	if err == nil {
		applyDirModes(root, log.dirs)
	}
	return created, err
}

// onBothWorkerCounts runs a tree case once with a single worker and once with
// several, since one worker must do exactly what a group does.
func onBothWorkerCounts(t *testing.T, run func(t *testing.T, workers int)) {
	t.Helper()
	for _, workers := range []int{1, 8} {
		t.Run(strconv.Itoa(workers)+"worker", func(t *testing.T) {
			run(t, workers)
		})
	}
}

func seedTree(t *testing.T, src string) {
	t.Helper()
	stamp := time.Date(2021, 3, 4, 5, 6, 7, 123456789, time.UTC)
	if err := os.MkdirAll(filepath.Join(src, "keep empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(src, "deep"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(src, "read only"), 0o400); err != nil {
		t.Fatal(err)
	}
	// A name that is not valid UTF-8 must survive untouched.
	odd := filepath.Join(src, "\xff\xfe.bin")
	writeTestFile(t, odd, "\xff\x00bytes\xff")
	if err := os.Chmod(odd, 0o444); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(src, "a.txt"), "hello")
	writeTestFile(t, filepath.Join(src, "deep", "b.bin"), string(bytes.Repeat([]byte{7}, 100_000)))
	if err := os.Symlink("a.txt", filepath.Join(src, "link-in")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("keep empty", filepath.Join(src, "link-dir")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(src, "link-out")); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(filepath.Join(src, "pipe"), 0o644); err != nil {
		t.Fatalf("cannot make a pipe here: %v", err)
	}
	if err := unix.Mknod(filepath.Join(src, "sock"), unix.S_IFSOCK|0o644, 0); err != nil {
		t.Fatalf("cannot make a socket here: %v", err)
	}
	for _, rel := range []string{"", "keep empty", "deep", "read only", "a.txt", "deep/b.bin", "link-in", "link-dir", "\xff\xfe.bin"} {
		if err := os.Chtimes(filepath.Join(src, rel), stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	// read only has no children and a mode that blocks writing; it still copies.
}

func TestCopyTreeMatches(t *testing.T) {
	onBothWorkerCounts(t, func(t *testing.T, workers int) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src")
		if err := os.MkdirAll(src, 0o755); err != nil {
			t.Fatal(err)
		}
		seedTree(t, src)
		dst := filepath.Join(dir, "dst")
		if err := os.MkdirAll(dst, 0o755); err != nil {
			t.Fatal(err)
		}
		created, err := copyTree(t, src, dst, "copied", workers)
		if err != nil || !created {
			t.Fatalf("copy = %v, %v", created, err)
		}
		sameSnapshot(t, src, filepath.Join(dst, "copied"))
	})
}

func TestCopyTreeManyFiles(t *testing.T) {
	onBothWorkerCounts(t, func(t *testing.T, workers int) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src")
		if err := os.MkdirAll(src, 0o755); err != nil {
			t.Fatal(err)
		}
		manyFiles(t, src, 5000, 8)
		dst := filepath.Join(dir, "dst")
		if err := os.MkdirAll(dst, 0o755); err != nil {
			t.Fatal(err)
		}
		if created, err := copyTree(t, src, dst, "copied", workers); err != nil || !created {
			t.Fatalf("copy = %v, %v", created, err)
		}
		sameSnapshot(t, src, filepath.Join(dst, "copied"))
	})
}

func TestCopyTreeDeep(t *testing.T) {
	onBothWorkerCounts(t, func(t *testing.T, workers int) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src")
		deep := src
		for i := range 300 {
			deep = filepath.Join(deep, "level"+strconv.Itoa(i))
		}
		if err := os.MkdirAll(deep, 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(deep, "bottom.txt"), "there")
		dst := filepath.Join(dir, "dst")
		if err := os.MkdirAll(dst, 0o755); err != nil {
			t.Fatal(err)
		}
		if created, err := copyTree(t, src, dst, "copied", workers); err != nil || !created {
			t.Fatalf("copy = %v, %v", created, err)
		}
		sameSnapshot(t, src, filepath.Join(dst, "copied"))
	})
}

func TestCopyTreeKeepsHoles(t *testing.T) {
	onBothWorkerCounts(t, func(t *testing.T, workers int) {
		dir := t.TempDir()
		path := filepath.Join(dir, "sparse.bin")
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		const size = 10 << 20
		if _, err := f.WriteAt([]byte("data"), size/2); err != nil {
			t.Fatal(err)
		}
		if err := f.Truncate(size); err != nil {
			t.Fatal(err)
		}
		f.Close()
		var st unix.Stat_t
		if err := unix.Stat(path, &st); err != nil {
			t.Fatal(err)
		}
		if int64(st.Blocks)*512 >= size {
			t.Skip("this filesystem keeps no holes to preserve")
		}
		dst := filepath.Join(dir, "dst")
		if err := os.MkdirAll(dst, 0o755); err != nil {
			t.Fatal(err)
		}
		if created, err := copyTree(t, path, dst, "sparse.bin", workers); err != nil || !created {
			t.Fatalf("copy = %v, %v", created, err)
		}
		var got unix.Stat_t
		if err := unix.Stat(filepath.Join(dst, "sparse.bin"), &got); err != nil {
			t.Fatal(err)
		}
		if got.Size != size {
			t.Fatalf("copied size = %d, want %d", got.Size, size)
		}
		if int64(got.Blocks)*512 >= size {
			t.Fatalf("the copy filled the holes: blocks = %d", got.Blocks)
		}
		a, _ := os.ReadFile(path)
		b, _ := os.ReadFile(filepath.Join(dst, "sparse.bin"))
		if !bytes.Equal(a, b) {
			t.Fatal("the copied bytes differ")
		}
	})
}

// TestCopyTreeFailureLeavesNothing checks that a copy which stops part way
// clears its own work (OB-029) and never touches the source.
func TestCopyTreeFailureLeavesNothing(t *testing.T) {
	for _, workers := range []int{1, 8} {
		for _, name := range []string{"unreadable file", "unreadable folder"} {
			t.Run(strconv.Itoa(workers)+"worker-"+name, func(t *testing.T) {
				if os.Getuid() == 0 {
					t.Skip("root reads what a person cannot")
				}
				testCopyWorkers.Store(int32(workers))
				defer testCopyWorkers.Store(0)
				dir := t.TempDir()
				src := filepath.Join(dir, "src")
				if err := os.MkdirAll(filepath.Join(src, "sub"), 0o755); err != nil {
					t.Fatal(err)
				}
				writeTestFile(t, filepath.Join(src, "first.txt"), "one")
				writeTestFile(t, filepath.Join(src, "sub", "last.txt"), "two")
				switch name {
				case "unreadable file":
					blocked := filepath.Join(src, "sub", "secret")
					writeTestFile(t, blocked, "x")
					if err := os.Chmod(blocked, 0); err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { os.Chmod(blocked, 0o600) })
				default:
					shut := filepath.Join(src, "sub", "locked")
					if err := os.Mkdir(shut, 0); err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { os.Chmod(shut, 0o755) })
				}
				dst := filepath.Join(dir, "dst")
				if err := os.MkdirAll(dst, 0o755); err != nil {
					t.Fatal(err)
				}
				if _, apiErr := copyEntry(testCtx, src, dst); apiErr == nil {
					t.Fatal("a bad tree copied without a complaint")
				}
				rest, err := os.ReadDir(dst)
				if err != nil {
					t.Fatal(err)
				}
				if len(rest) != 0 {
					t.Fatalf("a failed copy left %d names", len(rest))
				}
				if body, err := os.ReadFile(filepath.Join(src, "sub", "last.txt")); err != nil || string(body) != "two" {
					t.Fatal("the source was damaged by a failed copy")
				}
			})
		}
	}
}

func TestCopyTreeCancelLeavesNothing(t *testing.T) {
	for _, workers := range []int{1, 8} {
		t.Run(strconv.Itoa(workers)+"worker", func(t *testing.T) {
			testCopyWorkers.Store(int32(workers))
			defer testCopyWorkers.Store(0)
			defer func() { testCopyCount.Store(false); testCopyHold.Store(nil) }()
			dir := t.TempDir()
			src := filepath.Join(dir, "src")
			if err := os.MkdirAll(src, 0o755); err != nil {
				t.Fatal(err)
			}
			manyFiles(t, src, 2000, 4096)
			for i := range 10 {
				dst := filepath.Join(dir, "dst"+strconv.Itoa(i))
				if err := os.MkdirAll(dst, 0o755); err != nil {
					t.Fatal(err)
				}
				// The copy itself asks for the stop, at a file somewhere on its way: from
				// outside, a quick disk was through with all of them before it came.
				ctx, cancel := context.WithCancel(context.Background())
				var files atomic.Int32
				hold := func() {
					if files.Add(1) == int32(1+i*150) {
						cancel()
					}
				}
				testCopyHold.Store(&hold)
				testCopyCount.Store(true)
				done := goCopy(ctx, src, dst, false)
				if got := <-done; got.err == nil {
					t.Fatal("a cancelled copy reported success")
				}
				rest, err := os.ReadDir(dst)
				if err != nil {
					t.Fatal(err)
				}
				if len(rest) != 0 {
					t.Fatalf("a cancelled copy left %d names", len(rest))
				}
			}
		})
	}
}

func TestCopyTreeTopNameTaken(t *testing.T) {
	onBothWorkerCounts(t, func(t *testing.T, workers int) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src")
		if err := os.MkdirAll(filepath.Join(src, "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(src, "a"), "mine")
		dst := filepath.Join(dir, "dst")
		if err := os.MkdirAll(dst, 0o755); err != nil {
			t.Fatal(err)
		}
		// A foreign folder already stands at the chosen name: refuse, never write over.
		foreign := filepath.Join(dst, "copied")
		writeTestFile(t, foreign, "foreign")
		created, err := copyTree(t, src, dst, "copied", workers)
		if created {
			t.Fatal("the copy claims it made a name that was taken")
		}
		if !errors.Is(err, unix.EEXIST) {
			t.Fatalf("copy error = %v, want EEXIST", err)
		}
		if body, _ := os.ReadFile(foreign); string(body) != "foreign" {
			t.Fatal("the copy wrote over a name it did not make")
		}
	})
}

func TestCopyTreeNoLeak(t *testing.T) {
	onBothWorkerCounts(t, func(t *testing.T, workers int) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src")
		if err := os.MkdirAll(src, 0o755); err != nil {
			t.Fatal(err)
		}
		manyFiles(t, src, 1200, 64)
		dst := filepath.Join(dir, "dst")
		if err := os.MkdirAll(dst, 0o755); err != nil {
			t.Fatal(err)
		}
		runtime.GC()
		beforeFd := openDescriptors(t)
		beforeGo := runtime.NumGoroutine()
		if created, err := copyTree(t, src, dst, "copied", workers); err != nil || !created {
			t.Fatalf("copy = %v, %v", created, err)
		}
		if created, err := copyTree(t, filepath.Join(src, "d0"), dst, "half", workers); err != nil || !created {
			_ = created
			_ = err
		}
		time.Sleep(50 * time.Millisecond)
		runtime.GC()
		if after := openDescriptors(t); after > beforeFd+4 {
			t.Fatalf("descriptors went from %d to %d", beforeFd, after)
		}
		if after := runtime.NumGoroutine(); after > beforeGo+4 {
			t.Fatalf("goroutines went from %d to %d", beforeGo, after)
		}
	})
}

func openDescriptors(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Skip(err)
	}
	return len(entries)
}

// TestCopyTreeRecordsOnlyForMove checks the one difference between a copy and a
// move: only a move fills the copied log, because only a move reads it back.
func TestCopyTreeRecordsOnlyForMove(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(src, "a.txt"), "a")
	writeTestFile(t, filepath.Join(src, "sub", "b.txt"), "b")
	if err := os.Symlink("a.txt", filepath.Join(src, "link")); err != nil {
		t.Fatal(err)
	}
	run := func(record bool, into string) *copyLog {
		parent, err := openDirNoSymlinks(filepath.Dir(src))
		if err != nil {
			t.Fatal(err)
		}
		defer unix.Close(parent)
		root, err := os.OpenRoot(into)
		if err != nil {
			t.Fatal(err)
		}
		defer root.Close()
		log := &copyLog{copied: map[string]copiedStamp{}, record: record}
		if _, err := copyPathAt(testCtx, parent, filepath.Base(src), root, "copied", log); err != nil {
			t.Fatal(err)
		}
		return log
	}
	for _, d := range []string{"c1", "c2"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	copyLogEmpty := run(false, filepath.Join(dir, "c1"))
	if len(copyLogEmpty.copied) != 0 {
		t.Fatalf("a copy filled the stamp log: %d", len(copyLogEmpty.copied))
	}
	if len(copyLogEmpty.dirs) == 0 {
		t.Fatal("a copy logged no folder modes")
	}
	moved := run(true, filepath.Join(dir, "c2"))
	// src, src/sub, src/a.txt, src/sub/b.txt, src/link
	if len(moved.copied) != 5 {
		t.Fatalf("a move logged %d stamps, want 5", len(moved.copied))
	}
	if _, ok := moved.copied["copied/sub/b.txt"]; !ok {
		t.Fatal("a move missed a nested stamp")
	}
}

// A size read from a file is only a hint. copy_file_range and fstat can report no
// size at all (every file under /proc) or a size a file has since grown past, and
// a copy that stops at the number would arrive short. These run copyFile on one
// file with a doctored stat to force each case, since a move uses the same copy.

func testCopier(ctx context.Context, dir string) (int, *copier, error) {
	fd, err := openDirNoSymlinks(dir)
	if err != nil {
		return 0, nil, err
	}
	return fd, &copier{ctx: ctx, log: &copyLog{copied: map[string]copiedStamp{}}, far: &progress{}}, nil
}

func TestCopyTreeGrownFileArrivesWhole(t *testing.T) {
	dir := t.TempDir()
	body := bytes.Repeat([]byte("abcdefgh"), 900) // 7200 bytes
	if err := os.WriteFile(filepath.Join(dir, "grew.txt"), body, 0o644); err != nil {
		t.Fatal(err)
	}
	var st unix.Stat_t
	if err := unix.Stat(filepath.Join(dir, "grew.txt"), &st); err != nil {
		t.Fatal(err)
	}
	st.Size = 100 // as if the file grew after its size was read
	fd, j, err := testCopier(testCtx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	if created, err := j.copyFile(fd, "out.bin", fd, "grew.txt", &st); err != nil || !created {
		t.Fatalf("copy = %v, %v", created, err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "out.bin"))
	if !bytes.Equal(got, body) {
		t.Fatalf("a file grown past its size arrived with %d bytes, want %d", len(got), len(body))
	}
}

func TestCopyTreeCancelledSizelessErrors(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "empty.bin"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	var st unix.Stat_t
	if err := unix.Stat(filepath.Join(dir, "empty.bin"), &st); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(testCtx)
	cancel()
	fd, j, err := testCopier(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	if _, err := j.copyFile(fd, "out.bin", fd, "empty.bin", &st); err == nil {
		t.Fatal("a cancelled copy of a sizeless file reported success")
	}
}

// A file the disk gives no size, but which still has words (every file under
// /proc), must arrive whole for both a copy and a move, whose byte path is the
// same held-descriptor copy. The move must not take the original away for a
// short copy.
func TestCopyOfAFileWithoutASizeHasItsWords(t *testing.T) {
	want, err := os.ReadFile("/proc/version")
	if err != nil || len(want) == 0 {
		t.Skip("no /proc/version to read here")
	}
	var st unix.Stat_t
	if unix.Stat("/proc/version", &st) != nil || st.Size != 0 {
		t.Skip("this /proc/version is not sizeless here")
	}
	full, apiErr := copyEntry(testCtx, "/proc/version", t.TempDir())
	if apiErr != nil || full == "" {
		t.Fatalf("copy = %q, %v", full, apiErr)
	}
	if got, err := os.ReadFile(full); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("a sizeless copy arrived with %q, want its words", got)
	}
	// The move shares this copy path. Whatever the cross-device result, the words
	// must be intact and the original must not have been taken away.
	mv, _ := moveEntry(testCtx, "/proc/version", t.TempDir())
	if mv != "" {
		if got, err := os.ReadFile(mv); err != nil || !bytes.Equal(got, want) {
			t.Fatalf("a sizeless move arrived with %q, want its words", got)
		}
	}
	if _, err := os.ReadFile("/proc/version"); err != nil {
		t.Fatal("the move took the original away")
	}
}

// A plain file under /sys claims a page and holds a few bytes. Its copy has those
// bytes and not one zero after them.
func TestCopyOfAFileThatClaimsTooMuchHasItsWords(t *testing.T) {
	const name = "/sys/class/net/lo/address"
	want, err := os.ReadFile(name)
	var st unix.Stat_t
	if err != nil || unix.Stat(name, &st) != nil || st.Size <= int64(len(want)) {
		t.Skip("no file here that claims more than it holds")
	}
	real, err := filepath.EvalSymlinks(name)
	if err != nil {
		t.Fatal(err)
	}
	full, apiErr := copyEntry(testCtx, real, t.TempDir())
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got, err := os.ReadFile(full); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("copied %d bytes %q, want %q", len(got), got, want)
	}
}

// A file with holes that is cut after its size was taken ends where it ends now:
// in its first data, in a hollow, or in a later piece. Nothing is filled up with zeros.
func TestHolesOfACutFileEndWhereItEnds(t *testing.T) {
	const piece = 256 << 10
	for _, cut := range []int64{0, 10_000, piece, piece + 5000, 2 * piece, 2*piece + 7000, 3 * piece, 4 * piece} {
		dir := t.TempDir()
		src, err := os.Create(filepath.Join(dir, "src"))
		if err != nil {
			t.Fatal(err)
		}
		dst, err := os.Create(filepath.Join(dir, "dst"))
		if err != nil {
			t.Fatal(err)
		}
		for _, at := range []int64{0, 2 * piece} {
			if _, err := src.WriteAt(bytes.Repeat([]byte("word "), piece/5), at); err != nil {
				t.Fatal(err)
			}
		}
		if err := src.Truncate(cut); err != nil {
			t.Fatal(err)
		}
		j := &copier{ctx: testCtx, log: &copyLog{}, far: progressOf(testCtx)}
		var buf []byte
		end, holes, err := j.copySparse(int(src.Fd()), int(dst.Fd()), 4*piece, &buf)
		if err != nil {
			t.Fatal(err)
		}
		if !holes {
			t.Skip("this disk does not tell where its holes are")
		}
		want, _ := os.ReadFile(src.Name())
		if got, _ := os.ReadFile(dst.Name()); end != cut || !bytes.Equal(got, want) {
			t.Errorf("cut at %d: the copy holds %d bytes and says %d", cut, len(got), end)
		}
		src.Close()
		dst.Close()
	}
}

// FAT and exFAT have no holes: one write far behind the end makes the kernel fill up
// everything before it, and no stop reaches that. There the file goes piece by piece,
// so the copy grows from its start and a stop ends it.
func TestHolesAreWrittenOutWhereADriveKeepsNone(t *testing.T) {
	testNoHoles.Store(true)
	testCopyNoClone.Store(true)
	t.Cleanup(func() { testNoHoles.Store(false); testCopyNoClone.Store(false) })
	dir := t.TempDir()
	src := filepath.Join(dir, "image")
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	const size = 64 << 20
	if _, err := f.WriteAt([]byte("the end"), size-7); err != nil {
		t.Fatal(err)
	}
	f.Close()

	// The first piece asked for ends the copy: what stands there then is its length.
	ctx, cancel := context.WithCancel(testCtx)
	defer cancel()
	out, err := os.Create(filepath.Join(dir, "part"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	in, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	var st unix.Stat_t
	if err := unix.Fstat(int(in.Fd()), &st); err != nil {
		t.Fatal(err)
	}
	far := &progress{tell: func(int64, int64) { cancel() }}
	far.total.Store(size)
	j := &copier{ctx: ctx, log: &copyLog{}, far: far, hollows: keepsHoles(int(out.Fd()))}
	var buf []byte
	if _, err := j.transfer(int(in.Fd()), int(out.Fd()), &st, &buf); !errors.Is(err, context.Canceled) {
		t.Fatalf("a stop in the hollow was not felt: %v", err)
	}
	if info, err := out.Stat(); err != nil || info.Size() > size/2 {
		t.Fatalf("%d bytes stood there when the first piece was told", info.Size())
	}

	full, apiErr := copyEntry(testCtx, src, t.TempDir())
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	want, _ := os.ReadFile(src)
	if got, err := os.ReadFile(full); err != nil || !bytes.Equal(got, want) {
		t.Fatal("the image arrived changed")
	}
	// where blocks can be shared the copy shares them, holes too, and at once
	if err := unix.Stat(full, &st); err != nil || (st.Blocks*512 < size && !clonesWork(t)) {
		t.Fatalf("a hole was asked for: %d of %d bytes on the disk", st.Blocks*512, size)
	}
}

// A disk that turns, or one nobody can tell, gets one worker on either side.
func TestCopyGivesATurningDiskOneWorker(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"fast", "fast/share", "turns"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	table := "30 1 8:48 / " + root + " rw - ext4 /dev/sdd1 rw\n" +
		"31 1 8:16 / " + root + "/turns rw shared:1 - ext4 /dev/sdb1 rw\n" +
		"32 1 0:77 / " + root + "/fast/share rw - fuse.sshfs me@host: rw\n"
	oldTable, oldBlock, oldDisks := mountinfoPath, blockRoot, disks
	t.Cleanup(func() { mountinfoPath, blockRoot, disks = oldTable, oldBlock, oldDisks })
	mountinfoPath = filepath.Join(t.TempDir(), "mountinfo")
	if err := os.WriteFile(mountinfoPath, []byte(table), 0o644); err != nil {
		t.Fatal(err)
	}
	blockRoot = slowTree(t)
	disks = &spindles{slow: rotates}
	fd, err := unix.Open(root, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	quick := root + "/plain"
	for _, one := range []struct {
		src, dst string
		alone    bool
	}{
		{quick, quick, false},
		{root + "/turns/films", quick, true},
		{quick, root + "/turns/films", true},
		{root + "/fast", quick, true}, // the share below it
		{quick, root + "/fast/share", true},
	} {
		if n, _ := copyWorkers(one.src, one.dst, fd); (n == 1) != one.alone {
			t.Errorf("%s to %s: %d workers", one.src, one.dst, n)
		}
	}
}

// clonesWork reports whether a reflink succeeds here, so the order test can skip on
// a filesystem that cannot share a file's data in one call.
func clonesWork(t *testing.T) bool {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a"), []byte("source"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	a, err := os.Open(filepath.Join(dir, "a"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := os.OpenFile(filepath.Join(dir, "b"), os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	return unix.IoctlFileClone(int(b.Fd()), int(a.Fd())) == nil
}

// A sparse image on a filesystem that can reflink stays one clone instead of being
// laid out region by region: the copy is whole, shares its data, and keeps its holes.
func TestImageWithHolesStaysOneClone(t *testing.T) {
	if !clonesWork(t) {
		t.Skip("this filesystem cannot reflink")
	}
	dir := t.TempDir()
	const size = 4 << 20
	f, err := os.Create(filepath.Join(dir, "vm.img"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte("head"), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte("mid"), size/2); err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(size); err != nil {
		t.Fatal(err)
	}
	f.Close()
	var st unix.Stat_t
	if err := unix.Stat(filepath.Join(dir, "vm.img"), &st); err != nil {
		t.Fatal(err)
	}
	if int64(st.Blocks)*512 >= size {
		t.Skip("this filesystem keeps no holes to preserve")
	}
	fd, j, err := testCopier(testCtx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	if _, err := j.copyFile(fd, "clone.bin", fd, "vm.img", &st); err != nil {
		t.Fatal(err)
	}
	var got unix.Stat_t
	if err := unix.Stat(filepath.Join(dir, "clone.bin"), &got); err != nil {
		t.Fatal(err)
	}
	if int64(got.Blocks)*512 >= size {
		t.Fatalf("the copy filled the holes: blocks = %d", got.Blocks)
	}
	a, _ := os.ReadFile(filepath.Join(dir, "vm.img"))
	b, _ := os.ReadFile(filepath.Join(dir, "clone.bin"))
	if !bytes.Equal(a, b) {
		t.Fatal("the copied bytes differ")
	}
}

// A file with holes copied without a reflink is laid out a region at a time, and the
// data that grew past the size first read still has to arrive. Progress counts each
// region and each hollow as it is passed, so the total is the whole file.
func TestCopyTreeSparseTailAndProgress(t *testing.T) {
	dir := t.TempDir()
	const size = 4 << 20
	f, err := os.Create(filepath.Join(dir, "sparse.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte("d1"), 1<<10); err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte("d2"), 3<<20); err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(size); err != nil {
		t.Fatal(err)
	}
	f.Close()
	var st unix.Stat_t
	if err := unix.Stat(filepath.Join(dir, "sparse.bin"), &st); err != nil {
		t.Fatal(err)
	}
	if int64(st.Blocks)*512 >= size {
		t.Skip("this filesystem keeps no holes to preserve")
	}
	st.Size = 3 << 20 // as if the last megabyte appeared after the size was read
	fd, j, err := testCopier(testCtx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	j.cloneOff.Store(true) // force the region-by-region path even where a clone works
	if _, err := j.copyFile(fd, "out.bin", fd, "sparse.bin", &st); err != nil {
		t.Fatal(err)
	}
	var got unix.Stat_t
	if err := unix.Stat(filepath.Join(dir, "out.bin"), &got); err != nil {
		t.Fatal(err)
	}
	a, _ := os.ReadFile(filepath.Join(dir, "sparse.bin"))
	b, _ := os.ReadFile(filepath.Join(dir, "out.bin"))
	if !bytes.Equal(a, b) {
		t.Fatalf("a holey file grown past its size arrived with %d bytes, want %d", got.Size, size)
	}
	if j.far.done.Load() != size {
		t.Fatalf("progress counted %d, want the whole file %d", j.far.done.Load(), size)
	}
}

func copyTreeCtx(t *testing.T, ctx context.Context, src, dst, name string, workers int, fat bool) (bool, error) {
	t.Helper()
	parent, err := openDirNoSymlinks(filepath.Dir(src))
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(parent)
	root, err := os.OpenRoot(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	log := &copyLog{copied: map[string]copiedStamp{}}
	created, err := copyPathAtWorkers(ctx, parent, filepath.Base(src), root, name, log, workers, fat)
	if err == nil {
		applyDirModes(root, log.dirs)
	}
	return created, err
}

// A name that a racing writer puts in the destination while we work must never be
// written over: the copy refuses (O_EXCL), fails the job, and leaves that file whole.
func TestCopyTreeNameAppearsDuring(t *testing.T) {
	onBothWorkerCounts(t, func(t *testing.T, workers int) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src")
		if err := os.MkdirAll(src, 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(src, "one.txt"), "SRC")
		dst := filepath.Join(dir, "dst")
		if err := os.MkdirAll(dst, 0o755); err != nil {
			t.Fatal(err)
		}
		tr := func(dstFd, srcFd int, name string) {
			fd, err := unix.Openat(dstFd, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL, 0o644)
			if err != nil {
				return
			}
			unix.Write(fd, []byte("FOREIGN"))
			unix.Close(fd)
		}
		testCopyTrap.Store(&tr)
		defer testCopyTrap.Store(nil)
		if created, err := copyTreeCtx(t, testCtx, src, dst, "copied", workers, false); err == nil {
			t.Fatalf("a copy wrote over a name taken during it, created=%v", created)
		}
		got, _ := os.ReadFile(filepath.Join(dst, "copied", "one.txt"))
		if string(got) != "FOREIGN" {
			t.Fatalf("the foreign file became %q, want FOREIGN", got)
		}
	})
}

// If a source entry is swapped for a link that points out of the tree after we
// looked at it, the held descriptor with RESOLVE_NO_SYMLINKS must refuse to follow:
// the copy fails and the outside file is never read into the destination.
func TestCopyTreeSwappedToLinkDuring(t *testing.T) {
	onBothWorkerCounts(t, func(t *testing.T, workers int) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src")
		if err := os.MkdirAll(src, 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(src, "one.txt"), "SRC")
		secret := filepath.Join(dir, "secret")
		writeTestFile(t, secret, "DO-NOT-COPY")
		dst := filepath.Join(dir, "dst")
		if err := os.MkdirAll(dst, 0o755); err != nil {
			t.Fatal(err)
		}
		tr := func(dstFd, srcFd int, name string) {
			unix.Unlinkat(srcFd, name, 0)
			_ = unix.Symlinkat(secret, srcFd, name)
		}
		testCopyTrap.Store(&tr)
		defer testCopyTrap.Store(nil)
		if created, err := copyTreeCtx(t, testCtx, src, dst, "copied", workers, false); err == nil {
			t.Fatalf("a source swapped for a link was followed, created=%v", created)
		}
		body, _ := os.ReadFile(filepath.Join(dst, "copied", "one.txt"))
		if bytes.Contains(body, []byte("DO-NOT-COPY")) {
			t.Fatal("the copy read through a swapped link to the secret")
		}
	})
}

// A FAT destination runs every file's slow close and date on its own goroutine. The
// tree must still come out whole, with the dates set, once the job has waited for all
// of them.
func TestCopyTreeFatEndsDelayed(t *testing.T) {
	onBothWorkerCounts(t, func(t *testing.T, workers int) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src")
		if err := os.MkdirAll(filepath.Join(src, "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		for i := range 60 {
			writeTestFile(t, filepath.Join(src, "sub", "f"+strconv.Itoa(i)+".txt"), "body"+strconv.Itoa(i))
		}
		dst := filepath.Join(dir, "dst")
		if err := os.MkdirAll(dst, 0o755); err != nil {
			t.Fatal(err)
		}
		if created, err := copyTreeCtx(t, testCtx, src, dst, "copied", workers, true); err != nil || !created {
			t.Fatalf("copy = %v, %v", created, err)
		}
		sameSnapshot(t, src, filepath.Join(dst, "copied"))
	})
}

// A stop that comes while files wait for their slow close must end the job, not
// leave it waiting for a place nobody gives back.
func TestCopyTreeFatStopsAtOnce(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	manyFiles(t, src, 1500, 200)
	for i := range 40 {
		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(time.Duration(i)*200*time.Microsecond, cancel)
		done := make(chan error, 1)
		go func() {
			_, err := copyTreeCtx(t, ctx, src, dir, "copied"+strconv.Itoa(i), 8, true)
			done <- err
		}()
		select {
		case <-done:
		case <-time.After(20 * time.Second):
			t.Fatal("a stopped copy never came back")
		}
	}
}

// A tree copy stopped by the pause gate must grow nothing while it is held, then
// finish whole when it is let go, and every worker stops and starts as one job.
func TestCopyTreePauseHoldsWhole(t *testing.T) {
	onBothWorkerCounts(t, func(t *testing.T, workers int) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src")
		if err := os.MkdirAll(filepath.Join(src, "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		for i := range 40 {
			if err := os.WriteFile(filepath.Join(src, "sub", "f"+strconv.Itoa(i)), bytes.Repeat([]byte("x"), 256<<10), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		dst := filepath.Join(dir, "dst")
		if err := os.MkdirAll(dst, 0o755); err != nil {
			t.Fatal(err)
		}
		ctx, _, gate, paused := pausingJob(t, 2<<20)
		done := make(chan error, 1)
		go func() {
			_, err := copyTreeCtxNoAssert(ctx, src, dst, "copied", workers, true)
			done <- err
		}()
		<-paused
		holdsStill(t, func() int64 { return bytesUnder(dst) })
		select {
		case <-done:
			t.Fatal("a paused tree copy ended on its own")
		default:
		}
		gate.set(false)
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("the resumed copy failed: %v", err)
			}
		case <-time.After(15 * time.Second):
			t.Fatal("the resumed copy did not finish")
		}
		sameSnapshot(t, src, filepath.Join(dst, "copied"))
	})
}

// copyTreeCtxNoAssert is copyTreeCtx without test calls in the body, so it can run
// on a helper goroutine while the copy is paused.
func copyTreeCtxNoAssert(ctx context.Context, src, dst, name string, workers int, fat bool) (bool, error) {
	parent, err := openDirNoSymlinks(filepath.Dir(src))
	if err != nil {
		return false, err
	}
	defer unix.Close(parent)
	root, err := os.OpenRoot(dst)
	if err != nil {
		return false, err
	}
	defer root.Close()
	log := &copyLog{copied: map[string]copiedStamp{}}
	created, err := copyPathAtWorkers(ctx, parent, filepath.Base(src), root, name, log, workers, fat)
	if err == nil {
		applyDirModes(root, log.dirs)
	}
	return created, err
}

// A hollow file with many regions, laid out a region at a time (no reflink), must
// keep every one of them: a length once passed where an end belongs silently cut or
// skipped the regions that did not begin at zero. Seeded so the failures repeat.
func TestHolesKeepEveryRegion(t *testing.T) {
	rnd := rand.New(rand.NewSource(20261228))
	extent := int64(64 << 10)
	src := t.TempDir()
	type want struct {
		name string
		data []byte
	}
	var files []want
	for i := 0; i < 200; i++ {
		name := "f" + strconv.Itoa(i)
		f, err := os.Create(filepath.Join(src, name))
		if err != nil {
			t.Fatal(err)
		}
		full := make([]byte, 0)
		pos := int64(0)
		regions := 1 + rnd.Intn(12)
		for r := 0; r < regions; r++ {
			// a hole before this region (also at the start, and side by side)
			pos += int64(rnd.Intn(4)) * extent
			n := 1 + rnd.Intn(3)
			body := make([]byte, n)
			for b := range body {
				body[b] = byte(rnd.Intn(256))
			}
			if _, err := f.WriteAt(body, pos); err != nil {
				t.Fatal(err)
			}
			if int64(len(full)) < pos+int64(n) {
				full = append(full, make([]byte, pos+int64(n)-int64(len(full)))...)
			}
			copy(full[pos:], body)
			pos += int64(n)
		}
		// sometimes a hole at the very end
		if rnd.Intn(2) == 0 {
			if err := f.Truncate(pos + int64(rnd.Intn(3))*extent); err != nil {
				t.Fatal(err)
			}
		}
		fi, err := f.Stat()
		if err != nil {
			t.Fatal(err)
		}
		f.Close()
		if int64(len(full)) < fi.Size() {
			full = append(full, make([]byte, fi.Size()-int64(len(full)))...)
		} else {
			full = full[:fi.Size()]
		}
		files = append(files, want{name, full})
	}
	dst := t.TempDir()
	testCopyNoClone.Store(true)
	testCopyWorkers.Store(0)
	defer func() { testCopyNoClone.Store(false); testCopyWorkers.Store(0) }()
	for _, workers := range []int{1, 8} {
		out := filepath.Join(dst, strconv.Itoa(workers))
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
		if created, err := copyTreeCtx(t, testCtx, src, out, "copied", workers, false); err != nil || !created {
			t.Fatalf("copy at %d workers = %v, %v", workers, created, err)
		}
		for _, w := range files {
			got, err := os.ReadFile(filepath.Join(out, "copied", w.name))
			if err != nil {
				t.Fatalf("%d workers, %s: %v", workers, w.name, err)
			}
			if !bytes.Equal(got, w.data) {
				t.Fatalf("%d workers, %s: %d bytes copied, want %d, words differ", workers, w.name, len(got), len(w.data))
			}
			var gs, ws unix.Stat_t
			if unix.Stat(filepath.Join(out, "copied", w.name), &gs) != nil ||
				unix.Stat(filepath.Join(src, w.name), &ws) != nil {
				t.Fatal("stat")
			}
			if gs.Blocks > ws.Blocks {
				t.Fatalf("%d workers, %s: copy used %d blocks, source needs %d, holes were filled", workers, w.name, gs.Blocks, ws.Blocks)
			}
		}
	}
}

// limitFDs lowers the number of open files this test may hold to n, and puts the
// old limit back when it is done, so a copy that opens a folder only when it needs
// it can be proved against a tight cap.
func limitFDs(t *testing.T, n uint64) {
	t.Helper()
	var lim unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_NOFILE, &lim); err != nil {
		t.Skip(err)
	}
	old := lim
	lim.Cur = n
	if err := unix.Setrlimit(unix.RLIMIT_NOFILE, &lim); err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { unix.Setrlimit(unix.RLIMIT_NOFILE, &old) })
}

func TestCopyTreeFoldersUnderLowFdCap(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := range 5000 {
		if err := os.Mkdir(filepath.Join(src, "d"+strconv.Itoa(i)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	dst := filepath.Join(dir, "dst")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	limitFDs(t, 256)
	before := openDescriptors(t)
	onBothWorkerCounts(t, func(t *testing.T, workers int) {
		if created, err := copyTree(t, src, dst, "c"+strconv.Itoa(workers), workers); err != nil || !created {
			t.Fatalf("%d workers: 5000 folders under a low cap = %v, %v", workers, created, err)
		}
	})
	time.Sleep(50 * time.Millisecond)
	runtime.GC()
	if after := openDescriptors(t); after > before+4 {
		t.Fatalf("descriptors went from %d to %d", before, after)
	}
}

func TestCopyTreeFatFilesUnderLowFdCap(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := range 5000 {
		if err := os.WriteFile(filepath.Join(src, "f"+strconv.Itoa(i)), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dst := filepath.Join(dir, "dst")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	limitFDs(t, 256)
	before := openDescriptors(t)
	if created, err := copyTreeCtx(t, testCtx, src, dst, "copied", 8, true); err != nil || !created {
		t.Fatalf("fat copy of 5000 files under a low cap = %v, %v", created, err)
	}
	time.Sleep(100 * time.Millisecond)
	runtime.GC()
	if after := openDescriptors(t); after > before+4 {
		t.Fatalf("descriptors went from %d to %d", before, after)
	}
}

func TestCopyTreeCopiesTwoAtOnce(t *testing.T) {
	copiesTwoAtOnce(t, 200, 4096)
	// ten are one worker's own list, shared only because they are big
	copiesTwoAtOnce(t, 10, shareSize)
}

func copiesTwoAtOnce(t *testing.T, count, size int) {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := range count {
		if err := os.WriteFile(filepath.Join(src, "f"+strconv.Itoa(i)), bytes.Repeat([]byte{byte(i)}, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dst := filepath.Join(dir, "dst")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	hold := func() { time.Sleep(3 * time.Millisecond) }
	testCopyHold.Store(&hold)
	testCopyBusy.Store(0)
	testCopyPeak.Store(0)
	testCopyCount.Store(true)
	defer func() { testCopyCount.Store(false); testCopyHold.Store(nil) }()
	if created, err := copyTree(t, src, dst, "copied", 8); err != nil || !created {
		t.Fatalf("copy = %v, %v", created, err)
	}
	if peak := int(testCopyPeak.Load()); peak < 2 {
		t.Fatalf("a folder of %d files with 8 workers copied only %d at once", count, peak)
	}
}

// Where the space is set aside first, a file that ends early gives the rest back.
func TestCopyGivesBackTheSpaceItDidNotNeed(t *testing.T) {
	testCopyNoClone.Store(true)
	t.Cleanup(func() { testCopyNoClone.Store(false) })
	dir := t.TempDir()
	want := bytes.Repeat([]byte("film "), 60_000)
	src, err := os.Create(filepath.Join(dir, "src"))
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	if _, err := src.Write(want); err != nil {
		t.Fatal(err)
	}
	dst, err := os.Create(filepath.Join(dir, "dst"))
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	const claims = 64 << 20
	st := unix.Stat_t{Size: claims, Blocks: claims / 512}
	j := &copier{ctx: testCtx, log: &copyLog{}, far: progressOf(testCtx), reserves: true}
	var buf []byte
	n, err := j.transfer(int(src.Fd()), int(dst.Fd()), &st, &buf)
	if err != nil || n != int64(len(want)) {
		t.Fatalf("copied %d of %d bytes: %v", n, len(want), err)
	}
	if got, err := os.ReadFile(dst.Name()); err != nil || !bytes.Equal(got, want) {
		t.Fatal("the copy came out changed")
	}
	unix.Fsync(int(dst.Fd()))
	if err := unix.Fstat(int(dst.Fd()), &st); err != nil || st.Blocks*512 > 4<<20 {
		t.Fatalf("%d bytes of the disk are still set aside", st.Blocks*512)
	}
}

// A move never takes an original away whose copy came out shorter than what it
// read. A copy cut after it landed keeps every original of the tree.
func TestMoveKeepsAnOriginalWhoseCopyIsShort(t *testing.T) {
	dir := t.TempDir()
	forceExdev(t)
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(src, "a.txt"), "0123456789abcdef0123456789abcdef")
	writeTestFile(t, filepath.Join(src, "b.txt"), "bee")
	dst := filepath.Join(dir, "dst")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	origSync := syncDestination
	syncDestination = func(root *os.Root) error {
		_ = os.Truncate(filepath.Join(dst, "src", "a.txt"), 3)
		return origSync(root)
	}
	t.Cleanup(func() { syncDestination = origSync })
	if _, apiErr := moveEntry(testCtx, src, dst); apiErr == nil {
		t.Fatal("a move took the originals though a copy came out short")
	}
	for _, name := range []string{"a.txt", "b.txt"} {
		if _, err := os.Lstat(filepath.Join(src, name)); err != nil {
			t.Fatalf("%s: the original went for a short copy", name)
		}
	}
}

// a reflinked small file has to be the same as one that was read, inline ones too
func TestCopyTreeClonesSettledSmallFiles(t *testing.T) {
	if !clonesWork(t) {
		t.Skip("no reflinks here")
	}
	old := settleTime
	settleTime = -time.Hour
	t.Cleanup(func() { settleTime = old })
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	when := time.Unix(1_600_000_000, 123_456_789)
	sizes := []int{0, 1, 2000, 4096, 5000, smallCopyMax, smallCopyMax + 1}
	for _, size := range sizes {
		name := filepath.Join(src, strconv.Itoa(size))
		if err := os.WriteFile(name, bytes.Repeat([]byte("ab"), size)[:size], 0o640); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(name, when, when); err != nil {
			t.Fatal(err)
		}
	}
	if _, apiErr := copyEntryWithConflict(context.Background(), src, filepath.Join(dir), conflictKeepBoth, "to"); apiErr != nil {
		t.Fatal(apiErr)
	}
	for _, size := range sizes {
		name := filepath.Join(dir, "to", strconv.Itoa(size))
		got, err := os.ReadFile(name)
		if err != nil || !bytes.Equal(got, bytes.Repeat([]byte("ab"), size)[:size]) {
			t.Fatalf("%d bytes: %v, %d read", size, err, len(got))
		}
		if info, err := os.Stat(name); err != nil || !info.ModTime().Equal(when) || info.Mode().Perm() != 0o640 {
			t.Fatalf("%d bytes: %v %v", size, info.ModTime(), err)
		}
	}
}
