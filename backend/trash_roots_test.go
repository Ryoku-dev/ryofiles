// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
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
