// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestUnsafeToOpenReturnsResolvedPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	real := filepath.Join(home, "notes.txt")
	if err := os.WriteFile(real, []byte("plain text"), 0o600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(home, "alias.txt")
	if err := os.Symlink(real, alias); err != nil {
		t.Fatal(err)
	}

	resolved, apiErr := unsafeToOpen(context.Background(), alias)
	if apiErr != nil {
		t.Fatalf("harmless symlink was refused: %+v", apiErr)
	}
	if resolved != real {
		t.Fatalf("resolved = %q, want %q", resolved, real)
	}
}

func TestUnsafeToOpenCatchesSymlinkToDesktop(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	desktop := filepath.Join(home, "payload.desktop")
	payload := "[Desktop Entry]\nExec=something\n"
	if err := os.WriteFile(desktop, []byte(payload), 0o600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(home, "harmless.txt")
	if err := os.Symlink(desktop, alias); err != nil {
		t.Fatal(err)
	}

	_, apiErr := unsafeToOpen(context.Background(), alias)
	if apiErr == nil || apiErr.Code != errUnsafeFile {
		t.Fatalf("symlink to desktop entry was accepted: %+v", apiErr)
	}
	if apiErr := openEntry(testCtx, alias); apiErr == nil || apiErr.Code != errUnsafeFile {
		t.Fatalf("open expected unsafe_file, got %+v", apiErr)
	}
}

func TestUnsafeToOpenCatchesRenamedDesktopPayload(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	renamed := filepath.Join(home, "payload.txt")
	payload := "[Desktop Entry]\nExec=something\n"
	if err := os.WriteFile(renamed, []byte(payload), 0o600); err != nil {
		t.Fatal(err)
	}

	_, apiErr := unsafeToOpen(context.Background(), renamed)
	if apiErr == nil || apiErr.Code != errUnsafeFile {
		t.Fatalf("renamed desktop payload was accepted: %+v", apiErr)
	}
}

func TestUnsafeToOpenAcceptsPlainText(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	plain := filepath.Join(home, "notes.txt")
	if err := os.WriteFile(plain, []byte("just notes"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, apiErr := unsafeToOpen(context.Background(), plain)
	if apiErr != nil {
		t.Fatalf("plain text was refused: %+v", apiErr)
	}
}
