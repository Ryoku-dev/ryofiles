// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestCopyWalksPinnedDirectories(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	source := filepath.Join(home, "source")
	nested := filepath.Join(source, "nested")
	if err := os.MkdirAll(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "file.txt"), []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(source, "peer.txt"), []byte("peer"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("peer.txt", filepath.Join(source, "link")); err != nil {
		t.Fatal(err)
	}

	destination := filepath.Join(home, "destination")
	if err := os.Mkdir(destination, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, apiErr := copyEntry(testCtx, source, destination); apiErr != nil {
		t.Fatal(apiErr)
	}

	copied := filepath.Join(destination, "source", "nested", "file.txt")
	data, err := os.ReadFile(copied)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "ok" {
		t.Fatalf("copied content = %q", data)
	}

	link := filepath.Join(destination, "source", "link")
	info, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("symlink was copied as a real directory or file")
	}
	target, err := os.Readlink(link)
	if err != nil {
		t.Fatal(err)
	}
	if target != "peer.txt" {
		t.Fatalf("link target = %q, want peer.txt", target)
	}
}

func TestCopyUsesPinnedDirectoryFd(t *testing.T) {
	home := t.TempDir()
	source := filepath.Join(home, "source")
	if err := os.Mkdir(source, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "file.txt"), []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(home, "destination")
	if err := os.Mkdir(destination, 0o700); err != nil {
		t.Fatal(err)
	}

	fd, err := openDirNoSymlinks(source)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)

	moved := filepath.Join(home, "moved")
	if err := os.Rename(source, moved); err != nil {
		t.Fatal(err)
	}

	root, err := os.OpenRoot(destination)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if _, err := copyPathAt(testCtx, fd, "file.txt", root, "file.txt", &copyLog{copied: map[string]copiedStamp{}}); err != nil {
		t.Fatalf("copy through pinned fd failed: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(destination, "file.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "ok" {
		t.Fatalf("copied content = %q", data)
	}
}
