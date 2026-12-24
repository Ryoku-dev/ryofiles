// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/bmp"
)

// A static 8x8 WebP and an animated 8x8 WebP, both produced by ffmpeg. They
// are tiny fixtures, not user data.
const (
	staticWebPBase64   = "UklGRjwAAABXRUJQVlA4IDAAAADQAQCdASoIAAgAAgA0JaACdLoB+AADsAD+8Oj3/yC5YXXI1/8gP+QH/ID/+PIAAAA="
	animatedWebPBase64 = "UklGRsAAAABXRUJQVlA4WAoAAAACAAAABwAABwAAQU5JTQYAAAD/////AABBTk1GSAAAAAAAAAAAAAcAAAcAAHgAAAJWUDggMAAAANABAJ0BKggACAACADQloAJ0ugH4AAOwAP7w6Pf/ILlhdcjX/yA/5Af8gP/48gAAAEFOTUZEAAAAAAAAAAAABwAABwAAeAAAAFZQOCAsAAAAlAEAnQEqCAAIAAAANCWgAnS6AAOYAP75k2//kB//kB//kB//ID/iF3sgMAA="
)

func testImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 40), G: uint8(y * 40), B: 128, A: 255})
		}
	}
	return img
}

func decodeTestPNG(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("output is not a PNG: %v", err)
	}
	return img
}

func TestStillFormatFor(t *testing.T) {
	webpSig := make([]byte, 12)
	copy(webpSig, riffMagic)
	copy(webpSig[8:], webpMagic)

	cases := []struct {
		name string
		path string
		sig  []byte
		want stillFormat
		ok   bool
	}{
		{"png", "a.png", pngSignature, stillPNG, true},
		{"jpeg", "a.jpg", jpegMagic, stillJPEG, true},
		{"jpeg ext", "a.JPEG", jpegMagic, stillJPEG, true},
		{"gif", "a.gif", gif89aMagic, stillGIF, true},
		{"bmp", "a.bmp", bmpMagic, stillBMP, true},
		{"webp", "a.webp", webpSig, stillWebP, true},
		{"png with jpeg bytes", "a.png", jpegMagic, stillUnknown, false},
		{"jpeg with png bytes", "a.jpg", pngSignature, stillUnknown, false},
		{"short webp", "a.webp", webpSig[:8], stillUnknown, false},
		{"not an image", "a.txt", pngSignature, stillUnknown, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := stillFormatFor(tc.path, tc.sig, len(tc.sig))
			if ok != tc.ok || got != tc.want {
				t.Fatalf("got (%v, %v), want (%v, %v)", got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestDecodeStillFormats(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()

	var pngData bytes.Buffer
	if err := png.Encode(&pngData, testImage(64, 32)); err != nil {
		t.Fatal(err)
	}
	var jpegData bytes.Buffer
	if err := jpeg.Encode(&jpegData, testImage(64, 32), &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	var gifData bytes.Buffer
	if err := gif.Encode(&gifData, testImage(32, 32), nil); err != nil {
		t.Fatal(err)
	}
	var bmpData bytes.Buffer
	if err := bmp.Encode(&bmpData, testImage(40, 20)); err != nil {
		t.Fatal(err)
	}
	staticWebP, err := base64.StdEncoding.DecodeString(staticWebPBase64)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name   string
		file   string
		data   []byte
		format stillFormat
		size   int
		w, h   int
	}{
		{"png", "a.png", pngData.Bytes(), stillPNG, 32, 32, 16},
		{"jpeg", "a.jpg", jpegData.Bytes(), stillJPEG, 32, 32, 16},
		{"gif", "a.gif", gifData.Bytes(), stillGIF, 32, 32, 32},
		{"bmp", "a.bmp", bmpData.Bytes(), stillBMP, 20, 20, 10},
		{"webp", "a.webp", staticWebP, stillWebP, 4, 4, 4},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, tc.file)
			writeTestFile(t, path, string(tc.data))
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			format, _, ok := probeStill(path, info, tc.data, len(tc.data))
			if !ok || format != tc.format {
				t.Fatalf("probeStill = (%v, %v), want (%v, true)", format, ok, tc.format)
			}
			out, err := decodeStill(ctx, path, info, tc.size, tc.format)
			if err != nil {
				t.Fatalf("decodeStill: %v", err)
			}
			img := decodeTestPNG(t, out)
			if got := img.Bounds().Dx(); got != tc.w {
				t.Fatalf("width = %d, want %d", got, tc.w)
			}
			if got := img.Bounds().Dy(); got != tc.h {
				t.Fatalf("height = %d, want %d", got, tc.h)
			}
		})
	}
}

func TestDecodeStillAnimatedWebPIsRejected(t *testing.T) {
	dir := t.TempDir()
	data, err := base64.StdEncoding.DecodeString(animatedWebPBase64)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "anim.webp")
	writeTestFile(t, path, string(data))
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := probeStill(path, info, data, len(data)); ok {
		t.Fatal("animated WebP was routed to the Go decoder")
	}
	if _, err := decodeStill(context.Background(), path, info, 64, stillWebP); !errors.Is(err, errStillFormat) {
		t.Fatalf("decodeStill error = %v, want errStillFormat", err)
	}
	if !webpAnimated(bytes.NewReader(data), int64(len(data))) {
		t.Fatal("webpAnimated did not see the animation flag")
	}
	static := mustBase64(t, staticWebPBase64)
	if webpAnimated(bytes.NewReader(static), int64(len(static))) {
		t.Fatal("webpAnimated flagged a static file")
	}
}

// fataler is the part of *testing.T and *testing.F that mustBase64 needs, so
// the fuzz seed setup and the table tests share one decoder.
type fataler interface {
	Helper()
	Fatal(...any)
}

func mustBase64(t fataler, value string) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestDecodeStillRejectsOversizePixels(t *testing.T) {
	dir := t.TempDir()
	data := hugePNG(t, 100000, 100000)
	path := filepath.Join(dir, "huge.png")
	writeTestFile(t, path, string(data))
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := probeStill(path, info, data, len(data)); ok {
		t.Fatal("oversize image was routed to the Go decoder")
	}
	if _, err := decodeStill(context.Background(), path, info, 128, stillPNG); !errors.Is(err, errStillTooLarge) {
		t.Fatalf("decodeStill error = %v, want errStillTooLarge", err)
	}
}

// hugePNG rewrites the IHDR of a valid 1x1 PNG and fixes its CRC. The image
// data no longer matches, but DecodeConfig reads only the header.
func hugePNG(t *testing.T, w, h uint32) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, testImage(1, 1)); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	binary.BigEndian.PutUint32(data[16:20], w)
	binary.BigEndian.PutUint32(data[20:24], h)
	binary.BigEndian.PutUint32(data[29:33], crc32.ChecksumIEEE(data[12:29]))
	return data
}

func TestDecodeStillRejectsTooLargeFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sparse.png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(stillMaxFileBytes + 1); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := probeStill(path, info, []byte{0x89, 'P', 'N', 'G'}, 4); ok {
		t.Fatal("oversize file was routed to the Go decoder")
	}
	if _, err := decodeStill(context.Background(), path, info, 128, stillPNG); !errors.Is(err, errStillTooLarge) {
		t.Fatalf("decodeStill error = %v, want errStillTooLarge", err)
	}
}

func TestSafeDecodeRecoversPanic(t *testing.T) {
	img, err := safeDecode(func() (image.Image, error) {
		panic("decoder bug")
	})
	if img != nil || err == nil {
		t.Fatalf("safeDecode = (%v, %v), want (nil, error)", img, err)
	}
}

func TestDecodeStillHonoursCancel(t *testing.T) {
	dir := t.TempDir()
	var data bytes.Buffer
	if err := png.Encode(&data, testImage(16, 16)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "a.png")
	writeTestFile(t, path, string(data.Bytes()))
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := decodeStill(ctx, path, info, 8, stillPNG); !errors.Is(err, context.Canceled) {
		t.Fatalf("decodeStill error = %v, want context.Canceled", err)
	}
}

func TestContextReaderStopsAfterCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	reader := contextReader{ctx: ctx, read: bytes.NewReader([]byte("data"))}
	if _, err := reader.Read(make([]byte, 4)); !errors.Is(err, context.Canceled) {
		t.Fatalf("read after cancel = %v, want context.Canceled", err)
	}
}

func TestDecodeStillRejectsBadMagic(t *testing.T) {
	dir := t.TempDir()
	var data bytes.Buffer
	if err := jpeg.Encode(&data, testImage(8, 8), nil); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "renamed.png")
	writeTestFile(t, path, string(data.Bytes()))
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := probeStill(path, info, data.Bytes(), len(data.Bytes())); ok {
		t.Fatal("a JPEG named .png was routed to the Go decoder")
	}
	if _, err := decodeStill(context.Background(), path, info, 8, stillPNG); !errors.Is(err, errStillFormat) {
		t.Fatalf("decodeStill error = %v, want errStillFormat", err)
	}
}

func TestDecodeStillCMYKAnd16Bit(t *testing.T) {
	dir := t.TempDir()
	cmyk := image.NewCMYK(image.Rect(0, 0, 8, 8))
	var jpegData bytes.Buffer
	if err := jpeg.Encode(&jpegData, cmyk, nil); err != nil {
		t.Fatal(err)
	}
	jpegPath := filepath.Join(dir, "cmyk.jpg")
	writeTestFile(t, jpegPath, string(jpegData.Bytes()))
	info, err := os.Stat(jpegPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeStill(context.Background(), jpegPath, info, 8, stillJPEG); err != nil {
		t.Fatalf("CMYK JPEG: %v", err)
	}

	wide := image.NewNRGBA64(image.Rect(0, 0, 8, 8))
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, wide); err != nil {
		t.Fatal(err)
	}
	pngPath := filepath.Join(dir, "wide.png")
	writeTestFile(t, pngPath, string(pngData.Bytes()))
	info, err = os.Stat(pngPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeStill(context.Background(), pngPath, info, 8, stillPNG); err != nil {
		t.Fatalf("16 bit PNG: %v", err)
	}
}

func TestDecodeStillAnimatedGIFUsesFirstFrame(t *testing.T) {
	dir := t.TempDir()
	palette := color.Palette{color.Black, color.White}
	first := image.NewPaletted(image.Rect(0, 0, 8, 8), palette)
	second := image.NewPaletted(image.Rect(0, 0, 8, 8), palette)
	for i := range first.Pix {
		first.Pix[i] = 1
	}
	var data bytes.Buffer
	if err := gif.EncodeAll(&data, &gif.GIF{
		Image: []*image.Paletted{first, second},
		Delay: []int{10, 10},
	}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "anim.gif")
	writeTestFile(t, path, string(data.Bytes()))
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	out, err := decodeStill(context.Background(), path, info, 4, stillGIF)
	if err != nil {
		t.Fatalf("animated GIF: %v", err)
	}
	if got := decodeTestPNG(t, out).Bounds().Dx(); got != 4 {
		t.Fatalf("width = %d, want 4", got)
	}
}

func TestFitThumbnail(t *testing.T) {
	cases := []struct {
		w, h, size int
		dw, dh     int
	}{
		{64, 32, 32, 32, 16},
		{32, 64, 32, 16, 32},
		{32, 32, 32, 32, 32},
		{1, 1000, 128, 1, 128},
		{8, 8, 4, 4, 4},
		{100, 60, 480, 100, 60},
		{480, 20, 480, 480, 20},
	}
	for _, tc := range cases {
		dw, dh := fitThumbnail(tc.w, tc.h, tc.size)
		if dw != tc.dw || dh != tc.dh {
			t.Fatalf("fitThumbnail(%d,%d,%d) = %dx%d, want %dx%d", tc.w, tc.h, tc.size, dw, dh, tc.dw, tc.dh)
		}
	}
}

func TestOrientImage(t *testing.T) {
	red := color.NRGBA{R: 255, A: 255}
	blue := color.NRGBA{B: 255, A: 255}
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, red)
	src.SetNRGBA(1, 0, blue)

	cases := []struct {
		orientation int
		w, h        int
		topLeft     color.NRGBA
		bottomRight color.NRGBA
	}{
		{1, 2, 1, red, blue},
		{2, 2, 1, blue, red},
		{3, 2, 1, blue, red},
		{4, 2, 1, red, blue},
		{5, 1, 2, red, blue},
		{6, 1, 2, red, blue},
		{7, 1, 2, blue, red},
		{8, 1, 2, blue, red},
	}
	for _, tc := range cases {
		got := orientImage(src, tc.orientation)
		if got.Bounds().Dx() != tc.w || got.Bounds().Dy() != tc.h {
			t.Fatalf("orientation %d size = %dx%d, want %dx%d", tc.orientation, got.Bounds().Dx(), got.Bounds().Dy(), tc.w, tc.h)
		}
		topLeft := color.NRGBAModel.Convert(got.At(0, 0)).(color.NRGBA)
		bottomRight := color.NRGBAModel.Convert(got.At(tc.w-1, tc.h-1)).(color.NRGBA)
		if topLeft != tc.topLeft || bottomRight != tc.bottomRight {
			t.Fatalf("orientation %d = (%v, %v), want (%v, %v)", tc.orientation, topLeft, bottomRight, tc.topLeft, tc.bottomRight)
		}
	}
}

func TestDecodeStillAppliesOrientation(t *testing.T) {
	dir := t.TempDir()
	src := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 64; x++ {
			if x < 32 {
				src.SetNRGBA(x, y, color.NRGBA{R: 255, A: 255})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{B: 255, A: 255})
			}
		}
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, src, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	data := jpegWithOrientation(encoded.Bytes(), 6)
	path := filepath.Join(dir, "rotated.jpg")
	writeTestFile(t, path, string(data))
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	out, err := decodeStill(context.Background(), path, info, 32, stillJPEG)
	if err != nil {
		t.Fatal(err)
	}
	img := decodeTestPNG(t, out)
	if img.Bounds().Dx() != 16 || img.Bounds().Dy() != 32 {
		t.Fatalf("size = %dx%d, want 16x32", img.Bounds().Dx(), img.Bounds().Dy())
	}
	top := color.NRGBAModel.Convert(img.At(8, 4)).(color.NRGBA)
	bottom := color.NRGBAModel.Convert(img.At(8, 28)).(color.NRGBA)
	if top.R <= top.B || bottom.B <= bottom.R {
		t.Fatalf("orientation 6 did not rotate the image: top %v, bottom %v", top, bottom)
	}
}

func FuzzStillFormatFor(f *testing.F) {
	f.Add(".png", pngSignature)
	f.Add(".jpg", jpegMagic)
	webpSig := make([]byte, 12)
	copy(webpSig, riffMagic)
	copy(webpSig[8:], webpMagic)
	f.Add(".webp", webpSig)
	f.Fuzz(func(t *testing.T, name string, signature []byte) {
		format, ok := stillFormatFor(name, signature, len(signature))
		if ok && format == stillUnknown {
			t.Fatalf("accepted %q with unknown format", name)
		}
	})
}

func FuzzDecodeStill(f *testing.F) {
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, testImage(4, 4)); err != nil {
		f.Fatal(err)
	}
	f.Add(pngData.Bytes())
	f.Add(mustBase64(f, staticWebPBase64))
	f.Add([]byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10})

	f.Fuzz(func(t *testing.T, data []byte) {
		dir := t.TempDir()
		for _, ext := range []string{".png", ".jpg", ".gif", ".bmp", ".webp"} {
			path := filepath.Join(dir, "input"+ext)
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			format, _, ok := probeStill(path, info, data, len(data))
			if !ok {
				continue
			}
			out, err := decodeStill(context.Background(), path, info, 32, format)
			if err != nil {
				continue
			}
			if !bytes.HasPrefix(out, pngSignature) {
				t.Fatalf("%s output is not a PNG", ext)
			}
		}
	})
}
