// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"
)

func useFakeGio(t *testing.T, run func(context.Context, ...string) error) {
	t.Helper()
	original := gioRunner
	gioRunner = run
	t.Cleanup(func() { gioRunner = original })
}

func TestEmptyTrashSucceeds(t *testing.T) {
	called := false
	useFakeGio(t, func(ctx context.Context, args ...string) error {
		called = true
		if at, ok := ctx.Deadline(); !ok || time.Until(at) < 10*time.Minute {
			t.Error("empty trash needs a deadline that a full Trash fits in")
		}
		if len(args) != 2 || args[0] != "trash" || args[1] != "--empty" {
			t.Errorf("args = %q", args)
		}
		return nil
	})
	if err := emptyTrash(context.Background()); err != nil {
		t.Fatalf("unexpected error %+v", err)
	}
	if !called {
		t.Fatal("the command was not run")
	}
}

func TestEmptyTrashReportsFailure(t *testing.T) {
	_, trash := trashTestHome(t)
	makeTree(t, trash, "held.txt")
	writeTrashInfo(t, trash, "held.txt", "[Trash Info]\nPath=/home/clem/held.txt\n")
	must(t, os.Chmod(trash, 0o555))
	t.Cleanup(func() { must(t, os.Chmod(trash, 0o700)) })
	useFakeGio(t, func(context.Context, ...string) error { return errors.New("gio failed") })
	err := emptyTrash(context.Background())
	if err == nil || err.Code != errOperation {
		t.Fatalf("error = %+v, want %s", err, errOperation)
	}
}

// An empty that found nothing left is not a failure, whatever gio said.
func TestEmptyTrashOfNothingSucceeds(t *testing.T) {
	trashTestHome(t)
	useFakeGio(t, func(context.Context, ...string) error { return errors.New("gio failed") })
	if err := emptyTrash(context.Background()); err != nil {
		t.Fatalf("error = %+v, want the empty Trash taken for done", err)
	}
}

// gio stops at a folder it may not write, so what it left is taken away here.
func TestEmptyTrashDeletesWhatGioLeft(t *testing.T) {
	_, trash := trashTestHome(t)
	makeTree(t, trash, "box/cache/a/f.txt", "note.txt")
	must(t, os.Chmod(filepath.Join(trash, "box", "cache"), 0o555))
	writeTrashInfo(t, trash, "box", "[Trash Info]\nPath=/home/clem/box\n")
	writeTrashInfo(t, trash, "note.txt", "[Trash Info]\nPath=/home/clem/note.txt\n")
	useFakeGio(t, func(context.Context, ...string) error { return errors.New("gio failed") })

	if err := emptyTrash(context.Background()); err != nil {
		t.Fatalf("error = %+v", err)
	}
	if got := treeOf(t, trash); len(got) != 0 {
		t.Fatalf("files left %q", got)
	}
	if got := treeOf(t, trashInfoDir(trash)); len(got) != 0 {
		t.Fatalf("records left %q", got)
	}
}

// What is thrown away while gio still empties was never asked for, also under
// a name that was free again.
func TestEmptyTrashKeepsWhatCameMeanwhile(t *testing.T) {
	_, trash := trashTestHome(t)
	put := func(name string, age time.Duration) {
		makeTree(t, trash, name)
		writeTrashInfo(t, trash, name, "[Trash Info]\nPath=/home/clem/"+name+"\n")
		when := time.Now().Add(-age)
		must(t, os.Chtimes(filepath.Join(trashInfoDir(trash), name+".trashinfo"), when, when))
	}
	put("old.txt", time.Hour)
	put("again.txt", time.Hour)
	useFakeGio(t, func(context.Context, ...string) error {
		must(t, os.Remove(filepath.Join(trash, "again.txt")))
		put("again.txt", 0)
		put("new.txt", 0)
		return errors.New("gio failed")
	})

	if err := emptyTrash(context.Background()); err != nil {
		t.Fatalf("error = %+v", err)
	}
	if got := treeOf(t, trash); len(got) != 2 || !slices.Contains(got, "again.txt") || !slices.Contains(got, "new.txt") {
		t.Fatalf("left %q, want again.txt and new.txt", got)
	}
}

// One item that will not go must not hold the others.
func TestEmptyTrashKeepsGoingAfterAFailure(t *testing.T) {
	home, trash := trashTestHome(t)
	stick := t.TempDir()
	makeMountTrash(t, stick)
	writeMountinfo(t, home, stick)
	makeTree(t, trash, "at")
	writeTrashInfo(t, trash, "at", "[Trash Info]\nPath=/home/clem/at\n")
	onStick := filepath.Join(stick, ".Trash-"+strconv.Itoa(os.Getuid()), "files")
	writeTestFile(t, filepath.Join(onStick, "on-stick.txt"), "x")
	must(t, os.Chmod(onStick, 0o555))
	t.Cleanup(func() { must(t, os.Chmod(onStick, 0o700)) })
	useFakeGio(t, func(context.Context, ...string) error { return errors.New("gio failed") })

	err := emptyTrash(context.Background())
	if err == nil || err.Code != errOperation {
		t.Fatalf("error = %+v, want %s", err, errOperation)
	}
	if _, err := os.Lstat(filepath.Join(trash, "at")); !os.IsNotExist(err) {
		t.Fatal("the home item waited for the one that would not go")
	}
}

// A cancel is a person stopping the empty, not a job to take over.
func TestEmptyTrashOfACancelLeavesTheTrashAlone(t *testing.T) {
	_, trash := trashTestHome(t)
	makeTree(t, trash, "keep.txt")
	writeTrashInfo(t, trash, "keep.txt", "[Trash Info]\nPath=/home/clem/keep.txt\n")
	useFakeGio(t, func(context.Context, ...string) error { return context.Canceled })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := emptyTrash(ctx)
	if err == nil || err.Code != errCancelled {
		t.Fatalf("error = %+v, want %s", err, errCancelled)
	}
	if _, statErr := os.Lstat(filepath.Join(trash, "keep.txt")); statErr != nil {
		t.Fatal("a cancel deleted what it was told to leave")
	}
}

// A locked folder keeps what is in it, and cannot leave its place itself.
func TestTrashEntryNamesAPlaceItMayNotWrite(t *testing.T) {
	home, _ := trashTestHome(t)
	shut := filepath.Join(home, "shut")
	must(t, os.Mkdir(shut, 0o755))
	writeTestFile(t, filepath.Join(shut, "note.txt"), "x")
	must(t, os.Chmod(shut, 0o555))
	t.Cleanup(func() { must(t, os.Chmod(shut, 0o755)) })
	useFakeGio(t, func(context.Context, ...string) error { return errors.New("gio failed") })

	for _, path := range []string{filepath.Join(shut, "note.txt"), shut} {
		if _, err := trashEntry(testCtx, path); err == nil || err.Code != errOperation || err.Message != msgWriteDenied {
			t.Errorf("%s: %+v, want %s", path, err, msgWriteDenied)
		}
	}
}

// A folder that may be written keeps the plain failure: no cause is invented.
func TestTrashEntryKeepsThePlainFailure(t *testing.T) {
	home, _ := trashTestHome(t)
	writeTestFile(t, filepath.Join(home, "note.txt"), "x")
	useFakeGio(t, func(context.Context, ...string) error { return errors.New("gio failed") })

	_, err := trashEntry(context.Background(), filepath.Join(home, "note.txt"))
	if err == nil || err.Message != msgOperation {
		t.Fatalf("error = %+v, want %s", err, msgOperation)
	}
}

func TestTrashEntrySucceeds(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	called := false
	useFakeGio(t, func(ctx context.Context, args ...string) error {
		called = true
		if _, ok := ctx.Deadline(); !ok {
			t.Error("trash has no deadline")
		}
		if len(args) != 3 || args[0] != "trash" || args[1] != "--" {
			t.Errorf("args = %q", args)
		}
		return nil
	})
	if _, err := trashEntry(context.Background(), "~/notes.txt"); err != nil {
		t.Fatalf("unexpected error %+v", err)
	}
	if !called {
		t.Fatal("the command was not run")
	}
}

func TestTrashEntryReportsCancellation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	useFakeGio(t, func(ctx context.Context, args ...string) error { return ctx.Err() })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := trashEntry(ctx, "~/notes.txt")
	if err == nil || err.Code != errCancelled {
		t.Fatalf("error = %+v, want %s", err, errCancelled)
	}
}

func TestTrashEntryReportsTimeout(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	useFakeGio(t, func(context.Context, ...string) error { return context.DeadlineExceeded })
	_, err := trashEntry(context.Background(), "~/notes.txt")
	if err == nil || err.Code != errCancelled {
		t.Fatalf("error = %+v, want %s", err, errCancelled)
	}
}

func TestHandleContextDispatchesTrash(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	useFakeGio(t, func(context.Context, ...string) error { return errors.New("gio failed") })
	result, err := HandleContext(context.Background(), Request{Cmd: "trash", Path: "~/notes.txt"})
	if err == nil {
		t.Fatal("expected the handler to report failure")
	}
	if _, ok := result.(string); !ok {
		t.Fatalf("result = %T, want string", result)
	}
}

func TestHandleContextDispatchesEmptyTrash(t *testing.T) {
	trashTestHome(t)
	useFakeGio(t, func(context.Context, ...string) error { return errors.New("gio failed") })
	result, err := HandleContext(context.Background(), Request{Cmd: "emptyTrash"})
	if err != nil {
		t.Fatalf("unexpected error %+v", err)
	}
	if _, ok := result.(struct{}); !ok {
		t.Fatalf("result = %T, want struct{}", result)
	}
}
