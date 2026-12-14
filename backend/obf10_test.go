// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSourceMatchesDecoder(t *testing.T) {
	webpSig := make([]byte, 12)
	copy(webpSig, riffMagic)
	copy(webpSig[8:], webpMagic)
	webpJunk := make([]byte, 12)
	copy(webpJunk, riffMagic)
	copy(webpJunk[8:], []byte("JUNK"))

	cases := []struct {
		name      string
		signature []byte
		matches   bool
	}{
		{"a.pdf", append(append([]byte{}, pdfMagic...), "1.7\n"...), true},
		{"a.pdf", []byte("not a pdf"), false},
		{"a.png", pngSignature, true},
		{"a.png", []byte("not a png"), false},
		{"a.webp", webpSig, true},
		{"a.webp", webpJunk, false},
		{"a.gif", gif89aMagic, true},
		{"a.gif", gif87aMagic, true},
		{"a.gif", []byte("GIFxxa"), false},
		{"a.bmp", bmpMagic, true},
		{"a.bmp", []byte("MB\x00\x00"), false},
		{"a.jpg", append(append([]byte{}, jpegMagic...), 0xe0), true},
		{"a.jpg", []byte("anything"), false},
		// AVIF and video containers stay as they were, with no content gate.
		{"a.avif", []byte("anything"), true},
		{"a.mp4", []byte("anything"), true},
	}
	for _, tc := range cases {
		got := sourceMatchesDecoder(tc.name, tc.signature, len(tc.signature))
		if got != tc.matches {
			t.Errorf("%s: matches = %v, want %v", tc.name, got, tc.matches)
		}
	}
}

func TestThumbnailRefusesMismatchedContent(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	source := filepath.Join(dir, "fake.png")
	if err := os.WriteFile(source, []byte("this is not a png"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, apiErr := thumbnailForContext(testCtx, source, 128)
	if apiErr == nil || apiErr.Code != errBadSource {
		t.Fatalf("error = %+v, want %s", apiErr, errBadSource)
	}
}
