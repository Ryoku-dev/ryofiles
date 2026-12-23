// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	// mediaMaxDimension rejects absurd header values from a hostile file
	// before they reach the UI.
	mediaMaxDimension = 1 << 20
	// mediaMaxDuration bounds the reported seconds to one leap year.
	mediaMaxDuration = 366 * 24 * 3600
)

// mediaInfoForContext returns preview metadata for one path. A directory or a
// kind without media metadata succeeds with zero values; only an unreadable
// path or a cancelled request fails. Decoder failures also leave the unknown
// fields at zero instead of failing the whole reply, so a damaged file never
// hides the rest of the preview pane.
func mediaInfoForContext(ctx context.Context, path string) (MediaInfoResult, *APIError) {
	if ctx.Err() != nil {
		return MediaInfoResult{}, apiError(errCancelled, msgCancelled)
	}
	clean, pathErr := expandPath(path)
	if pathErr != nil {
		return MediaInfoResult{}, pathErr
	}
	info, err := os.Stat(clean)
	if err != nil {
		return MediaInfoResult{}, apiError(errBadSource, msgBadSource)
	}
	result := MediaInfoResult{Path: clean, Exif: ExifInfo{Orientation: 1}}
	if info.IsDir() {
		return result, nil
	}
	if !info.Mode().IsRegular() {
		return MediaInfoResult{}, apiError(errBadSource, msgBadSource)
	}

	file, openedInfo, openErr := openSource(clean)
	if openErr != nil {
		return MediaInfoResult{}, apiError(errBadSource, msgBadSource)
	}
	var signature [12]byte
	n, _ := file.Read(signature[:])
	kind := kindByExtension[strings.ToLower(filepath.Ext(clean))]
	if format, ok := stillFormatMatches(clean, signature[:], n, stillUnknown); ok && format == stillJPEG {
		result.Exif = exifInfo(file, openedInfo.Size())
	}
	file.Close()

	if kind == KindImage {
		_, config, _ := probeStill(clean, openedInfo, signature[:], n)
		result.Width = clampDimension(config.Width)
		result.Height = clampDimension(config.Height)
	}

	wantDimensions := kind == KindImage || kind == KindVideo
	needProbe := kind == KindVideo || kind == KindAudio
	if kind == KindImage && (result.Width == 0 || result.Height == 0) {
		needProbe = true
	}
	if needProbe {
		width, height, duration := probeMedia(ctx, clean, wantDimensions)
		if wantDimensions && result.Width == 0 && result.Height == 0 {
			result.Width, result.Height = width, height
		}
		if kind == KindVideo || kind == KindAudio {
			result.Duration = duration
		}
	}
	if ctx.Err() != nil {
		return MediaInfoResult{}, apiError(errCancelled, msgCancelled)
	}
	return result, nil
}

// clampDimension rejects zero, negative and absurd header values.
func clampDimension(value int) int {
	if value <= 0 || value > mediaMaxDimension {
		return 0
	}
	return value
}

// clampDimensionFloat converts ffprobe's number field with the same bounds.
func clampDimensionFloat(value float64) int {
	if math.IsNaN(value) || math.IsInf(value, 0) || value < 1 || value > mediaMaxDimension {
		return 0
	}
	return int(value)
}

// sanitizeDuration keeps a finite, non-negative duration inside the cap and
// rounds it to milliseconds so the wire reply stays short.
func sanitizeDuration(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) || value <= 0 || value > mediaMaxDuration {
		return 0
	}
	return math.Round(value*1000) / 1000
}

// probeNumber accepts the string and number forms ffprobe uses across
// versions and leaves a missing or "N/A" field at zero.
type probeNumber struct {
	value float64
	set   bool
}

func (n *probeNumber) UnmarshalJSON(data []byte) error {
	text := strings.Trim(string(data), "\" ")
	if text == "" || text == "N/A" || text == "null" {
		return nil
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return nil
	}
	n.value = value
	n.set = true
	return nil
}

func (n probeNumber) float() float64 {
	if !n.set {
		return 0
	}
	return n.value
}

type probeResult struct {
	Streams []struct {
		CodecType string      `json:"codec_type"`
		Width     probeNumber `json:"width"`
		Height    probeNumber `json:"height"`
		Duration  probeNumber `json:"duration"`
	} `json:"streams"`
	Format struct {
		Duration probeNumber `json:"duration"`
	} `json:"format"`
}

// probeMedia asks the sandboxed ffprobe for container duration and the first
// video stream's dimensions. It is only called for media kinds; any sandbox
// or decoder failure returns zero values, never an unsandboxed fallback.
func probeMedia(ctx context.Context, source string, wantDimensions bool) (int, int, float64) {
	if err := sandboxReady("ffprobe"); err != nil {
		return 0, 0, 0
	}
	normal, _, dirErr := thumbnailDirs()
	if dirErr != nil {
		return 0, 0, 0
	}
	if !acquireSlot(ctx, sandboxSlots) {
		return 0, 0, 0
	}
	defer func() { <-sandboxSlots }()
	out, err := os.MkdirTemp(normal, ".probe-")
	if err != nil {
		return 0, 0, 0
	}
	defer os.RemoveAll(out)

	probeCtx, cancel := context.WithTimeout(ctx, thumbnailTimeout)
	defer cancel()
	args := []string{
		"-v", "error", "-print_format", "json",
		"-show_entries", "format=duration:stream=codec_type,width,height,duration",
		"-o", "/out/meta.json", "/in",
	}
	command, cmdErr := sandboxCommand(probeCtx, "ffprobe", args, source, out, maxCachedPNG)
	if cmdErr != nil {
		return 0, 0, 0
	}
	if runErr := runSandbox(command); runErr != nil {
		return 0, 0, 0
	}
	data, readErr := readRendered(filepath.Join(out, "meta.json"), maxCachedPNG)
	if readErr != nil {
		return 0, 0, 0
	}
	var parsed probeResult
	if jsonErr := json.Unmarshal(data, &parsed); jsonErr != nil {
		return 0, 0, 0
	}

	width, height := 0, 0
	if wantDimensions {
		for _, stream := range parsed.Streams {
			if stream.CodecType != "video" {
				continue
			}
			w := clampDimensionFloat(stream.Width.float())
			h := clampDimensionFloat(stream.Height.float())
			if w > 0 && h > 0 {
				width, height = w, h
				break
			}
		}
	}
	duration := sanitizeDuration(parsed.Format.Duration.float())
	if duration <= 0 {
		for _, stream := range parsed.Streams {
			if d := sanitizeDuration(stream.Duration.float()); d > duration {
				duration = d
			}
		}
	}
	return width, height, duration
}
