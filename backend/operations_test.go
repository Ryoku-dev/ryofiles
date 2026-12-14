// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTestFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRenameEntry(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "old.txt")
	writeTestFile(t, source, "hello")

	got, apiErr := renameEntry(source, "new.txt")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got != filepath.Join(dir, "new.txt") {
		t.Fatalf("destination = %q", got)
	}
	if _, err := os.Stat(got); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(source); !os.IsNotExist(err) {
		t.Fatal("source still exists")
	}
}

func TestRenameRefusesBadNamesAndOverwrite(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "old.txt")
	writeTestFile(t, source, "hello")
	writeTestFile(t, filepath.Join(dir, "taken.txt"), "taken")

	for _, name := range []string{"", "..", "../escape", "a/b"} {
		if _, err := renameEntry(source, name); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
	if _, err := renameEntry(source, "taken.txt"); err == nil || err.Code != "exists" {
		t.Fatalf("overwrite error = %+v", err)
	}
}

func TestCopyEntryRecursive(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "folder")
	if err := os.MkdirAll(filepath.Join(source, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(source, "a.txt"), "a")
	writeTestFile(t, filepath.Join(source, "nested", "b.txt"), "b")
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}

	got, apiErr := copyEntry(testCtx, source, target)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got != filepath.Join(target, "folder") {
		t.Fatalf("destination = %q", got)
	}
	body, err := os.ReadFile(filepath.Join(got, "nested", "b.txt"))
	if err != nil || string(body) != "b" {
		t.Fatalf("copied body = %q, err = %v", body, err)
	}
}

func TestMoveEntry(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "file.txt")
	writeTestFile(t, source, "hello")
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}

	got, apiErr := moveEntry(testCtx, source, target)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got != filepath.Join(target, "file.txt") {
		t.Fatalf("destination = %q", got)
	}
	if _, err := os.Stat(source); !os.IsNotExist(err) {
		t.Fatal("source still exists")
	}
}

func TestDestinationRequiresFolder(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "file.txt")
	writeTestFile(t, source, "hello")
	if _, err := copyEntry(testCtx, source, filepath.Join(dir, "missing")); err == nil {
		t.Fatal("missing target accepted")
	}
}
