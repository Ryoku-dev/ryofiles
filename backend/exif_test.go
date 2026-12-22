// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"strings"
	"testing"
)

func seedJPEG() []byte {
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 2, 2)), nil)
	return buf.Bytes()
}

func tiffWithOrientation(orientation int, order binary.ByteOrder, bigEndian bool) []byte {
	data := make([]byte, 26)
	if bigEndian {
		data[0], data[1] = 'M', 'M'
	} else {
		data[0], data[1] = 'I', 'I'
	}
	order.PutUint16(data[2:4], 42)
	order.PutUint32(data[4:8], 8)
	order.PutUint16(data[8:10], 1) // one IFD entry
	order.PutUint16(data[10:12], 0x0112)
	order.PutUint16(data[12:14], 3) // SHORT
	order.PutUint32(data[14:18], 1)
	order.PutUint16(data[18:20], uint16(orientation))
	order.PutUint32(data[22:26], 0) // no next IFD
	return data
}

func appendAPP1(jpegData, tiff []byte) []byte {
	payload := append([]byte("Exif\x00\x00"), tiff...)
	segment := make([]byte, 4+len(payload))
	segment[0], segment[1] = 0xff, 0xe1
	binary.BigEndian.PutUint16(segment[2:4], uint16(2+len(payload)))
	copy(segment[4:], payload)
	out := make([]byte, 0, len(jpegData)+len(segment))
	out = append(out, jpegData[:2]...) // SOI
	out = append(out, segment...)
	out = append(out, jpegData[2:]...)
	return out
}

func jpegWithOrientation(jpegData []byte, orientation int) []byte {
	return appendAPP1(jpegData, tiffWithOrientation(orientation, binary.LittleEndian, false))
}

func TestExifOrientation(t *testing.T) {
	base := seedJPEG()
	if got := exifOrientationBytes(base); got != 1 {
		t.Fatalf("plain JPEG orientation = %d, want 1", got)
	}
	for orientation := 1; orientation <= 8; orientation++ {
		little := jpegWithOrientation(base, orientation)
		if got := exifOrientationBytes(little); got != orientation {
			t.Fatalf("little endian orientation = %d, want %d", got, orientation)
		}
		big := appendAPP1(base, tiffWithOrientation(orientation, binary.BigEndian, true))
		if got := exifOrientationBytes(big); got != orientation {
			t.Fatalf("big endian orientation = %d, want %d", got, orientation)
		}
		if got := exifOrientation(bytes.NewReader(little), int64(len(little))); got != orientation {
			t.Fatalf("reader orientation = %d, want %d", got, orientation)
		}
	}
}

func TestExifOrientationMalformed(t *testing.T) {
	base := seedJPEG()
	valid := jpegWithOrientation(base, 6)

	cases := []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"not jpeg", []byte("GIF89a")},
		{"truncated header", valid[:2]},
		{"truncated app1", valid[:12]},
		{"bad tiff offset", func() []byte {
			data := append([]byte(nil), valid...)
			binary.LittleEndian.PutUint32(data[16:20], 0xfffffff0)
			return data
		}()},
		{"bad tiff magic", func() []byte {
			data := append([]byte(nil), valid...)
			data[12], data[13] = 'X', 'Y'
			return data
		}()},
		{"bad entry count", func() []byte {
			data := append([]byte(nil), valid...)
			binary.LittleEndian.PutUint16(data[18:20], 0xffff)
			return data
		}()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := exifOrientationBytes(tc.data); got != 1 {
				t.Fatalf("orientation = %d, want 1", got)
			}
		})
	}
}

func FuzzExifOrientation(f *testing.F) {
	f.Add(jpegWithOrientation(seedJPEG(), 6))
	f.Add([]byte{0xff, 0xd8, 0xff, 0xe1, 0x00, 0x08, 'E', 'x', 'i', 'f', 0, 0})
	f.Add([]byte{0xff, 0xd8, 0xff, 0xe1, 0x00, 0x1a, 'E', 'x', 'i', 'f', 0, 0, 'I', 'I', 42, 0, 8, 0, 0, 0})
	f.Fuzz(func(t *testing.T, data []byte) {
		got := exifOrientationBytes(data)
		if got < 1 || got > 8 {
			t.Fatalf("orientation = %d, want 1 to 8", got)
		}
		info := exifInfoBytes(data)
		if info.Orientation < 1 || info.Orientation > 8 {
			t.Fatalf("info orientation = %d, want 1 to 8", info.Orientation)
		}
		if len(info.Make) > exifMaxString || len(info.Model) > exifMaxString || len(info.Date) > exifMaxString {
			t.Fatalf("exif text exceeds cap: %+v", info)
		}
	})
}

// tiffWithExif builds a TIFF block with Make, Model, Orientation, DateTime and
// an Exif sub-IFD holding DateTimeOriginal. Empty strings still get a valid
// one-byte NUL value, so the offsets stay predictable.
func tiffWithExif(order binary.ByteOrder, makeName, model, dateTime, dateOriginal string, orientation int) []byte {
	const (
		ifd0Offset = 8
		ifd0Size   = 2 + 5*12 + 4
		exifOffset = ifd0Offset + ifd0Size
		exifSize   = 2 + 1*12 + 4
		dataOffset = exifOffset + exifSize
	)
	texts := []string{makeName, model, dateTime, dateOriginal}
	offsets := make([]int, len(texts))
	cursor := dataOffset
	var payload []byte
	for i, text := range texts {
		offsets[i] = cursor
		chunk := append([]byte(text), 0)
		payload = append(payload, chunk...)
		cursor += len(chunk)
	}
	out := make([]byte, cursor)
	if order == binary.LittleEndian {
		out[0], out[1] = 'I', 'I'
	} else {
		out[0], out[1] = 'M', 'M'
	}
	order.PutUint16(out[2:4], 42)
	order.PutUint32(out[4:8], ifd0Offset)
	writeEntry := func(at int, tag, typ uint16, count uint32, value []byte) {
		order.PutUint16(out[at:at+2], tag)
		order.PutUint16(out[at+2:at+4], typ)
		order.PutUint32(out[at+4:at+8], count)
		copy(out[at+8:at+12], value)
	}
	writeASCII := func(at int, tag uint16, text string, offset int) {
		count := uint32(len(text) + 1)
		var value [4]byte
		if count <= 4 {
			copy(value[:], append([]byte(text), 0))
		} else {
			order.PutUint32(value[:], uint32(offset))
		}
		writeEntry(at, tag, 2, count, value[:])
	}
	order.PutUint16(out[ifd0Offset:ifd0Offset+2], 5)
	base := ifd0Offset + 2
	writeASCII(base+0*12, 0x010f, makeName, offsets[0])
	writeASCII(base+1*12, 0x0110, model, offsets[1])
	var orient [4]byte
	order.PutUint16(orient[:2], uint16(orientation))
	writeEntry(base+2*12, 0x0112, 3, 1, orient[:])
	writeASCII(base+3*12, 0x0132, dateTime, offsets[2])
	var exifPtr [4]byte
	order.PutUint32(exifPtr[:], exifOffset)
	writeEntry(base+4*12, 0x8769, 4, 1, exifPtr[:])
	order.PutUint16(out[exifOffset:exifOffset+2], 1)
	writeASCII(exifOffset+2, 0x9003, dateOriginal, offsets[3])
	copy(out[dataOffset:], payload)
	return out
}

func TestExifInfoParsesFields(t *testing.T) {
	base := seedJPEG()
	for _, bigEndian := range []bool{false, true} {
		var order binary.ByteOrder = binary.LittleEndian
		if bigEndian {
			order = binary.BigEndian
		}
		tiff := tiffWithExif(order, "  Canon ", "EOS\nR5", "2026:01:02 03:04:05", "2025:12:31 23:59:58", 6)
		jpeg := appendAPP1(base, tiff)
		info := exifInfoBytes(jpeg)
		if info.Make != "Canon" || info.Model != "EOS R5" ||
			info.Date != "2025:12:31 23:59:58" || info.Orientation != 6 {
			t.Fatalf("bigEndian=%v info = %+v", bigEndian, info)
		}
		if got := exifInfo(bytes.NewReader(jpeg), int64(len(jpeg))); got != info {
			t.Fatalf("reader info = %+v, want %+v", got, info)
		}
	}

	// Without DateTimeOriginal, DateTimeDigitized is next, then DateTime.
	noOriginal := appendAPP1(base, tiffWithExif(binary.LittleEndian, "A", "B", "2020:01:01 00:00:00", "", 1))
	if info := exifInfoBytes(noOriginal); info.Date != "2020:01:01 00:00:00" || info.Make != "A" || info.Model != "B" {
		t.Fatalf("fallback info = %+v", info)
	}
	// Short strings use the inline value field.
	short := appendAPP1(base, tiffWithExif(binary.LittleEndian, "A", "B", "", "", 3))
	if info := exifInfoBytes(short); info.Make != "A" || info.Model != "B" || info.Date != "" || info.Orientation != 3 {
		t.Fatalf("inline info = %+v", info)
	}
}

func TestExifInfoRefusesBadStringOffsets(t *testing.T) {
	base := seedJPEG()
	tiff := tiffWithExif(binary.LittleEndian, "Canon", "EOS", "2020:01:01 00:00:00", "2021:02:03 04:05:06", 2)
	// Corrupt the Make value offset (IFD0 entry 0, value at offset 8+2+8).
	binary.LittleEndian.PutUint32(tiff[18:22], 0xffffff00)
	info := exifInfoBytes(appendAPP1(base, tiff))
	if info.Make != "" {
		t.Fatalf("bad offset Make = %q, want empty", info.Make)
	}
	if info.Model != "EOS" || info.Orientation != 2 {
		t.Fatalf("other tags should still parse: %+v", info)
	}
}

func TestCleanExifText(t *testing.T) {
	if got := cleanExifText([]byte("  Canon\x00junk")); got != "Canon" {
		t.Fatalf("NUL clean = %q", got)
	}
	if got := cleanExifText([]byte("EOS\t\n  R5\x7f")); got != "EOS R5" {
		t.Fatalf("control clean = %q", got)
	}
	if got := cleanExifText([]byte{'A', 0xff, 'B'}); got != "AB" {
		t.Fatalf("invalid utf8 clean = %q", got)
	}
	if got := cleanExifText([]byte(strings.Repeat("x", exifMaxString+40))); len(got) != exifMaxString {
		t.Fatalf("long clean length = %d, want %d", len(got), exifMaxString)
	}
}
