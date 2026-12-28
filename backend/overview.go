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
	"time"
)

const (
	overviewMaxEntries = 4096
	overviewOld        = 30 * 24 * time.Hour
	overviewLargest    = 8
	overviewNewest     = 6
)

// OldFiles is what lies in a folder and has not changed for a month.
type OldFiles struct {
	Count   int       `json:"count"`
	Size    int64     `json:"size"`
	Largest []OldFile `json:"largest"`
}

// NewFile is an entry and when it changed, in Unix seconds.
type NewFile struct {
	Path     string `json:"path"`
	Kind     Kind   `json:"kind"`
	Modified int64  `json:"modified"`
}

// OldFile is one of the files that would free the most.
type OldFile struct {
	Path string `json:"path"`
	Kind Kind   `json:"kind"`
	Size int64  `json:"size"`
}

// OverviewResult is the reply to overview: the disk a folder is on, and what
// has been lying in that folder.
type OverviewResult struct {
	Path  string   `json:"path"`
	Total int64    `json:"total"`
	Free  int64    `json:"free"`
	Old   OldFiles `json:"old"`
	// whether there was a folder to look into; without one nothing is known of it
	Looked bool `json:"looked"`
	// what changed last, folders too
	Newest []NewFile `json:"newest"`
}

// overview reads one folder and the disk it is on. It looks at names, sizes and
// dates only; a folder inside counts as one item without a size, because
// walking it could take minutes. A folder that is missing has nothing old in it.
// The reader left the folder it was drawn for: the walk stops at the next name.
func overview(ctx context.Context, path string, now time.Time) (OverviewResult, *APIError) {
	if ctx.Err() != nil {
		return OverviewResult{}, apiError(errCancelled, msgCancelled)
	}
	clean, pathErr := expandPath(path)
	if pathErr != nil {
		return OverviewResult{}, pathErr
	}
	result := OverviewResult{Path: clean, Old: OldFiles{Largest: []OldFile{}}, Newest: []NewFile{}}
	var disk syscall.Statfs_t
	if err := syscall.Statfs(clean, &disk); err != nil {
		// the folder may not exist yet; the disk above it does
		if err := syscall.Statfs(filepath.Dir(clean), &disk); err != nil {
			return OverviewResult{}, apiError(errReadFailed, msgCouldNotOpenFolder)
		}
	}
	result.Total = int64(disk.Blocks) * int64(disk.Bsize)
	result.Free = int64(disk.Bavail) * int64(disk.Bsize)

	folder, err := os.OpenFile(clean, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return result, nil
	}
	defer folder.Close()
	entries, err := folder.ReadDir(overviewMaxEntries)
	if err != nil && err != io.EOF {
		return result, nil
	}
	result.Looked = true
	for _, entry := range entries {
		if ctx.Err() != nil {
			return OverviewResult{}, apiError(errCancelled, msgCancelled)
		}
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		result.Newest = append(result.Newest, NewFile{filepath.Join(clean, entry.Name()), kindOf(entry), info.ModTime().Unix()})
		if now.Sub(info.ModTime()) < overviewOld {
			continue
		}
		result.Old.Count++
		if info.Mode().IsRegular() {
			result.Old.Size += info.Size()
			result.Old.Largest = append(result.Old.Largest, OldFile{filepath.Join(clean, entry.Name()), kindOf(entry), info.Size()})
		}
	}
	sort.SliceStable(result.Newest, func(a, b int) bool { return result.Newest[a].Modified > result.Newest[b].Modified })
	result.Newest = result.Newest[:min(len(result.Newest), overviewNewest)]
	sort.SliceStable(result.Old.Largest, func(a, b int) bool { return result.Old.Largest[a].Size > result.Old.Largest[b].Size })
	result.Old.Largest = result.Old.Largest[:min(len(result.Old.Largest), overviewLargest)]
	return result, nil
}
