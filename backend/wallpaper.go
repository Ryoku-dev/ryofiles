// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"hash/crc32"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ryogami gives its own service 30 seconds.
const wallpaperWait = 40 * time.Second

// addressFine is the ASCII punctuation that stands in a file:// address as it is, beside
// the letters, the digits and the space.
const addressFine = "!$&'()*+,-./:;=@[]_~"

// addressSafe says whether a name can stand in the address ryogami builds for its own copy.
// The address is not encoded, so hash and question mark cut it short, percent starts a code
// that need not be one, and a quote, brace, pipe, angle bracket, backslash, caret or control
// character breaks it or the line it sits on. Such a name is reported as set with the old
// picture behind it. Characters beyond ASCII are left alone: the desktop shows them.
func addressSafe(name string) bool {
	for i := 0; i < len(name); i++ {
		switch c := name[i]; {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c >= 0x80:
		case c == ' ' || strings.IndexByte(addressFine, c) >= 0:
		default:
			return false
		}
	}
	return true
}

// pictureEnding is a known picture ending for the file: its own when that names the picture
// inside, and the ending of the picture otherwise. The link's name is what the desktop shows,
// and ryogami only takes a known ending, so a bad or missing one would lose the wallpaper.
func pictureEnding(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	var head [12]byte
	n, _ := file.ReadAt(head[:], 0)
	inside := ""
	switch {
	case n >= 8 && bytes.Equal(head[:8], pngSignature):
		inside = ".png"
	case n >= 3 && bytes.Equal(head[:3], jpegMagic):
		inside = ".jpg"
	case n >= 6 && (bytes.Equal(head[:6], gif87aMagic) || bytes.Equal(head[:6], gif89aMagic)):
		inside = ".gif"
	case n >= 2 && bytes.Equal(head[:2], bmpMagic):
		inside = ".bmp"
	case n >= 12 && bytes.Equal(head[:4], riffMagic) && bytes.Equal(head[8:12], webpMagic):
		inside = ".webp"
	case n >= 12 && string(head[4:8]) == "ftyp": // what noWallpaper reads as AVIF
		inside = ".avif"
	}
	if own := filepath.Ext(path); strings.EqualFold(own, inside) {
		return own
	}
	return inside
}

// canSetWallpaper: only a Ryoku desktop has the program that draws the wallpaper.
func canSetWallpaper() bool {
	_, err := exec.LookPath("ryogami")
	return err == nil
}

// noWallpaper says why the desktop could not show a picture, or nothing. Ryogami takes
// any file with the right ending and calls it done, and what is missing of a picture
// shows as grey. It goes by what is in the file, since a picture with another picture's
// ending is shown all the same.
func noWallpaper(ctx context.Context, path string) string {
	file, info, err := openSource(path)
	if err != nil {
		return msgCouldNotRead
	}
	defer file.Close()
	var head [12]byte
	n, _ := file.ReadAt(head[:], 0)
	whole := string(head[4:8]) == "ftyp" // AVIF, for the preview to judge
	for ending := range stillFormats {
		format, ok := stillFormatFor(ending, head[:], n)
		if !ok {
			continue
		}
		data := io.NewSectionReader(file, 0, info.Size())
		whole = !stillCut(file, format, info.Size()) && (format != stillJPEG || jpegWhole(data))
		_, _ = data.Seek(0, io.SeekStart)
		config, err := stillDecodeConfig(format, data)
		if whole && err == nil && int64(config.Width)*int64(config.Height) > shrinkMaxPixels {
			if format == stillJPEG {
				return "" // the desktop reads it smaller, and a preview may give up
			}
			return msgWallpaperLarge // Qt stops at the same size
		}
		break
	}
	if _, err := thumbnailForContext(ctx, path, 0); !whole || err != nil && err.Code == errThumbnail {
		if pngHeavy(ctx, file) {
			return msgWallpaperLarge // the preview ran out of memory on a whole picture
		}
		return msgWallpaperBroken
	}
	return ""
}

// pngHeavy reports whether the open file is a whole PNG heavier than the memory the picture
// decoders here are given. The preview answers a picture it ran out of memory on the same way
// it answers a damaged one, so the chunks are walked once, in order, and their own checksums
// compared: only a picture that is all there and really large is called large. A cut or bent
// one stays damaged, and so does a small one no decoder can finish.
func pngHeavy(ctx context.Context, file *os.File) bool {
	info, err := file.Stat()
	if err != nil {
		return false
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return false
	}
	head := make([]byte, 8+8+13+4) // the signature and the IHDR chunk, which comes first
	if _, err := io.ReadFull(file, head); err != nil {
		return false
	}
	if !bytes.Equal(head[:8], pngSignature) || !bytes.Equal(head[12:16], []byte("IHDR")) {
		return false
	}
	if binary.BigEndian.Uint32(head[8:12]) != 13 || !pngTextChecksum(head[12:16], head[16:33]) {
		return false
	}
	wide := int64(binary.BigEndian.Uint32(head[16:20]))
	high := int64(binary.BigEndian.Uint32(head[20:24]))
	chunk, tail := make([]byte, 8), make([]byte, 4)
	for {
		if _, err := io.ReadFull(file, chunk); err != nil {
			return false // it ends before the picture it said it held
		}
		length := int64(binary.BigEndian.Uint32(chunk[:4]))
		if length > info.Size() {
			return false // it claims more than the file holds
		}
		sum := crc32.NewIEEE()
		sum.Write(chunk[4:8])
		if read, err := io.CopyN(sum, file, length); err != nil || read != length {
			return false
		}
		if _, err := io.ReadFull(file, tail); err != nil {
			return false
		}
		if binary.BigEndian.Uint32(tail) != sum.Sum32() {
			return false
		}
		if string(chunk[4:8]) == "IEND" {
			return wide*high > stillMaxPixels || info.Size() > stillMaxFileBytes
		}
		if ctx.Err() != nil {
			return false
		}
	}
}

// setWallpaper gives a picture to the desktop, the same way Dolphin does on Ryoku. The
// desktop keeps a copy of its own, so the picture may go away with its drive.
func setWallpaper(ctx context.Context, path string) *APIError {
	clean, apiErr := expandTargetPath(path)
	if apiErr != nil {
		return apiErr
	}
	info, err := os.Stat(clean)
	if os.IsNotExist(err) {
		return apiError(errBadSource, msgSourceGone)
	}
	if err != nil || !info.Mode().IsRegular() {
		return apiError(errBadSource, msgWallpaper)
	}
	if why := noWallpaper(ctx, clean); why != "" {
		return apiError(errBadSource, why)
	}
	// ryogami puts the path on a line with its options and takes the name of the file into an
	// address: a name that would read as an option, end the line, or not stand in an address,
	// goes by a link of a name that does.
	if !addressSafe(filepath.Base(clean)) || strings.Contains(clean, "\n") || strings.Contains(clean, "--") {
		dir, err := os.MkdirTemp(os.Getenv("XDG_RUNTIME_DIR"), "ryofiles-")
		if err != nil {
			return apiError(errOperation, msgWallpaper)
		}
		defer os.RemoveAll(dir)
		link := filepath.Join(dir, "wallpaper"+pictureEnding(clean))
		if err := os.Symlink(clean, link); err != nil {
			return apiError(errOperation, msgWallpaper)
		}
		clean = link
	}
	timed, stop := context.WithTimeout(ctx, wallpaperWait)
	defer stop()
	out, err := exec.CommandContext(timed, "ryogami", "wallpaper", "import", clean).CombinedOutput()
	switch said := string(out); {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return apiError(errCancelled, msgCancelled)
	case strings.Contains(said, "not reachable"):
		return apiError(errOperation, msgWallpaperOff)
	case strings.Contains(said, "no space left"):
		return apiError(errOperation, msgNoSpace)
	}
	return apiError(errOperation, msgWallpaper)
}
