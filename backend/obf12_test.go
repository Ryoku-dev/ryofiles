// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestDeleteTrashItemRefusesSymlinkedRoot(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	trash := filepath.Join(home, ".local", "share", "Trash")
	if err := os.MkdirAll(trash, 0o700); err != nil {
		t.Fatal(err)
	}
	victimDir := filepath.Join(home, "elsewhere")
	if err := os.Mkdir(victimDir, 0o700); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(victimDir, "keep.txt")
	if err := os.WriteFile(victim, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	files := filepath.Join(trash, "files")
	if err := os.Symlink(victimDir, files); err != nil {
		t.Fatal(err)
	}

	apiErr := deleteTrashItem(context.Background(), filepath.Join(files, "keep.txt"))
	if apiErr == nil || apiErr.Code != errBadTarget {
		t.Fatalf("error = %+v, want %s", apiErr, errBadTarget)
	}
	if _, err := os.Stat(victim); err != nil {
		t.Fatalf("victim file was deleted through the symlinked root: %v", err)
	}
}

func TestDeleteTrashItemRefusesNonDirectoryRoot(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	trash := filepath.Join(home, ".local", "share", "Trash")
	if err := os.MkdirAll(trash, 0o700); err != nil {
		t.Fatal(err)
	}
	files := filepath.Join(trash, "files")
	if err := os.WriteFile(files, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	apiErr := deleteTrashItem(context.Background(), filepath.Join(files, "keep.txt"))
	if apiErr == nil || apiErr.Code != errBadTarget {
		t.Fatalf("error = %+v, want %s", apiErr, errBadTarget)
	}
}
