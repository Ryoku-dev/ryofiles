// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDestinationForPreservesLookupErrors(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	sourceDir := filepath.Join(home, "src")
	if err := os.Mkdir(sourceDir, 0o700); err != nil {
		t.Fatal(err)
	}
	// A name longer than NAME_MAX makes Lstat fail with ENAMETOOLONG, not
	// not-exist. destinationFor must not treat that as a free name.
	source := filepath.Join(sourceDir, strings.Repeat("x", 300))
	destination := filepath.Join(home, "dest")
	if err := os.Mkdir(destination, 0o700); err != nil {
		t.Fatal(err)
	}

	_, _, _, apiErr := destinationFor(source, destination)
	if apiErr == nil || apiErr.Code != errBadTarget {
		t.Fatalf("expected bad_target for a failed lookup, got %+v", apiErr)
	}
}

func TestDestinationForStillAcceptsMissingName(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	source := filepath.Join(home, "new.txt")
	if err := os.WriteFile(source, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(home, "dest")
	if err := os.Mkdir(destination, 0o700); err != nil {
		t.Fatal(err)
	}

	root, name, full, apiErr := destinationFor(source, destination)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	defer root.Close()
	if name != "new.txt" || full != filepath.Join(destination, "new.txt") {
		t.Fatalf("name=%q full=%q", name, full)
	}
}
