// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// A .trashinfo record is tiny: the spec stores one Path and one DeletionDate.
// The cap keeps a crafted file from turning a listing into an unbounded read.
const maxTrashInfoBytes = 64 * 1024

type trashInfo struct {
	OriginalPath string
}

// trashInfoDir pairs each Trash files directory with its info directory.
func trashInfoDir(filesRoot string) string {
	return filepath.Join(filepath.Dir(filesRoot), "info")
}

// trashBaseDir is the directory relative Path values are resolved against:
// the parent of the Trash directory itself, as the freedesktop spec defines.
func trashBaseDir(filesRoot string) string {
	top := filepath.Dir(filesRoot)
	if above := filepath.Dir(top); filepath.Base(above) == ".Trash" {
		top = above // a drive's shared folder, with one Trash for each user
	}
	return filepath.Dir(top)
}

// openTrashInfoDir opens the info directory as a pinned descriptor. The
// final component must be a real directory, not a symlink, and the opened
// path is the resolved one that was checked.
func openTrashInfoDir(filesRoot string) (*os.File, error) {
	dir := trashInfoDir(filesRoot)
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, unix.ENOTDIR
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	info, err = os.Lstat(real)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, unix.ENOTDIR
	}
	fd, err := openDirNoSymlinks(real)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), real), nil
}

// readTrashInfoAt reads one info record relative to an already opened info
// directory. O_NOFOLLOW refuses a symlinked record, the fstat check refuses
// special files such as a FIFO, and the size cap bounds the read.
//
// A record in a drive's own Trash may only lead back to that drive. Whoever had
// the stick before can have written it, and could name a place in the home
// folder where a file starts by itself.
func readTrashInfoAt(dir *os.File, name, filesRoot string) (trashInfo, bool) {
	baseDir := trashBaseDir(filesRoot)
	info, ok := readTrashRecord(dir, name, baseDir)
	if ok && driveTrash(filesRoot) && !within(info.OriginalPath, baseDir) {
		return trashInfo{}, false
	}
	return info, ok
}

// driveTrash tells a Trash that lies on a drive from the person's own one.
func driveTrash(filesRoot string) bool {
	name := filepath.Base(filepath.Dir(filesRoot))
	return strings.HasPrefix(name, ".Trash-") || filepath.Base(filepath.Dir(filepath.Dir(filesRoot))) == ".Trash"
}

func readTrashRecord(dir *os.File, name, baseDir string) (trashInfo, bool) {
	fd, err := unix.Openat(int(dir.Fd()), name+".trashinfo",
		unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return trashInfo{}, false
	}
	file := os.NewFile(uintptr(fd), name+".trashinfo")
	defer file.Close()

	var stat unix.Stat_t
	if err := unix.Fstat(fd, &stat); err != nil {
		return trashInfo{}, false
	}
	if stat.Mode&unix.S_IFMT != unix.S_IFREG {
		return trashInfo{}, false
	}
	if stat.Size < 0 || stat.Size > maxTrashInfoBytes {
		return trashInfo{}, false
	}
	data, err := io.ReadAll(io.LimitReader(file, maxTrashInfoBytes+1))
	if err != nil || len(data) > maxTrashInfoBytes {
		return trashInfo{}, false
	}
	return parseTrashInfo(data, baseDir)
}

// parseTrashInfo reads the subset of the freedesktop trash info format the
// app needs: the first line must be [Trash Info], and the first Path key
// wins. Unknown lines and other keys are ignored as the spec requires.
func parseTrashInfo(data []byte, baseDir string) (trashInfo, bool) {
	if len(data) == 0 || strings.IndexByte(string(data), 0) >= 0 {
		return trashInfo{}, false
	}
	lines := strings.Split(string(data), "\n")
	if len(lines) == 0 || strings.TrimSuffix(lines[0], "\r") != "[Trash Info]" {
		return trashInfo{}, false
	}
	rawPath := ""
	havePath := false
	for _, line := range lines[1:] {
		line = strings.TrimSuffix(line, "\r")
		if line == "" {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		if key != "Path" || havePath {
			continue
		}
		rawPath = strings.TrimSpace(line[eq+1:])
		havePath = true
	}
	if !havePath || rawPath == "" {
		return trashInfo{}, false
	}
	decoded, ok := unescapeTrashPath(rawPath)
	if !ok {
		return trashInfo{}, false
	}
	original, ok := resolveTrashOriginal(decoded, baseDir)
	if !ok {
		return trashInfo{}, false
	}
	return trashInfo{OriginalPath: original}, true
}

// unescapeTrashPath decodes the URL-style percent escapes the spec uses for
// Path values. A malformed escape or a NUL byte makes the record unusable.
func unescapeTrashPath(raw string) (string, bool) {
	if raw == "" {
		return "", false
	}
	var b strings.Builder
	b.Grow(len(raw))
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c == '%' {
			if i+2 >= len(raw) {
				return "", false
			}
			high, okHigh := hexValue(raw[i+1])
			low, okLow := hexValue(raw[i+2])
			if !okHigh || !okLow {
				return "", false
			}
			value := high<<4 | low
			if value == 0 {
				return "", false
			}
			b.WriteByte(value)
			i += 2
			continue
		}
		if c == 0 {
			return "", false
		}
		b.WriteByte(c)
	}
	return b.String(), true
}

func hexValue(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

// resolveTrashOriginal turns a decoded Path value into a clean absolute path.
// Relative values resolve from the directory holding the Trash directory.
// Traversal components, the root directory and NUL are refused.
func resolveTrashOriginal(decoded, baseDir string) (string, bool) {
	if decoded == "" || strings.ContainsRune(decoded, '\x00') {
		return "", false
	}
	for _, part := range strings.Split(decoded, "/") {
		if part == ".." {
			return "", false
		}
	}
	path := decoded
	if !strings.HasPrefix(path, "/") {
		if baseDir == "" || !filepath.IsAbs(baseDir) {
			return "", false
		}
		path = filepath.Join(baseDir, path)
	}
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) || clean == "/" {
		return "", false
	}
	name := filepath.Base(clean)
	if name == "" || name == "." || name == ".." {
		return "", false
	}
	return clean, true
}

// inTrashStorage reports whether clean sits inside any Trash directory
// itself, so a restore can never write metadata or files back into Trash.
func inTrashStorage(clean string) bool {
	return inTrashStorageAmong(trashRoots(), clean)
}

func inTrashStorageAmong(roots []string, clean string) bool {
	for _, root := range roots {
		top := filepath.Dir(root)
		if clean == top || strings.HasPrefix(clean, top+string(os.PathSeparator)) {
			return true
		}
	}
	return false
}
