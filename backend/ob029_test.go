// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestCopyFillsReadOnlyFolder(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "src")
	readonly := filepath.Join(source, "ro")
	if err := os.MkdirAll(readonly, 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(source, "a.txt"), "a")
	writeTestFile(t, filepath.Join(readonly, "b.txt"), "b")
	if err := os.Chmod(readonly, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(readonly, 0o700) })

	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}

	got, apiErr := copyEntry(testCtx, source, target)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(got, "ro"), 0o700) })

	body, err := os.ReadFile(filepath.Join(got, "ro", "b.txt"))
	if err != nil || string(body) != "b" {
		t.Fatalf("copied body = %q, err = %v", body, err)
	}
	if _, err := os.Stat(filepath.Join(got, "a.txt")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(got, "ro"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o500 {
		t.Fatalf("copied mode = %o, want 500", info.Mode().Perm())
	}
}

func TestFailedCopyRemovesPartialTree(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "src")
	nested := filepath.Join(source, "nested")
	if err := os.MkdirAll(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(nested, "ok.txt"), "ok")
	if err := unix.Mkfifo(filepath.Join(nested, "pipe"), 0o600); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}

	if _, apiErr := copyEntry(testCtx, source, target); apiErr == nil {
		t.Fatal("copy with a fifo succeeded")
	}
	if _, err := os.Lstat(filepath.Join(target, "src")); !os.IsNotExist(err) {
		t.Fatalf("partial tree left behind: %v", err)
	}
}
