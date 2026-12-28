// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func plainPNG(t *testing.T, w, h int, ink color.Color) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(ink), image.Point{}, draw.Src)
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func keep(t *testing.T, entry string, data []byte, meta map[string]string) {
	t.Helper()
	data, err := writePNGMetadata(data, meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := writePrivateFile(entry, data); err != nil {
		t.Fatal(err)
	}
}

// heavyPNG is small enough in pixels and too large in bytes: two bytes a
// colour, one pixel not opaque, nothing compressed.
func heavyPNG(t *testing.T, ink color.Color) []byte {
	t.Helper()
	img := image.NewNRGBA64(image.Rect(0, 0, thumbnailMaxSize, thumbnailMaxSize/2))
	draw.Draw(img, img.Bounds(), image.NewUniform(ink), image.Point{}, draw.Src)
	img.Set(0, 0, color.Transparent)
	var data bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.NoCompression}
	if err := encoder.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

// The source is blue and the larger thumbnail kept for it is red, so the
// colour of the answer tells which of them it was made from.
func TestRescaleReadsOnlyAValidLargerThumbnail(t *testing.T) {
	requireSandbox(t)
	red, blue := color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 255, A: 255}
	for _, test := range []struct {
		name string
		kept int
		harm func(t *testing.T, entry string, meta map[string]string)
		want color.NRGBA
	}{
		{"larger", 576, nil, red},
		{"of the largest size asked for", 1024, nil, red},
		{"wider than any size asked for", 576, func(t *testing.T, entry string, meta map[string]string) {
			keep(t, entry, plainPNG(t, thumbnailMaxSize+1, 512, red), meta)
		}, blue},
		{"over the byte cap", 576, func(t *testing.T, entry string, meta map[string]string) {
			data := heavyPNG(t, red)
			if len(data) <= maxCachedPNG {
				t.Fatalf("%d bytes are within the cap", len(data))
			}
			keep(t, entry, data, meta)
		}, blue},
		{"smaller is never blown up", 320, nil, blue},
		{"of another version of the file", 576, func(_ *testing.T, _ string, meta map[string]string) { meta["X-Ryofiles::MTimeNano"] = "1" }, blue},
		{"itself made from another", 576, func(_ *testing.T, _ string, meta map[string]string) { meta[rescaledMark] = "1" }, blue},
		{"readable by others", 576, func(t *testing.T, entry string, _ map[string]string) {
			if err := os.Chmod(entry, 0o644); err != nil {
				t.Fatal(err)
			}
		}, blue},
		{"cut short", 576, func(t *testing.T, entry string, _ map[string]string) {
			stat, err := os.Stat(entry)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Truncate(entry, stat.Size()-30); err != nil {
				t.Fatal(err)
			}
		}, blue},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
			source := filepath.Join(dir, "photo.png")
			if err := os.WriteFile(source, plainPNG(t, 2400, 1200, blue), 0o600); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(source)
			if err != nil {
				t.Fatal(err)
			}
			normal, _, apiErr := thumbnailDirs()
			if apiErr != nil {
				t.Fatal(apiErr)
			}
			meta := sourceMetadata(fileURI(source), info)
			entry, _ := cachePath(normal, thumbnailKey(source, test.kept, info.ModTime().UnixNano()))
			write := func() { keep(t, entry, plainPNG(t, test.kept, test.kept/2, red), meta) }
			write()
			if test.harm != nil {
				before := maps.Clone(meta)
				test.harm(t, entry, meta)
				if !maps.Equal(meta, before) {
					write()
				}
			}

			result, apiErr := thumbnailFor(source, 448)
			if apiErr != nil {
				t.Fatal(apiErr)
			}
			file, err := os.Open(result.File)
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			picture, err := png.Decode(file)
			if err != nil {
				t.Fatal(err)
			}
			if size := picture.Bounds().Size(); size != image.Pt(448, 224) {
				t.Errorf("size %v, want 448x224", size)
			}
			if got := color.NRGBAModel.Convert(picture.At(200, 100)); got != test.want {
				t.Errorf("made from the wrong picture: %v, want %v", got, test.want)
			}
		})
	}
}

// Dragging the size slider asks for one size after another. Each must come
// from the picture the source gave, never from the one made just before.
func TestRescaleNeverStartsFromARescaledThumbnail(t *testing.T) {
	requireSandbox(t)
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	source := filepath.Join(dir, "photo.png")
	if err := os.WriteFile(source, plainPNG(t, 2400, 1200, color.White), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{576, 448, 320} {
		result, apiErr := thumbnailFor(source, size)
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		info, err := os.Stat(source)
		if err != nil {
			t.Fatal(err)
		}
		normal, key := filepath.Dir(result.File), strings.TrimSuffix(filepath.Base(result.File), ".png")
		if _, original := readCachedPicture(normal, key, fileURI(source), info); original != (size == 576) {
			t.Errorf("%d can start another: %v", size, original)
		}
		if size == 320 {
			base := thumbnailKey(source, thumbnailSize, info.ModTime().UnixNano())
			if err := os.Remove(filepath.Join(normal, base+"-576.png")); err != nil {
				t.Fatal(err)
			}
			if _, ok := rescaledThumbnail(t.Context(), source, normal, base+"-256", fileURI(source), 256, info); ok {
				t.Error("256 was made from a rescaled thumbnail")
			}
		}
	}
}

// A small still is read as fast as a kept thumbnail, and gives a sharper one.
func TestASmallStillIsReadFromTheFile(t *testing.T) {
	red, blue := color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 255, A: 255}
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	source := filepath.Join(dir, "photo.png")
	if err := os.WriteFile(source, plainPNG(t, 800, 400, blue), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	normal, _, apiErr := thumbnailDirs()
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	entry, _ := cachePath(normal, thumbnailKey(source, 576, info.ModTime().UnixNano()))
	keep(t, entry, plainPNG(t, 576, 288, red), sourceMetadata(fileURI(source), info))

	result, apiErr := thumbnailFor(source, 448)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	file, err := os.Open(result.File)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	picture, err := png.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	if got := color.NRGBAModel.Convert(picture.At(200, 100)); got != blue {
		t.Errorf("made from the kept thumbnail: %v, want the file's %v", got, blue)
	}
}

// cancelledLater is cancelled when it is asked for the left-th time whether it is.
type cancelledLater struct {
	context.Context
	cancel context.CancelFunc
	left   atomic.Int32
}

func (c *cancelledLater) Err() error {
	if c.left.Add(-1) == 0 {
		c.cancel()
	}
	return c.Context.Err()
}

// stopped accepts both answers to a cancelled request: the decoder says it
// could not read what it was stopped from reading.
func stopped(apiErr *APIError) bool {
	return apiErr != nil && (apiErr.Code == errCancelled || apiErr.Code == errThumbnail)
}

func TestACancelledRescaleKeepsNothing(t *testing.T) {
	requireSandbox(t)
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	source := filepath.Join(dir, "photo.png")
	if err := os.WriteFile(source, plainPNG(t, 2400, 1200, color.White), 0o600); err != nil {
		t.Fatal(err)
	}
	original, apiErr := thumbnailFor(source, 576)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	normal, failed, apiErr := thumbnailDirs()
	if apiErr != nil || filepath.Dir(original.File) != normal {
		t.Fatal(apiErr, original.File)
	}
	key := thumbnailKey(source, 448, info.ModTime().UnixNano())
	nothingKept := func(t *testing.T, held int) {
		t.Helper()
		if _, err := os.Lstat(filepath.Join(normal, key+".png")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("an entry was left: %v", err)
		}
		if failRecorded(failed, key, fileURI(source), info) {
			t.Error("the file was recorded as one without a preview")
		}
		if len(goSlots) != held || len(sandboxSlots) != 0 {
			// one slot lost each time soon leaves the next request waiting for ever
			t.Fatalf("%d and %d slots held, want %d and 0", len(goSlots), len(sandboxSlots), held)
		}
		thumbnailFlights.Lock()
		defer thumbnailFlights.Unlock()
		if _, ok := thumbnailFlights.byKey[key]; ok {
			t.Error("a flight was left")
		}
	}

	t.Run("while it waits for a slot", func(t *testing.T) {
		holdSlots(t, goSlots, maxConcurrentGo)
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()
		if _, apiErr := thumbnailForContext(ctx, source, 448); !stopped(apiErr) {
			t.Fatalf("returned %v, want a request that was stopped", apiErr)
		}
		nothingKept(t, maxConcurrentGo)
	})

	// Cancelled one look later each time, until no look is left to cancel it.
	// What is cancelled goes on to the decoder, which takes its free slot or
	// not by chance, so each look is tried several times.
	looks := 1
	for cancelled := true; cancelled && looks < 20; {
		for try := 0; try < 8 && cancelled; try++ {
			ctx, cancel := context.WithCancel(t.Context())
			request := &cancelledLater{Context: ctx, cancel: cancel}
			request.left.Store(int32(looks))
			_, apiErr := thumbnailForContext(request, source, 448)
			cancel()
			if cancelled = request.left.Load() <= 0; !cancelled {
				if apiErr != nil {
					t.Fatal(apiErr)
				}
				continue
			}
			if !stopped(apiErr) {
				t.Fatalf("cancelled at look %d, returned %v", looks, apiErr)
			}
			nothingKept(t, 0)
		}
		if cancelled {
			looks++
		}
	}
	// before the flight, once the picture is read and once it is made anew
	if looks < 4 {
		t.Errorf("the request was looked at %d times, want 3", looks-1)
	}
	if len(goSlots) != 0 {
		t.Errorf("a finished rescale holds %d slots", len(goSlots))
	}
	if _, fromSource := readCachedPicture(normal, key, fileURI(source), info); fromSource {
		t.Error("the loop never went the way of a rescale")
	}
}

func TestAPageIsNeverRescaled(t *testing.T) {
	for name, want := range map[string]bool{"photo.png": true, "film.mp4": true, "paper.pdf": false} {
		dir := t.TempDir()
		t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
		source := filepath.Join(dir, name)
		if err := os.WriteFile(source, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(source)
		if err != nil {
			t.Fatal(err)
		}
		normal, _, apiErr := thumbnailDirs()
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		key := func(size int) string { return thumbnailKey(source, size, info.ModTime().UnixNano()) }
		if _, apiErr := writeThumbnail(plainPNG(t, 576, 288, color.White), normal, key(576), fileURI(source), info, false); apiErr != nil {
			t.Fatal(apiErr)
		}
		if _, got := rescaledThumbnail(t.Context(), source, normal, key(448), fileURI(source), 448, info); got != want {
			t.Errorf("%s rescaled: %v, want %v", name, got, want)
		}
	}
}

func TestLargerNamesTheEntriesOfTheSameSourceLargestFirst(t *testing.T) {
	index := newCacheIndex(t.TempDir(), thumbnailLimits)
	for _, key := range []string{"aa", "aa-256", "aa-576", "aa-1024", "aa-odd", "bb-480"} {
		index.touch(key, 1)
	}
	for size, want := range map[int][]string{128: {"aa-1024", "aa-576", "aa-256"}, 448: {"aa-1024", "aa-576"}, 576: {"aa-1024"}, 1024: {}} {
		if got := index.larger("aa", size); !slices.Equal(got, want) {
			t.Errorf("larger than %d: %q, want %q", size, got, want)
		}
	}
}
