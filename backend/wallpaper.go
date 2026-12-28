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

// previewMaxPixels: up to here, in a file of at most stillMaxFileBytes, the preview has the
// memory for any PNG, so one it cannot read is damaged. Measured with noise: 6500 x 6500 works,
// 7500 x 7500 seldom does. 16 bits with see-through take more than twice as much a pixel.
const previewMaxPixels = 16 << 20

// addressFine is the ASCII punctuation that stands in a file:// address as it is, beside
// the letters, the digits and the space.
const addressFine = "!$&'()*+,-./:;=@[]_~"

// addressSafe says whether a name can stand in the address ryogami builds for its own copy.
// The address is not encoded: hash and question mark cut it short, and percent starts a code
// that need not be one. A quote, a brace and the like may not stand in an address, and on a real
// desktop the old picture stayed. Names beyond ASCII are shown.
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
	if own := filepath.Ext(path); own != "" {
		if _, ok := stillFormatFor(own, head[:], n); ok {
			return own
		}
	}
	for _, ending := range []string{".png", ".jpg", ".gif", ".bmp", ".webp"} {
		if _, ok := stillFormatFor(ending, head[:], n); ok {
			return ending
		}
	}
	return ".avif" // noWallpaper let nothing else through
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
	asked := context.WithValue(ctx, readerAsked{}, true)
	if _, err := thumbnailForContext(asked, path, 0); !whole || err != nil && err.Code == errThumbnail {
		if whole && pngHeavy(ctx, file) {
			return msgWallpaperLarge // the preview ran out of memory on a whole picture
		}
		return msgWallpaperBroken
	}
	return ""
}

// pngHeavy reports whether a PNG the preview failed on is whole and past the bounds above. The
// preview says the same of a picture it has no memory for as of a damaged one, so the file is
// asked: past the bounds, one whose checksums all hold is too large, any other is damaged.
func pngHeavy(ctx context.Context, file *os.File) bool {
	info, err := file.Stat()
	if err != nil {
		return false
	}
	var head [24]byte // the signature, then IHDR, which comes first and names the size
	if _, err := file.ReadAt(head[:], 0); err != nil ||
		!bytes.Equal(head[:8], pngSignature) || string(head[12:16]) != "IHDR" {
		return false
	}
	wide := int64(binary.BigEndian.Uint32(head[16:20]))
	high := int64(binary.BigEndian.Uint32(head[20:24]))
	if wide*high <= previewMaxPixels && info.Size() <= stillMaxFileBytes {
		return false // the preview has the memory for it, so what it met is damage
	}
	chunk, tail := make([]byte, 8), make([]byte, 4)
	for at := int64(8); at+12 <= info.Size(); {
		if _, err := file.ReadAt(chunk, at); err != nil {
			return false // it ends before the picture it said it held
		}
		length := int64(binary.BigEndian.Uint32(chunk[:4]))
		if at+12+length > info.Size() {
			return false // a chunk that reaches past the end
		}
		sum := crc32.NewIEEE()
		sum.Write(chunk[4:8])
		if _, err := io.CopyN(sum, io.NewSectionReader(file, at+8, length), length); err != nil {
			return false
		}
		if _, err := file.ReadAt(tail, at+8+length); err != nil ||
			binary.BigEndian.Uint32(tail) != sum.Sum32() {
			return false
		}
		if string(chunk[4:8]) == "IEND" {
			return true
		}
		if ctx.Err() != nil {
			return false
		}
		at += 12 + length
	}
	return false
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
