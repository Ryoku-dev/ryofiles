// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// linkEntry is an explicit Link Here request. Unlike copying a tree, this
// intentionally records an absolute path outside the destination. Keep the
// selected name (including a shortcut's own path) and never open its data.
func linkEntry(path, target string) (string, *APIError) {
	source, apiErr := expandTargetPath(path)
	if apiErr != nil {
		return "", apiErr
	}
	if apiErr := validNewName(filepath.Base(source)); apiErr != nil {
		return "", apiErr
	}
	info, err := os.Stat(source)
	if errors.Is(err, os.ErrNotExist) {
		return "", apiError(errBadSource, msgSourceGone)
	}
	if err != nil {
		return "", apiError(errBadSource, msgBadSource)
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return "", apiError(errUnsupported, msgLinkType)
	}

	root, name, full, apiErr := destinationFor(source, target)
	if apiErr != nil {
		return "", apiErr
	}
	defer root.Close()
	if info.IsDir() && targetInsideSource(source, filepath.Dir(full)) {
		return "", apiError(errBadTarget, msgOutsideSource)
	}
	// Symlink creates the leaf exclusively inside the pinned directory.
	// A competitor claiming the name since destinationFor wins the race.
	if err := root.Symlink(source, name); err != nil {
		switch {
		case errors.Is(err, os.ErrExist):
			return "", apiError(errExists, msgExists)
		case errors.Is(err, unix.EOPNOTSUPP):
			return "", apiError(errUnsupported, msgLinkUnsupported)
		default:
			return "", classifyOpError(err)
		}
	}
	return full, nil
}
