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
	"os"
	"path/filepath"
	"runtime"
	"strconv"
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
			// a pipe or device is never copied; note it so a source check does not
			// hang trying to read it.
			out[rel] = "special"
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

// copyTree runs the engine on one entry into name inside dst, and applies the
// folder modes the way the operation does when the copy ends well.
func copyTree(t *testing.T, src, dst, name string) (bool, error) {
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
	created, err := copyPathAt(testCtx, parent, filepath.Base(src), root, name, log)
	if err == nil {
		applyDirModes(root, log.dirs)
	}
	return created, err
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
	for _, rel := range []string{"", "keep empty", "deep", "read only", "a.txt", "deep/b.bin", "link-in", "link-dir", "\xff\xfe.bin"} {
		if err := os.Chtimes(filepath.Join(src, rel), stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	// read only has no children and a mode that blocks writing; it still copies.
}

func TestCopyTreeMatches(t *testing.T) {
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
	created, err := copyTree(t, src, dst, "copied")
	if err != nil || !created {
		t.Fatalf("copy = %v, %v", created, err)
	}
	sameSnapshot(t, src, filepath.Join(dst, "copied"))
}

func TestCopyTreeManyFiles(t *testing.T) {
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
	if created, err := copyTree(t, src, dst, "copied"); err != nil || !created {
		t.Fatalf("copy = %v, %v", created, err)
	}
	sameSnapshot(t, src, filepath.Join(dst, "copied"))
}

func TestCopyTreeDeep(t *testing.T) {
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
	if created, err := copyTree(t, src, dst, "copied"); err != nil || !created {
		t.Fatalf("copy = %v, %v", created, err)
	}
	sameSnapshot(t, src, filepath.Join(dst, "copied"))
}

func TestCopyTreeKeepsHoles(t *testing.T) {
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
	if created, err := copyTree(t, path, dst, "sparse.bin"); err != nil || !created {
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
}

// TestCopyTreeFailureLeavesNothing checks that a copy which stops part way
// clears its own work (OB-029) and never touches the source. Both a special
// file it cannot copy and a link that would escape the destination are stopped.
func TestCopyTreeFailureLeavesNothing(t *testing.T) {
	for _, name := range []string{"fifo", "escaping link"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(dir, "src")
			if err := os.MkdirAll(filepath.Join(src, "sub"), 0o755); err != nil {
				t.Fatal(err)
			}
			writeTestFile(t, filepath.Join(src, "first.txt"), "one")
			writeTestFile(t, filepath.Join(src, "sub", "last.txt"), "two")
			switch name {
			case "fifo":
				if err := unix.Mkfifo(filepath.Join(src, "sub", "pipe"), 0o644); err != nil {
					t.Fatal(err)
				}
			default:
				if err := os.Symlink("../../../../etc/passwd", filepath.Join(src, "sub", "out")); err != nil {
					t.Fatal(err)
				}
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

func TestCopyTreeCancelLeavesNothing(t *testing.T) {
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
		ctx, cancel := context.WithCancel(context.Background())
		done := goCopy(ctx, src, dst, false)
		// Wait until the copy has made its top folder and begun filling it, so the
		// cancel lands in the middle rather than before the first step.
		for range 2000000 {
			if names, err := os.ReadDir(filepath.Join(dst, "src")); err == nil && len(names) > 0 {
				break
			}
			time.Sleep(time.Microsecond)
		}
		cancel()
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
}

func TestCopyTreeTopNameTaken(t *testing.T) {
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
	created, err := copyTree(t, src, dst, "copied")
	if created {
		t.Fatal("the copy claims it made a name that was taken")
	}
	if !errors.Is(err, unix.EEXIST) {
		t.Fatalf("copy error = %v, want EEXIST", err)
	}
	if body, _ := os.ReadFile(foreign); string(body) != "foreign" {
		t.Fatal("the copy wrote over a name it did not make")
	}
}

func TestCopyTreeNoLeak(t *testing.T) {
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
	if created, err := copyTree(t, src, dst, "copied"); err != nil || !created {
		t.Fatalf("copy = %v, %v", created, err)
	}
	if created, err := copyTree(t, filepath.Join(src, "d0"), dst, "half"); err != nil || !created {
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
