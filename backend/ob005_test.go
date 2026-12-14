// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCopyRefusesLinksThatEscapeDestination(t *testing.T) {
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
			if err := os.Mkdir(source, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(tc.target, filepath.Join(source, "link")); err != nil {
				t.Fatal(err)
			}
			destination := filepath.Join(home, "destination")
			if err := os.Mkdir(destination, 0o700); err != nil {
				t.Fatal(err)
			}

			_, apiErr := copyEntry(testCtx, source, destination)
			if apiErr == nil || apiErr.Code != errBadTarget {
				t.Fatalf("expected bad_target, got %+v", apiErr)
			}
			if _, err := os.Lstat(filepath.Join(destination, "source", "link")); !os.IsNotExist(err) {
				t.Fatalf("unsafe link was copied: %v", err)
			}
		})
	}
}
