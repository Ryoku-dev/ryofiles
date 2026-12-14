// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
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
	})
}
