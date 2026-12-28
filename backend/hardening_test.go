// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestProtocolRejectsOversizedRequest(t *testing.T) {
	line := `{"id":1,"cmd":"ping","path":"` + strings.Repeat("x", maxRequestBytes) + `"}`
	_, err := parseRequest(line)
	if err == nil || err.Code != "bad_request" {
		t.Fatalf("oversized request accepted: %+v", err)
	}
}

func TestStatBatchIsBounded(t *testing.T) {
	paths := make([]string, maxStatPaths+1)
	if _, err := statPaths(context.Background(), paths); err == nil || err.Code != "bad_request" {
		t.Fatalf("unbounded batch accepted: %+v", err)
	}
}

func TestNulPathsAreRejected(t *testing.T) {
	if _, err := expandPath("/tmp/a\x00b"); err == nil {
		t.Fatal("NUL path accepted")
	}
	result, err := statPaths(context.Background(), []string{"/tmp/a\x00b"})
	if err != nil || len(result.Stats) != 1 || result.Stats[0].Error == "" {
		t.Fatalf("NUL stat path accepted: %+v %+v", result, err)
	}
}

func TestDesktopFilesAreNotOpened(t *testing.T) {
	err := openEntry(testCtx, filepath.Join(t.TempDir(), "note.desktop"))
	if err == nil || err.Code != "unsafe_file" {
		t.Fatalf(".desktop file was opened: %+v", err)
	}
}

func TestCopyIntoItselfIsRejected(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "folder")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(source, "a.txt"), "a")

	for _, target := range []string{source, filepath.Join(source, "inner")} {
		if err := os.MkdirAll(target, 0o755); err != nil {
			t.Fatal(err)
		}
		if _, apiErr := copyEntry(testCtx, source, target); apiErr == nil || apiErr.Code != "bad_target" {
			t.Fatalf("copy into %q allowed: %+v", target, apiErr)
		}
	}
}

func TestSafeRelativeSymlinksAreCopiedAsLinks(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "peer.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink("peer.txt", link); err != nil {
		t.Fatal(err)
	}
	if _, apiErr := copyEntry(testCtx, link, target); apiErr != nil {
		t.Fatalf("symlink copy failed: %+v", apiErr)
	}
	copied := filepath.Join(target, "link")
	resolved, err := os.Readlink(copied)
	if err != nil || resolved != "peer.txt" {
		t.Fatalf("symlink was changed: %q %v", resolved, err)
	}
}

func TestSpecialFilesAreNotCopied(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(source, 0o644); err != nil {
		t.Skipf("cannot make a fifo here: %v", err)
	}
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, apiErr := copyEntry(testCtx, source, target); apiErr == nil {
		t.Fatal("a fifo was accepted for copying")
	}
}

func TestImageFormatsHaveSandboxFallback(t *testing.T) {
	for _, name := range []string{"a.png", "a.jpg", "a.gif", "a.webp", "a.bmp", "a.avif"} {
		if decoderFor(filepath.Join("/tmp", name)) != "ffmpeg" {
			t.Errorf("image %s has no sandbox fallback", name)
		}
	}
	for _, name := range []string{"a.svg", "a.html", "a.desktop"} {
		if decoderFor(filepath.Join("/tmp", name)) != "" {
			t.Errorf("unsafe type %s has a decoder", name)
		}
	}
}

func TestShortcutIntoHiddenFolderIsRefused(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, ".config")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "file.txt")
	writeTestFile(t, source, "hello")

	if _, apiErr := copyEntry(testCtx, source, link); apiErr == nil || apiErr.Code != "bad_target" {
		t.Fatalf("copy followed a symlinked destination: %+v", apiErr)
	}
	if _, apiErr := moveEntry(testCtx, source, link); apiErr == nil || apiErr.Code != "bad_target" {
		t.Fatalf("move followed a symlinked destination: %+v", apiErr)
	}
}

func TestDesktopSymlinkIsNotOpened(t *testing.T) {
	dir := t.TempDir()
	desktop := filepath.Join(dir, "run.desktop")
	writeTestFile(t, desktop, "[Desktop Entry]\nExec=id\n")
	link := filepath.Join(dir, "note.pdf")
	if err := os.Symlink(desktop, link); err != nil {
		t.Fatal(err)
	}
	if apiErr := openEntry(testCtx, link); apiErr == nil || apiErr.Code != "unsafe_file" {
		t.Fatalf("symlink to a desktop entry was opened: %+v", apiErr)
	}
}

func TestCacheDirectoryModeIsEnforced(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", root)
	normal := filepath.Join(root, "ryofiles", "thumbnails", "normal")
	if err := os.MkdirAll(normal, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, apiErr := thumbnailDirs(); apiErr != nil {
		t.Fatal(apiErr)
	}
	info, err := os.Stat(normal)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Fatalf("cache mode is %v, want 700", info.Mode().Perm())
	}
}

func TestLegacyCacheFilesAreRemoved(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", root)
	cacheRoot := filepath.Join(root, "ryofiles", "thumbnails")
	if err := os.MkdirAll(cacheRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(cacheRoot, "0123456789abcdef0123456789abcdef.png")
	writeTestFile(t, old, "old")
	keep := filepath.Join(cacheRoot, "notes.txt")
	writeTestFile(t, keep, "keep")

	normal, _, apiErr := thumbnailDirs()
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if !strings.HasSuffix(normal, filepath.Join("ryofiles", "thumbnails", "normal")) {
		t.Fatalf("unexpected cache path: %s", normal)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("legacy cache entry survived")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatal("unrelated file was removed")
	}
}
