// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"os"
)

// rescaledMark tells a thumbnail made from another one. It is never the start
// of a third: each round softens the picture, and a size slider makes many.
const rescaledMark = "X-Ryofiles::Rescaled"

// thumbnailStep is what Backend.pixels in the window rounds sizes up to.
const thumbnailStep = 32

// rescaledThumbnail makes a thumbnail from a larger one of the same source.
// Another view size or screen scale then costs no decoder process. Only our
// own PNG is read, checked like any cache hit; whatever is wrong with it is a
// miss, and the source is rendered as before.
func rescaledThumbnail(ctx context.Context, source, normal, key, uri string, size int, info os.FileInfo) (ThumbnailResult, bool) {
	// A page is drawn anew at every size: its small print does not survive this.
	if size >= thumbnailMaxSize || decoderFor(source) == "pdftoppm" {
		return ThumbnailResult{}, false
	}
	base := thumbnailKey(source, thumbnailSize, info.ModTime().UnixNano())
	larger := cacheIndexFor(normal, thumbnailLimits).larger(base, size)
	if len(larger) == 0 || !acquireSlot(ctx, goSlots) {
		return ThumbnailResult{}, false
	}
	defer func() { <-goSlots }()
	var picture image.Image
	for _, from := range larger {
		if kept, ok := readCachedPicture(normal, from, uri, info); ok {
			picture = kept
			break
		}
	}
	if picture == nil || ctx.Err() != nil {
		return ThumbnailResult{}, false
	}
	var data bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if encoder.Encode(&data, thumbnailImage(picture, size, 1)) != nil || ctx.Err() != nil {
		return ThumbnailResult{}, false
	}
	target, err := writeThumbnail(data.Bytes(), normal, key, uri, info, true)
	if err != nil {
		return ThumbnailResult{}, false
	}
	return ThumbnailResult{Path: source, File: target}, true
}

// readCachedPicture decodes one cache entry that was made from the source. It
// uses a single handle, so what was checked is what is read.
func readCachedPicture(normal, key, uri string, info os.FileInfo) (image.Image, bool) {
	file, stat, ok := openCacheEntry(normal, key)
	if !ok {
		return nil, false
	}
	defer file.Close()
	if stat.Size() > maxCachedPNG {
		return nil, false
	}
	meta, err := readPNGMetadataAt(file, stat.Size())
	if err != nil || !cacheMetadataMatches(meta, uri, info) || meta[rescaledMark] != "" {
		return nil, false
	}
	data, err := io.ReadAll(io.NewSectionReader(file, 0, stat.Size()))
	if err != nil {
		return nil, false
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || max(config.Width, config.Height) > thumbnailMaxSize {
		return nil, false
	}
	picture, err := safeDecode(func() (image.Image, error) { return png.Decode(bytes.NewReader(data)) })
	return picture, err == nil
}
