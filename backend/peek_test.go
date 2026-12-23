// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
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
	got, apiErr := peekFolder(dir)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got.Count != 6 || got.More || len(got.Pictures) != peekPictures || filepath.Base(got.Pictures[0]) != "a.jpg" || filepath.Base(got.Pictures[2]) != "c.jpg" {
		t.Fatalf("peek = %+v", got)
	}

	for i := range peekMaxEntries {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("n%d", i)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := peekFolder(dir); !got.More || got.Count > peekMaxEntries {
		t.Fatalf("a huge folder was read to its end: %+v", got.Count)
	}

	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{link, filepath.Join(dir, "a.jpg"), "/proc", filepath.Join(dir, "missing")} {
		if _, apiErr := peekFolder(path); apiErr == nil {
			t.Fatalf("peeked into %s", path)
		}
	}
}
