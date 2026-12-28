// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"testing"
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
	writeTestFile(t, filepath.Join(nested, "locked"), "x")
	must(t, os.Chmod(filepath.Join(nested, "locked"), 0))

	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}

	if _, apiErr := copyEntry(testCtx, source, target); apiErr == nil || apiErr.Message != msgCouldNotRead {
		t.Fatalf("copy with a locked file: %v", apiErr)
	}
	must(t, os.Chmod(filepath.Join(nested, "locked"), 0o600))
	must(t, os.Chmod(nested, 0))
	t.Cleanup(func() { os.Chmod(nested, 0o700) })
	if _, apiErr := copyEntry(testCtx, source, target); apiErr == nil || apiErr.Message != msgCouldNotOpenFolder {
		t.Fatalf("copy with a locked folder: %v", apiErr)
	}
	must(t, os.Chmod(nested, 0o700))
	must(t, os.Chmod(target, 0o500))
	t.Cleanup(func() { os.Chmod(target, 0o700) })
	if _, apiErr := copyEntry(testCtx, source, target); apiErr == nil || apiErr.Message != msgWriteDenied {
		t.Fatalf("copy into a locked folder: %v", apiErr)
	}
	if _, err := os.Lstat(filepath.Join(target, "src")); !os.IsNotExist(err) {
		t.Fatalf("partial tree left behind: %v", err)
	}
}
