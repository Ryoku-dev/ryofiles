// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

// restoreTrashItem moves one top-level Trash item back to the original
// location recorded in its .trashinfo record. The source is confined to the
// matched Trash root through pinned directory descriptors, the destination
// folder must be a real directory and the original name must be free, so a
// restore can never overwrite an existing entry.
func restoreTrashItem(ctx context.Context, path, conflict string) (string, *APIError) {
	if strings.Contains(path, "\x00") {
		return "", apiError(errBadPath, msgBadPath)
	}
	clean, pathErr := expandTargetPath(path)
	if pathErr != nil {
		return "", pathErr
	}
	rootPath := matchingTrashRoot(clean)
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
	if !ok || inTrashStorage(info.OriginalPath) {
		return "", apiError(errTrashInfo, msgTrashInfo)
	}
	original := info.OriginalPath
	originalName := filepath.Base(original)

	if apiErr := checkSourceExists(clean); apiErr != nil {
		return "", apiErr
	}

	// a folder the person deleted after the file is made again, so the Trash does
	// not hold the file forever
	wants := filepath.Dir(original)
	undo, ok := makeRoom(wants, rootPath)
	if !ok {
		return "", apiError(errBadTarget, msgRestoreFolder)
	}
	back := false
	defer func() { undo(back) }()

	destRoot, realParent, destErr := openDestinationFolder(wants)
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
		if conflict != conflictKeepBoth {
			return "", apiError(errExists, msgExists)
		}
		free, apiErr := freeName(destRoot, originalName)
		if apiErr != nil {
			return "", apiErr
		}
		originalName, original = free, filepath.Join(wants, free)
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
	back = true
	return restored, nil
}

// fstabPath names the folders the system mounts. A var so a test can hold one.
var fstabPath = "/etc/fstab"

// makeRoom builds the folders a restore needs below the deepest one that is
// still there, from its descriptor and without following a link. It gives back
// what it made, or says it made nothing, when the disk the record was written to
// is not there any more, or the deepest folder left is not ours to write.
func makeRoom(wants, rootPath string) (func(bool), bool) {
	var steps []string
	top := wants
	for {
		if _, err := os.Stat(top); err == nil {
			break
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, false // a folder we may not look at is not ours to guess
		}
		steps = append([]string{filepath.Base(top)}, steps...)
		if above := filepath.Dir(top); above != top {
			top = above
			continue
		}
		return nil, false
	}
	if len(steps) == 0 {
		return func(bool) {}, true
	}
	// the drive may be out with its folder left behind, and a file under a mount
	// point that comes back later is lost to the person
	if here, root := deviceAt(top), deviceAt(rootPath); here == 0 || root == 0 || here != root {
		return nil, false
	}
	for _, out := range fixedMountsNotInSight() {
		if within(wants, out) {
			return nil, false
		}
	}
	fd, err := openDirNoSymlinks(top)
	if err != nil {
		return nil, false
	}
	if unix.Faccessat(fd, ".", unix.W_OK, unix.AT_EACCESS) != nil {
		unix.Close(fd)
		return nil, false
	}
	fds, ours := []int{fd}, make([]bool, len(steps))
	undo := func(restored bool) {
		if !restored {
			for i := min(len(fds)-1, len(steps)-1); i >= 0; i-- {
				if ours[i] {
					unix.Unlinkat(fds[i], steps[i], unix.AT_REMOVEDIR)
				}
			}
		}
		for _, one := range fds {
			unix.Close(one)
		}
	}
	for i, step := range steps {
		switch err := unix.Mkdirat(fds[i], step, 0o755); {
		case err == nil:
			ours[i] = true
		case !errors.Is(err, unix.EEXIST):
			undo(false)
			return nil, false
		}
		next, err := openFolder(fds[i], step)
		if err != nil {
			undo(false)
			return nil, false
		}
		fds = append(fds, next)
	}
	return undo, true
}

// fixedMountsNotInSight are the folders /etc/fstab names that the kernel does not
// report as mounted now, read the way trash_roots.go looks for a drive.
func fixedMountsNotInSight() []string {
	data, err := os.ReadFile(fstabPath)
	if err != nil {
		return nil
	}
	now, err := os.ReadFile(mountinfoPath)
	if err != nil {
		return nil // with no table from the kernel nothing can be called out of sight
	}
	present := parseMountPoints(now)
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || strings.HasPrefix(line, "#") {
			continue
		}
		if point := unescapeMountPoint(fields[1]); filepath.IsAbs(point) && !slices.Contains(present, point) {
			out = append(out, point)
		}
	}
	return out
}
