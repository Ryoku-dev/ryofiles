// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"image"
	"io"
	"os"
	"syscall"
)

const (
	// One request holds what a window shows and a little more, so that the
	// first rows never wait for a folder of thousands.
	shapesMaxPaths = 256
	// A header that needs more than this is not worth waiting for.
	shapesMaxHeader = 1 << 20
)

// Shape is the size a picture is shown at. Zero means nobody could tell from
// its header, and the caller picks a shape of its own.
type Shape struct {
	Path   string `json:"path"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// ShapesResult is the reply to shapes, in the order that was asked for.
type ShapesResult struct {
	Shapes []Shape `json:"shapes"`
}

// pictureShapes reads the size of pictures from their headers, so that a row
// of them can be laid out before any is decoded. Only the pure Go decoders
// look at the bytes, and none of them reaches the pixels.
func pictureShapes(ctx context.Context, paths []string) (ShapesResult, *APIError) {
	if len(paths) == 0 {
		return ShapesResult{}, apiError(errBadRequest, msgNoPaths)
	}
	if len(paths) > shapesMaxPaths {
		return ShapesResult{}, apiError(errBadRequest, msgTooManyPaths)
	}
	result := ShapesResult{Shapes: make([]Shape, 0, len(paths))}
	for _, path := range paths {
		if ctx.Err() != nil {
			return ShapesResult{}, apiError(errCancelled, msgCancelled)
		}
		shape := Shape{Path: path}
		if clean, err := expandPath(path); err == nil {
			shape.Width, shape.Height = headerShape(clean)
		}
		result.Shapes = append(result.Shapes, shape)
	}
	return result, nil
}

func headerShape(path string) (int, int) {
	// O_NONBLOCK: a pipe with a picture's name must not hold the reply up.
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return 0, 0
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return 0, 0
	}
	var signature [12]byte
	n, _ := file.ReadAt(signature[:], 0)
	format, ok := stillFormatMatches(path, signature[:], n, stillUnknown)
	if !ok {
		return 0, 0
	}
	var config image.Config
	if _, err := safeDecode(func() (image.Image, error) {
		var err error
		config, err = stillDecodeConfig(format, io.NewSectionReader(file, 0, shapesMaxHeader))
		return nil, err
	}); err != nil {
		return 0, 0
	}
	width, height := clampDimension(config.Width), clampDimension(config.Height)
	if width == 0 || height == 0 {
		return 0, 0
	}
	// a photo taken with the phone upright is stored lying down
	if format == stillJPEG && exifOrientation(file, info.Size()) >= 5 {
		width, height = height, width
	}
	return width, height
}
