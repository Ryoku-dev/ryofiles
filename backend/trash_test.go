// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"errors"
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
	useFakeGio(t, func(context.Context, ...string) error { return errors.New("gio failed") })
	err := emptyTrash(context.Background())
	if err == nil || err.Code != errOperation {
		t.Fatalf("error = %+v, want %s", err, errOperation)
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
	useFakeGio(t, func(context.Context, ...string) error { return errors.New("gio failed") })
	result, err := HandleContext(context.Background(), Request{Cmd: "emptyTrash"})
	if err == nil {
		t.Fatal("expected the handler to report failure")
	}
	if _, ok := result.(struct{}); !ok {
		t.Fatalf("result = %T, want struct{}", result)
	}
}
