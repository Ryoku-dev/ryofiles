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

	"golang.org/x/sys/unix"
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

func TestSpecialFilesAreCopiedAsThemselves(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root is not the everyday case")
	}
	for _, kind := range []string{"fifo", "socket"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			source := filepath.Join(dir, kind)
			var err error
			if kind == "fifo" {
				err = syscall.Mkfifo(source, 0o644)
			} else {
				err = syscall.Mknod(source, syscall.S_IFSOCK|0o644, 0)
			}
			if err != nil {
				t.Skipf("cannot make a %s here: %v", kind, err)
			}
			target := filepath.Join(dir, "target")
			if err := os.Mkdir(target, 0o755); err != nil {
				t.Fatal(err)
			}
			if _, apiErr := copyEntry(testCtx, source, target); apiErr != nil {
				t.Fatalf("a %s was refused: %+v", kind, apiErr)
			}
			copied, err := os.Lstat(filepath.Join(target, kind))
			if err != nil {
				t.Fatal(err)
			}
			want := os.ModeNamedPipe
			if kind == "socket" {
				want = os.ModeSocket
			}
			if copied.Mode()&os.ModeType != want {
				t.Fatalf("copied %s is %v, want a %s", kind, copied.Mode(), kind)
			}
			if got := copied.Mode().Perm(); got != 0o644&^os.FileMode(processUmask) {
				t.Fatalf("copied %s perms = %o, want the source bits under the mask", kind, got)
			}
		})
	}
}

func TestCopyOnDriveRefusingSpecialSaysUnsupported(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root is not the everyday case")
	}
	restore := func() { symlinkAt, makeNodeAt = unix.Symlinkat, unix.Mknodat }

	t.Run("link", func(t *testing.T) {
		symlinkAt = func(string, int, string) error { return syscall.EPERM }
		defer restore()
		dir := t.TempDir()
		source := filepath.Join(dir, "src")
		if err := os.Mkdir(source, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("peer.txt", filepath.Join(source, "link")); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(dir, "target")
		if err := os.Mkdir(target, 0o755); err != nil {
			t.Fatal(err)
		}
		_, apiErr := copyEntry(testCtx, source, target)
		if apiErr == nil || apiErr.Message != msgLinkUnsupported {
			t.Fatalf("link on a refusing drive = %+v, want the unsupported message", apiErr)
		}
		if rest, err := os.ReadDir(target); err != nil || len(rest) != 0 {
			t.Fatalf("the half copy stayed: %v %v", rest, err)
		}
	})

	t.Run("pipe", func(t *testing.T) {
		makeNodeAt = func(int, string, uint32, int) error { return syscall.EPERM }
		defer restore()
		dir := t.TempDir()
		source := filepath.Join(dir, "pipe")
		if err := syscall.Mkfifo(source, 0o644); err != nil {
			t.Skipf("cannot make a fifo here: %v", err)
		}
		target := filepath.Join(dir, "target")
		if err := os.Mkdir(target, 0o755); err != nil {
			t.Fatal(err)
		}
		_, apiErr := copyEntry(testCtx, source, target)
		if apiErr == nil || apiErr.Message != msgLinkUnsupported {
			t.Fatalf("pipe on a refusing drive = %+v, want the unsupported message", apiErr)
		}
		if rest, err := os.ReadDir(target); err != nil || len(rest) != 0 {
			t.Fatalf("the half copy stayed: %v %v", rest, err)
		}
	})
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

func TestShortcutOnTheWayIntoHiddenFolderIsRefused(t *testing.T) {
	needUnpacker(t)
	dir := t.TempDir()
	real, plain := filepath.Join(dir, ".config", "below"), filepath.Join(dir, "disk", "below")
	for _, one := range []string{real, plain, filepath.Join(dir, "plain")} {
		if err := os.MkdirAll(one, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, to := range map[string]string{"conf": "../.config", "far": "../disk"} {
		if err := os.Symlink(to, filepath.Join(dir, "plain", name)); err != nil {
			t.Fatal(err)
		}
	}
	source := filepath.Join(dir, "file.txt")
	writeTestFile(t, source, "hello")
	moved := filepath.Join(dir, "moved.txt")
	writeTestFile(t, moved, "hello")
	packed, apiErr := compressEntries(testCtx, []string{source}, dir, "file.zip")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	ways := []struct {
		name string
		do   func(string) *APIError
	}{
		{"copy", func(to string) *APIError { _, err := copyEntry(testCtx, source, to); return err }},
		{"link", func(to string) *APIError { _, err := linkEntry(packed, to); return err }},
		{"unpack", func(to string) *APIError { _, err := extractArchive(testCtx, packed, to, "", ""); return err }},
		{"pack", func(to string) *APIError {
			_, err := compressEntries(testCtx, []string{source}, to, "new.zip")
			return err
		}},
		{"new file", func(to string) *APIError {
			_, err := createEntry(Request{Cmd: "createFile", Path: to, Name: "new.txt"})
			return err
		}},
		{"move", func(to string) *APIError { _, err := moveEntry(testCtx, moved, to); return err }},
	}
	for _, way := range ways {
		if err := way.do(filepath.Join(dir, "plain", "conf", "below")); err == nil || err.Code != errBadTarget {
			t.Errorf("%s went through the shortcut: %+v", way.name, err)
		}
	}
	if left, _ := os.ReadDir(real); len(left) != 0 {
		t.Errorf("the hidden folder got %v", left)
	}
	for _, way := range ways[1:] { // unpack brings the name a copy would take
		if err := way.do(filepath.Join(dir, "plain", "far", "below")); err != nil {
			t.Errorf("%s into a plain folder: %+v", way.name, err)
		}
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
