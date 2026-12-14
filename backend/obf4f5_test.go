// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func useFakeCheckedFile(t *testing.T, open func(context.Context, string, int, os.FileMode) (*os.File, error)) {
	t.Helper()
	original := openCheckedFile
	openCheckedFile = open
	t.Cleanup(func() { openCheckedFile = original })
}

func useCountingGio(t *testing.T) *int {
	t.Helper()
	original := gioRunner
	calls := new(int)
	gioRunner = func(context.Context, ...string) error {
		*calls++
		return nil
	}
	t.Cleanup(func() { gioRunner = original })
	return calls
}

func TestOpenRefusesFIFOWithoutBlocking(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	fifo := filepath.Join(home, "note.txt")
	if err := unix.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	calls := useCountingGio(t)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	start := time.Now()
	apiErr := openEntry(ctx, fifo)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("FIFO blocked the open for %s", elapsed)
	}
	if apiErr == nil || apiErr.Code != errBadTarget {
		t.Fatalf("error = %+v, want %s", apiErr, errBadTarget)
	}
	if *calls != 0 {
		t.Fatal("gio was called for a FIFO")
	}
}

func TestOpenRefusesFailedCheck(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	file := filepath.Join(home, "note.txt")
	if err := os.WriteFile(file, []byte("notes"), 0o600); err != nil {
		t.Fatal(err)
	}
	calls := useCountingGio(t)
	useFakeCheckedFile(t, func(context.Context, string, int, os.FileMode) (*os.File, error) {
		return nil, errors.New("simulated ELOOP after the symlink check")
	})

	apiErr := openEntry(context.Background(), file)
	if apiErr == nil || apiErr.Code != errBadTarget {
		t.Fatalf("error = %+v, want %s", apiErr, errBadTarget)
	}
	if *calls != 0 {
		t.Fatal("gio was called after a failed check")
	}
}

func TestOpenGuardRunsUnderDeadline(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	file := filepath.Join(home, "note.txt")
	if err := os.WriteFile(file, []byte("notes"), 0o600); err != nil {
		t.Fatal(err)
	}
	original := openCheckedFile
	t.Cleanup(func() { openCheckedFile = original })
	openCheckedFile = func(ctx context.Context, name string, flag int, perm os.FileMode) (*os.File, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("open guard runs without a deadline")
		}
		return original(ctx, name, flag, perm)
	}
	useCountingGio(t)
	if apiErr := openEntry(context.Background(), file); apiErr != nil {
		t.Fatalf("open failed: %+v", apiErr)
	}
}

func TestOpenRefusesCancelledContext(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	file := filepath.Join(home, "note.txt")
	if err := os.WriteFile(file, []byte("notes"), 0o600); err != nil {
		t.Fatal(err)
	}
	calls := useCountingGio(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	apiErr := openEntry(ctx, file)
	if apiErr == nil || apiErr.Code != errCancelled {
		t.Fatalf("error = %+v, want %s", apiErr, errCancelled)
	}
	if *calls != 0 {
		t.Fatal("gio was called after cancellation")
	}
}

func TestOpenAcceptsDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	var target string
	original := gioRunner
	gioRunner = func(_ context.Context, args ...string) error {
		if len(args) == 3 {
			target = args[2]
		}
		return nil
	}
	t.Cleanup(func() { gioRunner = original })

	if apiErr := openEntry(context.Background(), dir); apiErr != nil {
		t.Fatalf("opening a directory failed: %+v", apiErr)
	}
	if target != filepath.Clean(dir) {
		t.Fatalf("gio target = %q, want %q", target, filepath.Clean(dir))
	}
}
