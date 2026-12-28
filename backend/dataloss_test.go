// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A move to another disk copies first. What lands in the source meanwhile was
// never copied, so the removal must leave it.
func TestMoveAcrossDevicesKeepsWhatArrivedMeanwhile(t *testing.T) {
	forWorkers(t, testMoveAcrossDevicesKeepsWhatArrivedMeanwhile)
}

func testMoveAcrossDevicesKeepsWhatArrivedMeanwhile(t *testing.T) {
	dir := t.TempDir()
	forceExdev(t)
	source, target := filepath.Join(dir, "folder"), filepath.Join(dir, "target")
	for _, path := range []string{source, target} {
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeTestFile(t, filepath.Join(source, "a.txt"), "a")
	writeTestFile(t, filepath.Join(source, "edited.txt"), "before")
	original := syncDestination
	syncDestination = func(root *os.Root) error {
		writeTestFile(t, filepath.Join(source, "late-download.txt"), "late")
		writeTestFile(t, filepath.Join(source, "edited.txt"), "after the copy")
		return nil
	}
	t.Cleanup(func() { syncDestination = original })

	_, apiErr := moveEntry(testCtx, source, target)
	if apiErr == nil || apiErr.Message != msgMoveCopyLeftOriginal {
		t.Fatalf("error = %+v, want the leftover said", apiErr)
	}
	for name, want := range map[string]string{"late-download.txt": "late", "edited.txt": "after the copy"} {
		if body, err := os.ReadFile(filepath.Join(source, name)); err != nil || string(body) != want {
			t.Fatalf("%s = %q, %v: a file the copy never read was deleted", name, body, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(source, "a.txt")); !os.IsNotExist(err) {
		t.Fatal("a copied file stayed behind")
	}
}

func TestReplaceRefusesTheFolderHoldingTheSource(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "foo", "foo")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(source, "keep.txt"), "keep")
	if _, _, _, apiErr := moveEntryChecked(testCtx, source, dir, false, conflictReplace, ""); apiErr == nil || apiErr.Message != msgReplaceHoldsSource {
		t.Fatalf("error = %+v", apiErr)
	}
	if _, err := os.Stat(filepath.Join(source, "keep.txt")); err != nil {
		t.Fatal("the source went to Trash with its own parent")
	}
}

// "a\xff" becomes "a\uFFFD" in a program that cannot hold it. Acting on that
// string would hit the other file.
func TestUnreadableNamesAreRefused(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "a\xff"), "bytes")
	writeTestFile(t, filepath.Join(dir, "a\uFFFD"), "other")
	if _, apiErr := trashEntry(testCtx, filepath.Join(dir, "a\uFFFD")); apiErr == nil || apiErr.Message != msgUnreadableName {
		t.Fatalf("error = %+v", apiErr)
	}
}

func TestCopyKeepsDates(t *testing.T) {
	dir := t.TempDir()
	source, target := filepath.Join(dir, "folder"), filepath.Join(dir, "target")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2015, 3, 1, 12, 0, 0, 0, time.UTC)
	writeTestFile(t, filepath.Join(source, "a.txt"), "a")
	for _, path := range []string{filepath.Join(source, "a.txt"), source} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	got, apiErr := copyEntry(testCtx, source, target)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	for _, path := range []string{got, filepath.Join(got, "a.txt")} {
		if info, err := os.Stat(path); err != nil || !info.ModTime().Equal(old) {
			t.Fatalf("%s is dated %v, %v", path, info.ModTime(), err)
		}
	}
}

func TestEmptyFileIsSafeToOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.txt")
	writeTestFile(t, path, "")
	original := gioContentType
	gioContentType = func(context.Context, string) (string, error) { return "text/plain", nil }
	t.Cleanup(func() { gioContentType = original })
	if _, apiErr := unsafeToOpen(testCtx, path); apiErr != nil {
		t.Fatalf("error = %+v", apiErr)
	}
}

// Four copies must not hold up the next folder.
func TestLongJobsLeaveBrowsingFree(t *testing.T) {
	release := make(chan struct{})
	listed := make(chan struct{})
	handle := func(_ context.Context, req Request) (any, *APIError) {
		if req.Cmd == "copy" {
			<-release
		} else {
			close(listed)
		}
		return nil, nil
	}
	in := strings.NewReader(strings.Repeat(`{"cmd":"copy"}`+"\n", requestWorkers+longWorkers) + `{"cmd":"listDir"}` + "\n")
	done := make(chan struct{})
	go func() { serve(in, &strings.Builder{}, handle); close(done) }()
	select {
	case <-listed:
	case <-time.After(3 * time.Second):
		t.Error("a listing waited behind running copies")
	}
	close(release)
	<-done
}

// Stopping a replace, or a failed one, must not leave the folder without the
// item it was going to replace.
func TestStoppedReplacePutsTheOldItemBack(t *testing.T) {
	forWorkers(t, testStoppedReplacePutsTheOldItemBack)
}

func testStoppedReplacePutsTheOldItemBack(t *testing.T) {
	for _, move := range []bool{false, true} {
		home, trash := trashTestHome(t)
		forceExdev(t)
		source, target := filepath.Join(home, "file.txt"), filepath.Join(home, "target")
		if err := os.Mkdir(target, 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, source, "new")
		existing := filepath.Join(target, "file.txt")
		writeTestFile(t, existing, "old")
		ctx, stop := context.WithCancel(context.Background())
		useFakeGio(t, func(context.Context, ...string) error {
			defer stop()
			writeTrashInfo(t, trash, "file.txt", "[Trash Info]\nPath="+existing+"\nDeletionDate=2026-12-22T10:00:00\n")
			return os.Rename(existing, filepath.Join(trash, "file.txt"))
		})

		var apiErr *APIError
		if move {
			_, _, _, apiErr = moveEntryChecked(ctx, source, target, false, conflictReplace, "")
		} else {
			_, apiErr = copyEntryWithConflict(ctx, source, target, conflictReplace, "")
		}
		if apiErr == nil || apiErr.Code != errCancelled {
			t.Fatalf("move %v: error = %+v, want cancelled", move, apiErr)
		}
		for path, want := range map[string]string{existing: "old", source: "new"} {
			if body, err := os.ReadFile(path); err != nil || string(body) != want {
				t.Fatalf("move %v: %s = %q, %v", move, path, body, err)
			}
		}
	}
}

// A copy must be its own file, also where the filesystem shares the data.
func TestCopyIsIndependentOfItsSource(t *testing.T) {
	// The checkout's disk, since /tmp is often memory and cannot share data.
	dir, err := os.MkdirTemp(".", "copy-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	dir, _ = filepath.Abs(dir)
	source, target := filepath.Join(dir, "a.bin"), filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, source, strings.Repeat("data", 50000))
	copied, apiErr := copyEntry(testCtx, source, target)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	writeTestFile(t, source, "changed")
	if body, err := os.ReadFile(copied); err != nil || string(body) != strings.Repeat("data", 50000) {
		t.Fatalf("copy = %d bytes, %v: it followed its source", len(body), err)
	}
}
