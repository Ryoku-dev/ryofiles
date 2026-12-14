// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGioBinIsPinned(t *testing.T) {
	if !filepath.IsAbs(gioBin) {
		t.Fatalf("gioBin = %q, want an absolute path", gioBin)
	}
	if filepath.Base(gioBin) != "gio" {
		t.Fatalf("gioBin = %q, want a gio binary", gioBin)
	}
}

func TestRunGioIgnoresPlantedPath(t *testing.T) {
	original := gioBin
	t.Cleanup(func() { gioBin = original })

	pinnedDir := t.TempDir()
	plantedDir := t.TempDir()
	pinnedMarker := filepath.Join(t.TempDir(), "pinned")
	plantedMarker := filepath.Join(t.TempDir(), "planted")

	pinned := filepath.Join(pinnedDir, "gio")
	if err := os.WriteFile(pinned, []byte("#!/bin/sh\necho pinned > \"$MARKER\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	planted := filepath.Join(plantedDir, "gio")
	if err := os.WriteFile(planted, []byte("#!/bin/sh\necho planted > \"$MARKER\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	gioBin = pinned
	t.Setenv("PATH", plantedDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("MARKER", pinnedMarker)

	if err := runGio(context.Background(), "trash", "--empty"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(pinnedMarker); err != nil {
		t.Fatalf("pinned gio was not used: %v", err)
	}
	if _, err := os.Stat(plantedMarker); err == nil {
		t.Fatal("planted PATH gio was used")
	}
}

func TestLauncherPinsSystemBinaries(t *testing.T) {
	desktop, err := os.ReadFile(filepath.Join("..", "ryofiles.desktop"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(desktop), "/usr/bin/qs") {
		t.Fatal("desktop file does not pin qs")
	}
	if strings.Contains(string(desktop), " ryoku-ryofiles-lock qs ") {
		t.Fatal("desktop file still uses a bare qs")
	}

	lockHelper, err := os.ReadFile(filepath.Join("..", "ryoku-ryofiles-lock"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(lockHelper), "/usr/bin/flock") {
		t.Fatal("lock helper does not pin flock")
	}

	run, err := os.ReadFile(filepath.Join("..", "run.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(run), "/usr/bin/qs") {
		t.Fatal("run.sh does not pin qs")
	}
}
