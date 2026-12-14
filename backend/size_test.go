// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestFolderSizesRecursive(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	deep := filepath.Join(sub, "deep")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{
		filepath.Join(dir, "a.txt"):  "aaaaa",
		filepath.Join(sub, "b.txt"):  "bbbbbbb",
		filepath.Join(deep, "c.txt"): "ccccccccc",
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	result, apiErr := folderSizes(context.Background(), []string{dir, filepath.Join(dir, "a.txt")})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(result.Sizes) != 2 {
		t.Fatalf("sizes = %d", len(result.Sizes))
	}
	folder := result.Sizes[0]
	if folder.Size != 21 || folder.Files != 3 || folder.Folders != 2 {
		t.Fatalf("folder = %+v", folder)
	}
	if result.Sizes[1].Size != 5 {
		t.Fatalf("file = %+v", result.Sizes[1])
	}
}

func TestFolderSizesCancelled(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, apiErr := folderSizes(ctx, []string{dir})
	if apiErr == nil || apiErr.Code != errCancelled {
		t.Fatalf("expected cancelled, got %+v", apiErr)
	}
}
