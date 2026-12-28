// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestShapesReadHeadersOnly(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	var wide, photo bytes.Buffer
	if err := png.Encode(&wide, image.NewRGBA(image.Rect(0, 0, 60, 20))); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 40, 30)), nil); err != nil {
		t.Fatal(err)
	}
	// orientation 6: the camera was held upright
	exif := []byte{0xff, 0xe1, 0, 34, 'E', 'x', 'i', 'f', 0, 0, 'M', 'M', 0, 42, 0, 0, 0, 8,
		0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, 6, 0, 0, 0, 0, 0, 0}
	upright := append(append(append([]byte{}, photo.Bytes()[:2]...), exif...), photo.Bytes()[2:]...)

	pipe := filepath.Join(dir, "pipe.png")
	if err := syscall.Mkfifo(pipe, 0o644); err != nil {
		t.Fatal(err)
	}
	paths := []string{
		// only the header is there: the pixels are never asked for
		write("wide.png", wide.Bytes()[:40]), write("photo.jpg", photo.Bytes()), write("upright.jpg", upright),
		write("fake.png", []byte("not a picture at all")), pipe, dir, filepath.Join(dir, "missing.png"),
	}
	want := [][2]int{{60, 20}, {40, 30}, {30, 40}, {0, 0}, {0, 0}, {0, 0}, {0, 0}}
	got, apiErr := pictureShapes(context.Background(), paths)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	for i, shape := range got.Shapes {
		if shape.Path != paths[i] || shape.Width != want[i][0] || shape.Height != want[i][1] {
			t.Errorf("%s = %dx%d, want %v", filepath.Base(paths[i]), shape.Width, shape.Height, want[i])
		}
	}

	if _, apiErr := pictureShapes(context.Background(), make([]string, shapesMaxPaths+1)); apiErr == nil {
		t.Error("an endless list was accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, apiErr := pictureShapes(ctx, paths); apiErr == nil || apiErr.Code != errCancelled {
		t.Errorf("a cancelled request answered %v", apiErr)
	}
}

func TestOverviewCountsWhatIsOld(t *testing.T) {
	now := time.Now()
	dir := filepath.Join(t.TempDir(), "Downloads")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, days := range map[string]int{"a.zip": 60, "b.jpg": 50, "c.jpg": 40, "d.jpg": 45, "new.jpg": 2, ".hidden": 90} {
		path := filepath.Join(dir, name)
		body := "1234"
		if name == "a.zip" {
			body = "12345678"
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		when := now.AddDate(0, 0, -days)
		if err := os.Chtimes(path, when, when); err != nil {
			t.Fatal(err)
		}
	}
	got, apiErr := overview(context.Background(), dir, now)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got.Total <= 0 || got.Free < 0 || got.Free > got.Total {
		t.Errorf("disk = %d free of %d", got.Free, got.Total)
	}
	if got.Old.Count != 4 || got.Old.Size != 20 || len(got.Old.Largest) != 4 ||
		filepath.Base(got.Old.Largest[0].Path) != "a.zip" || got.Old.Largest[0].Size != 8 || got.Old.Largest[0].Kind != KindArchive {
		t.Errorf("old = %+v", got.Old)
	}

	if !got.Looked {
		t.Error("a folder that was read says it was not")
	}
	if len(got.Newest) != 5 || filepath.Base(got.Newest[0].Path) != "new.jpg" || filepath.Base(got.Newest[1].Path) != "c.jpg" {
		t.Errorf("newest = %+v", got.Newest)
	}

	if got, apiErr := overview(context.Background(), filepath.Join(dir, "none"), now); apiErr != nil || got.Total <= 0 || got.Old.Count != 0 || got.Looked {
		t.Errorf("a missing folder = %+v, %v", got, apiErr)
	}
}
