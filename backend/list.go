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
// directory read itself, so there is no stat per file. Size and mtime come
// later through a batched stat request, only for entries the frontend needs.
// A link gets one extra metadata call for its display hint, so its icon can
// show the target type under the link badge; the entry itself stays a link.
func listDir(path string) (ListResult, *APIError) {
	clean, pathErr := expandPath(path)
	if pathErr != nil {
		return ListResult{}, pathErr
	}

	entries, err := os.ReadDir(clean)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return ListResult{}, apiError(errReadFailed, msgNoSuchFolder)
	}
	if err != nil {
		return ListResult{}, apiError(errReadFailed, msgCouldNotOpenFolder)
	}

	result := ListResult{Path: clean, Entries: make([]Entry, 0, len(entries))}
	for _, entry := range entries {
		row := Entry{
			Name: entry.Name(),
			Path: filepath.Join(clean, entry.Name()),
			Kind: kindOf(entry),
		}
		if row.Kind == KindLink {
			row.LinkKind = targetKindOf(row.Path)
		}
		result.Entries = append(result.Entries, row)
	}
	return result, nil
}
