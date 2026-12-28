// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/image/draw"
	"golang.org/x/sys/unix"
)

const (
	shrinkLongestMin = 16
	shrinkLongestMax = 8192
	shrinkQualityMin = 40
	shrinkQualityMax = 95
	// A picture of more pixels than this is refused, whatever its file size.
	shrinkMaxPixels = 64 << 20
	shrinkTimeout   = 2 * time.Minute
)

// shrinkPicture makes a smaller copy of a picture beside it: "photo 1920.jpg".
// The first one stays as it was. A picture that is small enough gets a copy at
// its own size, never a blown up one. The copy holds no place, camera or colour
// profile data, since nothing is copied across but the pixels. The decoders are
// the ones the previews use: the Go ones inside their caps, else the sandbox.
func shrinkPicture(ctx context.Context, path string, longest, quality int) (string, *APIError) {
	if longest < shrinkLongestMin || longest > shrinkLongestMax || quality < shrinkQualityMin || quality > shrinkQualityMax {
		return "", apiError(errBadRequest, msgShrinkOptions)
	}
	clean, pathErr := expandTargetPath(path)
	if pathErr != nil {
		return "", pathErr
	}
	ctx, cancel := context.WithTimeout(ctx, shrinkTimeout)
	defer cancel()

	// Never through a link: the last part is opened without following one.
	file, err := os.OpenFile(clean, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		if errors.Is(err, unix.ENOENT) {
			return "", apiError(errBadSource, msgSourceGone)
		}
		return "", apiError(errBadSource, msgBadSource)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", apiError(errBadSource, msgBadSource)
	}
	if info.Size() > stillMaxFileBytes {
		return "", apiError(errBadSource, msgShrinkLarge)
	}
	var signature [12]byte
	n, _ := io.ReadFull(file, signature[:])
	format, ok := stillFormatMatches(clean, signature[:], n, stillUnknown)
	if !ok || format == stillWebP && webpAnimated(file, info.Size()) {
		return "", apiError(errUnsupported, msgShrinkKind)
	}
	config, err := stillConfigOf(file, format, ctx)
	if err != nil {
		return "", shrinkStopped(ctx)
	}
	if config.Width < 1 || config.Height < 1 || config.Width > mediaMaxDimension || config.Height > mediaMaxDimension ||
		int64(config.Width)*int64(config.Height) > shrinkMaxPixels {
		return "", apiError(errBadSource, msgShrinkLarge)
	}
	orientation := 1
	if format == stillJPEG {
		if !jpegWhole(io.NewSectionReader(file, 0, info.Size())) {
			return "", shrinkStopped(ctx)
		}
		orientation = exifOrientation(file, info.Size())
	}
	wide, high := fitThumbnail(config.Width, config.Height, longest)

	var decoded image.Image
	var decodeErr *APIError
	if stillConfigInProcess(format, config) {
		decoded, decodeErr = shrinkInProcess(ctx, file, format, wide, high)
	} else {
		decoded, decodeErr = shrinkInSandbox(ctx, clean, format, config, max(wide, high))
	}
	if decodeErr != nil {
		return "", decodeErr
	}
	picture := orientImage(decoded, orientation)

	// the same picture in the kind that keeps it: see-through parts want PNG
	asPNG := format != stillJPEG && !opaqueImage(picture)
	var encoded bytes.Buffer
	if asPNG {
		err = (&png.Encoder{CompressionLevel: png.DefaultCompression}).Encode(&encoded, picture)
	} else {
		err = jpeg.Encode(&encoded, picture, &jpeg.Options{Quality: quality})
	}
	if err != nil || ctx.Err() != nil {
		return "", shrinkStopped(ctx)
	}
	ending := ".jpg"
	if asPNG {
		ending = ".png"
	}
	return shrinkWrite(ctx, clean, file, info, longest, ending, encoded.Bytes())
}

// shrinkStopped says cancelled when the reader stopped it, and failed otherwise.
func shrinkStopped(ctx context.Context) *APIError {
	if ctx.Err() != nil {
		return apiError(errCancelled, msgCancelled)
	}
	return apiError(errBadSource, msgCouldNotRead)
}

func stillConfigOf(file *os.File, format stillFormat, ctx context.Context) (image.Config, error) {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return image.Config{}, err
	}
	return stillDecodeConfig(format, contextReader{ctx, io.LimitReader(file, stillMaxFileBytes)})
}

// shrinkInProcess decodes a small still with Go's own memory safe decoders and
// scales it, the way the previews do.
func shrinkInProcess(ctx context.Context, file *os.File, format stillFormat, wide, high int) (image.Image, *APIError) {
	if !acquireSlot(ctx, goSlots) {
		return nil, apiError(errCancelled, msgCancelled)
	}
	defer func() { <-goSlots }()
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, apiError(errBadSource, msgCouldNotRead)
	}
	decoded, err := safeDecode(func() (image.Image, error) {
		return stillDecode(format, contextReader{ctx, io.LimitReader(file, stillMaxFileBytes)})
	})
	if err != nil || ctx.Err() != nil {
		return nil, shrinkStopped(ctx)
	}
	return shrinkScale(decoded, wide, high), nil
}

// shrinkScale fits a picture into wide by high, or leaves it when that is its size.
func shrinkScale(src image.Image, wide, high int) image.Image {
	bounds := src.Bounds()
	if bounds.Dx() == wide && bounds.Dy() == high {
		return src
	}
	dst := image.NewNRGBA(image.Rect(0, 0, wide, high))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, bounds, draw.Src, nil)
	return dst
}

// jpegWhole is false for a JPEG that was cut short, a download that broke off
// for one: the decoder fills in the rest with grey and calls it done. The end
// mark is looked for behind the first scan, since a thumbnail in the head has
// one of its own, and a phone may have put a film behind the picture.
func jpegWhole(data io.Reader) bool {
	in := bufio.NewReaderSize(data, 256<<10)
	scan := false
	for {
		sign, err := in.ReadByte()
		if err != nil {
			return false
		}
		if sign != 0xFF {
			continue
		}
		for sign == 0xFF && err == nil {
			sign, err = in.ReadByte()
		}
		switch {
		case err != nil:
			return false
		case scan && sign == 0xD9:
			return true
		case scan || sign == 0xD8 || sign <= 0x01:
			continue
		}
		scan = sign == 0xDA
		var length [2]byte
		if _, err := io.ReadFull(in, length[:]); err != nil {
			return false
		}
		if _, err := in.Discard(max(0, int(binary.BigEndian.Uint16(length[:]))-2)); err != nil {
			return false
		}
	}
}

// shrinkArgs is the picture decoder's argument list: as the previews have it,
// but not turned, since the turn is done here from the picture's own tag.
func shrinkArgs(size, lowres int) []string {
	args := []string{"-nostdin", "-v", "error", "-y", "-noautorotate"}
	if lowres > 0 {
		args = append(args, "-lowres", strconv.Itoa(lowres))
	}
	scale := "scale=w='min(" + strconv.Itoa(size) + ",iw)':h='min(" + strconv.Itoa(size) + ",ih)':force_original_aspect_ratio=decrease"
	return append(args, "-i", "/in", "-threads", "1", "-filter_threads", "1", "-frames:v", "1", "-vf", scale,
		"-compression_level", "1", "-update", "1", "-f", "image2", "/out/thumb.png")
}

// shrinkInSandbox decodes a large picture where nothing can reach the files
// or the network, asked for no more than the size it is to get. What the
// sandbox hands back is a PNG of at most viewMaxSize, which Go decodes in full.
func shrinkInSandbox(ctx context.Context, source string, format stillFormat, config image.Config, size int) (image.Image, *APIError) {
	if size > viewMaxSize {
		return nil, apiError(errBadSource, msgShrinkLarge)
	}
	if !acquireSlot(ctx, sandboxSlots) {
		return nil, apiError(errCancelled, msgCancelled)
	}
	defer func() { <-sandboxSlots }()
	normal, _, dirErr := thumbnailDirs()
	if dirErr != nil {
		return nil, dirErr
	}
	out, err := os.MkdirTemp(normal, ".shrink-")
	if err != nil {
		return nil, apiError(errCache, msgCacheFailed)
	}
	defer os.RemoveAll(out)
	lowres := 0
	if format == stillJPEG {
		lowres = jpegLowres(config, size)
	}
	command, err := sandboxCommand(ctx, "ffmpeg", shrinkArgs(size, lowres), source, out, maxViewPNG)
	if err != nil {
		return nil, apiError(errSandbox, msgSandbox)
	}
	if err := runSandbox(command); err != nil {
		return nil, shrinkStopped(ctx)
	}
	data, err := readRendered(filepath.Join(out, "thumb.png"), maxViewPNG)
	if err != nil || !bytes.HasPrefix(data, pngSignature) {
		return nil, apiError(errThumbnail, msgNoRender)
	}
	header, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || header.Width > size || header.Height > size || header.Width < 1 || header.Height < 1 {
		return nil, apiError(errThumbnail, msgInvalidPreview)
	}
	decoded, err := safeDecode(func() (image.Image, error) { return png.Decode(bytes.NewReader(data)) })
	if err != nil {
		return nil, apiError(errThumbnail, msgInvalidPreview)
	}
	return decoded, nil
}

// opaqueImage is true when no part of a picture lets the page behind it show.
func opaqueImage(picture image.Image) bool {
	whole, ok := picture.(interface{ Opaque() bool })
	return ok && whole.Opaque()
}

// shrinkWrite puts the new picture beside the old one: under a name of its own,
// complete or not there at all, never over something. It has the old one's date
// and access, as a copy would.
func shrinkWrite(ctx context.Context, source string, from *os.File, info os.FileInfo, longest int, ending string, data []byte) (string, *APIError) {
	// the folder may be reached through a link, as Pictures on another disk is
	beside, err := filepath.EvalSymlinks(filepath.Dir(source))
	if err != nil {
		return "", apiError(errBadSource, msgBadSource)
	}
	root, folder, apiErr := openDestinationFolder(beside)
	if apiErr != nil {
		return "", apiErr
	}
	defer root.Close()
	base := filepath.Base(source)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if stem == "" {
		stem = "picture"
	}
	name := trimNameBytes(stem, maxNameBytes-len(ending)-12) + " " + strconv.Itoa(longest) + ending
	if _, err := root.Lstat(name); err == nil {
		if name, apiErr = freeName(root, name); apiErr != nil {
			return "", apiErr
		}
	} else if !os.IsNotExist(err) {
		return "", apiError(errBadTarget, msgCannotCheck)
	}

	allowed, err := rightsBeside(root, from)
	if err != nil {
		return "", shrinkWriteError(err)
	}
	stage := stagePrefix + rand.Text()
	out, err := root.OpenFile(stage, os.O_WRONLY|os.O_CREATE|os.O_EXCL|unix.O_NOFOLLOW, 0o600)
	if err != nil {
		return "", shrinkWriteError(err)
	}
	defer root.Remove(stage)
	buffered := bufio.NewWriterSize(out, 256<<10)
	_, err = buffered.Write(data)
	if err == nil {
		err = buffered.Flush()
	}
	if err == nil {
		allowed.give(int(out.Fd()))
		err = out.Sync()
	}
	if err := errors.Join(err, out.Close()); err != nil {
		return "", shrinkWriteError(err)
	}
	if ctx.Err() != nil {
		return "", apiError(errCancelled, msgCancelled)
	}
	_ = root.Chtimes(stage, info.ModTime(), info.ModTime())
	landed, err := land(folder, stage, root, folder, name)
	if err != nil {
		return "", shrinkWriteError(err)
	}
	return filepath.Join(folder, landed), nil
}

// shrinkWriteError names why the new picture could not be written: a folder
// that is read only is not one that is full.
func shrinkWriteError(err error) *APIError {
	if errors.Is(err, unix.EROFS) {
		return apiError(errOperation, msgReadOnly)
	}
	return classifyOpError(err)
}
