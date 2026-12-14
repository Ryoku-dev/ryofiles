// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSymlinkedAncestorCannotCopyIntoSource(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "a")
	sub := filepath.Join(source, "sub")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "file.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(source, link); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(link, "sub")

	_, apiErr := copyEntry(testCtx, source, target)
	if apiErr == nil || apiErr.Code != errBadTarget {
		t.Fatalf("copy expected bad_target, got %+v", apiErr)
	}
	nested := filepath.Join(sub, "a")
	if _, err := os.Stat(nested); !os.IsNotExist(err) {
		t.Fatalf("copy recursed into source: %v", err)
	}

	_, apiErr = moveEntry(testCtx, source, target)
	if apiErr == nil || apiErr.Code != errBadTarget {
		t.Fatalf("move expected bad_target, got %+v", apiErr)
	}
	if _, err := os.Stat(nested); !os.IsNotExist(err) {
		t.Fatalf("move recursed into source: %v", err)
	}
}
