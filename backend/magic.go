// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

// Leading-byte signatures for the formats the backend recognizes. They are
// checked before a decoder is chosen, so a file renamed to an image extension
// never reaches a decoder picked only by its name.
var (
	pngSignature = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	jpegMagic    = []byte{0xff, 0xd8, 0xff}
	gif87aMagic  = []byte("GIF87a")
	gif89aMagic  = []byte("GIF89a")
	bmpMagic     = []byte("BM")
	riffMagic    = []byte("RIFF")
	webpMagic    = []byte("WEBP")
	pdfMagic     = []byte("%PDF-")
)
