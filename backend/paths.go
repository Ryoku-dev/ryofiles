// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// expandTargetPath is the boundary for commands that act on a path. An empty
// name must never silently become the home directory: a display-only row with
// no path, or a truncated request, would otherwise target home.
func expandTargetPath(path string) (string, *APIError) {
	if strings.TrimSpace(path) == "" {
		return "", apiError(errBadTarget, msgBadPath)
	}
	return expandPath(path)
}

// expandPath turns a user-supplied path into a clean absolute one. An empty
// path means the home directory; ~ and ~/... are expanded.
func expandPath(path string) (string, *APIError) {
	if strings.Contains(path, "\x00") {
		return "", apiError(errBadPath, msgBadPath)
	}
	// JSON cannot carry a name that is not UTF-8: every bad byte arrives here as
	// U+FFFD, so the path could name a different file. Refuse it.
	// ponytail: such a file stays untouchable here; escape names both ways if that matters
	if strings.ContainsRune(path, utf8.RuneError) {
		return "", apiError(errBadPath, msgUnreadableName)
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", apiError(errNoHome, msgNoHome)
	}

	switch {
	case path == "" || path == "~":
		path = home
	case strings.HasPrefix(path, "~/"):
		path = filepath.Join(home, path[2:])
	}

	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", apiError(errBadPath, msgResolvePath)
	}
	return filepath.Clean(absolute), nil
}
