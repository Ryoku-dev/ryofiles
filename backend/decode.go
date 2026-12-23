// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/image/bmp"
	"golang.org/x/image/webp"
)

// The in-process still decoders are a deliberate, fixed exception to the
// sandbox rule. They are pure Go and memory safe by construction, so a crafted
// file cannot escape them the way it could a C decoder. The caps below bound
// the two things they can still do: allocate and take time.
const (
	// stillMaxFileBytes is the largest source file handed to a Go decoder.
	stillMaxFileBytes = 64 << 20
	// stillMaxPixels is the decoded pixel cap for PNG, GIF, BMP and WebP.
	// Measured on wallpapers: Go wins below this and ffmpeg wins above it.
	stillMaxPixels = 2 << 20
	// stillMaxJPEGPixels is lower because Go's JPEG decoder loses to ffmpeg
	// above roughly one megapixel. Small photos still avoid process startup.
	stillMaxJPEGPixels = 1 << 20
)

// stillFormat is a still image family the backend can decode itself.
type stillFormat int

const (
	stillUnknown stillFormat = iota
	stillPNG
	stillJPEG
	stillGIF
	stillBMP
	stillWebP
)

var (
	errStillFormat   = errors.New("unsupported still format")
	errStillTooLarge = errors.New("still image is too large to decode in process")
)

// stillFormats is the single table of extensions the Go still decoders
// handle. The extension only picks the decoder; the magic is checked too.
var stillFormats = map[string]stillFormat{
	".png":  stillPNG,
	".jpg":  stillJPEG,
	".jpeg": stillJPEG,
	".gif":  stillGIF,
	".bmp":  stillBMP,
	".webp": stillWebP,
}

func stillFormatForExt(ext string) (stillFormat, bool) {
	format, ok := stillFormats[strings.ToLower(ext)]
	return format, ok
}

// stillExt reports whether an extension belongs to a family the Go decoders
// handle.
func stillExt(ext string) bool {
	_, ok := stillFormatForExt(ext)
	return ok
}

// stillFormatMatches detects the format from the extension and the leading
// bytes. When want is not stillUnknown it also requires that format, so the
// second pass in decodeStill rejects a file swapped since the route choice.
func stillFormatMatches(path string, signature []byte, n int, want stillFormat) (stillFormat, bool) {
	format, ok := stillFormatFor(path, signature, n)
	if !ok || (want != stillUnknown && format != want) {
		return stillUnknown, false
	}
	return format, true
}

// stillFormatFor matches an extension against the documented leading bytes.
// It returns false on a mismatch, so a renamed file never reaches a decoder
// chosen only by its name.
func stillFormatFor(path string, signature []byte, n int) (stillFormat, bool) {
	format, ok := stillFormatForExt(filepath.Ext(path))
	if !ok {
		return stillUnknown, false
	}
	has := func(prefix []byte) bool {
		return n >= len(prefix) && bytes.Equal(signature[:len(prefix)], prefix)
	}
	switch format {
	case stillPNG:
		if has(pngSignature) {
			return stillPNG, true
		}
	case stillJPEG:
		if has(jpegMagic) {
			return stillJPEG, true
		}
	case stillGIF:
		if has(gif87aMagic) || has(gif89aMagic) {
			return stillGIF, true
		}
	case stillBMP:
		if has(bmpMagic) {
			return stillBMP, true
		}
	case stillWebP:
		if n >= 12 && has(riffMagic) && bytes.Equal(signature[8:12], webpMagic) {
			return stillWebP, true
		}
	}
	return stillUnknown, false
}

// openStillSource opens a source for an in-process decode and enforces the
// file cap on both the stat we already had and the opened handle, because the
// file can grow between the two. The caller closes it.
func openStillSource(source string, info os.FileInfo) (*os.File, os.FileInfo, error) {
	if info.Size() > stillMaxFileBytes {
		return nil, nil, errStillTooLarge
	}
	file, stat, err := openSource(source)
	if err != nil {
		return nil, nil, err
	}
	if stat.Size() > stillMaxFileBytes {
		file.Close()
		return nil, nil, errStillTooLarge
	}
	return file, stat, nil
}

// stillConfigInProcess applies the per-format pixel cap to a decoded header.
func stillConfigInProcess(format stillFormat, config image.Config) bool {
	return stillConfigFits(config, stillPixelLimit(format))
}

// probeStill returns the detected format and header even when the file does
// not fit the in-process caps, so the caller can still choose a sandbox
// option (lowres for a large JPEG). ok is true only when Go can decode it.
func probeStill(source string, info os.FileInfo, signature []byte, n int) (stillFormat, image.Config, bool) {
	format, ok := stillFormatMatches(source, signature, n, stillUnknown)
	if !ok {
		return stillUnknown, image.Config{}, false
	}
	file, stat, err := openStillSource(source, info)
	if err != nil {
		return format, image.Config{}, false
	}
	defer file.Close()
	if format == stillWebP && webpAnimated(file, stat.Size()) {
		return format, image.Config{}, false
	}
	config, err := stillDecodeConfig(format, io.LimitReader(file, stillMaxFileBytes))
	if err != nil {
		return format, image.Config{}, false
	}
	return format, config, stillConfigInProcess(format, config)
}

// stillPixelLimit returns the pixel cap for one format. JPEG has its own,
// lower cap because Go's JPEG decoder loses to ffmpeg above roughly one
// megapixel, so a larger JPEG is better served by the sandbox.
func stillPixelLimit(format stillFormat) int64 {
	if format == stillJPEG {
		return stillMaxJPEGPixels
	}
	return stillMaxPixels
}

// stillConfigFits bounds the pixel count before a decoder allocates anything.
func stillConfigFits(config image.Config, limit int64) bool {
	if config.Width <= 0 || config.Height <= 0 {
		return false
	}
	w, h := int64(config.Width), int64(config.Height)
	if w > limit || h > limit {
		return false
	}
	return w*h <= limit
}

// stillDecodeConfig reads only the image header.
func stillDecodeConfig(format stillFormat, r io.Reader) (image.Config, error) {
	switch format {
	case stillPNG:
		return png.DecodeConfig(r)
	case stillJPEG:
		return jpeg.DecodeConfig(r)
	case stillGIF:
		return gif.DecodeConfig(r)
	case stillBMP:
		return bmp.DecodeConfig(r)
	case stillWebP:
		return webp.DecodeConfig(r)
	default:
		return image.Config{}, errStillFormat
	}
}

// stillDecode runs the chosen pure Go decoder. The caller wraps it in
// safeDecode so a decoder panic becomes a normal thumbnail failure.
func stillDecode(format stillFormat, r io.Reader) (image.Image, error) {
	switch format {
	case stillPNG:
		return png.Decode(r)
	case stillJPEG:
		return jpeg.Decode(r)
	case stillGIF:
		return gif.Decode(r)
	case stillBMP:
		return bmp.Decode(r)
	case stillWebP:
		return webp.Decode(r)
	default:
		return nil, errStillFormat
	}
}

// safeDecode turns a decoder panic into an error. The Go image decoders are
// not expected to panic, but this is cheap insurance for hostile input.
func safeDecode(decode func() (image.Image, error)) (img image.Image, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			img = nil
			err = errors.New("image decoder panicked")
		}
	}()
	return decode()
}

// contextReader stops a long in-process decode when its request is cancelled.
// The Go decoders do not take a context, so this is the only place that can
// interrupt them; without it a cancel would wait for the whole file.
type contextReader struct {
	ctx  context.Context
	read io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.read.Read(p)
}

// decodeStill decodes one still image in process and returns a PNG sized for
// the cache. It checks the format and caps again because the file can change
// between the route decision and this call.
func decodeStill(ctx context.Context, source string, info os.FileInfo, size int, format stillFormat) ([]byte, error) {
	file, stat, err := openStillSource(source, info)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var signature [12]byte
	n, _ := io.ReadFull(file, signature[:])
	if _, ok := stillFormatMatches(source, signature[:], n, format); !ok {
		return nil, errStillFormat
	}
	if format == stillWebP && webpAnimated(file, stat.Size()) {
		return nil, errStillFormat
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	config, err := stillDecodeConfig(format, contextReader{ctx, io.LimitReader(file, stillMaxFileBytes)})
	if err != nil {
		return nil, err
	}
	if !stillConfigInProcess(format, config) {
		return nil, errStillTooLarge
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	orientation := 1
	if format == stillJPEG {
		orientation = exifOrientation(file, stat.Size())
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	decoded, err := safeDecode(func() (image.Image, error) {
		return stillDecode(format, contextReader{ctx, io.LimitReader(file, stillMaxFileBytes)})
	})
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// The scale and orient step reads every pixel, so a decoder that returned
	// odd bounds is caught here too, not only in the decode call.
	out, err := safeDecode(func() (image.Image, error) {
		return thumbnailImage(decoded, size, orientation), nil
	})
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&buf, out); err != nil {
		return nil, err
	}
	if int64(buf.Len()) > pngCap(size) {
		return nil, fmt.Errorf("encoded thumbnail is too large")
	}
	return buf.Bytes(), nil
}

// webpAnimated reports whether a WebP file carries an animation. The Go
// decoder ignores the VP8X animation flag and fails on the ANMF frames, so
// these files go to the sandbox instead.
func webpAnimated(r io.ReaderAt, size int64) bool {
	var header [12]byte
	if _, err := r.ReadAt(header[:], 0); err != nil {
		return false
	}
	if !bytes.Equal(header[0:4], riffMagic) || !bytes.Equal(header[8:12], webpMagic) {
		return false
	}
	for offset := int64(12); offset+8 <= size; {
		var chunk [8]byte
		if _, err := r.ReadAt(chunk[:], offset); err != nil {
			return false
		}
		length := int64(binary.LittleEndian.Uint32(chunk[4:8]))
		if length < 0 || offset+8+length > size {
			return false
		}
		if string(chunk[0:4]) == "VP8X" && length >= 10 {
			var flags [1]byte
			if _, err := r.ReadAt(flags[:], offset+8); err != nil {
				return false
			}
			return flags[0]&0x02 != 0
		}
		offset += 8 + length + (length & 1)
	}
	return false
}
