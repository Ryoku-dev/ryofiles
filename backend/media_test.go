// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func writeTestPNG(t *testing.T, path string, width, height int) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestMediaInfoStillImage(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	source := filepath.Join(dir, "photo.png")
	writeTestPNG(t, source, 40, 30)

	info, apiErr := mediaInfoForContext(context.Background(), source)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if info.Path != source || info.Width != 40 || info.Height != 30 || info.Duration != 0 {
		t.Fatalf("info = %+v", info)
	}
	if info.Exif.Orientation != 1 || info.Exif.Make != "" || info.Exif.Model != "" || info.Exif.Date != "" {
		t.Fatalf("exif = %+v", info.Exif)
	}
}

func TestMediaInfoJPEGExif(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	source := filepath.Join(dir, "photo.jpg")
	tiff := tiffWithExif(binary.LittleEndian, "Canon", "EOS R5", "2026:01:02 03:04:05", "2025:12:31 23:59:58", 6)
	if err := os.WriteFile(source, appendAPP1(seedJPEG(), tiff), 0o600); err != nil {
		t.Fatal(err)
	}

	info, apiErr := mediaInfoForContext(context.Background(), source)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if info.Width != 2 || info.Height != 2 || info.Exif.Make != "Canon" ||
		info.Exif.Model != "EOS R5" || info.Exif.Date != "2025:12:31 23:59:58" ||
		info.Exif.Orientation != 6 {
		t.Fatalf("info = %+v", info)
	}
}

func TestMediaInfoPlainAndDirectoryAndMissing(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	text := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(text, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, apiErr := mediaInfoForContext(context.Background(), text)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if info.Width != 0 || info.Height != 0 || info.Duration != 0 || info.Exif.Orientation != 1 {
		t.Fatalf("text info = %+v", info)
	}

	folder, apiErr := mediaInfoForContext(context.Background(), dir)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if folder.Path != dir || folder.Width != 0 || folder.Duration != 0 {
		t.Fatalf("folder info = %+v", folder)
	}

	if _, apiErr := mediaInfoForContext(context.Background(), filepath.Join(dir, "missing.mp4")); apiErr == nil ||
		apiErr.Code != errBadSource {
		t.Fatalf("missing error = %+v", apiErr)
	}
}

func TestMediaInfoCorruptMediaHasNoInventedFields(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	if err := sandboxReady("ffprobe"); err != nil {
		t.Skipf("sandbox not available: %v", err)
	}
	source := filepath.Join(dir, "broken.mp4")
	if err := os.WriteFile(source, []byte("not a video"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, apiErr := mediaInfoForContext(context.Background(), source)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if info.Width != 0 || info.Height != 0 || info.Duration != 0 {
		t.Fatalf("broken media info = %+v", info)
	}
}

func TestMediaInfoProbesVideoAndAudio(t *testing.T) {
	if err := sandboxReady("ffprobe"); err != nil {
		t.Skipf("sandbox not available: %v", err)
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))

	video := filepath.Join(dir, "clip.mp4")
	cmd := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-y", "-f", "lavfi",
		"-i", "color=c=blue:s=160x90:d=2", "-c:v", "mpeg4", video)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("ffmpeg fixture failed: %v\n%s", err, out)
	}
	info, apiErr := mediaInfoForContext(context.Background(), video)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if info.Width != 160 || info.Height != 90 {
		args := []string{
			"-v", "error", "-print_format", "json",
			"-show_entries", "format=duration:stream=codec_type,width,height,duration",
			"-o", "/out/meta.json", "/in",
		}
		output, probeErr := sandboxCommandOutput(t, "ffprobe", args, video)
		t.Fatalf("video dimensions = %dx%d, want 160x90; ffprobe: %v\n%s", info.Width, info.Height, probeErr, output)
	}
	if info.Duration < 1.5 || info.Duration > 2.5 {
		t.Fatalf("video duration = %v, want about 2", info.Duration)
	}

	audio := filepath.Join(dir, "tone.wav")
	cmd = exec.Command("ffmpeg", "-nostdin", "-v", "error", "-y", "-f", "lavfi",
		"-i", "sine=frequency=440:duration=1", "-c:a", "pcm_s16le", audio)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("ffmpeg audio fixture failed: %v\n%s", err, out)
	}
	info, apiErr = mediaInfoForContext(context.Background(), audio)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if info.Width != 0 || info.Height != 0 {
		t.Fatalf("audio dimensions = %dx%d, want none", info.Width, info.Height)
	}
	if info.Duration < 0.8 || info.Duration > 1.3 {
		t.Fatalf("audio duration = %v, want about 1", info.Duration)
	}
}

func TestMediaInfoHandler(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	source := filepath.Join(dir, "photo.png")
	writeTestPNG(t, source, 12, 8)
	result, apiErr := Handle(Request{Cmd: "mediaInfo", Path: source})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	info, ok := result.(MediaInfoResult)
	if !ok || info.Width != 12 || info.Height != 8 {
		t.Fatalf("handler result = %#v", result)
	}
}

func TestSanitizeDuration(t *testing.T) {
	for _, tc := range []struct {
		in   float64
		want float64
	}{
		{0, 0}, {-1, 0}, {1.23456, 1.235}, {1e12, 0},
	} {
		if got := sanitizeDuration(tc.in); got != tc.want {
			t.Errorf("sanitizeDuration(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
	if clampDimensionFloat(0) != 0 || clampDimensionFloat(-3) != 0 ||
		clampDimensionFloat(1<<21) != 0 || clampDimensionFloat(1920) != 1920 {
		t.Fatal("dimension clamp is wrong")
	}
}
