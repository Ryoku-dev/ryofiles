// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// makeMountTrash builds a spec-conforming top-level trash for a fake mount.
func makeMountTrash(t *testing.T, mount string) string {
	t.Helper()
	top := filepath.Join(mount, ".Trash-"+strconv.Itoa(os.Getuid()))
	files := filepath.Join(top, "files")
	if err := os.MkdirAll(files, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(top, 0o700); err != nil {
		t.Fatal(err)
	}
	return files
}

// writeMountinfo points the enumeration at a fixture carrying one mount.
func writeMountinfo(t *testing.T, home, mount string) {
	t.Helper()
	line := "36 35 0:30 / " + mount + " rw,relatime shared:2 - btrfs /dev/sdx rw\n"
	path := filepath.Join(home, "mountinfo")
	if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	original := mountinfoPath
	mountinfoPath = path
	t.Cleanup(func() { mountinfoPath = original })
}

func TestParseMountPointsUnescapes(t *testing.T) {
	data := []byte("36 35 0:30 / / rw shared:2 - ext4 /dev/sda1 rw\n" +
		"37 35 0:31 / /mnt/my\\040disk rw shared:3 - ext4 /dev/sdb1 rw\n" +
		"garbage\n" +
		"38 35 0:32 / rel/ative rw - x x\n")
	got := parseMountPoints(data)
	if len(got) != 2 || got[0] != "/" || got[1] != "/mnt/my disk" {
		t.Fatalf("mount points = %q", got)
	}
}

func TestTrashRootsMergesHomeAndMounts(t *testing.T) {
	home, homeRoot := trashTestHome(t)
	mount := t.TempDir()
	mountFiles := makeMountTrash(t, mount)
	writeMountinfo(t, home, mount)

	roots := trashRoots()
	if len(roots) != 2 || roots[0] != homeRoot || roots[1] != mountFiles {
		t.Fatalf("roots = %q, want home %q then mount %q", roots, homeRoot, mountFiles)
	}
}

func TestTrashRootsRejectsUnsafeMountTrash(t *testing.T) {
	home, homeRoot := trashTestHome(t)
	mount := t.TempDir()
	top := filepath.Join(mount, ".Trash-"+strconv.Itoa(os.Getuid()))
	// A world-readable top dir fails the spec's 0700 rule, so a planted
	// trash directory on a shared mount is never enumerated.
	if err := os.MkdirAll(filepath.Join(top, "files"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeMountinfo(t, home, mount)

	roots := trashRoots()
	if len(roots) != 1 || roots[0] != homeRoot {
		t.Fatalf("unsafe mount trash was enumerated: %q", roots)
	}
}

func TestTrashRootsRejectsSymlinkedMountTrash(t *testing.T) {
	home, homeRoot := trashTestHome(t)
	mount := t.TempDir()
	real := filepath.Join(mount, "real-trash")
	if err := os.MkdirAll(filepath.Join(real, "files"), 0o700); err != nil {
		t.Fatal(err)
	}
	top := filepath.Join(mount, ".Trash-"+strconv.Itoa(os.Getuid()))
	if err := os.Symlink(real, top); err != nil {
		t.Fatal(err)
	}
	writeMountinfo(t, home, mount)

	roots := trashRoots()
	if len(roots) != 1 || roots[0] != homeRoot {
		t.Fatalf("symlinked mount trash was enumerated: %q", roots)
	}
}

func TestListTrashMergesRoots(t *testing.T) {
	home, homeRoot := trashTestHome(t)
	mount := t.TempDir()
	mountFiles := makeMountTrash(t, mount)
	writeMountinfo(t, home, mount)
	writeTestFile(t, filepath.Join(homeRoot, "from-home.txt"), "h")
	writeTestFile(t, filepath.Join(mountFiles, "from-mount.png"), "m")

	result, apiErr := listTrash()
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if result.Path != trashLocation {
		t.Fatalf("path = %q, want %q", result.Path, trashLocation)
	}
	if len(result.Entries) != 2 {
		t.Fatalf("entries = %+v", result.Entries)
	}
	byName := make(map[string]Entry, 2)
	for _, entry := range result.Entries {
		byName[entry.Name] = entry
	}
	if got := byName["from-home.txt"].Path; got != filepath.Join(homeRoot, "from-home.txt") {
		t.Fatalf("home entry path = %q", got)
	}
	mountEntry := byName["from-mount.png"]
	if mountEntry.Path != filepath.Join(mountFiles, "from-mount.png") {
		t.Fatalf("mount entry path = %q", mountEntry.Path)
	}
	if mountEntry.Kind != KindImage {
		t.Fatalf("mount entry kind = %q", mountEntry.Kind)
	}
}

func TestDeleteTrashItemInMountRoot(t *testing.T) {
	home, _ := trashTestHome(t)
	mount := t.TempDir()
	mountFiles := makeMountTrash(t, mount)
	writeMountinfo(t, home, mount)

	item := filepath.Join(mountFiles, "old-folder")
	if err := os.MkdirAll(filepath.Join(item, "inner"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(item, "inner", "f.txt"), "x")

	if apiErr := deleteTrashItem(context.Background(), item); apiErr != nil {
		t.Fatal(apiErr)
	}
	if _, err := os.Stat(item); !os.IsNotExist(err) {
		t.Fatal("mount trash item survived")
	}

	outside := filepath.Join(mount, "keep.txt")
	writeTestFile(t, outside, "keep")
	if apiErr := deleteTrashItem(context.Background(), outside); apiErr == nil || apiErr.Code != errBadTarget {
		t.Fatalf("outside path was accepted: %+v", apiErr)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatal("outside path was touched")
	}
}

// looksInto tells whether anything opened one of these folders since.
func looksInto(t *testing.T, dirs ...string) func() bool {
	t.Helper()
	fd, err := unix.InotifyInit1(unix.IN_NONBLOCK | unix.IN_CLOEXEC)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { unix.Close(fd) })
	for _, dir := range dirs {
		if _, err := unix.InotifyAddWatch(fd, dir, unix.IN_OPEN|unix.IN_ACCESS); err != nil {
			t.Fatal(err)
		}
	}
	return func() bool {
		n, _ := unix.Read(fd, make([]byte, 4096))
		return n > 0
	}
}

// What is deleted in Home, brought back or deleted for good waits for no other
// drive: a stick that is busy or asleep held every delete up for seconds.
func TestADeleteAtHomeLeavesOtherDrivesAlone(t *testing.T) {
	b := newJobBox(t)
	stick := b.path("Stick")
	files := makeMountTrash(t, stick)
	info := filepath.Join(filepath.Dir(files), "info")
	if err := os.Mkdir(info, 0o700); err != nil {
		t.Fatal(err)
	}
	writeMountinfo(t, b.home, stick)
	b.write("a.txt", "b.txt", "c.txt", "d.txt", "Stick/on it.txt")
	looked := looksInto(t, stick, filepath.Dir(files), files, info)
	asked := 0 // also without looking into it
	t.Cleanup(func() { askDrive = mountTrashFilesRoots })
	askDrive = func(mount string, uid int) []string { asked++; return mountTrashFilesRoots(mount, uid) }
	quiet := func(what string) {
		t.Helper()
		if looked() || asked > 0 {
			t.Errorf("%s looked into the other drive, or asked it %d times", what, asked)
		}
		asked = 0
	}
	ask := func(cmd, path string) any {
		t.Helper()
		got, apiErr := Handle(Request{Cmd: cmd, Path: path, Paths: []string{path}})
		if apiErr != nil {
			t.Fatal(cmd, apiErr)
		}
		return got
	}

	trashed := ask("trash", b.path("a.txt")).(string)
	quiet("trash")
	if trashed == "" {
		t.Fatal("the trashed file was not found again")
	}
	if from := ask("stat", trashed).(StatResult).Stats[0].OriginalPath; from != b.path("a.txt") {
		t.Errorf("it came from %q", from)
	}
	quiet("stat")
	ask("restoreTrashItem", trashed)
	quiet("restore")
	if b.read("a.txt") == "" {
		t.Fatal("it is not back")
	}
	ask("deleteTrashItem", ask("trash", b.path("b.txt")).(string))
	quiet("delete for good")

	id := b.plan(trash("c.txt"), trash("d.txt"))
	looked() // a plan may ask what is on a drive
	asked = 0
	b.apply(id)
	quiet("a job")
	if _, err := backJob(context.Background(), id); err != nil || b.read("c.txt") == "" || b.read("d.txt") == "" {
		t.Fatal(err, b.tree())
	}
	quiet("the undo of a job")

	// the Trash itself shows what is on every drive
	if _, err := listTrash(); err != nil || !looked() {
		t.Error("nobody looked into the other drive", err)
	}
}

// A record may name any place. One in the Trash of another drive is refused still.
func TestNothingIsPutBackIntoTheTrashOfAnotherDrive(t *testing.T) {
	home, homeRoot := trashTestHome(t)
	stick := t.TempDir()
	files := makeMountTrash(t, stick)
	writeMountinfo(t, home, stick)
	item := makeTrashedItem(t, homeRoot, "a.txt", filepath.Join(files, "a.txt"))
	if got, _ := statPaths(context.Background(), []string{item}); got.Stats[0].OriginalPath != "" {
		t.Errorf("said to come from %q", got.Stats[0].OriginalPath)
	}
	if _, apiErr := restoreTrashItem(context.Background(), item, ""); apiErr == nil {
		t.Error("it was put into the other Trash")
	}
}

// A file is looked for where the system puts it, under every name of its folder.
func TestTrashRootsOfAFile(t *testing.T) {
	home, homeRoot := trashTestHome(t)
	mount, other := t.TempDir(), t.TempDir()
	files, otherFiles := makeMountTrash(t, mount), makeMountTrash(t, other)
	path := filepath.Join(home, "mountinfo")
	line := func(at string) string { return "36 35 0:30 / " + at + " rw - btrfs /dev/sdx rw\n" }
	if err := os.WriteFile(path, []byte(line(mount)+line(other)), 0o644); err != nil {
		t.Fatal(err)
	}
	defer func(old string) { mountinfoPath = old }(mountinfoPath)
	mountinfoPath = path
	if err := os.Symlink(mount, filepath.Join(home, "stick")); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string][]string{
		home + "/a":               {homeRoot},
		mount + "/a":              {homeRoot, files},
		mount + "/gone/deeper/a":  {homeRoot, files},
		mount + "x/a":             {homeRoot},
		home + "/stick/a":         {homeRoot, files},
		home + "/stick/gone/a":    {homeRoot, files},
		filepath.Join(files, "a"): {homeRoot, files},
	} {
		if got := trashRootsOf(file); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", file, got, want)
		}
	}
	if got := trashRootsOf(mount+"/a", other+"/a"); !slices.Equal(got, []string{homeRoot, files, otherFiles}) {
		t.Errorf("two drives: %q", got)
	}
}

// The Trash writes down where a file really was, also when it was thrown away through a link.
func TestADeleteThroughALinkCanBeUndone(t *testing.T) {
	b := newJobBox(t)
	stick := b.path("Stick")
	writeMountinfo(t, b.home, stick)
	b.write("Stick/a.txt")
	if err := os.Symlink(stick, b.path("link")); err != nil {
		t.Fatal(err)
	}
	gio := gioRunner // as gio does with a file on a drive
	gioRunner = func(ctx context.Context, args ...string) error {
		for i, path := range args[2:] {
			args[2+i] = strings.Replace(path, b.path("link"), stick, 1)
		}
		return gio(ctx, args...)
	}
	item, apiErr := trashEntry(context.Background(), b.path("link/a.txt"))
	if apiErr != nil || item == "" {
		t.Fatal("no Undo for it", apiErr)
	}
	if _, apiErr := restoreTrashItem(context.Background(), item, ""); apiErr != nil || b.read("Stick/a.txt") == "" {
		t.Fatal("it is not back", apiErr)
	}
}

// An Undo frees a name in the Trash, and the file thrown away at that moment takes it.
func TestADeleteTakesTheNameAnUndoSetFree(t *testing.T) {
	for _, plain := range []bool{false, true} {
		b := newJobBox(t)
		defer func(old func(string) bool) { plainDrive = old }(plainDrive)
		plainDrive = func(string) bool { return plain }
		b.write("one/a.txt", "two/a.txt", "three/a.txt")
		gio := gioRunner
		first, _ := trashEntry(context.Background(), b.path("one/a.txt"))
		undo := func(item string) {
			gioRunner = func(ctx context.Context, args ...string) error {
				gioRunner = gio
				if _, apiErr := restoreTrashItem(ctx, item, ""); apiErr != nil {
					t.Fatal(apiErr)
				}
				return gio(ctx, args...)
			}
		}
		undo(first)
		second, apiErr := trashEntry(context.Background(), b.path("two/a.txt"))
		if apiErr != nil || second != first {
			t.Fatalf("plain %t: %q, want the freed %q, %v", plain, second, first, apiErr)
		}
		undo(second)
		id := b.plan(trash("three/a.txt"))
		b.apply(id)
		if _, err := backJob(context.Background(), id); err != nil || b.read("three/a.txt") != "content of three/a.txt" {
			t.Fatal(err, b.tree())
		}
	}
}

// Two in the Trash that nobody can tell apart: then no Undo, rather than a wrong one.
func TestAFreedNameIsNotGuessed(t *testing.T) {
	b := newJobBox(t)
	defer func(old func(string) bool) { plainDrive = old }(plainDrive)
	plainDrive = func(string) bool { return true }
	b.write("a.txt", "other/a.txt.2")
	ctx := context.Background()
	taken, _ := trashEntry(ctx, b.path("other/a.txt.2"))
	if old, _ := trashEntry(ctx, b.path("a.txt")); old == "" {
		t.Fatal("no old one")
	}
	b.write("a.txt") // the same size and date as the old one
	gio := gioRunner
	gioRunner = func(ctx context.Context, args ...string) error {
		if _, apiErr := restoreTrashItem(ctx, taken, ""); apiErr != nil {
			t.Fatal(apiErr)
		}
		return gio(ctx, args...)
	}
	if item, apiErr := trashEntry(ctx, b.path("a.txt")); apiErr != nil || item != "" {
		t.Fatalf("it guessed %q, %v", item, apiErr)
	}
}
