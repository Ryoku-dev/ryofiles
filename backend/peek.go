// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

const (
	// A folder icon asks this for every folder on screen, so a huge one is
	// only opened at its start. The rest of it is only counted, up to a point.
	peekMaxEntries = 512
	peekMaxCount   = 10000
	peekCards      = 3
)

// What says most about a folder looks out of it first.
var peekOrder = map[Kind]int{
	KindImage: 0, KindVideo: 1, KindDocument: 2, KindText: 3, KindAudio: 4, KindFile: 5, KindArchive: 6, KindDir: 7, KindLink: 8,
}

// PeekCard is one thing that looks out of a folder.
type PeekCard struct {
	Path string `json:"path"`
	Kind Kind   `json:"kind"`
}

// PeekResult is the reply to peekFolder: enough to draw a folder that shows
// what is in it.
type PeekResult struct {
	Path  string     `json:"path"`
	Count int        `json:"count"`
	More  bool       `json:"more"`
	Cards []PeekCard `json:"cards"`
}

func peekFolder(ctx context.Context, path string) (PeekResult, *APIError) {
	// A look that arrived after its folder was left must not wake a disk at all.
	if ctx.Err() != nil {
		return PeekResult{}, apiError(errCancelled, msgCancelled)
	}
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
	if ctx.Err() != nil {
		return PeekResult{}, apiError(errCancelled, msgCancelled)
	}
	if err != nil && err != io.EOF {
		return PeekResult{}, apiError(errReadFailed, msgCouldNotOpenFolder)
	}

	result := PeekResult{Path: clean, Cards: []PeekCard{}}
	if len(entries) > peekMaxEntries {
		names, _ := folder.Readdirnames(peekMaxCount - peekMaxEntries)
		result.More = len(names) == peekMaxCount-peekMaxEntries
		for _, name := range append(names, entries[peekMaxEntries].Name()) {
			if !strings.HasPrefix(name, ".") {
				result.Count++
			}
		}
		entries = entries[:peekMaxEntries]
	}
	for _, entry := range entries {
		if ctx.Err() != nil {
			return PeekResult{}, apiError(errCancelled, msgCancelled)
		}
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		result.Count++
		result.Cards = append(result.Cards, PeekCard{Path: filepath.Join(clean, entry.Name()), Kind: kindOf(entry)})
	}
	sort.Slice(result.Cards, func(i, j int) bool {
		a, b := result.Cards[i], result.Cards[j]
		if peekOrder[a.Kind] != peekOrder[b.Kind] {
			return peekOrder[a.Kind] < peekOrder[b.Kind]
		}
		return a.Path < b.Path
	})
	if len(result.Cards) > peekCards {
		result.Cards = result.Cards[:peekCards]
	}
	return result, nil
}
