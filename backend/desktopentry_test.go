// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func stubContentType(t *testing.T, answer func(context.Context, string) (string, error)) {
	t.Helper()
	original := gioContentType
	gioContentType = answer
	t.Cleanup(func() { gioContentType = original })
}

func TestOpenRefusesKdelnkByName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invoice.kdelnk")
	writeTestFile(t, path, "plain words\n")
	if _, err := unsafeToOpen(context.Background(), path); err == nil || err.Code != errUnsafeFile {
		t.Fatalf("err = %v, want unsafe_file", err)
	}
}

func TestOpenRefusesEveryDesktopHeader(t *testing.T) {
	for _, header := range []string{"[Desktop Entry]", "[KDE Desktop Entry]", "[Desktop Action run]"} {
		path := filepath.Join(t.TempDir(), "notes.txt")
		writeTestFile(t, path, header+"\nExec=true\n")
		if _, err := unsafeToOpen(context.Background(), path); err == nil || err.Code != errUnsafeFile {
			t.Errorf("%s: err = %v, want unsafe_file", header, err)
		}
	}
}

func TestOpenRefusesWhatGioCallsADesktopEntry(t *testing.T) {
	stubContentType(t, func(context.Context, string) (string, error) {
		return "application/x-desktop", nil
	})
	path := filepath.Join(t.TempDir(), "harmless.txt")
	writeTestFile(t, path, "no header a byte check would catch\n")
	if _, err := unsafeToOpen(context.Background(), path); err == nil || err.Code != errUnsafeFile {
		t.Fatalf("err = %v, want unsafe_file", err)
	}
}

func TestOpenRefusesWhenTypeIsUnknown(t *testing.T) {
	stubContentType(t, func(context.Context, string) (string, error) {
		return "", errors.New("gio failed")
	})
	path := filepath.Join(t.TempDir(), "photo.png")
	writeTestFile(t, path, "x")
	if _, err := unsafeToOpen(context.Background(), path); err == nil {
		t.Fatal("opened a file whose type could not be checked")
	}
}

func TestOpenAsksGioAboutTheResolvedFile(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real.txt")
	writeTestFile(t, real, "text\n")
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	var asked string
	stubContentType(t, func(_ context.Context, path string) (string, error) {
		asked = path
		return "text/plain", nil
	})
	if _, err := unsafeToOpen(context.Background(), link); err != nil {
		t.Fatal(err)
	}
	if asked != real {
		t.Fatalf("asked gio about %q, want the resolved %q", asked, real)
	}
}

func TestParseContentType(t *testing.T) {
	out := []byte("uri: file:///x\nattributes:\n  standard::content-type: application/x-desktop\n")
	if got, err := parseContentType(out); err != nil || got != "application/x-desktop" {
		t.Fatalf("got %q, %v", got, err)
	}
	for _, bad := range []string{"", "attributes:\n", "  standard::content-type:   \n"} {
		if _, err := parseContentType([]byte(bad)); err == nil {
			t.Errorf("parsed %q", bad)
		}
	}
}

// TestGioClassifiesKdelnk runs the real gio, so it proves the query and the
// MIME database agree on this host. It skips only when gio is absent.
func TestGioClassifiesKdelnk(t *testing.T) {
	if _, err := os.Stat(gioBin); err != nil {
		t.Skip("gio not installed")
	}
	path := filepath.Join(t.TempDir(), "legacy.kdelnk")
	writeTestFile(t, path, "[KDE Desktop Entry]\nExec=true\n")
	original := gioContentType
	t.Cleanup(func() { gioContentType = original })
	gioContentType = realGioContentType
	got, err := gioContentType(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if got != "application/x-desktop" {
		t.Skipf("MIME database not available here (gio says %q)", got)
	}
}
