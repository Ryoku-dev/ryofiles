// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// restoreTrashItem moves one top-level Trash item back to the original
// location recorded in its .trashinfo record. The source is confined to the
// matched Trash root through pinned directory descriptors, the destination
// folder must be a real directory and the original name must be free, so a
// restore can never overwrite an existing entry.
func restoreTrashItem(ctx context.Context, path string) (string, *APIError) {
	if strings.Contains(path, "\x00") {
		return "", apiError(errBadPath, msgBadPath)
	}
	clean, pathErr := expandTargetPath(path)
	if pathErr != nil {
		return "", pathErr
	}
	roots := trashRoots()
	rootPath := matchingTrashRootIn(roots, clean)
	if rootPath == "" {
		return "", apiError(errBadTarget, msgNotInTrash)
	}
	relative, err := filepath.Rel(rootPath, clean)
	if err != nil || relative == "." || relative == ".." ||
		strings.HasPrefix(relative, ".."+string(os.PathSeparator)) ||
		filepath.IsAbs(relative) || filepath.Base(relative) != relative {
		return "", apiError(errBadTarget, msgNotInTrash)
	}

	if err := ctx.Err(); err != nil {
		return "", apiError(errCancelled, msgCancelled)
	}

	infoDir, err := openTrashInfoDir(rootPath)
	if err != nil {
		return "", apiError(errTrashInfo, msgTrashInfo)
	}
	defer infoDir.Close()
	info, ok := readTrashInfoAt(infoDir, relative, rootPath)
	if !ok || inTrashStorageAmong(roots, info.OriginalPath) {
		return "", apiError(errTrashInfo, msgTrashInfo)
	}
	original := info.OriginalPath
	originalName := filepath.Base(original)

	if apiErr := checkSourceExists(clean); apiErr != nil {
		return "", apiErr
	}

	destRoot, realParent, destErr := openDestinationFolder(filepath.Dir(original))
	if destErr != nil {
		return "", apiError(errBadTarget, msgRestoreFolder)
	}
	defer destRoot.Close()
	// a link on the drive could still lead away from it
	if driveTrash(rootPath) {
		base, err := filepath.EvalSymlinks(trashBaseDir(rootPath))
		if err != nil || !within(realParent, base) || deviceAt(realParent) != deviceAt(rootPath) {
			return "", apiError(errBadTarget, msgRestoreFolder)
		}
	}
	if _, err := destRoot.Lstat(originalName); err == nil {
		return "", apiError(errExists, msgExists)
	} else if !os.IsNotExist(err) {
		return "", apiError(errBadTarget, msgCannotCheck)
	}

	// The source Trash root must be a real directory before it is pinned;
	// a symlinked root would let a restore reach through the link.
	rootInfo, err := os.Lstat(rootPath)
	if err != nil || !rootInfo.IsDir() || rootInfo.Mode()&os.ModeSymlink != 0 {
		return "", apiError(errBadTarget, msgNotInTrash)
	}
	realRoot, err := filepath.EvalSymlinks(rootPath)
	if err != nil {
		return "", apiError(errBadTarget, msgNotInTrash)
	}
	rootInfo, err = os.Lstat(realRoot)
	if err != nil || !rootInfo.IsDir() || rootInfo.Mode()&os.ModeSymlink != 0 {
		return "", apiError(errBadTarget, msgNotInTrash)
	}
	sourceFd, err := openDirNoSymlinks(realRoot)
	if err != nil {
		return "", apiError(errBadTarget, msgNotInTrash)
	}
	defer unix.Close(sourceFd)
	destFd, err := openDirNoSymlinks(realParent)
	if err != nil {
		return "", apiError(errBadTarget, msgRestoreFolder)
	}
	defer unix.Close(destFd)

	if err := ctx.Err(); err != nil {
		return "", apiError(errCancelled, msgCancelled)
	}

	restored := original
	err = renameNoReplaceAt(sourceFd, relative, destFd, originalName)
	if err != nil && errors.Is(err, unix.EXDEV) {
		moved, apiErr := moveAcrossDevices(ctx, clean, sourceFd, destRoot, originalName, original)
		if apiErr != nil {
			return "", apiErr
		}
		restored = moved
	} else if err != nil {
		return "", renameError(err)
	}

	// The files entry is gone, so the Trash record is no longer listed even
	// if this cleanup fails. A completed restore must not be reported as an
	// error the UI would show as a failure.
	_ = unix.Unlinkat(int(infoDir.Fd()), relative+".trashinfo", 0)
	return restored, nil
}
