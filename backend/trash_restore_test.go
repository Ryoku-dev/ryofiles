// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func writeTrashInfo(t *testing.T, filesRoot, name, content string) string {
	t.Helper()
	infoDir := trashInfoDir(filesRoot)
	if err := os.MkdirAll(infoDir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(infoDir, name+".trashinfo")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func makeTrashedItem(t *testing.T, filesRoot, name, original string) string {
	t.Helper()
	item := filepath.Join(filesRoot, name)
	if err := os.MkdirAll(filepath.Dir(item), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(item, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeTrashInfo(t, filesRoot, name, "[Trash Info]\nPath="+escapeTrashPath(original)+"\nDeletionDate=2026-12-15T10:00:00\n")
	return item
}

func escapeTrashPath(path string) string {
	var b strings.Builder
	for i := 0; i < len(path); i++ {
		c := path[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '/' || c == '-' || c == '_' ||
			c == '.' || c == '~' {
			b.WriteByte(c)
			continue
		}
		b.WriteString("%")
		const hex = "0123456789ABCDEF"
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&0x0f])
	}
	return b.String()
}

func TestParseTrashInfoReadsEscapedPath(t *testing.T) {
	info, ok := parseTrashInfo([]byte("[Trash Info]\r\nPath = /home/clem/a%20b%23c.txt\r\nDeletionDate = 2026-12-15T10:00:00\r\n"), "/home/clem/.local/share")
	if !ok || info.OriginalPath != "/home/clem/a b#c.txt" {
		t.Fatalf("info = %+v ok = %v", info, ok)
	}
}

func TestParseTrashInfoResolvesRelativePath(t *testing.T) {
	info, ok := parseTrashInfo([]byte("[Trash Info]\nPath=Documents/notes.txt\n"), "/home/clem")
	if !ok || info.OriginalPath != "/home/clem/Documents/notes.txt" {
		t.Fatalf("info = %+v ok = %v", info, ok)
	}
}

func TestParseTrashInfoUsesFirstPathAndIgnoresUnknown(t *testing.T) {
	info, ok := parseTrashInfo([]byte("[Trash Info]\nComment=x\nPath=/first\nPath=/second\n"), "/home/clem")
	if !ok || info.OriginalPath != "/first" {
		t.Fatalf("info = %+v ok = %v", info, ok)
	}
}

func TestParseTrashInfoRejectsBadRecords(t *testing.T) {
	bad := []string{
		"",
		"[Trash Info]\n",
		"[Other]\nPath=/home/clem/a\n",
		"[Trash Info]\nPath=\n",
		"[Trash Info]\nPath=/home/clem/a%2\n",
		"[Trash Info]\nPath=/home/clem/a%ZZ\n",
		"[Trash Info]\nPath=/home/clem/a%00b\n",
		"[Trash Info]\nPath=/home/clem/../etc/passwd\n",
		"[Trash Info]\nPath=../outside\n",
		"[Trash Info]\nPath=/\n",
		"[Trash Info]\nPath=/home/clem/a\x00b\n",
	}
	for _, content := range bad {
		if _, ok := parseTrashInfo([]byte(content), "/home/clem"); ok {
			t.Fatalf("accepted bad trashinfo %q", content)
		}
	}
}

func TestStatReportsWhereTrashCameFrom(t *testing.T) {
	home, homeRoot := trashTestHome(t)
	mount := t.TempDir()
	mountFiles := makeMountTrash(t, mount)
	writeMountinfo(t, home, mount)

	original := filepath.Join(home, "Documents", "note.txt")
	writeTestFile(t, filepath.Join(homeRoot, "note.txt"), "n")
	writeTrashInfo(t, homeRoot, "note.txt", "[Trash Info]\nPath="+escapeTrashPath(original)+"\n")

	mountOriginal := filepath.Join(mount, "photo.png")
	writeTestFile(t, filepath.Join(mountFiles, "photo.png"), "p")
	writeTrashInfo(t, mountFiles, "photo.png", "[Trash Info]\nPath="+escapeTrashPath("photo.png")+"\n")

	writeTestFile(t, filepath.Join(homeRoot, "orphan.txt"), "o")
	writeTrashInfo(t, homeRoot, "bad.txt", "not trash info")
	writeTestFile(t, filepath.Join(homeRoot, "bad.txt"), "b")

	result, apiErr := listTrash()
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	byName := map[string]FileStat{}
	for _, entry := range result.Entries {
		stats, err := statPaths(context.Background(), []string{entry.Path})
		if err != nil {
			t.Fatal(err)
		}
		byName[entry.Name] = stats.Stats[0]
	}
	if got := byName["note.txt"].OriginalPath; got != original {
		t.Fatalf("home original = %q, want %q", got, original)
	}
	if got := byName["photo.png"].OriginalPath; got != mountOriginal {
		t.Fatalf("mount original = %q, want %q", got, mountOriginal)
	}
	if got := byName["orphan.txt"].OriginalPath; got != "" {
		t.Fatalf("orphan original = %q, want empty", got)
	}
	if got := byName["bad.txt"].OriginalPath; got != "" {
		t.Fatalf("bad original = %q, want empty", got)
	}
}

func TestStatRefusesSymlinkedInfoRecord(t *testing.T) {
	home, homeRoot := trashTestHome(t)
	original := filepath.Join(home, "Documents", "note.txt")
	writeTestFile(t, filepath.Join(homeRoot, "note.txt"), "n")
	outside := filepath.Join(home, "outside.trashinfo")
	writeTestFile(t, outside, "[Trash Info]\nPath="+escapeTrashPath(original)+"\n")
	infoDir := trashInfoDir(homeRoot)
	if err := os.MkdirAll(infoDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(infoDir, "note.txt.trashinfo")); err != nil {
		t.Fatal(err)
	}

	result, apiErr := listTrash()
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(result.Entries) != 1 || trashedFrom(trashRoots(), result.Entries[0].Path) != "" {
		t.Fatalf("symlinked record was read: %+v", result.Entries)
	}
}

func TestRestoreTrashItemMovesBackAndRemovesRecord(t *testing.T) {
	home, root := trashTestHome(t)
	original := filepath.Join(home, "Documents", "note.txt")
	if err := os.MkdirAll(filepath.Dir(original), 0o700); err != nil {
		t.Fatal(err)
	}
	item := makeTrashedItem(t, root, "note.txt", original)

	restored, apiErr := restoreTrashItem(context.Background(), item)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if restored != original {
		t.Fatalf("restored = %q, want %q", restored, original)
	}
	data, err := os.ReadFile(original)
	if err != nil || string(data) != "payload" {
		t.Fatalf("restored content = %q err = %v", data, err)
	}
	if _, err := os.Stat(item); !os.IsNotExist(err) {
		t.Fatalf("trash item still present: %v", err)
	}
	if _, err := os.Stat(filepath.Join(trashInfoDir(root), "note.txt.trashinfo")); !os.IsNotExist(err) {
		t.Fatalf("trash record still present: %v", err)
	}
}

func TestRestoreTrashItemUsesRecordedNameNotTrashName(t *testing.T) {
	home, root := trashTestHome(t)
	original := filepath.Join(home, "Documents", "note.txt")
	if err := os.MkdirAll(filepath.Dir(original), 0o700); err != nil {
		t.Fatal(err)
	}
	item := makeTrashedItem(t, root, "note.txt.2", original)

	restored, apiErr := restoreTrashItem(context.Background(), item)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if restored != original {
		t.Fatalf("restored = %q, want %q", restored, original)
	}
	if _, err := os.Stat(original); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(trashInfoDir(root), "note.txt.2.trashinfo")); !os.IsNotExist(err) {
		t.Fatalf("trash record still present: %v", err)
	}
}

func TestRestoreTrashItemRestoresFolder(t *testing.T) {
	home, root := trashTestHome(t)
	original := filepath.Join(home, "Documents", "folder")
	if err := os.MkdirAll(filepath.Dir(original), 0o700); err != nil {
		t.Fatal(err)
	}
	item := filepath.Join(root, "folder")
	if err := os.MkdirAll(filepath.Join(item, "inner"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(item, "inner", "a.txt"), "a")
	writeTrashInfo(t, root, "folder", "[Trash Info]\nPath="+escapeTrashPath(original)+"\n")

	if _, apiErr := restoreTrashItem(context.Background(), item); apiErr != nil {
		t.Fatal(apiErr)
	}
	if data, err := os.ReadFile(filepath.Join(original, "inner", "a.txt")); err != nil || string(data) != "a" {
		t.Fatalf("folder content = %q err = %v", data, err)
	}
}

func TestRestoreTrashItemRefusesExistingDestination(t *testing.T) {
	home, root := trashTestHome(t)
	original := filepath.Join(home, "Documents", "note.txt")
	if err := os.MkdirAll(filepath.Dir(original), 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, original, "keep")
	item := makeTrashedItem(t, root, "note.txt", original)

	_, apiErr := restoreTrashItem(context.Background(), item)
	if apiErr == nil || apiErr.Code != errExists || apiErr.Message != msgExists {
		t.Fatalf("error = %+v, want %s", apiErr, msgExists)
	}
	if data, err := os.ReadFile(original); err != nil || string(data) != "keep" {
		t.Fatalf("existing file changed: %q %v", data, err)
	}
	if _, err := os.Stat(item); err != nil {
		t.Fatal("trash item was moved despite conflict")
	}
	if _, err := os.Stat(filepath.Join(trashInfoDir(root), "note.txt.trashinfo")); err != nil {
		t.Fatal("trash record was removed despite conflict")
	}
}

func TestRestoreTrashItemRefusesMissingFolder(t *testing.T) {
	home, root := trashTestHome(t)
	original := filepath.Join(home, "Gone", "note.txt")
	item := makeTrashedItem(t, root, "note.txt", original)

	_, apiErr := restoreTrashItem(context.Background(), item)
	if apiErr == nil || apiErr.Code != errBadTarget || apiErr.Message != msgRestoreFolder {
		t.Fatalf("error = %+v, want %s", apiErr, msgRestoreFolder)
	}
	if _, err := os.Stat(item); err != nil {
		t.Fatal("trash item was moved despite missing folder")
	}
}

func TestRestoreTrashItemRefusesShortcutIntoHidden(t *testing.T) {
	home, root := trashTestHome(t)
	real := filepath.Join(home, ".real")
	if err := os.MkdirAll(real, 0o700); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(home, "Documents")
	if err := os.Symlink(real, linkDir); err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(linkDir, "note.txt")
	item := makeTrashedItem(t, root, "note.txt", original)

	_, apiErr := restoreTrashItem(context.Background(), item)
	if apiErr == nil || apiErr.Message != msgRestoreFolder {
		t.Fatalf("error = %+v, want %s", apiErr, msgRestoreFolder)
	}
	if _, err := os.Stat(filepath.Join(real, "note.txt")); !os.IsNotExist(err) {
		t.Fatal("restore wrote through symlinked folder")
	}
}

func TestRestoreTrashItemRefusesInvalidOrMissingRecord(t *testing.T) {
	home, root := trashTestHome(t)
	original := filepath.Join(home, "Documents", "note.txt")
	if err := os.MkdirAll(filepath.Dir(original), 0o700); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		content string
	}{
		{"missing", ""},
		{"escape", "[Trash Info]\nPath=/home/clem/../etc/passwd\n"},
		{"root", "[Trash Info]\nPath=/\n"},
		{"inside-trash", "[Trash Info]\nPath=" + escapeTrashPath(filepath.Join(root, "other")) + "\n"},
		{"bad-escape", "[Trash Info]\nPath=/home/clem/%ZZ\n"},
	}
	for _, tc := range cases {
		item := filepath.Join(root, tc.name)
		writeTestFile(t, item, "x")
		if tc.content != "" {
			writeTrashInfo(t, root, tc.name, tc.content)
		}
		if _, apiErr := restoreTrashItem(context.Background(), item); apiErr == nil || apiErr.Code != errTrashInfo {
			t.Fatalf("%s: error = %+v, want %s", tc.name, apiErr, errTrashInfo)
		}
		if _, err := os.Stat(item); err != nil {
			t.Fatalf("%s: trash item moved despite invalid record", tc.name)
		}
	}
}

func TestRestoreTrashItemRefusesSymlinkedRecord(t *testing.T) {
	home, root := trashTestHome(t)
	original := filepath.Join(home, "Documents", "note.txt")
	if err := os.MkdirAll(filepath.Dir(original), 0o700); err != nil {
		t.Fatal(err)
	}
	item := filepath.Join(root, "note.txt")
	writeTestFile(t, item, "x")
	outside := filepath.Join(home, "outside.trashinfo")
	writeTestFile(t, outside, "[Trash Info]\nPath="+escapeTrashPath(original)+"\n")
	infoDir := trashInfoDir(root)
	if err := os.MkdirAll(infoDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(infoDir, "note.txt.trashinfo")); err != nil {
		t.Fatal(err)
	}

	if _, apiErr := restoreTrashItem(context.Background(), item); apiErr == nil || apiErr.Code != errTrashInfo {
		t.Fatalf("error = %+v, want %s", apiErr, errTrashInfo)
	}
	if _, err := os.Stat(item); err != nil {
		t.Fatal("trash item moved through symlinked record")
	}
}

func TestRestoreTrashItemRefusesSymlinkedInfoDir(t *testing.T) {
	home, root := trashTestHome(t)
	original := filepath.Join(home, "Documents", "note.txt")
	if err := os.MkdirAll(filepath.Dir(original), 0o700); err != nil {
		t.Fatal(err)
	}
	item := filepath.Join(root, "note.txt")
	writeTestFile(t, item, "x")
	realInfo := filepath.Join(home, "real-info")
	if err := os.MkdirAll(realInfo, 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(realInfo, "note.txt.trashinfo"),
		"[Trash Info]\nPath="+escapeTrashPath(original)+"\n")
	if err := os.Symlink(realInfo, trashInfoDir(root)); err != nil {
		t.Fatal(err)
	}

	if _, apiErr := restoreTrashItem(context.Background(), item); apiErr == nil || apiErr.Code != errTrashInfo {
		t.Fatalf("error = %+v, want %s", apiErr, errTrashInfo)
	}
	if _, err := os.Stat(item); err != nil {
		t.Fatal("trash item moved through symlinked info dir")
	}
}

func TestRestoreTrashItemRefusesOutsideAndNestedPaths(t *testing.T) {
	home, root := trashTestHome(t)
	outside := filepath.Join(home, "keep.txt")
	writeTestFile(t, outside, "keep")
	if _, apiErr := restoreTrashItem(context.Background(), outside); apiErr == nil || apiErr.Code != errBadTarget {
		t.Fatalf("outside error = %+v, want %s", apiErr, errBadTarget)
	}
	nested := filepath.Join(root, "folder", "inner.txt")
	if err := os.MkdirAll(filepath.Dir(nested), 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, nested, "x")
	if _, apiErr := restoreTrashItem(context.Background(), nested); apiErr == nil || apiErr.Code != errBadTarget {
		t.Fatalf("nested error = %+v, want %s", apiErr, errBadTarget)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatal("outside path was touched")
	}
	if _, err := os.Stat(nested); err != nil {
		t.Fatal("nested item was moved")
	}
}

func TestRestoreTrashItemInMountRoot(t *testing.T) {
	home, _ := trashTestHome(t)
	mount := t.TempDir()
	mountFiles := makeMountTrash(t, mount)
	writeMountinfo(t, home, mount)
	original := filepath.Join(mount, "Documents", "photo.png")
	if err := os.MkdirAll(filepath.Dir(original), 0o700); err != nil {
		t.Fatal(err)
	}
	item := makeTrashedItem(t, mountFiles, "photo.png", "Documents/photo.png")

	restored, apiErr := restoreTrashItem(context.Background(), item)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if restored != original {
		t.Fatalf("restored = %q, want %q", restored, original)
	}
	if _, err := os.Stat(original); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(item); !os.IsNotExist(err) {
		t.Fatalf("mount trash item still present: %v", err)
	}
}

func TestRestoreTrashItemHonoursCancellation(t *testing.T) {
	home, root := trashTestHome(t)
	original := filepath.Join(home, "Documents", "note.txt")
	if err := os.MkdirAll(filepath.Dir(original), 0o700); err != nil {
		t.Fatal(err)
	}
	item := makeTrashedItem(t, root, "note.txt", original)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, apiErr := restoreTrashItem(ctx, item); apiErr == nil || apiErr.Code != errCancelled {
		t.Fatalf("error = %+v, want %s", apiErr, errCancelled)
	}
	if _, err := os.Stat(item); err != nil {
		t.Fatal("cancelled restore moved the item")
	}
}

func TestRestoreTrashItemFallsBackAcrossDevices(t *testing.T) {
	home, root := trashTestHome(t)
	original := filepath.Join(home, "Documents", "note.txt")
	if err := os.MkdirAll(filepath.Dir(original), 0o700); err != nil {
		t.Fatal(err)
	}
	item := makeTrashedItem(t, root, "note.txt", original)
	originalRename := renameNoReplaceAt
	renameNoReplaceAt = func(int, string, int, string) error { return unix.EXDEV }
	t.Cleanup(func() { renameNoReplaceAt = originalRename })

	restored, apiErr := restoreTrashItem(context.Background(), item)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if restored != original {
		t.Fatalf("restored = %q, want %q", restored, original)
	}
	if data, err := os.ReadFile(original); err != nil || string(data) != "payload" {
		t.Fatalf("restored content = %q err = %v", data, err)
	}
	if _, err := os.Stat(item); !os.IsNotExist(err) {
		t.Fatalf("trash item still present: %v", err)
	}
	if _, err := os.Stat(filepath.Join(trashInfoDir(root), "note.txt.trashinfo")); !os.IsNotExist(err) {
		t.Fatalf("trash record still present: %v", err)
	}
}

func TestTrashEntryReturnsNewTrashPath(t *testing.T) {
	home, root := trashTestHome(t)
	original := filepath.Join(home, "Documents", "note.txt")
	if err := os.MkdirAll(filepath.Dir(original), 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, original, "payload")
	useFakeGio(t, func(_ context.Context, args ...string) error {
		if len(args) != 3 || args[0] != "trash" || args[1] != "--" || args[2] != original {
			t.Errorf("args = %q", args)
		}
		item := filepath.Join(root, "note.txt")
		if err := os.Rename(original, item); err != nil {
			return err
		}
		writeTrashInfo(t, root, "note.txt", "[Trash Info]\nPath="+escapeTrashPath(original)+"\n")
		return nil
	})

	path, apiErr := trashEntry(context.Background(), original)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	want := filepath.Join(root, "note.txt")
	if path != want {
		t.Fatalf("path = %q, want %q", path, want)
	}
}

func TestHandleContextDispatchesRestoreTrashItem(t *testing.T) {
	home, root := trashTestHome(t)
	original := filepath.Join(home, "Documents", "note.txt")
	if err := os.MkdirAll(filepath.Dir(original), 0o700); err != nil {
		t.Fatal(err)
	}
	item := makeTrashedItem(t, root, "note.txt", original)
	result, apiErr := HandleContext(context.Background(), Request{Cmd: "restoreTrashItem", Path: item})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if restored, ok := result.(string); !ok || restored != original {
		t.Fatalf("result = %#v, want %q", result, original)
	}
}
