// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"encoding/binary"
	"io"
)

// jpegHeaderBytes bounds how much of a JPEG the marker walker reads. The
// markers before the scan are near the start.
const jpegHeaderBytes = 64 << 10

// walkJPEGSegments visits each marker segment before the scan. It stops when
// visit returns false, when the scan starts, or on malformed input. Every
// length is checked and the loop always advances, so hostile input cannot
// spin it or read out of bounds.
func walkJPEGSegments(data []byte, visit func(marker byte, payload []byte) bool) {
	if len(data) < 4 || data[0] != 0xff || data[1] != 0xd8 {
		return
	}
	offset := 2
	for offset+2 <= len(data) {
		if data[offset] != 0xff {
			return
		}
		for offset+1 < len(data) && data[offset+1] == 0xff {
			offset++
		}
		if offset+2 > len(data) {
			return
		}
		marker := data[offset+1]
		// Standalone markers carry no length.
		if marker == 0xd8 || marker == 0x01 || (marker >= 0xd0 && marker <= 0xd7) {
			offset += 2
			continue
		}
		// The image data starts here.
		if marker == 0xda || marker == 0xd9 {
			return
		}
		if offset+4 > len(data) {
			return
		}
		length := int(binary.BigEndian.Uint16(data[offset+2 : offset+4]))
		if length < 2 || offset+2+length > len(data) {
			return
		}
		if !visit(marker, data[offset+4:offset+2+length]) {
			return
		}
		offset += 2 + length
	}
}

// exifOrientation returns the EXIF orientation (1 to 8) for a JPEG, or 1 when
// there is no usable tag. It never reads more than jpegHeaderBytes.
func exifOrientation(r io.ReaderAt, size int64) int {
	limit := int64(jpegHeaderBytes)
	if size < limit {
		limit = size
	}
	if limit < 4 {
		return 1
	}
	data := make([]byte, limit)
	n, err := r.ReadAt(data, 0)
	if err != nil && err != io.EOF {
		return 1
	}
	return exifOrientationBytes(data[:n])
}

// exifOrientationBytes returns the first orientation tag in the marker
// segments before the scan. walkJPEGSegments bounds every length and offset.
func exifOrientationBytes(data []byte) int {
	orientation := 1
	walkJPEGSegments(data, func(marker byte, payload []byte) bool {
		if marker == 0xe1 && len(payload) >= 6 && bytes.Equal(payload[:6], []byte("Exif\x00\x00")) {
			orientation = tiffOrientation(payload[6:])
			return false
		}
		return true
	})
	return orientation
}

// tiffOrientation reads IFD0 of the embedded TIFF block and returns tag 0x0112
// when it is a single SHORT in range.
func tiffOrientation(data []byte) int {
	if len(data) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch {
	case data[0] == 'I' && data[1] == 'I':
		order = binary.LittleEndian
	case data[0] == 'M' && data[1] == 'M':
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(data[2:4]) != 42 {
		return 1
	}
	ifd := int(order.Uint32(data[4:8]))
	if ifd < 8 || ifd > len(data)-2 {
		return 1
	}
	count := int(order.Uint16(data[ifd : ifd+2]))
	if count > (len(data)-ifd-2)/12 {
		return 1
	}
	for i := 0; i < count; i++ {
		entry := ifd + 2 + i*12
		if order.Uint16(data[entry:entry+2]) != 0x0112 {
			continue
		}
		typ := order.Uint16(data[entry+2 : entry+4])
		n := order.Uint32(data[entry+4 : entry+8])
		if typ != 3 || n < 1 {
			return 1
		}
		value := order.Uint16(data[entry+8 : entry+10])
		if value >= 1 && value <= 8 {
			return int(value)
		}
		return 1
	}
	return 1
}
