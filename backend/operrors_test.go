// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// lockFolder makes a directory read-only for the owner and restores it for
// cleanup, so t.TempDir can be removed. Root ignores these permissions, so
// the tests that need one skip when uid is 0.
func lockFolder(t *testing.T, dir string) {
	t.Helper()
	if os.Getuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
}

func TestCopyIntoUnwritableFolderSaysWriteDenied(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "file.txt")
	writeTestFile(t, source, "hello")
	target := filepath.Join(dir, "locked")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	lockFolder(t, target)

	_, apiErr := copyEntry(testCtx, source, target)
	if apiErr == nil {
		t.Fatal("copy into a write-protected folder succeeded")
	}
	if apiErr.Message != msgWriteDenied {
		t.Fatalf("message = %q, want %q", apiErr.Message, msgWriteDenied)
	}
}

func TestRenameInUnwritableFolderSaysWriteDenied(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "old.txt")
	writeTestFile(t, source, "hello")
	lockFolder(t, dir)

	_, apiErr := renameEntry(source, "new.txt")
	if apiErr == nil {
		t.Fatal("rename inside a write-protected folder succeeded")
	}
	if apiErr.Message != msgWriteDenied {
		t.Fatalf("message = %q, want %q", apiErr.Message, msgWriteDenied)
	}
}

func TestCopyMissingSourceSaysSourceGone(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}

	_, apiErr := copyEntry(testCtx, filepath.Join(dir, "ghost.txt"), target)
	if apiErr == nil {
		t.Fatal("copy of a missing source succeeded")
	}
	if apiErr.Message != msgSourceGone {
		t.Fatalf("message = %q, want %q", apiErr.Message, msgSourceGone)
	}
}

func TestMoveMissingSourceSaysSourceGone(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}

	_, apiErr := moveEntry(testCtx, filepath.Join(dir, "ghost.txt"), target)
	if apiErr == nil {
		t.Fatal("move of a missing source succeeded")
	}
	if apiErr.Message != msgSourceGone {
		t.Fatalf("message = %q, want %q", apiErr.Message, msgSourceGone)
	}
}

func TestClassifyOpError(t *testing.T) {
	wrap := func(errno unix.Errno) error {
		return &os.PathError{Op: "test", Path: "/x", Err: errno}
	}
	for _, test := range []struct {
		err  error
		want string
	}{
		{wrap(unix.EACCES), msgWriteDenied},
		{wrap(unix.EPERM), msgWriteDenied},
		{wrap(unix.ENOSPC), msgNoSpace},
		{wrap(unix.EDQUOT), msgNoSpace},
		{wrap(unix.ENOENT), msgSourceGone},
		{wrap(unix.EIO), msgOperation},
		{wrap(unix.EINVAL), msgBadName},
		{wrap(unix.EILSEQ), msgBadName},
		{apiError(errExists, msgExists), msgExists},
	} {
		if got := classifyOpError(test.err); got == nil || got.Message != test.want {
			t.Errorf("classifyOpError(%v) = %+v, want message %q", test.err, got, test.want)
		}
	}
	for errno, want := range map[unix.Errno]string{unix.EILSEQ: msgBadName, unix.EIO: msgCannotCheck, unix.EACCES: msgCannotCheck} {
		if got := cannotCheck(wrap(errno)); got.Message != want {
			t.Errorf("cannotCheck(%v) = %q", errno, got.Message)
		}
	}
	if classifyOpError(nil) != nil {
		t.Error("classifyOpError(nil) must be nil")
	}
}
