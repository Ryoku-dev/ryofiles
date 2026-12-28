// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCopyLaysLinksThatEscapeVerbatim(t *testing.T) {
	// as cp -a does, a venv or a Wine folder is full of them
	cases := []struct {
		name   string
		target string
	}{
		{"absolute", "/etc/passwd"},
		{"escaping relative", "../../outside"},
		{"cleaned escape", "sub/../../../outside"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			source := filepath.Join(home, "source")
			if err := os.MkdirAll(filepath.Join(source, "sub"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(tc.target, filepath.Join(source, "sub", "link")); err != nil {
				t.Fatal(err)
			}
			destination := filepath.Join(home, "destination")
			if err := os.Mkdir(destination, 0o700); err != nil {
				t.Fatal(err)
			}

			if _, apiErr := copyEntry(testCtx, source, destination); apiErr != nil {
				t.Fatalf("a link that climbs out was refused: %+v", apiErr)
			}
			copied, err := os.Readlink(filepath.Join(destination, "source", "sub", "link"))
			if err != nil || copied != tc.target {
				t.Fatalf("copied link = %q, want %q (%v)", copied, tc.target, err)
			}
		})
	}
}

func TestCopyASingleLinkEscapingIsLaidAsLink(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	link := filepath.Join(home, "shortcut")
	if err := os.Symlink("/etc/passwd", link); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(home, "destination")
	if err := os.Mkdir(destination, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, apiErr := copyEntry(testCtx, link, destination); apiErr != nil {
		t.Fatalf("a single escaping link was refused: %+v", apiErr)
	}
	copied, err := os.Readlink(filepath.Join(destination, "shortcut"))
	if err != nil || copied != "/etc/passwd" {
		t.Fatalf("copied link = %q, want /etc/passwd (%v)", copied, err)
	}
}
