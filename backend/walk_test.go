// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// walkLike is how the walk tells what an entry is: a folder, a link, an ordinary
// file, or a thing no tile can show.
func walkLike(mode fs.FileMode) fs.FileMode {
	switch {
	case mode&fs.ModeSymlink != 0:
		return fs.ModeSymlink
	case mode.IsDir():
		return fs.ModeDir
	case mode.IsRegular():
		return 0
	}
	return fs.ModeIrregular
}

// makeWalkTree builds a folder whose names are awkward: hidden ones, bytes that
// are not UTF-8, a name of the longest length, links, a pipe, an empty folder, one
// nobody may read, and one with more entries than fit in a buffer.
func makeWalkTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	put := func(rel, kind string) string {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		var err error
		switch kind {
		case "dir":
			err = os.Mkdir(path, 0o755)
		case "fifo":
			err = unix.Mkfifo(path, 0o644)
		default:
			err = os.WriteFile(path, []byte("x"), 0o644)
		}
		if err != nil {
			t.Fatalf("%s %s: %v", kind, rel, err)
		}
		return path
	}
	put("plain.txt", "file")
	put(".hidden/keep.txt", "file")
	put("odd-\xff\xfe.txt", "file")
	put(strings.Repeat("n", 255), "file")
	put("empty", "dir")
	put("a/z.txt", "file")
	put("a-b.txt", "file")
	put("deep/one/two/three/far.txt", "file")
	put("pipe", "fifo")
	for _, link := range [][2]string{{"to-file", "plain.txt"}, {"to-dir", "deep"}, {"to-nothing", "gone"}} {
		if err := os.Symlink(filepath.Join(root, link[1]), filepath.Join(root, link[0])); err != nil {
			t.Fatal(err)
		}
	}

	locked := put("locked", "dir")
	put("locked/secret.txt", "file")
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	many := put("many", "dir")
	for i := range 3000 {
		name := filepath.Join(many, "e"+strings.Repeat("q", 20)+strconv.Itoa(1000+i))
		if err := os.WriteFile(name, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// walkSeen is what the walk handed over: every path with what it said it was.
func walkSeen(t *testing.T, root string, workers int, skip func(string) bool) map[string]fs.FileMode {
	t.Helper()
	var mu sync.Mutex
	seen := map[string]fs.FileMode{}
	err := walkFolders(context.Background(), root, workers, func(_ int, dir string, _ int, name []byte, kind fs.FileMode) bool {
		mu.Lock()
		seen[under(dir, string(name))] = kind
		mu.Unlock()
		return true
	}, skip)
	if err != nil {
		t.Fatal(err)
	}
	return seen
}

func TestWalkFoldersSeesWhatWalkDirSees(t *testing.T) {
	root := makeWalkTree(t)

	want := map[string]fs.FileMode{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || path == root {
			return nil
		}
		want[path] = walkLike(entry.Type())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(want) < 3010 {
		t.Fatalf("the tree is too small to test: %d names", len(want))
	}

	for _, workers := range []int{1, 16} {
		got := walkSeen(t, root, workers, nil)
		if len(got) != len(want) {
			t.Fatalf("%d workers: got %d names, want %d", workers, len(got), len(want))
		}
		for path, kind := range want {
			if got[path] != kind {
				t.Errorf("%d workers: %q = %v, want %v", workers, path, got[path], kind)
			}
		}
	}
}

// A folder the reader cannot open is left out, as it has been, and the walk says
// nothing of it.
func TestWalkFoldersGivesUpOnARootItCannotOpen(t *testing.T) {
	root := t.TempDir()
	missing := filepath.Join(root, "gone")
	if err := walkFolders(context.Background(), missing, 2, func(int, string, int, []byte, fs.FileMode) bool {
		t.Fatal("nothing is under a folder that is not there")
		return false
	}, nil); err == nil {
		t.Fatal("an error was wanted for a root that cannot be opened")
	}
}

func TestWalkFoldersKeepsOneSlashAtTheRoot(t *testing.T) {
	var names []string
	err := walkFolders(context.Background(), "/", 1, func(_ int, dir string, _ int, name []byte, _ fs.FileMode) bool {
		names = append(names, under(dir, string(name)))
		return true
	}, func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	var sawEtc bool
	for _, name := range names {
		if strings.HasPrefix(name, "//") {
			t.Fatalf("two slashes below the root: %q", name)
		}
		sawEtc = sawEtc || name == "/etc"
	}
	if !sawEtc {
		t.Fatalf("no /etc among %d names", len(names))
	}
}

func TestWalkFoldersLeavesOutWhatSkipRefuses(t *testing.T) {
	root := makeWalkTree(t)
	got := walkSeen(t, root, 4, func(dir string) bool {
		base := filepath.Base(dir)
		return base == "many" || base == "deep"
	})
	for path := range got {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(rel, "many/") || (strings.HasPrefix(rel, "deep/") && rel != "deep") {
			t.Fatalf("skip left %q open", rel)
		}
	}
	if _, any := got[filepath.Join(root, "plain.txt")]; !any {
		t.Fatal("skip also hid what it was not asked about")
	}
	if _, any := got[filepath.Join(root, "deep")]; !any {
		t.Fatal("a folder that is not gone into must still be told")
	}
}

func TestWalkFoldersTellsLinksAndDoesNotEnter(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "inside.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	seen := walkSeen(t, root, 2, nil)
	if kind := seen[filepath.Join(root, "linked")]; kind != fs.ModeSymlink {
		t.Fatalf("link = %v, want a link", kind)
	}
	if _, any := seen[filepath.Join(root, "linked", "inside.txt")]; any {
		t.Fatal("the walk went into a link")
	}
}

// A file system that never tells the type gets one metadata call that follows no
// link, and the answer is the same as the one the kernel gives elsewhere.
func TestWalkKindOfUnknownRecords(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "file.txt"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(filepath.Join(root, "pipe"), 0o644); err != nil {
		t.Fatal(err)
	}
	fd, err := unix.Open(root, unix.O_RDONLY|unix.O_DIRECTORY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	for _, tc := range []struct {
		name string
		want fs.FileMode
	}{
		{"file.txt", 0},
		{"folder", fs.ModeDir},
		{"link", fs.ModeSymlink},
		{"pipe", fs.ModeIrregular},
		{"missing", fs.ModeIrregular},
	} {
		if got := direntKind(unix.DT_UNKNOWN, fd, []byte(tc.name)); got != tc.want {
			t.Errorf("%s = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestWalkCutRecords(t *testing.T) {
	record := func(dt uint8, name string) []byte {
		raw := make([]byte, walkHeader+len(name)+1)
		binary.LittleEndian.PutUint16(raw[16:18], uint16(len(raw)))
		raw[18] = dt
		copy(raw[walkHeader:], name)
		return raw
	}
	var got []string
	if !cutRecords(-1, append(record(unix.DT_REG, "one"), record(unix.DT_DIR, "two")...), func(name []byte, _ fs.FileMode) {
		got = append(got, string(name))
	}) {
		t.Fatal("two whole records were told a lie about the buffer")
	}
	if strings.Join(got, ",") != "one,two" {
		t.Fatalf("names = %v", got)
	}

	// The two names every folder holds of itself and its parent are left out.
	got = nil
	cutRecords(-1, append(append(record(unix.DT_DIR, "."), record(unix.DT_DIR, "..")...), record(unix.DT_REG, "x")...),
		func(name []byte, _ fs.FileMode) { got = append(got, string(name)) })
	if strings.Join(got, ",") != "x" {
		t.Fatalf("self names came through: %v", got)
	}

	broken := func(raw []byte) bool {
		return cutRecords(-1, raw, func([]byte, fs.FileMode) {})
	}
	if broken(record(unix.DT_REG, "half")[:18]) {
		t.Error("a record with no room for its fields read as whole")
	}
	if broken(append(record(unix.DT_REG, "long"), 'z')) {
		t.Error("a record longer than the buffer read as whole")
	}
	if broken(record(unix.DT_REG, "nul")[:walkHeader]) {
		t.Error("a record with no name read as whole")
	}
}

func TestWalkFoldersEndsOnACancelFromEach(t *testing.T) {
	root := makeWalkTree(t)
	deep := filepath.Join(root, "many")
	for i := range 40 {
		if err := os.Mkdir(filepath.Join(deep, "f"+string(rune('a'+i%26))+strconv.Itoa(100+i)), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	before := runtime.NumGoroutine()
	ctx, cancel := context.WithCancel(context.Background())
	var asked atomic.Int64
	err := walkFolders(ctx, root, 6, func(_ int, _ string, _ int, _ []byte, _ fs.FileMode) bool {
		if asked.Add(1) == 20 {
			cancel()
		}
		return true
	}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want cancelled", err)
	}
	if asked.Load() < 20 {
		t.Fatalf("the walk ended before the cancel: %d entries", asked.Load())
	}

	deadline := time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() > before && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if left := runtime.NumGoroutine() - before; left > 0 {
		t.Fatalf("%d goroutines left behind by the walk", left)
	}
}
