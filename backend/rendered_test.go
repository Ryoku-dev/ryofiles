// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A hostile decoder owns the output directory. Each planted shape must be
// refused without following it, blocking, or reading past the cap.
func TestReadRenderedRefusesPlantedSymlink(t *testing.T) {
	private := filepath.Join(t.TempDir(), "private.png")
	if err := os.WriteFile(private, tinyPNG, 0o600); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	link := filepath.Join(out, "thumb.png")
	if err := os.Symlink(private, link); err != nil {
		t.Fatal(err)
	}
	if data, err := readRendered(link, maxCachedPNG); err == nil || bytes.Equal(data, tinyPNG) {
		t.Fatal("followed a symlink out of the decoder's output directory")
	}
}

func TestReadRenderedRefusesFIFOWithoutBlocking(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "thumb.png")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := readRendered(fifo, maxCachedPNG)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("read a FIFO as a rendered thumbnail")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a planted FIFO blocked the reader")
	}
}

func TestReadRenderedRefusesDirectoryEmptyAndHuge(t *testing.T) {
	dir := t.TempDir()
	if _, err := readRendered(dir, maxCachedPNG); err == nil {
		t.Error("read a directory")
	}
	empty := filepath.Join(dir, "empty.png")
	writeTestFile(t, empty, "")
	if _, err := readRendered(empty, maxCachedPNG); err == nil {
		t.Error("read an empty file")
	}
	huge := filepath.Join(dir, "huge.png")
	file, err := os.Create(huge)
	if err != nil {
		t.Fatal(err)
	}
	file.Truncate(maxCachedPNG + 1)
	file.Close()
	if _, err := readRendered(huge, maxCachedPNG); err == nil {
		t.Error("read past the cache cap")
	}
}

func TestReadRenderedReadsARealFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "thumb.png")
	if err := os.WriteFile(path, tinyPNG, 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := readRendered(path, maxCachedPNG)
	if err != nil || !bytes.Equal(data, tinyPNG) {
		t.Fatalf("data %d bytes, err %v", len(data), err)
	}
}
