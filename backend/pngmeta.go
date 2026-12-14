// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"sort"
	"strings"
)

// tinyPNG is the failure marker from the freedesktop spec: a valid but empty
// looking one-pixel PNG. It lets other readers recognise a failed thumbnail.
var tinyPNG = func() []byte {
	data, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")
	if err != nil {
		panic(err)
	}
	return data
}()

const (
	maxPNGChunk  = 64 * 1024
	maxPNGText   = 16 * 1024
	maxPNGChunks = 4096
)

// pngChunkLength reads and bounds checks the chunk header at offset, which
// must have room for the 12 byte header. The reader and the writer must agree
// on what a chunk may claim before either touches its payload.
func pngChunkLength(data []byte, offset int) (int, bool) {
	length := int(binary.BigEndian.Uint32(data[offset : offset+4]))
	if length < 0 || length > maxPNGChunk || offset+12+length > len(data) {
		return 0, false
	}
	return length, true
}

// readPNGMetadata reads tEXt chunks only. It does not decode pixels, so a
// hostile PNG cannot reach an image decoder here. Lengths are checked before
// every slice, and the work is bounded.
func readPNGMetadata(data []byte) (map[string]string, error) {
	if !bytes.HasPrefix(data, pngSignature) || len(data) < 12 {
		return nil, errors.New("not a PNG")
	}
	meta := make(map[string]string)
	for offset := len(pngSignature); offset+12 <= len(data); {
		length, ok := pngChunkLength(data, offset)
		if !ok {
			return nil, errors.New("bad PNG chunk")
		}
		want := binary.BigEndian.Uint32(data[offset+8+length : offset+12+length])
		if crc32.ChecksumIEEE(data[offset+4:offset+8+length]) != want {
			return nil, errors.New("bad PNG checksum")
		}
		kind := string(data[offset+4 : offset+8])
		if kind == "tEXt" && length <= maxPNGText {
			parsePNGText(data[offset+8:offset+8+length], meta)
		}
		if kind == "IEND" {
			return meta, nil
		}
		offset += 12 + length
	}
	return nil, errors.New("PNG has no end")
}

// parsePNGText splits one tEXt payload into its keyword and value. A payload
// without a separator is ignored, as the spec allows.
func parsePNGText(payload []byte, meta map[string]string) {
	part := bytes.SplitN(payload, []byte{0}, 2)
	if len(part) == 2 {
		meta[string(part[0])] = string(part[1])
	}
}

// readPNGMetadataAt reads the tEXt chunks of a PNG through a ReaderAt. It
// reads the signature, one header per chunk and the payload of tEXt chunks
// only, so a cache hit does not read the image data. The tEXt checksums are
// verified; skipped chunks are never decoded here. The work is bounded by the
// file size, the chunk size and the chunk count.
func readPNGMetadataAt(r io.ReaderAt, size int64) (map[string]string, error) {
	if size < int64(len(pngSignature)) || size > maxCachedPNG {
		return nil, errors.New("bad PNG size")
	}
	header := make([]byte, len(pngSignature))
	if _, err := r.ReadAt(header, 0); err != nil || !bytes.Equal(header, pngSignature) {
		return nil, errors.New("not a PNG")
	}
	meta := make(map[string]string)
	offset := int64(len(pngSignature))
	for count := 0; count < maxPNGChunks; count++ {
		if offset+12 > size {
			return nil, errors.New("bad PNG chunk")
		}
		var head [8]byte
		if _, err := r.ReadAt(head[:], offset); err != nil {
			return nil, errors.New("bad PNG chunk")
		}
		length := int64(binary.BigEndian.Uint32(head[:4]))
		if length > maxPNGChunk || offset+12+length > size {
			return nil, errors.New("bad PNG chunk")
		}
		kind := string(head[4:8])
		if kind == "tEXt" {
			if length > maxPNGText {
				return nil, errors.New("bad PNG chunk")
			}
			payload := make([]byte, length+4)
			if _, err := r.ReadAt(payload, offset+8); err != nil {
				return nil, errors.New("bad PNG chunk")
			}
			if !pngTextChecksum(head[4:8], payload) {
				return nil, errors.New("bad PNG checksum")
			}
			parsePNGText(payload[:length], meta)
		}
		if kind == "IEND" {
			return meta, nil
		}
		offset += 12 + length
	}
	return nil, errors.New("too many PNG chunks")
}

// pngTextChecksum checks the CRC of one tEXt chunk. The four checksum bytes
// ride at the end of payload because the reader fetched them in the same read,
// so verifying costs no second seek.
func pngTextChecksum(kind, payload []byte) bool {
	want := binary.BigEndian.Uint32(payload[len(payload)-4:])
	checksum := crc32.NewIEEE()
	checksum.Write(kind)
	checksum.Write(payload[:len(payload)-4])
	return checksum.Sum32() == want
}

// writePNGMetadata inserts tEXt chunks just before IEND and leaves the image
// data untouched. Keys are sorted so the same input always yields the same
// output. This is only ever called on a PNG produced by the sandbox decoder.
func writePNGMetadata(data []byte, values map[string]string) ([]byte, error) {
	if !bytes.HasPrefix(data, pngSignature) {
		return nil, errors.New("not a PNG")
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		if strings.ContainsAny(key, "\x00\n\r") || len(key) > 128 {
			return nil, errors.New("bad metadata key")
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)

	var chunks bytes.Buffer
	for _, key := range keys {
		value := values[key]
		if strings.ContainsAny(value, "\x00") || len(value) > maxPNGText {
			return nil, errors.New("bad metadata value")
		}
		payload := append([]byte(key), 0)
		payload = append(payload, value...)
		var chunk bytes.Buffer
		binary.Write(&chunk, binary.BigEndian, uint32(len(payload)))
		chunk.WriteString("tEXt")
		chunk.Write(payload)
		checksum := crc32.ChecksumIEEE(chunk.Bytes()[4:])
		binary.Write(&chunk, binary.BigEndian, checksum)
		chunks.Write(chunk.Bytes())
	}

	iend := -1
	for offset := len(pngSignature); offset+12 <= len(data); {
		length, ok := pngChunkLength(data, offset)
		if !ok {
			return nil, errors.New("bad PNG chunk")
		}
		if string(data[offset+4:offset+8]) == "IEND" {
			iend = offset
			break
		}
		offset += 12 + length
	}
	if iend < 0 {
		return nil, errors.New("PNG has no end")
	}

	result := make([]byte, 0, len(data)+chunks.Len())
	result = append(result, data[:iend]...)
	result = append(result, chunks.Bytes()...)
	result = append(result, data[iend:]...)
	return result, nil
}

// metadataMatches verifies that a cached PNG belongs to the file we are
// asking about. A stale or swapped cache entry is a miss, never a hit.
func metadataMatches(meta map[string]string, uri, mtime, size string) bool {
	return meta["Thumb::URI"] == uri &&
		meta["Thumb::MTime"] == mtime &&
		meta["Thumb::Size"] == size
}
