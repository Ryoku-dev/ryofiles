// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// testThumbMetadata is the source metadata a fresh cache entry carries.
func testThumbMetadata(uri string, info os.FileInfo) map[string]string {
	return map[string]string{
		"Thumb::URI":            uri,
		"Thumb::MTime":          strconv.FormatInt(info.ModTime().Unix(), 10),
		"Thumb::Size":           strconv.FormatInt(info.Size(), 10),
		"X-Ryofiles::MTimeNano": strconv.FormatInt(info.ModTime().UnixNano(), 10),
	}
}

// holdSlots takes every slot in one decoder pool and releases them when the
// test ends, so a test can prove a path does not need that pool.
func holdSlots(t *testing.T, slots chan struct{}, count int) {
	t.Helper()
	for i := 0; i < count; i++ {
		slots <- struct{}{}
	}
	t.Cleanup(func() {
		for i := 0; i < count; i++ {
			<-slots
		}
	})
}

// holdAllSlots fills both decoder pools.
func holdAllSlots(t *testing.T) {
	t.Helper()
	holdSlots(t, sandboxSlots, maxConcurrentSandbox)
	holdSlots(t, goSlots, maxConcurrentGo)
}

func TestFileURI(t *testing.T) {
	for _, test := range []struct{ in, want string }{
		{"/home/clem/photo.png", "file:///home/clem/photo.png"},
		{"/home/clem/My Photos/a#1.png", "file:///home/clem/My%20Photos/a%231.png"},
		{"/home/clem/a;b.png", "file:///home/clem/a%3Bb.png"},
		{"/home/clem/a$b.png", "file:///home/clem/a$b.png"},
		{"/home/clem/a%b.png", "file:///home/clem/a%25b.png"},
	} {
		if got := fileURI(test.in); got != test.want {
			t.Errorf("fileURI(%q) = %q, want %q", test.in, got, test.want)
		}
	}
}

func TestThumbnailKeyIsStable(t *testing.T) {
	path := "/home/clem/photo.png"
	nano := int64(1700000000123456789)
	if thumbnailKey(path, thumbnailSize, nano) != thumbnailKey(path, thumbnailSize, nano) {
		t.Fatal("key is not stable")
	}
	if thumbnailKey(path, thumbnailSize, nano) == thumbnailKey("/home/clem/other.png", thumbnailSize, nano) {
		t.Fatal("two files share a key")
	}
	if thumbnailKey(path, thumbnailSize, nano) == thumbnailKey(path, 288, nano) {
		t.Fatal("two sizes share a key")
	}
	if thumbnailKey(path, 288, nano) != thumbnailKey(path, 288, nano) {
		t.Fatal("sized key is not stable")
	}
	if thumbnailKey(path, thumbnailSize, nano) == thumbnailKey(path, thumbnailSize, nano+1) {
		t.Fatal("an edited source shares the key of the old state")
	}
}

// Issue #9: after an image is edited, the served preview path must change, so
// a frontend that caches images by URL loads the new pixels. Same path and
// size, different mtime, different entry; an unchanged source keeps its entry.
func TestEditedSourceGetsNewCacheEntry(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	source := filepath.Join(dir, "photo.png")

	writeTint := func(tint color.RGBA) {
		t.Helper()
		img := image.NewRGBA(image.Rect(0, 0, 8, 8))
		for y := 0; y < 8; y++ {
			for x := 0; x < 8; x++ {
				img.Set(x, y, tint)
			}
		}
		file, err := os.Create(source)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(file, img); err != nil {
			t.Fatal(err)
		}
		file.Close()
	}

	writeTint(color.RGBA{R: 200, A: 255})
	first, apiErr := thumbnailFor(source, 64)
	if apiErr != nil {
		t.Fatal(apiErr)
	}

	writeTint(color.RGBA{B: 200, A: 255})
	edited := time.Now().Add(time.Second)
	if err := os.Chtimes(source, edited, edited); err != nil {
		t.Fatal(err)
	}
	second, apiErr := thumbnailFor(source, 64)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if second.File == first.File {
		t.Fatalf("edited source reused the old cache entry: %s", second.File)
	}

	third, apiErr := thumbnailFor(source, 64)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if third.File != second.File {
		t.Fatalf("one source state produced two entries: %s and %s", second.File, third.File)
	}
}

func TestPNGMetadataRoundTrip(t *testing.T) {
	meta := map[string]string{
		"Thumb::URI":   "file:///home/clem/photo.png",
		"Thumb::MTime": "1700000000",
		"Thumb::Size":  "42",
		"Software":     "ryofiles 1.0",
	}
	withMeta, err := writePNGMetadata(tinyPNG, meta)
	if err != nil {
		t.Fatal(err)
	}
	got, err := readPNGMetadata(withMeta)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range meta {
		if got[key] != want {
			t.Errorf("metadata %s = %q, want %q", key, got[key], want)
		}
	}
	if !bytesEqual(withMeta[:8], pngSignature) {
		t.Fatal("signature changed")
	}

	broken := append([]byte(nil), withMeta...)
	broken[20] ^= 0xff
	if _, err := readPNGMetadata(broken); err == nil {
		t.Fatal("corrupt PNG was accepted")
	}
}

func bytesEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestMetadataMatches(t *testing.T) {
	meta := map[string]string{"Thumb::URI": "u", "Thumb::MTime": "1", "Thumb::Size": "2"}
	if !metadataMatches(meta, "u", "1", "2") {
		t.Fatal("matching metadata rejected")
	}
	if metadataMatches(meta, "u", "1", "3") {
		t.Fatal("stale thumbnail accepted")
	}
}

func TestDecoderAllowlist(t *testing.T) {
	if decoderFor("/x/a.pdf") != "pdftoppm" {
		t.Fatal("pdf decoder missing")
	}
	if decoderFor("/x/a.mp4") != "ffmpeg" {
		t.Fatal("video decoder missing")
	}
	for _, name := range []string{"/x/a.txt", "/x/a.html", "/x/a.sh"} {
		if decoderFor(name) != "" {
			t.Errorf("unexpected decoder for %s", name)
		}
	}
	if sandboxReady("sh") == nil {
		t.Fatal("unknown decoder allowed")
	}
}

func TestSandboxCommandHasNoShellAndIsLockedDown(t *testing.T) {
	source := "/home/clem/My Photos/clip.mp4"
	out := t.TempDir()
	cmd, err := sandboxCommand(context.Background(), "ffmpeg", []string{"-i", "/in", "/out/thumb.png"}, source, out, maxCachedPNG)
	if err != nil {
		t.Skipf("sandbox tools not installed: %v", err)
	}
	if cmd.Env == nil || len(cmd.Env) != 0 {
		t.Fatalf("sandbox environment = %v, want explicit empty", cmd.Env)
	}
	if cmd.Path != prlimitBin {
		t.Fatalf("wrapper is %q, want prlimit", cmd.Path)
	}
	joined := strings.Join(cmd.Args, " ")
	for _, want := range []string{"--unshare-all", "--new-session", "--die-with-parent", "--clearenv", "--add-seccomp-fd", "--size", "67108864", bwrapBin, source, "--bind", out, "ffmpeg"} {
		if !strings.Contains(joined, want) {
			t.Errorf("sandbox args lack %q", want)
		}
	}
	for _, bad := range []string{"sh -c", "bash -c", "eval"} {
		if strings.Contains(joined, bad) {
			t.Errorf("sandbox args contain a shell: %q", bad)
		}
	}
}

func TestWritePrivateFileIsAtomicAndPrivate(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "entry.png")
	if err := writePrivateFile(target, tinyPNG); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(target)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 {
		t.Fatalf("bad mode: %v", info.Mode())
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("left temporary files: %v %v", entries, err)
	}
}

func TestCachedThumbnailRejectsStaleAndForeignEntries(t *testing.T) {
	dir := t.TempDir()
	normal := filepath.Join(dir, "normal")
	if err := os.Mkdir(normal, 0o700); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "photo.png")
	writeTestFile(t, source, "data")
	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	key := thumbnailKey(source, thumbnailSize, info.ModTime().UnixNano())
	uri := fileURI(source)
	meta := map[string]string{
		"Thumb::URI":   uri,
		"Thumb::MTime": strconv.FormatInt(info.ModTime().Unix(), 10),
		"Thumb::Size":  strconv.FormatInt(info.Size(), 10),
	}
	data, err := writePNGMetadata(tinyPNG, meta)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(normal, key+".png")
	if err := writePrivateFile(path, data); err != nil {
		t.Fatal(err)
	}
	if got, ok := cachedThumbnail(normal, key, uri, info); !ok || got != path {
		t.Fatal("valid cache entry rejected")
	}

	meta["Thumb::MTime"] = "1"
	stale, err := writePNGMetadata(tinyPNG, meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := writePrivateFile(path, stale); err != nil {
		t.Fatal(err)
	}
	if _, ok := cachedThumbnail(normal, key, uri, info); ok {
		t.Fatal("stale cache entry accepted")
	}

	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	meta["Thumb::MTime"] = strconv.FormatInt(info.ModTime().Unix(), 10)
	data, _ = writePNGMetadata(tinyPNG, meta)
	writeTestFile(t, path, string(data))
	if _, ok := cachedThumbnail(normal, key, uri, info); ok {
		t.Fatal("world readable cache entry accepted")
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(source, path); err != nil {
		t.Fatal(err)
	}
	if _, ok := cachedThumbnail(normal, key, uri, info); ok {
		t.Fatal("symlink cache entry accepted")
	}
}

func TestFailRecordExpires(t *testing.T) {
	failed := t.TempDir()
	key := "abc"
	source := filepath.Join(t.TempDir(), "broken.mp4")
	writeTestFile(t, source, "x")
	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	uri := fileURI(source)
	writeFailRecord(failed, key, uri, info)
	if !failRecorded(failed, key, uri, info) {
		t.Fatal("fresh failure not recorded")
	}
	other := filepath.Join(t.TempDir(), "other.mp4")
	writeTestFile(t, other, "x")
	otherInfo, err := os.Stat(other)
	if err != nil {
		t.Fatal(err)
	}
	if failRecorded(failed, key, fileURI(other), otherInfo) {
		t.Fatal("failure marker applied to a different file")
	}
	path := filepath.Join(failed, key+".png")
	old := time.Now().Add(-failRecordTTL - time.Hour)
	os.Chtimes(path, old, old)
	if failRecorded(failed, key, uri, info) {
		t.Fatal("expired failure still recorded")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("expired failure was not removed")
	}
}

func TestPruneThumbnailsKeepsNewest(t *testing.T) {
	cache := t.TempDir()
	limits := cacheLimits{entries: 20}
	for i := 0; i < 25; i++ {
		path := filepath.Join(cache, string(rune('a'+i%26))+string(rune('a'+i/26))+".png")
		writeTestFile(t, path, "x")
		older := time.Now().Add(-time.Duration(25-i) * time.Hour)
		os.Chtimes(path, older, older)
	}
	pruneThumbnails(cache, limits)
	entries, err := os.ReadDir(cache)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != limits.entries {
		t.Fatalf("cache holds %d, want %d", len(entries), limits.entries)
	}
}

func TestPruneThumbnailsEnforcesByteCap(t *testing.T) {
	cache := t.TempDir()
	// Four 100 byte entries under a 250 byte cap: the two oldest go.
	for i := 0; i < 4; i++ {
		path := filepath.Join(cache, string(rune('a'+i))+".png")
		writeTestFile(t, path, strings.Repeat("x", 100))
		older := time.Now().Add(-time.Duration(4-i) * time.Hour)
		os.Chtimes(path, older, older)
	}
	pruneThumbnails(cache, cacheLimits{entries: 100, bytes: 250})
	entries, err := os.ReadDir(cache)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("cache holds %d entries, want 2", len(entries))
	}
}

func TestCacheHitDoesNotWaitForDecoderSlots(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	source := filepath.Join(dir, "photo.png")
	file, err := os.Create(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	file.Close()
	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	normal, _, dirErr := thumbnailDirs()
	if dirErr != nil {
		t.Fatal(dirErr)
	}
	key := thumbnailKey(source, thumbnailSize, info.ModTime().UnixNano())
	data, err := writePNGMetadata(tinyPNG, testThumbMetadata(fileURI(source), info))
	if err != nil {
		t.Fatal(err)
	}
	path, ok := cachePath(normal, key)
	if !ok {
		t.Fatal("cache path rejected")
	}
	if err := writePrivateFile(path, data); err != nil {
		t.Fatal(err)
	}

	// Fill every decoder slot: a cache hit is a read and must still answer.
	holdAllSlots(t)

	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, apiErr := thumbnailForContext(context.Background(), source, thumbnailSize); apiErr != nil {
			t.Errorf("cache hit failed: %v", apiErr)
		}
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("cache hit waited for a decoder slot")
	}
}

func TestOpenSourceRejectsFifo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		_, _, err := openSource(path)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("FIFO accepted as a source")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("openSource blocked on a FIFO")
	}
}

func requireSandbox(t *testing.T) {
	t.Helper()
	if err := sandboxReady("ffmpeg"); err != nil {
		t.Skipf("sandbox not available: %v", err)
	}
}

func TestCancelledContextStopsRender(t *testing.T) {
	requireSandbox(t)
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	source := filepath.Join(dir, "clip.mp4")
	command := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-y", "-f", "lavfi", "-i", "color=c=blue:s=32x32:d=1", source)
	if output, err := command.CombinedOutput(); err != nil {
		t.Skipf("could not make a test video: %s", output)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, apiErr := thumbnailForContext(ctx, source, 64); apiErr == nil {
		t.Fatal("a cancelled render was accepted")
	}
}

func TestCancelledLeaderDoesNotWedgeThumbnailKey(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	source := filepath.Join(dir, "photo.png")
	file, err := os.Create(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	file.Close()

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, apiErr := thumbnailForContext(cancelled, source, 64); apiErr == nil || apiErr.Code != errCancelled {
		t.Fatalf("cancelled leader returned %v, want request cancelled", apiErr)
	}

	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	thumbnailFlights.Lock()
	_, stuck := thumbnailFlights.byKey[thumbnailKey(source, 64, info.ModTime().UnixNano())]
	thumbnailFlights.Unlock()
	if stuck {
		t.Fatal("cancelled leader left a flight behind")
	}

	waitCtx, waitCancel := context.WithTimeout(context.Background(), time.Second)
	defer waitCancel()
	if _, apiErr := thumbnailForContext(waitCtx, source, 64); apiErr != nil && apiErr.Code == errCancelled {
		t.Fatal("second request waited on a wedged flight")
	}
}

func TestThumbnailRejectsBadSource(t *testing.T) {
	if _, err := thumbnailFor(filepath.Join(t.TempDir(), "missing.mp4"), 128); err == nil {
		t.Fatal("missing file accepted")
	}
}

func TestThumbnailRejectsUnsupportedAndCacheFiles(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	root, err := thumbnailCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(root, "normal", "a.png")
	if err := os.MkdirAll(filepath.Dir(inside), 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, inside, "x")
	if _, apiErr := thumbnailFor(inside, 128); apiErr == nil || apiErr.Code != "bad_source" {
		t.Fatalf("cache file accepted: %v", apiErr)
	}
	script := filepath.Join(dir, "a.sh")
	writeTestFile(t, script, "#!/bin/sh\n")
	if _, apiErr := thumbnailFor(script, 128); apiErr == nil || apiErr.Code != "unsupported" {
		t.Fatalf("unsupported file accepted: %v", apiErr)
	}
}

func TestThumbnailGeneratesFromPdfInSandbox(t *testing.T) {
	requireSandbox(t)
	if _, err := os.Stat(pdftoppmBin); err != nil {
		t.Skip("pdftoppm not installed")
	}
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	source := filepath.Join(dir, "page.pdf")
	pdf := []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n" +
		"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n" +
		"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 64 64] /Contents 4 0 R >>\nendobj\n" +
		"4 0 obj\n<< /Length 0 >>\nstream\n\nendstream\nendobj\n" +
		"trailer\n<< /Root 1 0 R >>\n%%EOF\n")
	if err := os.WriteFile(source, pdf, 0o644); err != nil {
		t.Fatal(err)
	}

	result, apiErr := thumbnailFor(source, 64)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	info, err := os.Stat(result.File)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("bad cache file: %v %v", info, err)
	}
	data, err := os.ReadFile(result.File)
	if err != nil {
		t.Fatal(err)
	}
	meta, err := readPNGMetadata(data)
	if err != nil {
		t.Fatal(err)
	}
	if meta["Software"] != "ryofiles 1.0" || meta["Thumb::URI"] != fileURI(source) {
		t.Fatalf("bad metadata: %v", meta)
	}
	if strings.Contains(result.File, ".tmp") {
		t.Fatalf("left a temp file as the cache entry: %s", result.File)
	}
}

func TestThumbnailGeneratesFromVideoAndCaches(t *testing.T) {
	requireSandbox(t)
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	source := filepath.Join(dir, "clip.mp4")
	command := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-y", "-f", "lavfi", "-i", "color=c=blue:s=32x32:d=1", source)
	if output, err := command.CombinedOutput(); err != nil {
		t.Skipf("could not make a test video: %s", output)
	}

	result, apiErr := thumbnailFor(source, 64)
	if apiErr != nil {
		args, _ := sandboxArgs("ffmpeg", 64, 0)
		output, renderErr := sandboxCommandOutput(t, "ffmpeg", args, source)
		t.Fatalf("%v; ffmpeg: %v\n%s", apiErr, renderErr, output)
	}
	again, apiErr := thumbnailFor(source, 64)
	if apiErr != nil || again.File != result.File {
		t.Fatalf("cache miss: %+v %v", again, apiErr)
	}
}

func TestImageDecodesWithoutSandboxSlots(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	source := filepath.Join(dir, "photo.png")
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 40, B: 30, A: 255})
		}
	}
	file, err := os.Create(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, img); err != nil {
		t.Fatal(err)
	}
	file.Close()

	// Hold every sandbox slot. A PNG must not need one: it is decoded in
	// process by the Go route.
	holdSlots(t, sandboxSlots, maxConcurrentSandbox)

	type outcome struct {
		result ThumbnailResult
		err    *APIError
	}
	done := make(chan outcome, 1)
	go func() {
		result, apiErr := thumbnailFor(source, 64)
		done <- outcome{result: result, err: apiErr}
	}()
	select {
	case got := <-done:
		if got.err != nil {
			t.Fatal(got.err)
		}
		if got.result.File == "" || !strings.HasPrefix(got.result.File, filepath.Join(dir, "cache")) {
			t.Fatalf("image was not served from cache: %+v", got.result)
		}
		info, err := os.Stat(got.result.File)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("bad cache file: %v %v", info, err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("PNG thumbnail waited for a sandbox slot")
	}
}

func TestBrokenVideoIsRecordedAsFailure(t *testing.T) {
	requireSandbox(t)
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	source := filepath.Join(dir, "broken.mp4")
	writeTestFile(t, source, "not a video")

	if _, err := thumbnailFor(source, 64); err == nil {
		t.Fatal("broken file was accepted")
	}
	_, failed, err := thumbnailDirs()
	if err != nil {
		t.Fatal(err)
	}
	info, statErr := os.Stat(source)
	if statErr != nil {
		t.Fatal(statErr)
	}
	if !failRecorded(failed, thumbnailKey(source, 64, info.ModTime().UnixNano()), fileURI(source), info) {
		t.Fatal("failure was not recorded")
	}
}

func TestRefreshThumbnailAndClearCache(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))

	makePNG := func(name string) string {
		path := filepath.Join(dir, name)
		img := image.NewRGBA(image.Rect(0, 0, 16, 16))
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
		return path
	}

	target := makePNG("target.png")
	other := makePNG("other.png")

	t1, err := thumbnailFor(target, 64)
	if err != nil {
		t.Fatal(err)
	}
	t2, err := thumbnailFor(target, 128)
	if err != nil {
		t.Fatal(err)
	}
	o1, err := thumbnailFor(other, 64)
	if err != nil {
		t.Fatal(err)
	}

	// Also plant a failure marker for target so refreshThumbnail clears both.
	info, statErr := os.Stat(target)
	if statErr != nil {
		t.Fatal(statErr)
	}
	_, failed, dirErr := thumbnailDirs()
	if dirErr != nil {
		t.Fatal(dirErr)
	}
	failKey := thumbnailKey(target, 288, info.ModTime().UnixNano())
	writeFailRecord(failed, failKey, fileURI(target), info)

	if apiErr := refreshThumbnail(target); apiErr != nil {
		t.Fatal(apiErr)
	}
	for _, gone := range []string{t1.File, t2.File} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Fatalf("expected %s to be removed", gone)
		}
	}
	if failRecorded(failed, failKey, fileURI(target), info) {
		t.Fatal("failure marker was not cleared by refreshThumbnail")
	}
	if _, err := os.Stat(o1.File); err != nil {
		t.Fatalf("refreshThumbnail removed unrelated cache file: %v", err)
	}

	if apiErr := clearThumbnailCache(); apiErr != nil {
		t.Fatal(apiErr)
	}
	if _, err := os.Stat(o1.File); !os.IsNotExist(err) {
		t.Fatal("clearThumbnailCache left cached file behind")
	}
	if apiErr := refreshThumbnail(filepath.Join(dir, "missing.png")); apiErr == nil || apiErr.Code != errBadSource {
		t.Fatalf("missing source error = %+v", apiErr)
	}
}
