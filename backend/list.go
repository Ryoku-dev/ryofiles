// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// listDir reads one directory. os.ReadDir gets the entry type from the
// directory read itself, so there is no stat per file. Size and owner come
// later through a batched stat request, only for entries the frontend needs.
// A folder shown in the order of its dates needs them all before it opens, so
// dates asks for them here: one lstat each, and no look into the folders.
// A link gets one extra metadata call for its display hint, so its icon can
// show the target type under the link badge; the entry itself stays a link.
func listDir(path string, dates bool) (ListResult, *APIError) {
	clean, pathErr := expandPath(path)
	if pathErr != nil {
		return ListResult{}, pathErr
	}

	stamp := folderStamp(clean)
	entries, err := os.ReadDir(clean)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return ListResult{}, apiError(errNoFolder, msgNoSuchFolder)
	}
	if err != nil {
		return ListResult{}, apiError(errReadFailed, msgCouldNotOpenFolder)
	}

	result := ListResult{Path: clean, Dated: dates, Stamp: stamp, Entries: make([]Entry, 0, len(entries))}
	for _, entry := range entries {
		row := Entry{
			Name: entry.Name(),
			Path: filepath.Join(clean, entry.Name()),
			Kind: kindOf(entry),
		}
		if row.Kind == KindLink {
			row.LinkKind = targetKindOf(row.Path)
		}
		if dates {
			if info, err := entry.Info(); err == nil {
				row.Modified = info.ModTime().Unix()
			}
		}
		result.Entries = append(result.Entries, row)
	}
	return result, nil
}
