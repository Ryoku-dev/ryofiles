// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"errors"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// createEntry takes a listing's directory and a single new name. Never
// interpret a virtual location or a relative path against the backend's cwd.
func createEntry(req Request) (string, *APIError) {
	parent, name := req.Path, req.Name
	if !filepath.IsAbs(parent) && parent != "~" && !strings.HasPrefix(parent, "~/") {
		return "", apiError(errBadTarget, msgBadFolder)
	}
	dir, pathErr := expandTargetPath(parent)
	if pathErr != nil {
		return "", pathErr
	}
	if nameErr := validNewName(name); nameErr != nil {
		return "", nameErr
	}

	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", apiError(errBadTarget, msgBadFolder)
	}
	if leadsIntoHidden(dir, real) {
		return "", apiError(errBadTarget, msgShortcutFolder)
	}
	// Pin the directory without following a shortcut swapped in since. The
	// kernel claims the leaf in the same operation that creates it, even for a
	// dangling symlink collision.
	fd, err := openDirNoSymlinks(real)
	if err != nil {
		return "", createError(err)
	}
	defer unix.Close(fd)
	switch req.Cmd {
	case "createFolder":
		err = unix.Mkdirat(fd, name, 0700)
	case "createDocument":
		err = createDocument(fd, name)
	case "createFile":
		var file int
		file, err = unix.Openat(fd, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
		if err == nil {
			err = unix.Close(file)
		}
	default:
		return "", apiError(errUnknownCommand, msgUnknownCommand)
	}
	if err != nil {
		return "", createError(err)
	}
	return filepath.Join(dir, name), nil
}

func createError(err error) *APIError {
	switch {
	case errors.Is(err, unix.EEXIST):
		return apiError(errExists, msgExists)
	case errors.Is(err, unix.ELOOP):
		return apiError(errBadTarget, msgShortcutFolder)
	case errors.Is(err, unix.ENOENT), errors.Is(err, unix.ENOTDIR):
		return apiError(errBadTarget, msgBadFolder)
	case errors.Is(err, unix.EROFS):
		return apiError(errOperation, msgReadOnly)
	case errors.Is(err, unix.ENAMETOOLONG):
		return apiError(errBadPath, msgBadPath)
	default:
		return classifyOpError(err)
	}
}
