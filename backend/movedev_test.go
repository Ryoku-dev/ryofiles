// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// forceExdev makes every rename in one test report the cross-device failure,
// so the copy-then-remove path runs without needing a second filesystem.
func forceExdev(t *testing.T) {
	t.Helper()
	original := renameNoReplaceAt
	renameNoReplaceAt = func(oldDirFd int, oldName string, newDirFd int, newName string) error {
		return unix.EXDEV
	}
	t.Cleanup(func() { renameNoReplaceAt = original })
}

func TestMoveAcrossDevicesCopiesThenRemoves(t *testing.T) {
	dir := t.TempDir()
	forceExdev(t)

	outside := filepath.Join(dir, "outside.txt")
	writeTestFile(t, outside, "keep me")
	source := filepath.Join(dir, "folder")
	if err := os.MkdirAll(filepath.Join(source, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(source, "a.txt"), "a")
	writeTestFile(t, filepath.Join(source, "nested", "b.txt"), "b")
	// A link whose literal target stays inside the destination root, so the
	// copy accepts it and the removal must unlink it without following it.
	if err := os.Symlink("../outside.txt", filepath.Join(source, "link")); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}

	got, apiErr := moveEntry(testCtx, source, target)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got != filepath.Join(target, "folder") {
		t.Fatalf("destination = %q", got)
	}
	body, err := os.ReadFile(filepath.Join(got, "nested", "b.txt"))
	if err != nil || string(body) != "b" {
		t.Fatalf("moved body = %q, err = %v", body, err)
	}
	linkTarget, err := os.Readlink(filepath.Join(got, "link"))
	if err != nil || linkTarget != "../outside.txt" {
		t.Fatalf("moved link = %q, err = %v", linkTarget, err)
	}
	if kept, err := os.ReadFile(outside); err != nil || string(kept) != "keep me" {
		t.Fatal("removal followed a symlink and damaged its target")
	}
	if _, err := os.Lstat(source); !os.IsNotExist(err) {
		t.Fatal("source tree still exists after a cross-device move")
	}
}

func TestMoveAcrossDevicesCancelKeepsSource(t *testing.T) {
	dir := t.TempDir()
	forceExdev(t)

	source := filepath.Join(dir, "payload.txt")
	writeTestFile(t, source, "stay")
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, apiErr := moveEntry(ctx, source, target)
	if apiErr == nil || apiErr.Code != errCancelled {
		t.Fatalf("cancelled move returned %+v, want cancelled", apiErr)
	}
	if _, err := os.Stat(source); err != nil {
		t.Fatal("cancelled move removed the source")
	}
	entries, err := os.ReadDir(target)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatal("cancelled move left a partial copy behind")
	}
}

// TestMoveAcrossRealDevices uses a real second filesystem when the machine
// offers one, so the genuine EXDEV path is covered, not only the forced one.
func TestMoveAcrossRealDevices(t *testing.T) {
	const other = "/dev/shm"
	dir := t.TempDir()
	var homeDev, otherDev unix.Stat_t
	if err := unix.Stat(dir, &homeDev); err != nil {
		t.Skip(err)
	}
	if err := unix.Stat(other, &otherDev); err != nil {
		t.Skipf("%s not available: %v", other, err)
	}
	if homeDev.Dev == otherDev.Dev {
		t.Skip("temp dir and /dev/shm are the same device")
	}
	work, err := os.MkdirTemp(other, "ryofiles-move-")
	if err != nil {
		t.Skipf("%s not writable: %v", other, err)
	}
	t.Cleanup(func() { os.RemoveAll(work) })

	source := filepath.Join(dir, "payload.txt")
	writeTestFile(t, source, "move me")

	if _, apiErr := moveEntry(testCtx, source, work); apiErr != nil {
		t.Fatal(apiErr)
	}
	body, err := os.ReadFile(filepath.Join(work, "payload.txt"))
	if err != nil || string(body) != "move me" {
		t.Fatalf("moved body = %q, err = %v", body, err)
	}
	if _, err := os.Lstat(source); !os.IsNotExist(err) {
		t.Fatal("source still exists after a real cross-device move")
	}
}

func TestRemoveTreeAtRefusesLockedParent(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(filepath.Join(sub, "inner"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(sub, "inner", "f.txt"), "x")

	parentFd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(parentFd)

	lockFolder(t, sub)
	if err := removeTreeAt(parentFd, "sub"); err == nil {
		t.Fatal("removal inside a write-protected folder succeeded")
	}
}
