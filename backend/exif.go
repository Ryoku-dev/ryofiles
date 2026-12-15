// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"strings"
)

// jpegHeaderBytes bounds how much of a JPEG the marker walker reads. The
// markers before the scan are near the start.
const jpegHeaderBytes = 64 << 10

// exifMaxString caps one EXIF text field in bytes before cleaning, so a
// hostile count cannot make the parser copy a huge payload.
const exifMaxString = 160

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
	return exifInfo(r, size).Orientation
}

// exifInfo reads the EXIF block from the leading JPEG marker segments. It
// never reads more than jpegHeaderBytes, and any malformed field leaves its
// value empty (or orientation 1) instead of failing the whole read.
func exifInfo(r io.ReaderAt, size int64) ExifInfo {
	limit := int64(jpegHeaderBytes)
	if size < limit {
		limit = size
	}
	if limit < 4 {
		return ExifInfo{Orientation: 1}
	}
	data := make([]byte, limit)
	n, err := r.ReadAt(data, 0)
	if err != nil && err != io.EOF {
		return ExifInfo{Orientation: 1}
	}
	return exifInfoBytes(data[:n])
}

// exifOrientationBytes returns the first orientation tag in the marker
// segments before the scan. walkJPEGSegments bounds every length and offset.
func exifOrientationBytes(data []byte) int {
	return exifInfoBytes(data).Orientation
}

// exifInfoBytes parses the first APP1 Exif segment before the scan.
func exifInfoBytes(data []byte) ExifInfo {
	info := ExifInfo{Orientation: 1}
	walkJPEGSegments(data, func(marker byte, payload []byte) bool {
		if marker == 0xe1 && len(payload) >= 6 && bytes.Equal(payload[:6], []byte("Exif\x00\x00")) {
			info = parseExifTIFF(payload[6:])
			return false
		}
		return true
	})
	return info
}

// parseExifTIFF reads IFD0 and the Exif sub-IFD. Every offset and count is
// checked against the data length before use, so a hostile TIFF block cannot
// read out of bounds or spin.
func parseExifTIFF(data []byte) ExifInfo {
	info := ExifInfo{Orientation: 1}
	if len(data) < 8 {
		return info
	}
	var order binary.ByteOrder
	switch {
	case data[0] == 'I' && data[1] == 'I':
		order = binary.LittleEndian
	case data[0] == 'M' && data[1] == 'M':
		order = binary.BigEndian
	default:
		return info
	}
	if order.Uint16(data[2:4]) != 42 {
		return info
	}
	ifd := int(order.Uint32(data[4:8]))
	var exifIFD int
	var dateTime, dateOriginal, dateDigitized string
	readIFD(data, order, ifd, func(tag, typ uint16, count uint32, value []byte) bool {
		switch tag {
		case 0x0112:
			if typ == 3 && count >= 1 {
				orientation := order.Uint16(value[:2])
				if orientation >= 1 && orientation <= 8 {
					info.Orientation = int(orientation)
				}
			}
		case 0x010f:
			info.Make = exifASCII(data, order, typ, count, value)
		case 0x0110:
			info.Model = exifASCII(data, order, typ, count, value)
		case 0x0132:
			dateTime = exifASCII(data, order, typ, count, value)
		case 0x8769:
			if typ == 4 && count >= 1 {
				offset := order.Uint32(value)
				if offset >= 8 && uint64(offset) < uint64(len(data)) {
					exifIFD = int(offset)
				}
			}
		}
		return true
	})
	if exifIFD >= 8 {
		readIFD(data, order, exifIFD, func(tag, typ uint16, count uint32, value []byte) bool {
			switch tag {
			case 0x9003:
				dateOriginal = exifASCII(data, order, typ, count, value)
			case 0x9004:
				dateDigitized = exifASCII(data, order, typ, count, value)
			}
			return true
		})
	}
	switch {
	case dateOriginal != "":
		info.Date = dateOriginal
	case dateDigitized != "":
		info.Date = dateDigitized
	default:
		info.Date = dateTime
	}
	return info
}

// readIFD visits one TIFF directory. It returns false and visits nothing on a
// malformed offset or entry count.
func readIFD(data []byte, order binary.ByteOrder, offset int, visit func(tag, typ uint16, count uint32, value []byte) bool) bool {
	if offset < 8 || offset > len(data)-2 {
		return false
	}
	count := int(order.Uint16(data[offset : offset+2]))
	if count > (len(data)-offset-2)/12 {
		return false
	}
	for i := 0; i < count; i++ {
		entry := offset + 2 + i*12
		tag := order.Uint16(data[entry : entry+2])
		typ := order.Uint16(data[entry+2 : entry+4])
		n := order.Uint32(data[entry+4 : entry+8])
		value := data[entry+8 : entry+12]
		if !visit(tag, typ, n, value) {
			return true
		}
	}
	return true
}

// exifASCII decodes one ASCII tag. Counts are capped and offsets checked
// before slicing; values of four bytes or fewer sit inline in the entry.
func exifASCII(data []byte, order binary.ByteOrder, typ uint16, count uint32, value []byte) string {
	if typ != 2 || count == 0 || count > exifMaxString {
		return ""
	}
	n := int(count)
	if n <= 4 {
		return cleanExifText(value[:n])
	}
	offset := int64(order.Uint32(value))
	if offset < 8 || offset > int64(len(data))-int64(n) {
		return ""
	}
	return cleanExifText(data[int(offset) : int(offset)+n])
}

// cleanExifText turns raw EXIF bytes into a bounded printable string. It
// stops at the first NUL, drops invalid UTF-8, replaces control runes with
// spaces, collapses spaces and trims both ends.
func cleanExifText(raw []byte) string {
	if cut := bytes.IndexByte(raw, 0); cut >= 0 {
		raw = raw[:cut]
	}
	text := strings.ToValidUTF8(string(raw), "")
	var out strings.Builder
	spaced := true
	count := 0
	for _, r := range text {
		if r < 0x20 || r == 0x7f || r == 0x2028 || r == 0x2029 {
			r = ' '
		}
		if r == ' ' {
			if spaced {
				continue
			}
			spaced = true
		} else {
			spaced = false
		}
		if count >= exifMaxString {
			break
		}
		out.WriteRune(r)
		count++
	}
	return strings.TrimSpace(out.String())
}

// tiffOrientation reads IFD0 of the embedded TIFF block and returns tag 0x0112
// when it is a single SHORT in range. It remains the direct helper for the
// orientation tests and the decoder route.
func tiffOrientation(data []byte) int {
	return parseExifTIFF(data).Orientation
}
