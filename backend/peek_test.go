// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestPeekFolderShowsWhatIsInside(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "album")
	if err := os.MkdirAll(filepath.Join(dir, "inner.jpg"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"d.jpg", "b.png", "a.jpg", "c.jpg", "notes.txt", ".hidden.jpg"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, apiErr := peekFolder(context.Background(), dir)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got.Count != 6 || got.More || len(got.Cards) != peekCards || filepath.Base(got.Cards[0].Path) != "a.jpg" || filepath.Base(got.Cards[2].Path) != "c.jpg" {
		t.Fatalf("peek = %+v", got)
	}

	for i := range peekMaxEntries + 40 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("n%d", i)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := peekFolder(context.Background(), dir); got.More || got.Count != peekMaxEntries+46 || len(got.Cards) != peekCards {
		t.Fatalf("a large folder counts %d, more %v", got.Count, got.More)
	}
	for i := range peekMaxCount {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("m%d", i)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := peekFolder(context.Background(), dir); !got.More || got.Count > peekMaxCount+1 {
		t.Fatalf("a huge folder was read to its end: %d", got.Count)
	}

	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{link, filepath.Join(dir, "a.jpg"), "/proc", filepath.Join(dir, "missing")} {
		if _, apiErr := peekFolder(context.Background(), path); apiErr == nil {
			t.Fatalf("peeked into %s", path)
		}
	}
}

// A folder without pictures is not an empty one: something always looks out.
func TestPeekFolderAlwaysHasSomethingToShow(t *testing.T) {
	dir := t.TempDir()
	if got, apiErr := peekFolder(context.Background(), dir); apiErr != nil || len(got.Cards) != 0 {
		t.Fatalf("an empty folder showed %+v", got.Cards)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, _ := peekFolder(context.Background(), dir); len(got.Cards) != 1 || got.Cards[0].Kind != KindDir {
		t.Fatalf("only folders inside: %+v", got.Cards)
	}
	for _, name := range []string{"a.bin", "notes.md", "film.mp4", "song.mp3"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := peekFolder(context.Background(), dir)
	kinds := fmt.Sprint(got.Cards[0].Kind, got.Cards[1].Kind, got.Cards[2].Kind)
	if kinds != fmt.Sprint(KindVideo, KindText, KindAudio) {
		t.Fatalf("cards = %s", kinds)
	}
}
