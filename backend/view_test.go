// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func writeTestJPEG(t *testing.T, path string, width, height int) {
	t.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			picture.Set(x, y, color.RGBA{uint8(x), uint8(y), uint8(x ^ y), 255})
		}
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := jpeg.Encode(file, picture, nil); err != nil {
		t.Fatal(err)
	}
}

func renderedSize(t *testing.T, path string, size int) (string, image.Point) {
	t.Helper()
	result, apiErr := thumbnailFor(path, size)
	if apiErr != nil {
		t.Fatalf("%s at %d: %v", filepath.Base(path), size, apiErr)
	}
	file, err := os.Open(result.File)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	config, err := png.DecodeConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	return result.File, image.Pt(config.Width, config.Height)
}

// An opened picture was made at 1024 pixels at the most, from a JPEG already
// reduced to a quarter, and looked blurred on a large window.
func TestViewKeepsThePixelsItIsAskedFor(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	dir := t.TempDir()
	large, small := filepath.Join(dir, "large.jpg"), filepath.Join(dir, "small.png")
	writeTestJPEG(t, large, 3600, 2400)
	writeTestPNG(t, small, 300, 200)

	view, got := renderedSize(t, large, 2560)
	if got.X != 2560 || got.Y < 1705 || got.Y > 1708 {
		t.Errorf("a view of 2560 pixels is %v", got)
	}
	if _, got = renderedSize(t, large, viewMaxSize); got != image.Pt(3600, 2400) {
		t.Errorf("a view larger than the picture is %v, not the picture itself", got)
	}
	if _, got = renderedSize(t, small, 2048); got != image.Pt(300, 200) {
		t.Errorf("a small picture was blown up to %v", got)
	}
	if _, got = renderedSize(t, small, 512); got != image.Pt(300, 200) {
		t.Errorf("a small picture was blown up to %v for its tile", got)
	}
	tile, got := renderedSize(t, large, 512)
	if got.X != 512 {
		t.Errorf("a tile of 512 pixels is %v", got)
	}

	// views have an area with limits of its own, and are cleared with the rest
	if filepath.Base(filepath.Dir(view)) != viewArea || filepath.Base(filepath.Dir(tile)) == viewArea {
		t.Errorf("a view lies in %s and a tile in %s", view, tile)
	}
	if info, err := os.Stat(filepath.Dir(view)); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("the area of the views is not private: %v %v", info, err)
	}
	if apiErr := clearThumbnailCache(); apiErr != nil {
		t.Fatal(apiErr)
	}
	for _, file := range []string{view, tile} {
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Errorf("%s is still there after the cache was cleared", file)
		}
	}
}

func TestReducedJPEGIsNeverSmallerThanAsked(t *testing.T) {
	for _, size := range []int{128, 512, 1024, 1536, 2560, viewMaxSize} {
		for _, width := range []int{800, 2000, 3999, 6000, 12000} {
			reduce := jpegLowres(image.Config{Width: width, Height: width * 2 / 3}, size)
			if reduce > 0 && width>>reduce < size {
				t.Errorf("%d pixels reduced by %d leave less than %d", width, reduce, size)
			}
		}
	}
	if jpegLowres(image.Config{Width: 6000, Height: 4000}, 512) != 2 {
		t.Error("a large photo is read whole for a small tile")
	}
}

func TestViewAreaHasItsOwnLimits(t *testing.T) {
	normal := filepath.Join(t.TempDir(), "normal")
	if limits, largest := limitsOf(viewDir(normal)); limits != viewLimits || largest != maxViewPNG {
		t.Error("the views use the limits of the tiles")
	}
	if limits, largest := limitsOf(normal); limits != thumbnailLimits || largest != maxCachedPNG {
		t.Error("the tiles use the limits of the views")
	}
	if pngCap(thumbnailMaxSize) != maxCachedPNG || pngCap(thumbnailMaxSize+1) != maxViewPNG {
		t.Error("the largest PNG does not follow the size asked for")
	}
}
