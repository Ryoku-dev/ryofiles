// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// trashLocation is the virtual listing path the frontend uses for the merged
// Trash view. It is a protocol token, never a filesystem path, and the QML
// side keeps the identical constant in protocol.js.
const trashLocation = "trash:"

// mountinfoPath is a var so tests can point the trash-root enumeration at a
// fixture instead of the live kernel mount table.
var mountinfoPath = "/proc/self/mountinfo"

// parseMountPoints reads mount point paths out of mountinfo content. Field 5
// is the mount point; the kernel octal-escapes spaces, tabs, newlines and
// backslashes in it, which is undone here.
func parseMountPoints(data []byte) []string {
	var points []string
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		fields := strings.Split(scanner.Text(), " ")
		if len(fields) < 5 {
			continue
		}
		point := unescapeMountPoint(fields[4])
		if filepath.IsAbs(point) {
			points = append(points, point)
		}
	}
	return points
}

func unescapeMountPoint(raw string) string {
	if !strings.Contains(raw, `\`) {
		return raw
	}
	var b strings.Builder
	for i := 0; i < len(raw); i++ {
		if raw[i] == '\\' && i+3 < len(raw) {
			if value, err := strconv.ParseUint(raw[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(value))
				i += 3
				continue
			}
		}
		b.WriteByte(raw[i])
	}
	return b.String()
}

// mountTrashFilesRoot applies the freedesktop trash spec's safety rules to
// one mount's top-level trash directory: a real directory, never a symlink,
// owned by this user, mode 0700, with a files subdirectory. This extends the
// refusal a redirected home Trash root already gets (8bf56d5) to every root
// the app lists or deletes from.
func mountTrashFilesRoot(mount string, uid int) string {
	top := filepath.Join(mount, ".Trash-"+strconv.Itoa(uid))
	info, err := os.Lstat(top)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return ""
	}
	if info.Mode().Perm() != 0o700 {
		return ""
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok && stat.Uid != uint32(uid) {
		return ""
	}
	files := filepath.Join(top, "files")
	info, err = os.Lstat(files)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return ""
	}
	return files
}

// trashRoots returns every Trash files directory this user can see (OB-036):
// the home Trash first, then each mounted filesystem's top-level trash.
// Duplicates are dropped and the order is stable, so the merged listing is
// deterministic. The home root is trusted as before; only mount roots pass
// the spec gates, because any writable mount point could carry a planted
// trash directory.
func trashRoots() []string {
	roots := make([]string, 0, 4)
	seen := make(map[string]bool)
	add := func(root string) {
		if root == "" || seen[root] {
			return
		}
		seen[root] = true
		roots = append(roots, root)
	}
	if home, err := trashFilesRoot(); err == nil {
		add(home)
	}
	uid := os.Getuid()
	data, err := os.ReadFile(mountinfoPath)
	if err != nil {
		return roots
	}
	for _, mount := range parseMountPoints(data) {
		add(mountTrashFilesRoot(mount, uid))
	}
	return roots
}

// listTrash merges every trash root into one listing. Entries carry real
// absolute paths, so stat, thumbnails, open and permanent delete work on
// them unchanged. A root that cannot be read is skipped: one vanished or
// locked mount must not turn the whole Trash view into an error.
func listTrash() (ListResult, *APIError) {
	result := ListResult{Path: trashLocation, Entries: make([]Entry, 0)}
	for _, root := range trashRoots() {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			result.Entries = append(result.Entries, Entry{
				Name: entry.Name(),
				Path: filepath.Join(root, entry.Name()),
				Kind: kindOf(entry),
			})
		}
	}
	return result, nil
}

// matchingTrashRoot returns the trash files directory that contains clean,
// or "" when none does. Containment is by path first; the delete itself is
// then confined to the matched root through os.Root, as before.
func matchingTrashRoot(clean string) string {
	for _, root := range trashRoots() {
		relative, err := filepath.Rel(root, clean)
		if err != nil || relative == "." || relative == ".." ||
			strings.HasPrefix(relative, ".."+string(os.PathSeparator)) ||
			filepath.IsAbs(relative) {
			continue
		}
		return root
	}
	return ""
}
