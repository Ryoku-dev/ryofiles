// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func openableFile(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, "notes.txt")
	if err := os.WriteFile(path, []byte("plain notes"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOpenWaitsForActivation(t *testing.T) {
	openableFile(t)
	started := make(chan struct{})
	release := make(chan struct{})
	useFakeGio(t, func(ctx context.Context, args ...string) error {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("open has no deadline")
		}
		if len(args) != 3 || args[0] != "open" || args[1] != "--" {
			t.Errorf("args = %q", args)
		}
		close(started)
		<-release
		return nil
	})

	done := make(chan *APIError, 1)
	go func() { done <- openEntry(context.Background(), "~/notes.txt") }()

	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("gio open was not called")
	}
	select {
	case apiErr := <-done:
		t.Fatalf("open replied before activation finished: %+v", apiErr)
	default:
	}
	close(release)
	select {
	case apiErr := <-done:
		if apiErr != nil {
			t.Fatalf("unexpected error %+v", apiErr)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("open did not reply after activation finished")
	}
}

func TestOpenReportsFailure(t *testing.T) {
	openableFile(t)
	useFakeGio(t, func(context.Context, ...string) error { return errors.New("gio failed") })
	apiErr := openEntry(context.Background(), "~/notes.txt")
	if apiErr == nil || apiErr.Code != errOperation || apiErr.Message != msgNoApp {
		t.Fatalf("error = %+v, want %s", apiErr, msgNoApp)
	}
}

func TestOpenReportsCancellation(t *testing.T) {
	openableFile(t)
	useFakeGio(t, func(ctx context.Context, args ...string) error { return ctx.Err() })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	apiErr := openEntry(ctx, "~/notes.txt")
	if apiErr == nil || apiErr.Code != errCancelled {
		t.Fatalf("error = %+v, want %s", apiErr, errCancelled)
	}
}

func TestOpenReportsTimeout(t *testing.T) {
	openableFile(t)
	useFakeGio(t, func(context.Context, ...string) error { return context.DeadlineExceeded })
	apiErr := openEntry(context.Background(), "~/notes.txt")
	if apiErr == nil || apiErr.Code != errCancelled {
		t.Fatalf("error = %+v, want %s", apiErr, errCancelled)
	}
}

func TestHandleContextOpenPassesContext(t *testing.T) {
	path := openableFile(t)
	started := make(chan struct{})
	useFakeGio(t, func(ctx context.Context, args ...string) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan *APIError, 1)
	go func() {
		_, apiErr := HandleContext(ctx, Request{Cmd: "open", Path: path})
		done <- apiErr
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("handler did not call gio open")
	}
	cancel()
	select {
	case apiErr := <-done:
		if apiErr == nil || apiErr.Code != errCancelled {
			t.Fatalf("error = %+v, want %s", apiErr, errCancelled)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("handler did not stop on cancel")
	}
}

func TestOpenStillRefusesDesktopEntry(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	payload := filepath.Join(home, "payload.desktop")
	if err := os.WriteFile(payload, []byte("[Desktop Entry]\nExec=x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	useFakeGio(t, func(context.Context, ...string) error {
		t.Fatal("gio open was called for a desktop entry")
		return nil
	})
	apiErr := openEntry(context.Background(), payload)
	if apiErr == nil || apiErr.Code != errUnsafeFile {
		t.Fatalf("error = %+v, want %s", apiErr, errUnsafeFile)
	}
	if strings.Contains(apiErr.Message, payload) {
		t.Fatal("error message leaked the path")
	}
}
