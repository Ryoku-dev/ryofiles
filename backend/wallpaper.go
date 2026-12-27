// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ryogami gives its own service 30 seconds.
const wallpaperWait = 40 * time.Second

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
		return msgWallpaperBroken
	}
	return ""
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
	// ryogami puts the path on a line with its options: a name that would read as one, or
	// end the line, goes by another.
	if strings.Contains(clean, "\n") || strings.Contains(clean, "--") {
		dir, err := os.MkdirTemp(os.Getenv("XDG_RUNTIME_DIR"), "ryofiles-")
		if err != nil {
			return apiError(errOperation, msgWallpaper)
		}
		defer os.RemoveAll(dir)
		link := filepath.Join(dir, "wallpaper"+filepath.Ext(clean))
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
