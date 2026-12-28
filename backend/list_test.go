// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestListDir(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"b.md", "a.png", "Folder"} {
		path := filepath.Join(dir, name)
		if name == "Folder" {
			if err := os.Mkdir(path, 0o755); err != nil {
				t.Fatal(err)
			}
		} else if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	result, apiErr := listDir(dir, false)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if result.Path != dir {
		t.Errorf("path = %q", result.Path)
	}
	if len(result.Entries) != 3 {
		t.Fatalf("entries = %d", len(result.Entries))
	}
	// os.ReadDir returns names in sorted order.
	if result.Entries[0].Name != "Folder" || result.Entries[1].Name != "a.png" || result.Entries[2].Name != "b.md" {
		t.Fatalf("order = %+v", result.Entries)
	}
	if result.Entries[0].Kind != KindDir || result.Entries[1].Kind != KindImage || result.Entries[2].Kind != KindText {
		t.Fatalf("kinds = %+v", result.Entries)
	}
	if result.Entries[1].Path != filepath.Join(dir, "a.png") {
		t.Fatalf("entry path = %q", result.Entries[1].Path)
	}
}

func TestListDirReportsLinksWithTargetHint(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, to := range map[string]string{
		"shortcut":  target,
		"file-link": file,
		"broken":    filepath.Join(dir, "missing"),
	} {
		if err := os.Symlink(to, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}

	result, apiErr := listDir(dir, false)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(result.Entries) != 5 {
		t.Fatalf("entries = %+v", result.Entries)
	}
	// os.ReadDir returns names in sorted order.
	want := []struct {
		name     string
		kind     Kind
		linkKind Kind
	}{
		{"broken", KindLink, ""},
		{"file", KindFile, ""},
		{"file-link", KindLink, KindFile},
		{"shortcut", KindLink, KindDir},
		{"target", KindDir, ""},
	}
	for i, expect := range want {
		got := result.Entries[i]
		if got.Name != expect.name || got.Kind != expect.kind || got.LinkKind != expect.linkKind {
			t.Fatalf("entry %d = %+v, want %+v", i, got, expect)
		}
	}
}

func TestListDirMissingPath(t *testing.T) {
	if _, err := listDir(filepath.Join(t.TempDir(), "missing"), false); err == nil {
		t.Fatal("expected an error for a missing directory")
	}
}

func TestListDirBringsDatesWhenAsked(t *testing.T) {
	dir := t.TempDir()
	when := time.Unix(1700000000, 0)
	if err := os.WriteFile(filepath.Join(dir, "a"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(dir, "a"), when, when); err != nil {
		t.Fatal(err)
	}
	// a link has its own date, as in stat, and one that leads nowhere too
	if err := os.Symlink("nowhere", filepath.Join(dir, "b")); err != nil {
		t.Fatal(err)
	}
	plain, _ := listDir(dir, false)
	if plain.Dated || plain.Entries[0].Modified != 0 {
		t.Fatalf("dates without asking: %+v", plain)
	}
	dated, apiErr := listDir(dir, true)
	if apiErr != nil || !dated.Dated || dated.Entries[0].Modified != when.Unix() || dated.Entries[1].Modified <= when.Unix() {
		t.Fatalf("dated = %+v, %v", dated, apiErr)
	}
	stats, _ := statPaths(context.Background(), []string{dated.Entries[1].Path})
	if stats.Stats[0].Modified != dated.Entries[1].Modified {
		t.Fatal("a listing and a stat disagree on a link")
	}
}
