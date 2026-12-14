// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRenameAndMoveStillWork(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	src := filepath.Join(home, "src")
	dst := filepath.Join(home, "dst")
	if err := os.MkdirAll(src, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dst, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(src, "a.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	renamed, apiErr := renameEntry(file, "b.txt")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	wantRenamed := filepath.Join(src, "b.txt")
	if renamed != wantRenamed {
		t.Fatalf("renamed = %q, want %q", renamed, wantRenamed)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("old name still present: %v", err)
	}

	moved, apiErr := moveEntry(testCtx, renamed, dst)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	wantMoved := filepath.Join(dst, "b.txt")
	if moved != wantMoved {
		t.Fatalf("moved = %q, want %q", moved, wantMoved)
	}
	if _, err := os.Stat(renamed); !os.IsNotExist(err) {
		t.Fatalf("source still present after move: %v", err)
	}
	if _, err := os.Stat(wantMoved); err != nil {
		t.Fatalf("destination missing after move: %v", err)
	}
}

func TestRenameThroughSymlinkedParentUsesRealFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	real := filepath.Join(home, "realSrc")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "a.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(home, "aliasSrc")
	if err := os.Symlink(real, alias); err != nil {
		t.Fatal(err)
	}

	result, apiErr := renameEntry(filepath.Join(alias, "a.txt"), "b.txt")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	want := filepath.Join(real, "b.txt")
	if result != want {
		t.Fatalf("result = %q, want %q", result, want)
	}
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("renamed file missing in real folder: %v", err)
	}
}

func TestMoveRejectsExistingDestination(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	src := filepath.Join(home, "src")
	dst := filepath.Join(home, "dst")
	if err := os.MkdirAll(src, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dst, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(src, "a.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "a.txt"), []byte("y"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, apiErr := moveEntry(testCtx, file, dst)
	if apiErr == nil || apiErr.Code != errExists {
		t.Fatalf("expected exists, got %+v", apiErr)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("source was moved despite conflict: %v", err)
	}
}
