// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// setPermissionsEntry updates the basic rwxrwxrwx (0o777) access bits on a
// regular file or folder without changing ownership or elevating privileges.
// Ancestors and the final component are pinned without following symlinks so a
// swapped link can never redirect chmod onto another target.
func setPermissionsEntry(path string, perm *int) (PermissionsResult, *APIError) {
	if perm == nil || *perm < 0 || *perm > 0o777 {
		return PermissionsResult{}, apiError(errBadRequest, msgInvalidPerm)
	}
	if path == trashLocation {
		return PermissionsResult{}, apiError(errBadTarget, msgBadPath)
	}
	clean, pathErr := expandTargetPath(path)
	if pathErr != nil {
		return PermissionsResult{}, pathErr
	}
	parent := filepath.Dir(clean)
	base := filepath.Base(clean)
	if parent == clean || base == "." || base == ".." || base == "/" {
		return PermissionsResult{}, apiError(errBadTarget, msgBadPath)
	}

	parentReal, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return PermissionsResult{}, permError(err)
	}
	dirFd, err := openDirNoSymlinks(parentReal)
	if err != nil {
		return PermissionsResult{}, permError(err)
	}
	defer unix.Close(dirFd)

	entryFd, err := unix.Openat(dirFd, base, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return PermissionsResult{}, permError(err)
	}
	defer unix.Close(entryFd)

	var st unix.Stat_t
	if err := unix.Fstat(entryFd, &st); err != nil {
		return PermissionsResult{}, permError(err)
	}
	switch st.Mode & unix.S_IFMT {
	case unix.S_IFLNK:
		return PermissionsResult{}, apiError(errBadTarget, msgPermSymlink)
	case unix.S_IFREG, unix.S_IFDIR:
	default:
		return PermissionsResult{}, apiError(errUnsupported, msgPermUnsupported)
	}

	// Preserve any special mode bits (setuid/setgid/sticky) and update only 0o777.
	targetMode := (st.Mode & 0o7000) | (uint32(*perm) & 0o777)
	procFD := fmt.Sprintf("/proc/self/fd/%d", entryFd)
	if err := unix.Chmod(procFD, targetMode); err != nil {
		return PermissionsResult{}, permError(err)
	}

	info, err := os.Stat(procFD)
	if err != nil {
		return PermissionsResult{}, permError(err)
	}
	return PermissionsResult{
		Path:        clean,
		Permissions: info.Mode().String(),
		Mode:        int(info.Mode().Perm()),
	}, nil
}

func permError(err error) *APIError {
	if errors.Is(err, unix.EROFS) {
		return apiError(errOperation, msgReadOnly)
	}
	return classifyOpError(err)
}
