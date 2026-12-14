// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
)

// Desktop entries can carry Exec lines, so Open never hands one to GIO.
// Three independent checks decide what counts as one:
//   - the name: shared-mime-info globs *.desktop and *.kdelnk as
//     application/x-desktop
//   - the first bytes: the group headers its magic rules match
//   - GIO itself: the content type that `gio open` will act on, from the same
//     MIME database, so a glob or magic rule we do not list is still caught
var (
	desktopExtensions = []string{".desktop", ".kdelnk"}
	desktopMarkers    = [][]byte{
		[]byte("[desktop entry]"),
		[]byte("[kde desktop entry]"),
		[]byte("[desktop action"),
	}
	desktopContentTypes = map[string]bool{"application/x-desktop": true}
)

func hasDesktopExtension(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	for _, known := range desktopExtensions {
		if ext == known {
			return true
		}
	}
	return false
}

func hasDesktopMarker(head []byte) bool {
	lower := bytes.ToLower(head)
	for _, marker := range desktopMarkers {
		if bytes.Contains(lower, marker) {
			return true
		}
	}
	return false
}

// gioContentType asks GIO which content type it gives a file. It is a
// variable so tests can answer without the host's MIME database. The argv
// is fixed and the path follows `--`, as for every other gio call.
var gioContentType = realGioContentType

func realGioContentType(ctx context.Context, path string) (string, error) {
	output, err := exec.CommandContext(ctx, gioBin, "info", "-a", "standard::content-type", "--", path).Output()
	if err != nil {
		return "", err
	}
	return parseContentType(output)
}

// parseContentType reads the one attribute line `gio info -a` prints.
func parseContentType(output []byte) (string, error) {
	const key = "standard::content-type:"
	scanner := bufio.NewScanner(bytes.NewReader(output))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if value, ok := strings.CutPrefix(line, key); ok {
			if value = strings.TrimSpace(value); value != "" {
				return value, nil
			}
		}
	}
	return "", errors.New("no content type")
}
