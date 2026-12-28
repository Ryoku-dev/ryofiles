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
	}, nil, skip)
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
	}, nil, nil); err == nil {
		t.Fatal("an error was wanted for a root that cannot be opened")
	}
}

func TestWalkFoldersKeepsOneSlashAtTheRoot(t *testing.T) {
	var names []string
	err := walkFolders(context.Background(), "/", 1, func(_ int, dir string, _ int, name []byte, _ fs.FileMode) bool {
		names = append(names, under(dir, string(name)))
		return true
	}, nil, func(string) bool { return true })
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
	}, nil, nil)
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

// A disk that turns gets one reader wherever it lies below the start, while the
// rest of the tree is read by many. So does a share nobody can tell.
func TestWalkFoldersReadsASlowDiskAlone(t *testing.T) {
	root := t.TempDir()
	for _, part := range []string{"fast", "turns", "fast/share", "turns/chip"} {
		for n := range 12 {
			if err := os.MkdirAll(filepath.Join(root, part, "d"+strconv.Itoa(n), "in"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	table := ""
	for n, row := range []string{
		"8:48 / " + root + " rw - ext4 /dev/sdd1 rw",
		"8:16 / " + root + "/turns rw shared:1 - ext4 /dev/sdb1 rw",
		"8:48 /chip " + root + "/turns/chip rw - ext4 /dev/sdd1 rw",
		"0:77 / " + root + "/fast/share rw - fuse.sshfs me@host: rw",
	} {
		table += "3" + strconv.Itoa(n) + " 1 " + row + "\n"
	}
	oldTable, oldBlock, oldDisks := mountinfoPath, blockRoot, disks
	t.Cleanup(func() { mountinfoPath, blockRoot, disks = oldTable, oldBlock, oldDisks })
	mountinfoPath = filepath.Join(t.TempDir(), "mountinfo")
	if err := os.WriteFile(mountinfoPath, []byte(table), 0o644); err != nil {
		t.Fatal(err)
	}
	blockRoot = slowTree(t)
	disks = &spindles{slow: rotates}

	for start, wantOpen := range map[string]bool{root: true, root + "/turns": true, root + "/turns/d3": false} {
		var mu sync.Mutex
		now, most, seen := map[string]int{}, map[string]int{}, 0
		err := walkFolders(context.Background(), start, 8, func(_ int, dir string, _ int, _ []byte, _ fs.FileMode) bool {
			disk := "open"
			switch {
			case within(dir, root+"/turns/chip"):
			case within(dir, root+"/turns"):
				disk = "turns"
			case within(dir, root+"/fast/share"):
				disk = "share"
			}
			mu.Lock()
			seen++
			now[disk]++
			most[disk] = max(most[disk], now[disk])
			mu.Unlock()
			time.Sleep(2 * time.Millisecond)
			mu.Lock()
			now[disk]--
			mu.Unlock()
			return true
		}, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if most["turns"] != 1 || most["share"] > 1 {
			t.Errorf("from %s: %d readers on the disk that turns, %d on the share, want one each", start, most["turns"], most["share"])
		}
		if wantOpen && most["open"] < 2 {
			t.Errorf("from %s: the fast disk was read by %d at once", start, most["open"])
		}
		if want := map[string]int{root: 100, root + "/turns": 49, root + "/turns/d3": 1}[start]; seen != want {
			t.Errorf("from %s: %d names, want %d", start, seen, want)
		}
	}
}

// openFDCount counts what the process holds open, so a test can say the walk
// gave back every descriptor a list stood on.
func openFDCount(t *testing.T) int {
	t.Helper()
	names, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Skip("/proc/self/fd is not here")
	}
	return len(names)
}

// With someone to read them, a folder's regular files no longer come to each:
// they go onto lists of at most fileBatchMax names that all the workers share,
// read through the folder's own descriptor, which the last list done closes.
func TestWalkSharesTheFilesOfAFolder(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	want := 0
	for _, part := range []struct {
		dir  string
		n, m int
	}{{root, 200, 0}, {filepath.Join(root, "sub"), 40, 0}} {
		for n := part.n; n > 0; n-- {
			name := filepath.Join(part.dir, "f"+strconv.Itoa(n)+".txt")
			if err := os.WriteFile(name, []byte("text"), 0o644); err != nil {
				t.Fatal(err)
			}
			want++
		}
	}

	before := openFDCount(t)
	var mu sync.Mutex
	longest, badFD, missed := 0, 0, 0
	names := map[string]int{}
	workers := map[int]bool{}
	err := walkFolders(context.Background(), root, 4, func(_ int, _ string, _ int, _ []byte, kind fs.FileMode) bool {
		if kind.IsRegular() {
			mu.Lock()
			missed++
			mu.Unlock()
		}
		return true
	}, func(_ context.Context, worker int, dir string, fd int, list []string) {
		mu.Lock()
		defer mu.Unlock()
		if len(list) == 0 {
			t.Error("an empty list came back")
		}
		longest = max(longest, len(list))
		workers[worker] = true
		for _, name := range list {
			names[under(dir, name)]++
			var st unix.Stat_t
			if unix.Fstatat(fd, name, &st, unix.AT_SYMLINK_NOFOLLOW) != nil {
				badFD++
			}
		}
		time.Sleep(time.Millisecond)
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if missed > 0 {
		t.Errorf("%d regular files came to each while lists waited", missed)
	}
	if len(names) != want {
		t.Errorf("%d names on the lists, want %d", len(names), want)
	}
	for name, seen := range names {
		if seen != 1 {
			t.Errorf("%s was listed %d times", name, seen)
		}
	}
	if longest > fileBatchMax {
		t.Errorf("a list held %d names, at most %d are allowed", longest, fileBatchMax)
	}
	if badFD > 0 {
		t.Errorf("%d names could not be opened through their folder", badFD)
	}
	if len(workers) < 2 {
		t.Errorf("one worker read every list of %d names", want)
	}
	if after := openFDCount(t); after != before {
		t.Errorf("%d descriptors open after the walk, it had %d before", after, before)
	}
}

// A stop is felt at every file and not only at every folder: a worker asked to
// leave in the middle of a list stops there, and the descriptors of the lists
// nobody will read are given back.
func TestWalkFeelsAStopAtEveryFile(t *testing.T) {
	root := t.TempDir()
	for n := range 500 {
		if err := os.WriteFile(filepath.Join(root, "f"+strconv.Itoa(n)), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	before := openFDCount(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var asked atomic.Int64
	err := walkFolders(ctx, root, 4, func(_ int, _ string, _ int, _ []byte, _ fs.FileMode) bool {
		return true
	}, func(ctx context.Context, _ int, _ string, _ int, list []string) {
		for range list {
			if asked.Add(1) == 3 {
				cancel()
			}
			if ctx.Err() != nil {
				return
			}
		}
	}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want cancelled", err)
	}
	if got := asked.Load(); got > 3*fileBatchMax {
		t.Errorf("%d names were gone through after the stop, want a few lists at most", got)
	}
	if after := openFDCount(t); after != before {
		t.Errorf("%d descriptors open after the stop, it had %d before", after, before)
	}
}

// The lists belong to the lane of their folder: a disk that turns lends its one
// reader to a list of files, but never to a second reader beside a folder.
func TestWalkListsShareASlowDiskAlone(t *testing.T) {
	root := t.TempDir()
	for _, part := range []string{"fast", "turns", "fast/share", "turns/chip"} {
		if err := os.MkdirAll(filepath.Join(root, part), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for n := range 200 {
		if err := os.WriteFile(filepath.Join(root, "turns", "t"+strconv.Itoa(n)+".txt"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for n := range 200 {
		if err := os.WriteFile(filepath.Join(root, "fast", "f"+strconv.Itoa(n)+".txt"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	table := ""
	for n, row := range []string{
		"8:48 / " + root + " rw - ext4 /dev/sdd1 rw",
		"8:16 / " + root + "/turns rw shared:1 - ext4 /dev/sdb1 rw",
		"8:48 /chip " + root + "/turns/chip rw - ext4 /dev/sdd1 rw",
		"0:77 / " + root + "/fast/share rw - fuse.sshfs me@host: rw",
	} {
		table += "3" + strconv.Itoa(n) + " 1 " + row + "\n"
	}
	oldTable, oldBlock, oldDisks := mountinfoPath, blockRoot, disks
	t.Cleanup(func() { mountinfoPath, blockRoot, disks = oldTable, oldBlock, oldDisks })
	mountinfoPath = filepath.Join(t.TempDir(), "mountinfo")
	if err := os.WriteFile(mountinfoPath, []byte(table), 0o644); err != nil {
		t.Fatal(err)
	}
	blockRoot = slowTree(t)
	disks = &spindles{slow: rotates}

	hold := func(dir string) string {
		switch {
		case within(dir, root+"/turns/chip"):
			return "open"
		case within(dir, root+"/turns"):
			return "turns"
		case within(dir, root+"/fast/share"):
			return "share"
		}
		return "open"
	}
	var mu sync.Mutex
	now, most := map[string]int{}, map[string]int{}
	var onTurns, onFast int
	in := func(dir string) {
		disk := hold(dir)
		mu.Lock()
		now[disk]++
		most[disk] = max(most[disk], now[disk])
		mu.Unlock()
	}
	out := func(dir string) {
		mu.Lock()
		now[hold(dir)]--
		mu.Unlock()
	}
	err := walkFolders(context.Background(), root, 8, func(_ int, dir string, _ int, _ []byte, _ fs.FileMode) bool {
		in(dir)
		time.Sleep(2 * time.Millisecond)
		out(dir)
		return true
	}, func(_ context.Context, _ int, dir string, _ int, names []string) {
		in(dir)
		time.Sleep(2 * time.Millisecond)
		out(dir)
		mu.Lock()
		if hold(dir) == "turns" {
			onTurns += len(names)
		} else {
			onFast += len(names)
		}
		mu.Unlock()
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if onTurns != 200 || onFast != 200 {
		t.Errorf("%d names read on the disk that turns and %d on the fast one, want 200 each", onTurns, onFast)
	}
	if most["turns"] != 1 {
		t.Errorf("%d readers on the disk that turns, want one", most["turns"])
	}
	if most["share"] > 1 {
		t.Errorf("%d readers on the share, want one", most["share"])
	}
	if most["open"] < 2 {
		t.Errorf("the fast disk was read by %d at once", most["open"])
	}
}
