// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// trashFilesRoot is the same desktop Trash the UI browses. It is derived from
// HOME, not from a path the UI sends.
func trashFilesRoot() (string, *APIError) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", apiError(errNoHome, msgNoHome)
	}
	return filepath.Join(home, ".local", "share", "Trash", "files"), nil
}

// deleteTrashItem removes one item from the desktop Trash permanently. The
// path must sit inside one of the enumerated trash roots, and the delete is
// confined to that root by its descriptor, so a path outside any Trash cannot
// delete anything else. The root itself must be a real directory:
// os.OpenRoot follows a symlinked root name, which would delete through the
// link. There is no shell and no network here.
func deleteTrashItem(ctx context.Context, path string) *APIError {
	if strings.Contains(path, "\x00") {
		return apiError(errBadPath, msgBadPath)
	}
	clean, pathErr := expandTargetPath(path)
	if pathErr != nil {
		return pathErr
	}
	rootPath := matchingTrashRoot(clean)
	if rootPath == "" {
		return apiError(errBadTarget, msgNotInTrash)
	}
	relative, err := filepath.Rel(rootPath, clean)
	if err != nil || relative == "." || relative == ".." ||
		strings.HasPrefix(relative, ".."+string(os.PathSeparator)) ||
		filepath.IsAbs(relative) {
		return apiError(errBadTarget, msgNotInTrash)
	}

	if err := ctx.Err(); err != nil {
		return apiError(errCancelled, msgCancelled)
	}

	// F12: refuse a symlinked root. Resolving it and deleting through the
	// target would legitimise a delete outside Trash, so we never do that.
	info, err := os.Lstat(rootPath)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return apiError(errBadTarget, msgNotInTrash)
	}

	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return apiError(errOperation, msgOperation)
	}
	defer root.Close()
	// OB-025: the delete starts at the opened root and follows no link.
	dir, err := root.Open(".")
	if err != nil {
		return apiError(errOperation, msgOperation)
	}
	defer dir.Close()
	if err := removeAllAt(int(dir.Fd()), relative); err != nil {
		return apiError(errOperation, msgOperation)
	}
	// A top-level item's info record goes with it; a nested path inside a
	// trashed folder keeps the folder's record intact.
	if filepath.Base(relative) == relative {
		if infoDir, infoErr := openTrashInfoDir(rootPath); infoErr == nil {
			_ = unix.Unlinkat(int(infoDir.Fd()), relative+".trashinfo", 0)
			infoDir.Close()
		}
	}
	return nil
}
