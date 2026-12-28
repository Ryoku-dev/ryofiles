// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	thumbnailSize       = 128
	thumbnailMaxSize    = 1024
	thumbnailEntriesMax = 8192      // entry backstop for the normal cache
	thumbnailBytesMax   = 512 << 20 // total bytes for the normal cache
	failMax             = 1024      // entry backstop for failure markers
	thumbnailTimeout    = 8 * time.Second
	failRecordTTL       = 7 * 24 * time.Hour
	maxCachedPNG        = 4 << 20
	// A picture that is opened is rendered for the whole window. Those few are
	// large, so they have a cache area with limits of its own.
	viewMaxSize          = 4096
	viewEntriesMax       = 64
	viewBytesMax         = 256 << 20
	maxViewPNG           = 48 << 20
	maxConcurrentSandbox = 6
	maxConcurrentGo      = 6
	failurePruneEvery    = uint64(64)
)

// One render per key at a time, and hard ceilings on decoders in flight. A
// folder with 1000 files must not start 1000 ffmpeg processes, and the Go
// decoders get their own slots so a burst of large PNGs cannot crowd out the
// sandbox or the reverse.
var (
	sandboxSlots     = make(chan struct{}, maxConcurrentSandbox)
	goSlots          = make(chan struct{}, maxConcurrentGo)
	failureWrites    atomic.Uint64
	thumbnailFlights = struct {
		sync.Mutex
		byKey map[string]*thumbnailFlight
	}{byKey: make(map[string]*thumbnailFlight)}
)

type thumbnailFlight struct {
	done   chan struct{}
	result ThumbnailResult
	err    *APIError
}

// thumbnailCacheDir is private to the app and under the user's cache, never
// beside the source file. We keep our own namespace so we never display a PNG
// another app wrote and never prune another app's cache.
func thumbnailCacheDir() (string, *APIError) {
	base := os.Getenv("XDG_CACHE_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return "", apiError(errNoCache, msgNoCache)
		}
		base = filepath.Join(home, ".cache")
	}
	return filepath.Join(base, "ryofiles", "thumbnails"), nil
}

// viewArea is the directory of the renders made for a whole window.
const viewArea = "view"

func viewDir(normal string) string { return filepath.Join(filepath.Dir(normal), viewArea) }

// limitsOf gives one cache area its caps: for all of it, and for one PNG.
func limitsOf(dir string) (cacheLimits, int64) {
	if filepath.Base(dir) == viewArea {
		return viewLimits, maxViewPNG
	}
	return thumbnailLimits, maxCachedPNG
}

// pngCap is the largest PNG a render of this size may be.
func pngCap(size int) int64 {
	if size > thumbnailMaxSize {
		return maxViewPNG
	}
	return maxCachedPNG
}

// thumbnailDirs returns the cache and failure directories, both 0700.
func thumbnailDirs() (string, string, *APIError) {
	root, err := thumbnailCacheDir()
	if err != nil {
		return "", "", err
	}
	normal := filepath.Join(root, "normal")
	failed := filepath.Join(root, "fail", "ryofiles-1.0")
	for _, dir := range []string{normal, viewDir(normal), failed} {
		if mkdirErr := os.MkdirAll(dir, 0o700); mkdirErr != nil {
			return "", "", apiError(errCache, msgCacheFailed)
		}
		// MkdirAll does not change the mode of a directory that already
		// exists, so enforce the private mode on every call.
		if chmodErr := os.Chmod(dir, 0o700); chmodErr != nil {
			return "", "", apiError(errCache, msgCacheFailed)
		}
	}
	removeLegacyCache(root)
	return normal, failed, nil
}

// removeLegacyCache drops flat PNGs from the old unsandboxed cache layout.
// They are 32 hex characters plus .png and live at the old cache root. The
// current layout never reads them, and the old decoder was not sandboxed, so
// they are removed instead of migrated.
func removeLegacyCache(root string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || len(name) != 36 || !strings.HasSuffix(name, ".png") {
			continue
		}
		if _, err := hex.DecodeString(name[:32]); err == nil {
			os.Remove(filepath.Join(root, name))
		}
	}
}

// thumbnailKey is the cache key for one source state and render size. The
// source's modification time is part of the hash, so an edited file gets a
// new entry name (OB-032): the old PNG stays untouched until the LRU or the
// byte cap prunes it, and a frontend that caches images by URL is handed a
// different path and must load the new pixels. Non-default sizes add a
// suffix, so a 288 px tile never reuses a 128 px PNG.
func thumbnailKey(path string, size int, mtimeNano int64) string {
	// "own": those made before kept small pictures blown up
	sum := md5.Sum([]byte(fmt.Sprintf("%s-%d-own", fileURI(path), mtimeNano)))
	key := hex.EncodeToString(sum[:])
	if size == thumbnailSize {
		return key
	}
	return key + "-" + strconv.Itoa(size)
}

// cachePath keeps a cache key a single path element, so a join cannot escape
// the cache root. The key is checked rather than assumed because callers can
// pass one that did not come from thumbnailKey.
func cachePath(root, key string) (string, bool) {
	if key == "" || key == "." || key == ".." || filepath.Base(key) != key || strings.ContainsAny(key, `/\`) {
		return "", false
	}
	path := filepath.Join(root, key+".png")
	if !strings.HasPrefix(path, filepath.Clean(root)+string(os.PathSeparator)) {
		return "", false
	}
	return path, true
}

// decoderFor refuses extensions we do not handle, and keeps the decoder
// choice outside the parsed file name.
func decoderFor(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".pdf":
		return "pdftoppm"
	case ".mp4", ".mkv", ".webm", ".avi", ".mov":
		return "ffmpeg"
	}
	if stillExt(ext) || ext == ".avif" {
		// Common still formats are decoded in process when they fit the Go
		// caps. ffmpeg stays the sandbox fallback for large or animated
		// stills and for AVIF. QML never loads the original file.
		return "ffmpeg"
	}
	return ""
}

// sourceMatchesDecoder checks the leading bytes for the families whose format
// signatures are documented and short. A mismatch is refused before a decoder
// is chosen by filename. F10: AVIF and video containers remain pending because
// their checks need deeper parsing that has not been verified from primary
// sources.
func sourceMatchesDecoder(path string, signature []byte, n int) bool {
	ext := strings.ToLower(filepath.Ext(path))
	if stillExt(ext) {
		_, ok := stillFormatFor(path, signature, n)
		return ok
	}
	if ext == ".pdf" {
		return n >= len(pdfMagic) && bytes.Equal(signature[:len(pdfMagic)], pdfMagic)
	}
	return true
}

// errNotRegular refuses a source that is not a regular file after the open.
// The check is on the opened handle because a path swapped for a FIFO or a
// device between listing and open must not reach a decoder.
var errNotRegular = errors.New("source is not a regular file")

// openSource opens a source for reading without blocking on a FIFO and checks
// the opened handle, not the path. A file swapped for a special file between
// the directory listing and the open cannot stall a worker.
func openSource(path string) (*os.File, os.FileInfo, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		file.Close()
		return nil, nil, errNotRegular
	}
	return file, info, nil
}

func thumbnailFor(path string, size int) (ThumbnailResult, *APIError) {
	return thumbnailForContext(context.Background(), path, size)
}

// readerAsked marks a preview a press waits for: it takes no place behind tiles,
// and the stopped render of a tile is no answer for it.
type readerAsked struct{}

func thumbnailForContext(ctx context.Context, path string, size int) (ThumbnailResult, *APIError) {
	clean, pathErr := expandPath(path)
	if pathErr != nil {
		return ThumbnailResult{}, pathErr
	}
	root, rootErr := thumbnailCacheDir()
	if rootErr != nil {
		return ThumbnailResult{}, rootErr
	}
	// Never thumbnail the cache itself, as the standard requires.
	if clean == root || strings.HasPrefix(clean, root+string(os.PathSeparator)) {
		return ThumbnailResult{}, apiError(errBadSource, msgCacheSource)
	}

	info, err := os.Stat(clean)
	if err != nil || !info.Mode().IsRegular() {
		return ThumbnailResult{}, apiError(errBadSource, msgBadSource)
	}
	// Check the source is readable before touching the cache at all, or a
	// permission change would be hidden by an old success or failure marker.
	// O_NONBLOCK keeps a path swapped for a FIFO from stalling the worker,
	// and the handle is checked again after the open.
	file, info, err := openSource(clean)
	if err != nil {
		return ThumbnailResult{}, apiError(errBadSource, msgBadSource)
	}
	defer file.Close()
	decoder := decoderFor(clean)
	if decoder == "" {
		return ThumbnailResult{}, apiError(errUnsupported, msgUnsupported)
	}
	if size <= 0 || size > viewMaxSize {
		size = thumbnailSize
	}

	normal, failed, dirErr := thumbnailDirs()
	if dirErr != nil {
		return ThumbnailResult{}, dirErr
	}
	if size > thumbnailMaxSize {
		normal = viewDir(normal)
	}
	key := thumbnailKey(clean, size, info.ModTime().UnixNano())
	uri := fileURI(clean)

	// Single flight: every tile asking for the same file waits on one render.
	thumbnailFlights.Lock()
	if flight, ok := thumbnailFlights.byKey[key]; ok {
		thumbnailFlights.Unlock()
		select {
		case <-flight.done:
			if ctx.Value(readerAsked{}) != nil && flight.err != nil && flight.err.Code == errCancelled {
				return thumbnailForContext(ctx, path, size)
			}
			return flight.result, flight.err
		case <-ctx.Done():
			return ThumbnailResult{}, apiError(errCancelled, msgCancelled)
		}
	}
	flight := &thumbnailFlight{done: make(chan struct{})}
	thumbnailFlights.byKey[key] = flight
	thumbnailFlights.Unlock()
	// OB-001: cleanup must run on every exit, including an already-cancelled leader.
	defer func() {
		thumbnailFlights.Lock()
		delete(thumbnailFlights.byKey, key)
		thumbnailFlights.Unlock()
		close(flight.done)
	}()

	if err := ctx.Err(); err != nil {
		flight.err = apiError(errCancelled, msgCancelled)
		return ThumbnailResult{}, flight.err
	}
	// A cache hit or a recorded failure is a read of our own PNG, not a
	// decode, so it must not wait behind decoder slots.
	if result, apiErr, ok := cachedResult(clean, normal, failed, key, uri, info); ok {
		flight.result, flight.err = result, apiErr
		return flight.result, flight.err
	}
	// From here the file itself is read, which a disk with one head cannot share
	// with the folder the reader asked for. The cache answer above read our own
	// folder, so a preview that is already made never waits for that head.
	if head := spindleFor(clean); head != nil && ctx.Value(readerAsked{}) == nil {
		gate, stop := context.WithCancel(ctx)
		got, give := head.decor(gate.Done(), stop)
		if !got {
			stop()
			flight.err = apiError(errCancelled, msgCancelled)
			return ThumbnailResult{}, flight.err
		}
		defer func() { stop(); give() }()
		ctx = gate
	}
	signature := make([]byte, 12)
	n, _ := file.Read(signature)
	if !sourceMatchesDecoder(clean, signature, n) {
		if decoder == "pdftoppm" {
			flight.err = apiError(errBadSource, msgNotPDF)
		} else {
			flight.err = apiError(errBadSource, msgBadFormat)
		}
		return ThumbnailResult{}, flight.err
	}
	still, config, inProcess := probeStill(clean, info, signature, n)
	// A small still is read again as fast as a kept thumbnail, and is sharper.
	if !inProcess {
		if result, ok := rescaledThumbnail(ctx, clean, normal, key, uri, size, info); ok {
			flight.result = result
			return flight.result, nil
		}
	}
	route := chooseRoute(decoder, still, config, inProcess, size)
	flight.result, flight.err = renderThumbnail(ctx, clean, info, route, normal, failed, key, uri, size)

	return flight.result, flight.err
}

// cachedResult answers from the cache when it can. ok is true for a valid hit
// or a recorded failure, so the caller skips the decoder entirely.
func cachedResult(path, normal, failed, key, uri string, info os.FileInfo) (ThumbnailResult, *APIError, bool) {
	if hit, ok := cachedThumbnail(normal, key, uri, info); ok {
		return ThumbnailResult{Path: path, File: hit}, nil, true
	}
	if failRecorded(failed, key, uri, info) {
		return ThumbnailResult{}, apiError(errThumbnail, msgNoPreview), true
	}
	return ThumbnailResult{}, nil, false
}

// chooseRoute picks the in-process decoder when the still fits its caps, and
// otherwise the sandbox decoder, adding a DCT downscale for a large JPEG.
func chooseRoute(decoder string, still stillFormat, config image.Config, inProcess bool, size int) thumbRoute {
	route := thumbRoute{decoder: decoder}
	if inProcess {
		return thumbRoute{inProcess: true, format: still}
	}
	if still == stillJPEG {
		route.lowres = jpegLowres(config, size)
	}
	return route
}

// openCacheEntry opens a cache file without following symlinks and checks the
// opened handle, not the path, so a symlink planted in the cache is a miss and
// a swap between check and read cannot redirect us. The caller closes it.
func openCacheEntry(root, key string) (*os.File, os.FileInfo, bool) {
	path, ok := cachePath(root, key)
	if !ok {
		return nil, nil, false
	}
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, false
	}
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Mode().Perm() != 0o600 {
		file.Close()
		return nil, nil, false
	}
	if raw, ok := stat.Sys().(*syscall.Stat_t); ok && raw.Uid != uint32(os.Getuid()) {
		file.Close()
		return nil, nil, false
	}
	return file, stat, true
}

// cacheMetadataMatches checks the metadata that ties a cached PNG to the
// source file. Seconds are in the spec, but two same-size edits in one second
// would otherwise keep showing the old pixels. New entries also carry the
// nanosecond value; older entries without it are still accepted.
func cacheMetadataMatches(meta map[string]string, uri string, info os.FileInfo) bool {
	mtime := strconv.FormatInt(info.ModTime().Unix(), 10)
	size := strconv.FormatInt(info.Size(), 10)
	if !metadataMatches(meta, uri, mtime, size) {
		return false
	}
	if nano, ok := meta["X-Ryofiles::MTimeNano"]; ok && nano != strconv.FormatInt(info.ModTime().UnixNano(), 10) {
		return false
	}
	return true
}

// cacheEntry is one opened cache PNG: its path, the stat from the opened
// handle and the tEXt metadata read from it.
type cacheEntry struct {
	path string
	stat os.FileInfo
	meta map[string]string
}

// readCacheEntry opens one cache entry and reads its metadata through the
// opened handle. ok is false when the metadata cannot be read, but the entry
// still describes the open handle so a caller can apply an age policy before
// rejecting it. Judging the metadata is left to the caller, because that check
// must run in a fixed order relative to the entry's age.
func readCacheEntry(root, key string) (cacheEntry, bool) {
	file, stat, opened := openCacheEntry(root, key)
	if !opened {
		return cacheEntry{}, false
	}
	defer file.Close()
	meta, err := readPNGMetadataAt(file, stat.Size())
	if err != nil {
		return cacheEntry{path: file.Name(), stat: stat}, false
	}
	return cacheEntry{path: file.Name(), stat: stat, meta: meta}, true
}

// cachedThumbnail accepts a cache file only when it is a regular, private,
// owned file with metadata that still matches the source. Only the chunk
// headers and the tEXt payloads are read, never the image data.
func cachedThumbnail(normal, key, uri string, info os.FileInfo) (string, bool) {
	entry, ok := readCacheEntry(normal, key)
	if !ok {
		return "", false
	}
	limits, largest := limitsOf(normal)
	if entry.stat.Size() == 0 || entry.stat.Size() > largest {
		return "", false
	}
	if !cacheMetadataMatches(entry.meta, uri, info) {
		return "", false
	}
	cacheIndexFor(normal, limits).touch(key, entry.stat.Size())
	return entry.path, true
}

// thumbRoute is the decoder decision for one file. A route is either an
// in-process Go decode or one of the two pinned sandbox decoders.
type thumbRoute struct {
	inProcess bool
	format    stillFormat
	decoder   string
	lowres    int
}

// jpegLowres picks ffmpeg's DCT downscale for JPEGs too large for the Go
// decoder. The value is log2 of the reduction: 1 halves each side, 2 quarters.
// What is left is never smaller than what was asked for, or it would be blown
// up again and look blurred.
func jpegLowres(config image.Config, size int) int {
	if config.Width <= 0 || config.Height <= 0 {
		return 0
	}
	long := max(config.Width, config.Height)
	for reduce := 2; reduce > 0; reduce-- {
		if long>>reduce >= size {
			return reduce
		}
	}
	return 0
}

func renderThumbnail(parent context.Context, source string, info os.FileInfo, route thumbRoute, normal, failed, key, uri string, size int) (ThumbnailResult, *APIError) {
	ctx, cancel := context.WithTimeout(parent, thumbnailTimeout)
	defer cancel()
	// A cancelled or timed-out render is not a broken file. Only record a
	// failure marker when the context is still live.
	fail := func() {
		if ctx.Err() == nil {
			writeFailRecord(failed, key, uri, info)
		}
	}
	if route.inProcess {
		return renderStill(ctx, source, info, route.format, normal, key, uri, size, fail)
	}
	return renderSandbox(ctx, source, info, route.decoder, route.lowres, normal, key, uri, size, fail)
}

// acquireSlot takes one decoder slot, or reports false when the request is
// cancelled while it waits. The caller releases the slot.
func acquireSlot(ctx context.Context, slots chan struct{}) bool {
	select {
	case slots <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	}
}

// renderStill decodes a still image in process. It never starts a process,
// which is the point of the Go route.
func renderStill(ctx context.Context, source string, info os.FileInfo, format stillFormat, normal, key, uri string, size int, fail func()) (ThumbnailResult, *APIError) {
	if !acquireSlot(ctx, goSlots) {
		return ThumbnailResult{}, apiError(errCancelled, msgCancelled)
	}
	defer func() { <-goSlots }()
	data, err := decodeStill(ctx, source, info, size, format)
	if err != nil {
		if ctx.Err() != nil {
			return ThumbnailResult{}, apiError(errCancelled, msgCancelled)
		}
		// A file that grew past the cap between the route and the decode is
		// not broken. Skip the failure marker so the next request can send it
		// to the sandbox.
		if errors.Is(err, errStillTooLarge) {
			return ThumbnailResult{}, apiError(errThumbnail, msgCouldNotRead)
		}
		fail()
		return ThumbnailResult{}, apiError(errThumbnail, msgCouldNotRead)
	}
	if ctx.Err() != nil {
		return ThumbnailResult{}, apiError(errCancelled, msgCancelled)
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width > max(size, thumbnailMaxSize) || config.Height > max(size, thumbnailMaxSize) {
		fail()
		return ThumbnailResult{}, apiError(errThumbnail, msgInvalidPreview)
	}
	target, apiErr := writeThumbnail(data, normal, key, uri, info, false)
	if apiErr != nil {
		return ThumbnailResult{}, apiErr
	}
	return ThumbnailResult{Path: source, File: target}, nil
}

// sandboxArgs builds one decoder's argument list and the file it will write.
func sandboxArgs(decoder string, size, lowres int) (args []string, produced string) {
	if decoder == "pdftoppm" {
		return []string{"-f", "1", "-l", "1", "-singlefile", "-png", "-scale-to", fmt.Sprint(size), "/in", "/out/page"}, "page.png"
	}
	// One thread keeps the 1 GiB address-space cap usable. Larger ffmpeg
	// thread pools reserve a stack per thread and hit EAGAIN. -lowres is an
	// input option, so it must come before -i.
	args = []string{"-nostdin", "-v", "error", "-y"}
	if lowres > 0 {
		args = append(args, "-lowres", strconv.Itoa(lowres))
	}
	// no larger than the picture is
	scale := fmt.Sprintf("scale=w='min(%d,iw)':h='min(%d,ih)'", size, size)
	quick := []string{}
	if size > thumbnailMaxSize {
		quick = []string{"-compression_level", "1"}
	}
	args = append(args, "-i", "/in", "-threads", "1", "-filter_threads", "1",
		"-frames:v", "1", "-vf", scale+":force_original_aspect_ratio=decrease")
	args = append(append(args, quick...), "-update", "1", "-f", "image2", "/out/thumb.png")
	return args, "thumb.png"
}

// renderSandbox is the C decoder path. The output directory is treated as
// hostile, as before.
func renderSandbox(ctx context.Context, source string, info os.FileInfo, decoder string, lowres int, normal, key, uri string, size int, fail func()) (ThumbnailResult, *APIError) {
	if !acquireSlot(ctx, sandboxSlots) {
		return ThumbnailResult{}, apiError(errCancelled, msgCancelled)
	}
	defer func() { <-sandboxSlots }()
	out, err := os.MkdirTemp(normal, ".render-")
	if err != nil {
		return ThumbnailResult{}, apiError(errCache, msgCacheFailed)
	}
	defer os.RemoveAll(out)

	args, produced := sandboxArgs(decoder, size, lowres)

	command, cmdErr := sandboxCommand(ctx, decoder, args, source, out, pngCap(size))
	if cmdErr != nil {
		return ThumbnailResult{}, apiError(errSandbox, msgSandbox)
	}
	if cmdErr := runSandbox(command); cmdErr != nil {
		fail()
		return ThumbnailResult{}, apiError(errThumbnail, msgCouldNotRead)
	}

	// OB-028: the decoder owns this directory, so never follow what it left.
	image, err := readRendered(filepath.Join(out, produced), pngCap(size))
	if err != nil || !bytes.HasPrefix(image, pngSignature) {
		fail()
		return ThumbnailResult{}, apiError(errThumbnail, msgNoRender)
	}
	// Fully decode the generated PNG in Go before caching it. Go's PNG reader
	// is memory safe and checks every chunk, so Qt only ever sees a PNG we
	// have already validated.
	config, err := png.DecodeConfig(bytes.NewReader(image))
	if err != nil || config.Width > max(size, thumbnailMaxSize) || config.Height > max(size, thumbnailMaxSize) {
		fail()
		return ThumbnailResult{}, apiError(errThumbnail, msgInvalidPreview)
	}
	if _, err := png.Decode(bytes.NewReader(image)); err != nil {
		fail()
		return ThumbnailResult{}, apiError(errThumbnail, msgInvalidPreview)
	}
	target, apiErr := writeThumbnail(image, normal, key, uri, info, false)
	if apiErr != nil {
		return ThumbnailResult{}, apiErr
	}
	return ThumbnailResult{Path: source, File: target}, nil
}

// sourceMetadata is the spec metadata that ties a cache entry to its source.
func sourceMetadata(uri string, info os.FileInfo) map[string]string {
	return map[string]string{
		"Thumb::URI":            uri,
		"Thumb::MTime":          strconv.FormatInt(info.ModTime().Unix(), 10),
		"Thumb::Size":           strconv.FormatInt(info.Size(), 10),
		"X-Ryofiles::MTimeNano": strconv.FormatInt(info.ModTime().UnixNano(), 10),
	}
}

// writeThumbnail stores the PNG atomically, so a cache entry is always
// complete or absent, never half written.
func writeThumbnail(data []byte, normal, key, uri string, info os.FileInfo, rescaled bool) (string, *APIError) {
	meta := sourceMetadata(uri, info)
	meta["Software"] = "ryofiles 1.0"
	if rescaled {
		meta[rescaledMark] = "1"
	}
	image, err := writePNGMetadata(data, meta)
	limits, largest := limitsOf(normal)
	if err != nil || int64(len(image)) > largest {
		return "", apiError(errThumbnail, msgNoRender)
	}
	target, ok := cachePath(normal, key)
	if !ok {
		return "", apiError(errThumbnail, msgNoRender)
	}
	if err := writePrivateFile(target, image); err != nil {
		return "", apiError(errCache, msgCacheFailed)
	}
	// The index evicts by least recent use once a cap is passed, so a cold
	// render never scans the directory.
	cacheIndexFor(normal, limits).record(key, int64(len(image)))
	return target, nil
}

// writePrivateFile writes to a temp file in the same directory and renames it,
// so a cache entry is always complete or absent, never half written.
func writePrivateFile(target string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(target), ".tmp-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), target)
}

// writeFailRecord stores why a file failed, not just its key. A stale or
// swapped marker must never suppress previews for a different file.
func writeFailRecord(failed, key, uri string, info os.FileInfo) {
	data, err := writePNGMetadata(tinyPNG, sourceMetadata(uri, info))
	if err != nil {
		return
	}
	path, ok := cachePath(failed, key)
	if !ok {
		return
	}
	if err := writePrivateFile(path, data); err != nil {
		return
	}
	// OB-013: prune amortized, never on every failure, so a burst of bad
	// files cannot make one worker scan the cache for each request.
	if failureWrites.Add(1)%failurePruneEvery == 0 {
		pruneThumbnails(failed, failLimits)
	}
}

func failRecorded(failed, key, uri string, info os.FileInfo) bool {
	entry, ok := readCacheEntry(failed, key)
	if entry.path == "" {
		return false
	}
	if time.Since(entry.stat.ModTime()) >= failRecordTTL {
		os.Remove(entry.path)
		return false
	}
	return ok && cacheMetadataMatches(entry.meta, uri, info)
}

// cacheLimits bounds one cache area. A zero byte limit means entries only.
type cacheLimits struct {
	entries int
	bytes   int64
}

// within reports whether an area at these counts is inside both caps.
func (limits cacheLimits) within(entries int, total int64) bool {
	return entries <= limits.entries && (limits.bytes <= 0 || total <= limits.bytes)
}

var (
	thumbnailLimits = cacheLimits{entries: thumbnailEntriesMax, bytes: thumbnailBytesMax}
	viewLimits      = cacheLimits{entries: viewEntriesMax, bytes: viewBytesMax}
	failLimits      = cacheLimits{entries: failMax}
)

// pruneThumbnails keeps one cache area bounded by entry count and total bytes,
// removing the oldest entries first. Hidden temporary files are left alone
// because a render may still be using them.
func pruneThumbnails(dir string, limits cacheLimits) {
	files := scanCacheDir(dir)
	var total int64
	for _, file := range files {
		total += file.size
	}
	if limits.within(len(files), total) {
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mtime.Before(files[j].mtime) })
	count := len(files)
	for _, file := range files {
		if limits.within(count, total) {
			break
		}
		if os.Remove(file.path) == nil {
			count--
			total -= file.size
		}
	}
}

func clearCacheDir(dir string) *APIError {
	for _, file := range scanCacheDir(dir) {
		key := strings.TrimSuffix(file.name, ".png")
		path, ok := cachePath(dir, key)
		if !ok {
			continue
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return apiError(errCache, msgCacheFailed)
		}
	}
	return nil
}

// clearThumbnailCache removes every cached thumbnail and failure record owned
// by Ryofiles so previews are generated fresh on next view.
func clearThumbnailCache() *APIError {
	normal, failed, dirErr := thumbnailDirs()
	if dirErr != nil {
		return dirErr
	}
	for _, dir := range []string{normal, viewDir(normal), failed} {
		if err := clearCacheDir(dir); err != nil {
			return err
		}
	}
	cacheIndexFor(normal, thumbnailLimits).clear()
	cacheIndexFor(viewDir(normal), viewLimits).clear()
	return nil
}

// refreshThumbnail drops every cached size and failure record for one file.
// The frontend then forgets its session URL and requests a fresh render.
func refreshThumbnail(path string) *APIError {
	clean, pathErr := expandPath(path)
	if pathErr != nil {
		return pathErr
	}
	root, rootErr := thumbnailCacheDir()
	if rootErr != nil {
		return rootErr
	}
	if clean == root || strings.HasPrefix(clean, root+string(os.PathSeparator)) {
		return apiError(errBadSource, msgCacheSource)
	}
	info, err := os.Stat(clean)
	if err != nil || !info.Mode().IsRegular() {
		return apiError(errBadSource, msgBadSource)
	}
	normal, failed, dirErr := thumbnailDirs()
	if dirErr != nil {
		return dirErr
	}
	prefix := thumbnailKey(clean, thumbnailSize, info.ModTime().UnixNano())
	for _, dir := range []string{normal, viewDir(normal), failed} {
		limits, _ := limitsOf(dir)
		for _, file := range scanCacheDir(dir) {
			key := strings.TrimSuffix(file.name, ".png")
			if key != prefix && !strings.HasPrefix(key, prefix+"-") {
				continue
			}
			entryPath, ok := cachePath(dir, key)
			if !ok {
				continue
			}
			if err := os.Remove(entryPath); err != nil && !os.IsNotExist(err) {
				return apiError(errCache, msgCacheFailed)
			}
			if dir != failed {
				cacheIndexFor(dir, limits).remove(key)
			}
		}
	}
	return nil
}
