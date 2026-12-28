// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

func forWorkers(t *testing.T, fn func(*testing.T)) {
	t.Helper()
	for _, w := range []int{1, manyRemovers} {
		t.Run(fmt.Sprintf("workers%d", w), func(t *testing.T) {
			testRemoveWorkers.Store(int32(w))
			t.Cleanup(func() { testRemoveWorkers.Store(0) })
			fn(t)
		})
	}
}

func TestMoveAcrossDevicesCopiesThenRemoves(t *testing.T) {
	forWorkers(t, testMoveAcrossDevicesCopiesThenRemoves)
}

func testMoveAcrossDevicesCopiesThenRemoves(t *testing.T) {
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
	forWorkers(t, testMoveAcrossDevicesCancelKeepsSource)
}

func testMoveAcrossDevicesCancelKeepsSource(t *testing.T) {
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
func TestMoveAcrossRealDevices(t *testing.T) { forWorkers(t, testMoveAcrossRealDevices) }

func testMoveAcrossRealDevices(t *testing.T) {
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
	forWorkers(t, testRemoveTreeAtRefusesLockedParent)
}

func testRemoveTreeAtRefusesLockedParent(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	dir := t.TempDir()
	sub, target := filepath.Join(dir, "sub"), filepath.Join(dir, "copy")
	for _, at := range []string{sub, filepath.Join(target, "sub")} {
		if err := os.MkdirAll(filepath.Join(at, "inner"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(at, "inner", "f.txt"), "x")
	}
	root, err := os.OpenRoot(target)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()

	parentFd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(parentFd)

	lockFolder(t, sub)
	copied := map[string]copiedStamp{}
	for _, rel := range []string{"sub", "sub/inner", "sub/inner/f.txt"} {
		var stat unix.Stat_t
		if err := unix.Lstat(filepath.Join(dir, rel), &stat); err != nil {
			t.Fatal(err)
		}
		copied[rel] = stampOf(&stat)
		if copied[rel].mode == unix.S_IFREG {
			cs := copied[rel]
			cs.length = stat.Size
			copied[rel] = cs
		}
	}
	if err := removeCopiedAt(parentFd, "sub", "sub", copied, root); err == nil {
		t.Fatal("removal inside a write-protected folder succeeded")
	}
}

func TestMoveReplyMetadataAndNoCrossDevice(t *testing.T) {
	dir := t.TempDir()
	realSourceDir := filepath.Join(dir, "real")
	target := filepath.Join(dir, "target")
	if err := os.MkdirAll(realSourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(dir, "linkdir")
	if err := os.Symlink(realSourceDir, linkDir); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(linkDir, "note.txt")
	writeTestFile(t, filepath.Join(realSourceDir, "note.txt"), "hello")

	line, err := json.Marshal(Request{ID: 1, Cmd: "move", Path: source, Target: target})
	if err != nil {
		t.Fatal(err)
	}
	out, err := HandleLine(string(line))
	if err != nil {
		t.Fatal(err)
	}
	var resp Response
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || resp.CrossDevice {
		t.Fatalf("same-device move response = %+v", resp)
	}
	if resp.Source != filepath.Join(realSourceDir, "note.txt") {
		t.Fatalf("resolved source = %q", resp.Source)
	}
	var dest string
	if err := json.Unmarshal(resp.Result, &dest); err != nil || dest != filepath.Join(target, "note.txt") {
		t.Fatalf("result = %s, err = %v", resp.Result, err)
	}

	forceExdev(t)
	blocked, err := json.Marshal(Request{ID: 2, Cmd: "move", Path: dest, Target: realSourceDir, NoCrossDevice: true})
	if err != nil {
		t.Fatal(err)
	}
	blockedOut, err := HandleLine(string(blocked))
	if err != nil {
		t.Fatal(err)
	}
	var blockedResp Response
	if err := json.Unmarshal(blockedOut, &blockedResp); err != nil {
		t.Fatal(err)
	}
	if blockedResp.OK || blockedResp.Code != errBadTarget || blockedResp.Error != msgCrossDeviceMove {
		t.Fatalf("noCrossDevice response = %+v", blockedResp)
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatal("refused cross-device move removed source")
	}

	allowed, err := json.Marshal(Request{ID: 3, Cmd: "move", Path: dest, Target: realSourceDir})
	if err != nil {
		t.Fatal(err)
	}
	allowedOut, err := HandleLine(string(allowed))
	if err != nil {
		t.Fatal(err)
	}
	var allowedResp Response
	if err := json.Unmarshal(allowedOut, &allowedResp); err != nil {
		t.Fatal(err)
	}
	if !allowedResp.OK || !allowedResp.CrossDevice {
		t.Fatalf("cross-device move response = %+v", allowedResp)
	}
}

// the name is another file just while it is opened, so the copy holds that one and
// the first has to stay
func TestMoveKeepsAnOriginalSwappedWhileItIsOpened(t *testing.T) {
	for _, what := range []string{"k/x", "k"} {
		forceExdev(t)
		dir := t.TempDir()
		src, target := filepath.Join(dir, "src"), filepath.Join(dir, "target")
		name, other := filepath.Join(src, "k", "x"), filepath.Join(src, "other")
		if err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o755), os.Mkdir(target, 0o755),
			os.WriteFile(name, []byte("mine"), 0o644), os.WriteFile(other, []byte("else"), 0o644)); err != nil {
			t.Fatal(err)
		}
		swap := func() {
			if err := unix.Renameat2(unix.AT_FDCWD, name, unix.AT_FDCWD, other, unix.RENAME_EXCHANGE); err != nil {
				t.Error(err)
			}
		}
		trap := func(int, int, string) { swap() }
		testCopyTrap.Store(&trap)
		testCopyHold.Store(&swap)
		testCopyCount.Store(true)
		_, apiErr := moveEntry(context.Background(), filepath.Join(src, what), target)
		testCopyCount.Store(false)
		testCopyHold.Store(nil)
		testCopyTrap.Store(nil)
		if apiErr == nil {
			t.Errorf("%s: a move that copied another file said it was done", what)
		}
		if got, err := os.ReadFile(name); err != nil || string(got) != "mine" {
			t.Errorf("%s: the original is gone: %q %v", what, got, err)
		}
	}
}
