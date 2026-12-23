// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

const (
	// A folder icon asks this for every folder on screen, so a huge one is
	// only opened at its start.
	peekMaxEntries = 512
	peekPictures   = 3
)

// PeekResult is the reply to peekFolder: enough to draw a folder that shows
// what is in it.
type PeekResult struct {
	Path     string   `json:"path"`
	Count    int      `json:"count"`
	More     bool     `json:"more"`
	Pictures []string `json:"pictures"`
}

func peekFolder(path string) (PeekResult, *APIError) {
	clean, pathErr := expandPath(path)
	if pathErr != nil {
		return PeekResult{}, pathErr
	}
	info, err := os.Lstat(clean)
	parent, parentErr := os.Lstat(filepath.Dir(clean))
	if err != nil || parentErr != nil || !info.IsDir() {
		return PeekResult{}, apiError(errReadFailed, msgCouldNotOpenFolder)
	}
	// Drawing an icon must not wake a network share or a sleeping disk, so a
	// folder on another file system stays closed.
	here, ok := info.Sys().(*syscall.Stat_t)
	above, okAbove := parent.Sys().(*syscall.Stat_t)
	if !ok || !okAbove || here.Dev != above.Dev {
		return PeekResult{}, apiError(errReadFailed, msgCouldNotOpenFolder)
	}
	folder, err := os.OpenFile(clean, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return PeekResult{}, apiError(errReadFailed, msgCouldNotOpenFolder)
	}
	defer folder.Close()
	entries, err := folder.ReadDir(peekMaxEntries + 1)
	if err != nil && err != io.EOF {
		return PeekResult{}, apiError(errReadFailed, msgCouldNotOpenFolder)
	}

	result := PeekResult{Path: clean, Pictures: []string{}}
	if len(entries) > peekMaxEntries {
		entries, result.More = entries[:peekMaxEntries], true
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		result.Count++
		if kindOf(entry) == KindImage {
			result.Pictures = append(result.Pictures, filepath.Join(clean, entry.Name()))
		}
	}
	sort.Strings(result.Pictures)
	if len(result.Pictures) > peekPictures {
		result.Pictures = result.Pictures[:peekPictures]
	}
	return result, nil
}
