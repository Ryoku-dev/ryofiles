// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestStatPaths(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(file, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	result, apiErr := statPaths(context.Background(), []string{file, filepath.Join(dir, "missing")})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(result.Stats) != 2 {
		t.Fatalf("stats = %d", len(result.Stats))
	}
	if result.Stats[0].Size != 5 || result.Stats[0].Error != "" || result.Stats[0].Mode != 0o644 {
		t.Fatalf("file stat = %+v", result.Stats[0])
	}
	if result.Stats[0].Modified <= 0 {
		t.Fatalf("missing mtime: %+v", result.Stats[0])
	}
	if result.Stats[1].Error == "" || result.Stats[1].Mode != -1 {
		t.Fatal("missing path did not report an error and mode -1")
	}
}

func TestStatPathsIncludesProperties(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(file, []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "b.txt"), []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}

	result, apiErr := statPaths(context.Background(), []string{file, dir})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(result.Stats) != 2 {
		t.Fatalf("stats = %d", len(result.Stats))
	}

	one := result.Stats[0]
	if one.Kind != "file" || one.Files != 0 || one.Folders != 0 {
		t.Fatalf("file stat = %+v", one)
	}
	if one.Owner == "" || one.Group == "" || one.Permissions == "" {
		t.Fatalf("missing identity fields: %+v", one)
	}

	folder := result.Stats[1]
	if folder.Kind != "dir" || folder.Files != 1 || folder.Folders != 1 {
		t.Fatalf("folder stat = %+v", folder)
	}
}

func TestStatPathsKeepsLinkIdentity(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(file, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	fileLink := filepath.Join(dir, "notes-link")
	if err := os.Symlink("notes.txt", fileLink); err != nil {
		t.Fatal(err)
	}
	dirLink := filepath.Join(dir, "sub-link")
	if err := os.Symlink(sub, dirLink); err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(dir, "broken-link")
	if err := os.Symlink("missing", broken); err != nil {
		t.Fatal(err)
	}

	result, apiErr := statPaths(context.Background(), []string{fileLink, dirLink, broken})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(result.Stats) != 3 {
		t.Fatalf("stats = %d", len(result.Stats))
	}

	toFile := result.Stats[0]
	if toFile.Kind != "link" || toFile.Error != "" {
		t.Fatalf("file link = %+v", toFile)
	}
	if toFile.Target != file || toFile.TargetKind != "file" {
		t.Fatalf("file link target = %+v", toFile)
	}
	if toFile.Files != 0 || toFile.Folders != 0 {
		t.Fatalf("link counted contents: %+v", toFile)
	}
	if toFile.Permissions == "" || toFile.Owner == "" {
		t.Fatalf("link identity missing: %+v", toFile)
	}

	toDir := result.Stats[1]
	if toDir.Kind != "link" || toDir.Target != sub || toDir.TargetKind != "dir" {
		t.Fatalf("dir link = %+v", toDir)
	}
	if toDir.Files != 0 || toDir.Folders != 0 {
		t.Fatalf("dir link counted contents: %+v", toDir)
	}

	dead := result.Stats[2]
	if dead.Kind != "link" || dead.Error != "" {
		t.Fatalf("broken link = %+v", dead)
	}
	if dead.Target != filepath.Join(dir, "missing") || dead.TargetKind != "" {
		t.Fatalf("broken link target = %+v", dead)
	}
}

func TestStatPathsRequiresAtLeastOnePath(t *testing.T) {
	if _, err := statPaths(context.Background(), nil); err == nil {
		t.Fatal("expected bad_request")
	}
}
