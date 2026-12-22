// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func startPathMust(t *testing.T) string {
	t.Helper()
	path, apiErr := startPath()
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	return path
}

func TestStartPathOpensHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	config := filepath.Join(home, ".config")
	t.Setenv("XDG_CONFIG_HOME", config)
	if err := os.MkdirAll(filepath.Join(home, "Documents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(config, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, "user-dirs.dirs"),
		[]byte("XDG_DOCUMENTS_DIR=\"$HOME/Documents\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if got := startPathMust(t); got != home {
		t.Fatalf("startPath() = %q, want home %q", got, home)
	}
}

func TestStartPathRejectsMissingHome(t *testing.T) {
	t.Setenv("HOME", "")
	if _, apiErr := startPath(); apiErr == nil || apiErr.Code != errNoHome {
		t.Fatalf("startPath() error = %v, want %s", apiErr, errNoHome)
	}
}
