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
	"time"
)

const (
	overviewMaxEntries = 4096
	overviewOld        = 30 * 24 * time.Hour
	overviewPictures   = 2
)

// OldFiles is what lies in a folder and has not changed for a month.
type OldFiles struct {
	Count    int      `json:"count"`
	Size     int64    `json:"size"`
	Pictures []string `json:"pictures"`
}

// OverviewResult is the reply to overview: the disk a folder is on, and what
// has been lying in that folder.
type OverviewResult struct {
	Path  string   `json:"path"`
	Total int64    `json:"total"`
	Free  int64    `json:"free"`
	Old   OldFiles `json:"old"`
}

// overview reads one folder and the disk it is on. It looks at names, sizes and
// dates only; a folder inside counts as one item without a size, because
// walking it could take minutes. A folder that is missing has nothing old in it.
func overview(path string, now time.Time) (OverviewResult, *APIError) {
	clean, pathErr := expandPath(path)
	if pathErr != nil {
		return OverviewResult{}, pathErr
	}
	result := OverviewResult{Path: clean, Old: OldFiles{Pictures: []string{}}}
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
	type picture struct {
		path    string
		changed time.Time
	}
	var pictures []picture
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		info, err := entry.Info()
		if err != nil || now.Sub(info.ModTime()) < overviewOld {
			continue
		}
		result.Old.Count++
		if info.Mode().IsRegular() {
			result.Old.Size += info.Size()
		}
		if kindOf(entry) == KindImage {
			pictures = append(pictures, picture{filepath.Join(clean, entry.Name()), info.ModTime()})
		}
	}
	sort.Slice(pictures, func(a, b int) bool { return pictures[a].changed.After(pictures[b].changed) })
	for i := 0; i < len(pictures) && i < overviewPictures; i++ {
		result.Old.Pictures = append(result.Old.Pictures, pictures[i].path)
	}
	return result, nil
}
