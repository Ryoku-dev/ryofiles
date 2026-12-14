// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"path/filepath"
	"testing"
)

func TestExpandPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	for _, test := range []struct{ in, want string }{
		{"", home},
		{"~", home},
		{"~/Pictures", filepath.Join(home, "Pictures")},
		{"~/a/../b", filepath.Join(home, "b")},
	} {
		got, err := expandPath(test.in)
		if err != nil {
			t.Fatalf("expand %q: %v", test.in, err)
		}
		if got != test.want {
			t.Errorf("expand %q = %q, want %q", test.in, got, test.want)
		}
	}
}

func TestExpandPathMakesRelativeAbsolute(t *testing.T) {
	got, err := expandPath("somewhere")
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(got) {
		t.Fatalf("not absolute: %q", got)
	}
}
