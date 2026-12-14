// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"math/rand/v2"
	"testing"
)

// countingReaderAt records how many bytes a reader asked for, so a test can
// prove that a cache hit does not read the image data.
type countingReaderAt struct {
	reader io.ReaderAt
	read   int
}

func (counter *countingReaderAt) ReadAt(p []byte, offset int64) (int, error) {
	n, err := counter.reader.ReadAt(p, offset)
	counter.read += n
	return n, err
}

func TestReadPNGMetadataAtMatchesBytes(t *testing.T) {
	meta := map[string]string{
		"Thumb::URI":            "file:///home/clem/photo.png",
		"Thumb::MTime":          "1700000000",
		"Thumb::Size":           "42",
		"X-Ryofiles::MTimeNano": "1700000000000000000",
		"Software":              "ryofiles 1.0",
	}
	data, err := writePNGMetadata(tinyPNG, meta)
	if err != nil {
		t.Fatal(err)
	}
	want, err := readPNGMetadata(data)
	if err != nil {
		t.Fatal(err)
	}
	got, err := readPNGMetadataAt(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("read %d keys, want %d", len(got), len(want))
	}
	for key, value := range want {
		if got[key] != value {
			t.Errorf("metadata %s = %q, want %q", key, got[key], value)
		}
	}
}

func TestReadPNGMetadataAtSkipsImageData(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	source := rand.New(rand.NewPCG(1, 2))
	for i := range img.Pix {
		img.Pix[i] = byte(source.Uint32())
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	if encoded.Len() < 64<<10 {
		t.Fatalf("test image compresses to %d bytes, need a large IDAT", encoded.Len())
	}
	data, err := writePNGMetadata(encoded.Bytes(), map[string]string{"Thumb::URI": "file:///x"})
	if err != nil {
		t.Fatal(err)
	}
	counter := &countingReaderAt{reader: bytes.NewReader(data)}
	meta, err := readPNGMetadataAt(counter, int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if meta["Thumb::URI"] != "file:///x" {
		t.Fatalf("metadata = %v", meta)
	}
	if counter.read >= len(data)/4 {
		t.Fatalf("read %d of %d bytes, image data was not skipped", counter.read, len(data))
	}
}

func TestReadPNGMetadataAtRejectsBadTextChecksum(t *testing.T) {
	data, err := writePNGMetadata(tinyPNG, map[string]string{"Thumb::URI": "file:///x"})
	if err != nil {
		t.Fatal(err)
	}
	index := bytes.Index(data, []byte("file:///x"))
	if index < 0 {
		t.Fatal("test metadata missing")
	}
	data[index] ^= 0xff
	if _, err := readPNGMetadataAt(bytes.NewReader(data), int64(len(data))); err == nil {
		t.Fatal("corrupt tEXt was accepted")
	}
}

func TestReadPNGMetadataAtRejectsTruncated(t *testing.T) {
	data, err := writePNGMetadata(tinyPNG, map[string]string{"Thumb::URI": "file:///x"})
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int64{0, int64(len(pngSignature)), int64(len(data) - 1)} {
		if _, err := readPNGMetadataAt(bytes.NewReader(data), size); err == nil {
			t.Errorf("size %d accepted", size)
		}
	}
}
