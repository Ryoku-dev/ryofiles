// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDestinationForOpensResolvedFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	real := filepath.Join(home, "real")
	sub := filepath.Join(real, "sub")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(home, "alias")
	if err := os.Symlink(real, alias); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(home, "source.txt")
	if err := os.WriteFile(source, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	root, name, full, apiErr := destinationFor(source, filepath.Join(alias, "sub"))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	defer root.Close()

	wantFull := filepath.Join(sub, name)
	if full != wantFull {
		t.Fatalf("full = %q, want %q", full, wantFull)
	}
	rootInfo, err := root.Stat(".")
	if err != nil {
		t.Fatal(err)
	}
	realInfo, err := os.Stat(sub)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(rootInfo, realInfo) {
		t.Fatal("opened root is not the resolved destination folder")
	}
}

func TestDestinationForStillRefusesShortcutIntoHidden(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	real := filepath.Join(home, ".real")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(home, "alias")
	if err := os.Symlink(real, alias); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(home, "source.txt")
	if err := os.WriteFile(source, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, _, _, apiErr := destinationFor(source, alias)
	if apiErr == nil || apiErr.Code != errBadTarget {
		t.Fatalf("expected bad_target for a shortcut into a hidden folder, got %+v", apiErr)
	}
}
