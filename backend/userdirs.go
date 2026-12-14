// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// xdgDocumentsDir reads XDG_DOCUMENTS_DIR from the user-dirs file the
// desktop writes. Only that one key is parsed and no shell is involved: a
// value is used when it is a plain absolute path, or starts with the literal
// "$HOME", which is substituted here. Comments, other keys and anything
// malformed are ignored, and a later assignment wins like a shell would.
func xdgDocumentsDir(home string) string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(home, ".config")
	}
	file, err := os.Open(filepath.Join(base, "user-dirs.dirs"))
	if err != nil {
		return ""
	}
	defer file.Close()

	const key = "XDG_DOCUMENTS_DIR="
	docs := ""
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "#") {
			continue
		}
		value, ok := strings.CutPrefix(line, key)
		if !ok {
			continue
		}
		value = strings.Trim(strings.TrimSpace(value), `"`)
		if strings.ContainsRune(value, 0) {
			continue
		}
		switch {
		case strings.HasPrefix(value, "$HOME/"):
			value = filepath.Join(home, value[len("$HOME/"):])
		case value == "$HOME":
			value = home
		}
		if !filepath.IsAbs(value) {
			continue
		}
		docs = filepath.Clean(value)
	}
	return docs
}

// startPath picks the folder the app opens with, so path policy stays in Go.
// The desktop's Documents folder wins, then the usual home folders, then home
// itself. The answer is always an existing directory, so a machine without
// ~/Documents never starts on a failed listing (OB-031).
func startPath() (string, *APIError) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", apiError(errNoHome, msgNoHome)
	}
	candidates := []string{
		xdgDocumentsDir(home),
		filepath.Join(home, "Documents"),
		filepath.Join(home, "Pictures"),
		filepath.Join(home, "Downloads"),
	}
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if info, statErr := os.Stat(candidate); statErr == nil && info.IsDir() {
			return candidate, nil
		}
	}
	return home, nil
}
