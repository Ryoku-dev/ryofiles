// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

const (
	maxNameBytes     = 255
	copyBufferBytes  = 32 * 1024
	readlinkBufBytes = 4096
	headerProbeBytes = 512
)

// validNewName rejects names that could escape the parent directory.
func validNewName(name string) *APIError {
	if strings.TrimSpace(name) == "" {
		return apiError(errBadName, msgEnterName)
	}
	if name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") || len(name) > maxNameBytes {
		return apiError(errBadName, msgBadName)
	}
	return nil
}

// openDestinationFolder opens the target folder as a confined root. The
// final component must be a real directory, not a symlink: a symlink here
// could point into ~/.config/autostart and turn a copy into code execution at
// next login. os.Root keeps every later write inside that folder even if a
// component is swapped while we work.
func openDestinationFolder(target string) (*os.Root, string, *APIError) {
	cleanTarget, pathErr := expandTargetPath(target)
	if pathErr != nil {
		return nil, "", pathErr
	}
	info, err := os.Lstat(cleanTarget)
	if err != nil {
		return nil, "", apiError(errBadTarget, msgBadFolder)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, "", apiError(errBadTarget, msgShortcutFolder)
	}
	if !info.IsDir() {
		return nil, "", apiError(errBadTarget, msgBadFolder)
	}
	// OB-002: resolve ancestor symlinks before opening, so the folder that is
	// opened is the folder the check validated.
	realTarget, err := filepath.EvalSymlinks(cleanTarget)
	if err != nil {
		return nil, "", apiError(errBadTarget, msgBadFolder)
	}
	info, err = os.Lstat(realTarget)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, "", apiError(errBadTarget, msgBadFolder)
	}
	root, err := os.OpenRoot(realTarget)
	if err != nil {
		return nil, "", apiError(errBadTarget, msgUnusableFolder)
	}
	return root, realTarget, nil
}

// destinationFor checks that the destination folder is a real directory and
// that the source's name is still free there.
func destinationFor(path, target string) (*os.Root, string, string, *APIError) {
	root, realTarget, apiErr := openDestinationFolder(target)
	if apiErr != nil {
		return nil, "", "", apiErr
	}
	name := filepath.Base(filepath.Clean(path))
	if name == "." || name == ".." || name == "" {
		root.Close()
		return nil, "", "", apiError(errBadName, msgBadName)
	}
	if _, err := root.Lstat(name); err == nil {
		root.Close()
		return nil, "", "", apiError(errExists, msgExists)
	} else if !os.IsNotExist(err) {
		// OB-007: only not-found means the name is free.
		root.Close()
		return nil, "", "", apiError(errBadTarget, msgCannotCheck)
	}
	return root, name, filepath.Join(realTarget, name), nil
}

// openDirNoSymlinks pins a directory before a rename. The path must already
// be resolved; RESOLVE_NO_SYMLINKS makes a late symlink swap fail instead of
// silently redirecting the rename.
func openDirNoSymlinks(path string) (int, error) {
	return unix.Openat2(unix.AT_FDCWD, path, &unix.OpenHow{
		Flags:   uint64(unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC),
		Resolve: unix.RESOLVE_NO_SYMLINKS,
	})
}

// renameNoReplaceAt is an atomic no-replace rename between two pinned
// directories. AT_FDCWD absolute paths would be resolved again at call time,
// which can differ from the path that was checked.
// OB-003: dirfds make the rename use the same directories as the check.
// A var so a test can force EXDEV and exercise the cross-device path
// without a second filesystem.
var renameNoReplaceAt = func(oldDirFd int, oldName string, newDirFd int, newName string) error {
	return unix.Renameat2(oldDirFd, oldName, newDirFd, newName, unix.RENAME_NOREPLACE)
}

func renameError(err error) *APIError {
	if errors.Is(err, unix.EEXIST) {
		return apiError(errExists, msgExists)
	}
	return classifyOpError(err)
}

// classifyOpError maps a filesystem failure from a copy, move or rename to
// one distinct pinned message per cause (OB-033), so the notice explains
// itself instead of collapsing everything into "Operation failed". Messages
// carry no paths (OB-009); an unrecognized cause stays the generic failure.
func classifyOpError(err error) *APIError {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, unix.EACCES), errors.Is(err, unix.EPERM):
		return apiError(errOperation, msgWriteDenied)
	case errors.Is(err, unix.ENOSPC), errors.Is(err, unix.EDQUOT):
		return apiError(errOperation, msgNoSpace)
	case errors.Is(err, unix.ENOENT):
		return apiError(errBadSource, msgSourceGone)
	}
	if apiErr, ok := err.(*APIError); ok {
		return apiErr
	}
	return apiError(errOperation, msgOperation)
}

// checkSourceExists reports a vanished source before any guard that would
// mask it with a destination-worded message. The checks below re-validate
// through pinned descriptors, so this is an honest message, not a trust.
func checkSourceExists(clean string) *APIError {
	if _, err := os.Lstat(clean); err != nil {
		if errors.Is(err, unix.ENOENT) {
			return apiError(errBadSource, msgSourceGone)
		}
		return apiError(errBadSource, msgBadSource)
	}
	return nil
}

// renameEntry renames within the same folder. It never overwrites.
func renameEntry(path, name string) (string, *APIError) {
	clean, pathErr := expandTargetPath(path)
	if pathErr != nil {
		return "", pathErr
	}
	if nameErr := validNewName(name); nameErr != nil {
		return "", nameErr
	}
	sourceDir, err := filepath.EvalSymlinks(filepath.Dir(clean))
	if err != nil {
		return "", apiError(errBadSource, msgBadSource)
	}
	dirFd, err := openDirNoSymlinks(sourceDir)
	if err != nil {
		return "", apiError(errBadSource, msgBadSource)
	}
	defer unix.Close(dirFd)
	if err := renameNoReplaceAt(dirFd, filepath.Base(clean), dirFd, name); err != nil {
		return "", renameError(err)
	}
	return filepath.Join(sourceDir, name), nil
}

// targetInsideSource checks the real destination, not the path string the UI
// sent. A symlinked ancestor can make a path look outside the source while it
// resolves back inside it; copying through that alias recurses forever.
func targetInsideSource(source, target string) bool {
	realSource, err := filepath.EvalSymlinks(source)
	if err != nil {
		return true
	}
	realTarget, err := filepath.EvalSymlinks(target)
	if err != nil {
		return true
	}
	if realTarget == realSource || strings.HasPrefix(realTarget, realSource+string(os.PathSeparator)) {
		return true
	}
	sourceInfo, err := os.Stat(realSource)
	if err != nil {
		return true
	}
	targetInfo, err := os.Stat(realTarget)
	if err != nil {
		return true
	}
	// OB-006: compare identity too, so an alias cannot fool the path check.
	return os.SameFile(sourceInfo, targetInfo)
}

// copyEntry copies a file, symlink or directory tree without following
// symlinks into other trees, and writes only inside the target root.
func copyEntry(ctx context.Context, path, target string) (string, *APIError) {
	clean, pathErr := expandTargetPath(path)
	if pathErr != nil {
		return "", pathErr
	}
	cleanTarget, targetErr := expandTargetPath(target)
	if targetErr != nil {
		return "", targetErr
	}
	if apiErr := checkSourceExists(clean); apiErr != nil {
		return "", apiErr
	}
	if targetInsideSource(clean, cleanTarget) {
		return "", apiError(errBadTarget, msgOutsideSource)
	}
	if err := ctx.Err(); err != nil {
		return "", apiError(errCancelled, msgCancelled)
	}
	root, name, full, destErr := destinationFor(path, target)
	if destErr != nil {
		return "", destErr
	}
	defer root.Close()

	sourceDir, err := filepath.EvalSymlinks(filepath.Dir(clean))
	if err != nil {
		return "", apiError(errBadSource, msgBadSource)
	}
	sourceFd, err := openDirNoSymlinks(sourceDir)
	if err != nil {
		return "", apiError(errBadSource, msgBadSource)
	}
	defer unix.Close(sourceFd)

	// OB-004: walk by pinned directory fd, never by reopened path strings.
	dirs := make([]pendingDirMode, 0)
	created, err := copyPathAt(ctx, sourceFd, filepath.Base(clean), root, name, &dirs)
	if err != nil {
		if created {
			// OB-029: a failed copy must not leave a half-finished tree. The
			// destination name was free when it was checked, so everything
			// under it came from this copy.
			_ = root.RemoveAll(name)
		}
		if apiErr, ok := err.(*APIError); ok {
			return "", apiErr
		}
		if ctx.Err() != nil || err == context.Canceled || err == context.DeadlineExceeded {
			return "", apiError(errCancelled, msgCancelled)
		}
		return "", classifyOpError(err)
	}
	applyDirModes(root, dirs)
	return full, nil
}

// safeLinkTarget refuses absolute links and relative links that climb above
// the destination root. Root.Symlink writes the target verbatim, so a link
// that escapes here would point outside the folder the user chose.
func safeLinkTarget(relative, target string) bool {
	if target == "" || filepath.IsAbs(target) || strings.Contains(target, "\x00") {
		return false
	}
	joined := filepath.Clean(filepath.Join(filepath.Dir(relative), target))
	if joined == ".." || strings.HasPrefix(joined, ".."+string(os.PathSeparator)) {
		return false
	}
	return true
}

// copyWithContext checks cancellation between reads so a long file copy can
// stop at a bounded granularity without wrapping the reader.
func copyWithContext(ctx context.Context, dst io.Writer, src io.Reader) error {
	buf := make([]byte, copyBufferBytes)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, readErr := src.Read(buf)
		if n > 0 {
			if _, err := dst.Write(buf[:n]); err != nil {
				return err
			}
		}
		if readErr == io.EOF {
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}

// pendingDirMode remembers a copied directory's final permissions until the
// whole tree has landed. Creating it writable lets the copy fill a read-only
// source folder, and holding the mode until the end keeps a failed copy
// removable.
type pendingDirMode struct {
	path string
	perm os.FileMode
}

// applyDirModes sets the source permissions after the tree is complete. It
// walks deepest first, so a restrictive parent cannot block a child. A
// filesystem that cannot store the mode keeps the owner-writable mode from
// the copy, because a complete copy is better than a failed one.
func applyDirModes(root *os.Root, dirs []pendingDirMode) {
	for i := len(dirs) - 1; i >= 0; i-- {
		_ = root.Chmod(dirs[i].path, dirs[i].perm)
	}
}

// copyPathAt copies one entry into root. The boolean reports whether it
// created the entry, so copyEntry can remove a failed top-level copy.
func copyPathAt(ctx context.Context, dirFd int, name string, root *os.Root, relative string, dirs *[]pendingDirMode) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	var stat unix.Stat_t
	if err := unix.Fstatat(dirFd, name, &stat, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return false, err
	}
	mode := stat.Mode & unix.S_IFMT
	perm := os.FileMode(stat.Mode & 0777)

	switch mode {
	case unix.S_IFLNK:
		buf := make([]byte, readlinkBufBytes)
		n, err := unix.Readlinkat(dirFd, name, buf)
		if err != nil {
			return false, err
		}
		target := string(buf[:n])
		// OB-005: a copied shortcut must stay inside the chosen destination.
		if !safeLinkTarget(relative, target) {
			return false, apiError(errBadTarget, msgUnsafeLink)
		}
		if err := root.Symlink(target, relative); err != nil {
			return false, err
		}
		return true, nil
	case unix.S_IFDIR:
		// OB-029: create the directory writable so its children can land even
		// when the source is read-only. applyDirModes sets the real mode once
		// the whole tree is complete.
		if err := root.Mkdir(relative, perm|0o700); err != nil {
			return false, err
		}
		*dirs = append(*dirs, pendingDirMode{path: relative, perm: perm})
		childFd, err := unix.Openat2(dirFd, name, &unix.OpenHow{
			Flags:   uint64(unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC),
			Resolve: unix.RESOLVE_NO_SYMLINKS,
		})
		if err != nil {
			return true, err
		}
		dir := os.NewFile(uintptr(childFd), name)
		entries, err := dir.ReadDir(-1)
		if err != nil {
			dir.Close()
			return true, err
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				dir.Close()
				return true, err
			}
			if _, err := copyPathAt(ctx, childFd, entry.Name(), root,
				filepath.Join(relative, entry.Name()), dirs); err != nil {
				dir.Close()
				return true, err
			}
		}
		return true, dir.Close()
	case unix.S_IFREG:
		fd, err := unix.Openat2(dirFd, name, &unix.OpenHow{
			Flags:   uint64(unix.O_RDONLY | unix.O_CLOEXEC),
			Resolve: unix.RESOLVE_NO_SYMLINKS,
		})
		if err != nil {
			return false, err
		}
		in := os.NewFile(uintptr(fd), name)
		defer in.Close()
		out, err := root.OpenFile(relative,
			os.O_WRONLY|os.O_CREATE|os.O_EXCL|unix.O_NOFOLLOW, perm)
		if err != nil {
			return false, err
		}
		if err := copyWithContext(ctx, out, in); err != nil {
			out.Close()
			return true, err
		}
		if err := out.Close(); err != nil {
			return true, err
		}
		return true, nil
	default:
		return false, fmt.Errorf("not a regular file")
	}
}

// moveEntry uses one atomic no-replace rename when it can. rename refuses
// with EXDEV when source and destination sit on different filesystems
// (man 2 rename), and the move then falls back to copy-then-remove with the
// same guards, the same open destination root and the OB-029 partial-tree
// cleanup on the copy phase.
func moveEntry(ctx context.Context, path, target string) (string, *APIError) {
	full, _, _, apiErr := moveEntryChecked(ctx, path, target, false)
	return full, apiErr
}

func moveEntryChecked(ctx context.Context, path, target string, noCrossDevice bool) (string, string, bool, *APIError) {
	clean, pathErr := expandTargetPath(path)
	if pathErr != nil {
		return "", "", false, pathErr
	}
	cleanTarget, targetErr := expandTargetPath(target)
	if targetErr != nil {
		return "", "", false, targetErr
	}
	if apiErr := checkSourceExists(clean); apiErr != nil {
		return "", "", false, apiErr
	}
	if targetInsideSource(clean, cleanTarget) {
		return "", "", false, apiError(errBadTarget, msgOutsideSource)
	}
	root, name, full, destErr := destinationFor(path, target)
	if destErr != nil {
		return "", "", false, destErr
	}
	defer root.Close()

	sourceDir, err := filepath.EvalSymlinks(filepath.Dir(clean))
	if err != nil {
		return "", "", false, apiError(errBadSource, msgBadSource)
	}
	sourceFd, err := openDirNoSymlinks(sourceDir)
	if err != nil {
		return "", "", false, apiError(errBadSource, msgBadSource)
	}
	defer unix.Close(sourceFd)

	destDir := filepath.Dir(full)
	destFd, err := openDirNoSymlinks(destDir)
	if err != nil {
		return "", "", false, apiError(errBadTarget, msgBadFolder)
	}
	defer unix.Close(destFd)

	resolvedSource := filepath.Join(sourceDir, filepath.Base(clean))
	err = renameNoReplaceAt(sourceFd, filepath.Base(clean), destFd, filepath.Base(full))
	if err == nil {
		return full, resolvedSource, false, nil
	}
	if !errors.Is(err, unix.EXDEV) {
		return "", "", false, renameError(err)
	}
	if noCrossDevice {
		return "", "", false, apiError(errBadTarget, msgCrossDeviceMove)
	}
	moved, apiErr := moveAcrossDevices(ctx, clean, sourceFd, root, name, full)
	if apiErr != nil {
		return "", "", false, apiErr
	}
	return moved, resolvedSource, true, nil
}

// moveAcrossDevices is the EXDEV fallback (OB-034): copy the tree into the
// already open destination root, then remove the source through its pinned
// fd. Once the copy has fully landed the removal always proceeds, even if a
// cancel arrived meanwhile, because stopping there would silently leave a
// duplicate. A removal that fails says so instead of claiming a clean move.
func moveAcrossDevices(ctx context.Context, clean string, sourceFd int, root *os.Root, name, full string) (string, *APIError) {
	dirs := make([]pendingDirMode, 0)
	created, err := copyPathAt(ctx, sourceFd, filepath.Base(clean), root, name, &dirs)
	if err != nil {
		if created {
			_ = root.RemoveAll(name)
		}
		if apiErr, ok := err.(*APIError); ok {
			return "", apiErr
		}
		if ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return "", apiError(errCancelled, msgCancelled)
		}
		return "", classifyOpError(err)
	}
	applyDirModes(root, dirs)
	if err := removeTreeAt(sourceFd, filepath.Base(clean)); err != nil {
		return "", apiError(errOperation, msgMoveCopyLeftOriginal)
	}
	return full, nil
}

// removeTreeAt deletes one entry under a pinned directory, bottom-up through
// open descriptors and never through a path string. Symlinks are unlinked as
// links, so removing a moved tree can never reach a target outside it.
func removeTreeAt(parentFd int, name string) error {
	var stat unix.Stat_t
	if err := unix.Fstatat(parentFd, name, &stat, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return err
	}
	if stat.Mode&unix.S_IFMT != unix.S_IFDIR {
		return unix.Unlinkat(parentFd, name, 0)
	}
	childFd, err := unix.Openat2(parentFd, name, &unix.OpenHow{
		Flags:   uint64(unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC),
		Resolve: unix.RESOLVE_NO_SYMLINKS,
	})
	if err != nil {
		return err
	}
	dir := os.NewFile(uintptr(childFd), name)
	entries, err := dir.ReadDir(-1)
	if err != nil {
		dir.Close()
		return err
	}
	for _, entry := range entries {
		if err := removeTreeAt(childFd, entry.Name()); err != nil {
			dir.Close()
			return err
		}
	}
	if err := dir.Close(); err != nil {
		return err
	}
	return unix.Unlinkat(parentFd, name, unix.AT_REMOVEDIR)
}

func trashEntry(ctx context.Context, path string) (string, *APIError) {
	clean, pathErr := expandTargetPath(path)
	if pathErr != nil {
		return "", pathErr
	}
	before := trashEntryPaths(trashRoots())
	// OB-010: a stuck gio call must release its worker on cancel or timeout.
	timed, cancel := gioContext(ctx)
	defer cancel()
	if err := gioRunner(timed, "trash", "--", clean); err != nil {
		return "", gioError(timed, err)
	}
	return findNewTrashEntry(clean, before), nil
}

// unsafeToOpen returns the path GIO should actually open, or the reason the
// path cannot be verified. Only a verified safe path may be handed to GIO:
// the string returned on failure must never be opened downstream.
// OB-008: the resolved path, not the supplied name, is what GIO opens.
// F4/F5: the check runs under the request deadline and refuses non-regular
// files, so a FIFO cannot block a worker before the deadline exists.
var openCheckedFile = func(ctx context.Context, name string, flag int, perm os.FileMode) (*os.File, error) {
	return os.OpenFile(name, flag, perm)
}

func unsafeToOpen(ctx context.Context, path string) (string, *APIError) {
	refuse := func() (string, *APIError) {
		return "", apiError(errBadTarget, msgCannotCheck)
	}
	clean, pathErr := expandPath(path)
	if pathErr != nil {
		return refuse()
	}
	if hasDesktopExtension(clean) {
		return "", apiError(errUnsafeFile, msgUnsafeDesktop)
	}
	resolved, linkErr := filepath.EvalSymlinks(clean)
	if linkErr != nil {
		return refuse()
	}
	if hasDesktopExtension(resolved) {
		return "", apiError(errUnsafeFile, msgUnsafeDesktop)
	}
	info, err := os.Lstat(resolved)
	if err != nil || !info.Mode().IsRegular() {
		return refuse()
	}
	if err := ctx.Err(); err != nil {
		return "", apiError(errCancelled, msgCancelled)
	}
	file, err := openCheckedFile(ctx, resolved, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return refuse()
	}
	defer file.Close()
	buf := make([]byte, headerProbeBytes)
	n, err := file.Read(buf)
	if err != nil && n == 0 {
		return refuse()
	}
	if err := ctx.Err(); err != nil {
		return "", apiError(errCancelled, msgCancelled)
	}
	if hasDesktopMarker(buf[:n]) {
		return "", apiError(errUnsafeFile, msgUnsafeDesktop)
	}
	// The last word is GIO's: it is the type `gio open` will act on. A query
	// that fails or times out refuses the open rather than guessing.
	// OB-027: GIO's own classification catches .kdelnk and other variants.
	contentType, err := gioContentType(ctx, resolved)
	if err != nil {
		if ctx.Err() != nil {
			return "", apiError(errCancelled, msgCancelled)
		}
		return refuse()
	}
	if desktopContentTypes[contentType] {
		return "", apiError(errUnsafeFile, msgUnsafeDesktop)
	}
	return resolved, nil
}

func openEntry(ctx context.Context, path string) *APIError {
	clean, pathErr := expandTargetPath(path)
	if pathErr != nil {
		return pathErr
	}
	// Desktop entries can carry Exec lines. Nautilus and Dolphin both had
	// CVEs where opening one ran a command without a real prompt. We never
	// auto-execute one; the user can inspect it as text instead. This also
	// checks the target of a symlink whose name ends in something harmless.
	// OB-017: one deadline covers the guard and the activation. OB-004/F5:
	// it is created before the guard so a stuck check cannot hold a worker.
	timed, cancel := gioContext(ctx)
	defer cancel()
	// A folder is a legitimate open target. It has no desktop-entry payload,
	// so it goes straight to GIO; the content guard is only for files.
	if info, err := os.Stat(clean); err == nil && info.IsDir() {
		if err := gioRunner(timed, "open", "--", clean); err != nil {
			return gioError(timed, err)
		}
		return nil
	}
	openPath, apiErr := unsafeToOpen(timed, clean)
	if apiErr != nil {
		return apiErr
	}
	if err := gioRunner(timed, "open", "--", openPath); err != nil {
		return gioError(timed, err)
	}
	return nil
}
