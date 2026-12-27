// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// trashLocation is the virtual listing path the frontend uses for the merged
// Trash view. It is a protocol token, never a filesystem path, and the QML
// side keeps the identical constant in protocol.js.
const trashLocation = "trash:"

// mountinfoPath is a var so tests can point the trash-root enumeration at a
// fixture instead of the live kernel mount table.
var mountinfoPath = "/proc/self/mountinfo"

// mountEntry is one mount: the disk it is from, which part of that disk, and
// where it hangs.
type mountEntry struct{ device, root, point string }

// parseMounts reads mountinfo content. Fields 3 to 5 are the device, the root
// inside it and the mount point; the kernel octal-escapes spaces, tabs,
// newlines and backslashes in the paths, which is undone here.
func parseMounts(data []byte) []mountEntry {
	var mounts []mountEntry
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		fields := strings.Split(scanner.Text(), " ")
		if len(fields) < 5 {
			continue
		}
		point := unescapeMountPoint(fields[4])
		if filepath.IsAbs(point) {
			mounts = append(mounts, mountEntry{device: fields[2], root: unescapeMountPoint(fields[3]), point: point})
		}
	}
	return mounts
}

func parseMountPoints(data []byte) []string {
	var points []string
	for _, mount := range parseMounts(data) {
		points = append(points, mount.point)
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

// plainDrive tells a FAT or exFAT drive, as most sticks are. Every file on one
// shows the same access, and files get new inode numbers when it is mounted
// again. A var for tests.
var plainDrive = func(path string) bool {
	var drive unix.Statfs_t
	return unix.Statfs(path, &drive) == nil && (drive.Type == unix.MSDOS_SUPER_MAGIC || drive.Type == unix.EXFAT_SUPER_MAGIC)
}

// deviceAt is the disk a file is on, 0 when it cannot be told. A var for tests.
var deviceAt = func(path string) uint64 {
	at, _, _ := stampAt(path)
	return at.Dev
}

// trashTops are the two places the freedesktop spec gives a user's Trash on a
// drive, in the order gio takes them. An administrator's shared folder counts
// only with the sticky bit, or others could take a Trash away.
func trashTops(mount string, uid int) []string {
	own := strconv.Itoa(uid)
	tops := []string{filepath.Join(mount, ".Trash-"+own)}
	shared := filepath.Join(mount, ".Trash")
	if info, err := os.Lstat(shared); err == nil && info.IsDir() && info.Mode()&os.ModeSticky != 0 {
		tops = append([]string{filepath.Join(shared, own)}, tops...)
	}
	return tops
}

// safeTrashTop applies the spec's safety rules to one of those places: a real
// directory, never a symlink, owned by this user, mode 0700. A plain drive
// cannot keep that mode, so there it is enough that no one else may write.
func safeTrashTop(top string, uid int) bool {
	info, err := os.Lstat(top)
	if err != nil || !info.IsDir() {
		return false
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok && stat.Uid != uint32(uid) {
		return false
	}
	mode := info.Mode().Perm()
	return mode == 0o700 || mode&0o022 == 0 && plainDrive(top)
}

// askDrive looks for the Trash of one drive, which takes seconds on one that is busy or
// asleep. A var, so that a test can count.
var askDrive = mountTrashFilesRoots

// mountTrashFilesRoots are the files directories of one mount's Trash. This
// extends the refusal a redirected home Trash root already gets (8bf56d5) to
// every root the app lists or deletes from.
func mountTrashFilesRoots(mount string, uid int) []string {
	var roots []string
	for _, top := range trashTops(mount, uid) {
		files := filepath.Join(top, "files")
		if info, err := os.Lstat(files); err == nil && info.IsDir() && safeTrashTop(top, uid) {
			roots = append(roots, files)
		}
	}
	return roots
}

// trashInSight tells whether what gio takes from this folder will lie in a
// Trash that trashRoots looks into. Only then can it be brought back.
func trashInSight(dir string) bool {
	disk := deviceAt(dir)
	if disk == deviceAt(realHome()) {
		return true
	}
	// gio walks up to where the disk begins
	top := dir
	for top != "/" && deviceAt(filepath.Dir(top)) == disk {
		top = filepath.Dir(top)
	}
	data, err := os.ReadFile(mountinfoPath)
	if disk == 0 || err != nil || !slices.Contains(parseMountPoints(data), top) {
		return false
	}
	uid := os.Getuid()
	for _, place := range trashTops(top, uid) {
		info, err := os.Lstat(place)
		if err == nil && (!info.IsDir() || info.Sys().(*syscall.Stat_t).Uid != uint32(uid)) || err != nil && unix.Access(filepath.Dir(place), unix.W_OK) != nil {
			continue // gio takes the other one
		}
		if err == nil {
			return safeTrashTop(place, uid)
		}
		// it will be made, private where the drive can keep that
		above, err := os.Stat(top)
		return err == nil && (above.Mode().Perm()&0o022 == 0 || !plainDrive(top))
	}
	return false
}

// trashRoots returns every Trash files directory this user can see (OB-036):
// the home Trash first, then each mounted filesystem's top-level trash.
// Duplicates are dropped and the order is stable, so the merged listing is
// deterministic. The home root is trusted as before; only mount roots pass
// the spec gates, because any writable mount point could carry a planted
// trash directory.
func trashRoots() []string { return trashRootsIf(func(string) bool { return true }) }

// trashRootsOf are those of trashRoots that these files can go to, came from or
// lie in: the home Trash and the ones of the drives they are on. It asks no other
// drive anything, for one that is busy or asleep takes seconds to answer.
func trashRootsOf(paths ...string) []string {
	near := map[string]bool{}
	for _, path := range paths {
		// a folder on the way can be a link to a drive, or be gone by now
		for dir := filepath.Dir(path); !near[dir]; dir = filepath.Dir(dir) {
			near[dir] = true
			if real, err := filepath.EvalSymlinks(dir); err == nil {
				near[real] = true
				break
			}
		}
	}
	return trashRootsIf(func(mount string) bool {
		for dir := range near {
			if within(dir, mount) {
				return true
			}
		}
		return false
	})
}

func trashRootsIf(asks func(mount string) bool) []string {
	roots := make([]string, 0, 4)
	seen := make(map[string]bool)
	add := func(root string) {
		// one Trash can be reached by two names, when a folder above it is a link
		real, err := filepath.EvalSymlinks(root)
		if err != nil {
			real = root
		}
		if seen[real] {
			return
		}
		seen[real] = true
		roots = append(roots, root)
	}
	if home, err := trashFilesRoot(); err == nil {
		add(home)
	}
	// gio puts things here when the person's data folder is elsewhere
	if data := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(data) {
		add(filepath.Join(filepath.Clean(data), "Trash", "files"))
	}
	uid := os.Getuid()
	data, err := os.ReadFile(mountinfoPath)
	if err != nil {
		return roots
	}
	for _, mount := range parseMountPoints(data) {
		if !asks(mount) {
			continue
		}
		for _, root := range askDrive(mount, uid) {
			add(root)
		}
	}
	return roots
}

// listTrash merges every trash root into one listing. Where the items came from
// is not in it: five thousand records on a slow stick took 24 seconds to read.
// Entries carry real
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

// trashedFrom is where an item of the Trash would go back to, "" when nothing
// says so. Each answer is a small file to read, so only what is asked for is.
func trashedFrom(roots []string, item string) string {
	root := filepath.Dir(item)
	if !slices.Contains(roots, root) {
		return ""
	}
	dir, err := openTrashInfoDir(root)
	if err != nil {
		return ""
	}
	defer dir.Close()
	info, ok := readTrashInfoAt(dir, filepath.Base(item), root)
	if !ok || inTrashStorage(info.OriginalPath) {
		return ""
	}
	return info.OriginalPath
}

// matchingTrashRoot returns the trash files directory that contains clean,
// or "" when none does. Containment is by path first; the delete itself is
// then confined to the matched root through os.Root, as before.
func matchingTrashRoot(clean string) string {
	return matchingTrashRootIn(trashRootsOf(clean), clean)
}

func matchingTrashRootIn(roots []string, clean string) string {
	for _, root := range roots {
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

// trashEntryPaths snapshots every current top-level Trash item path, so a
// trash command can identify the entry gio just created.
func trashEntryPaths(roots []string) map[string]bool {
	seen := make(map[string]bool)
	for _, root := range roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			seen[filepath.Join(root, entry.Name())] = true
		}
	}
	return seen
}

// findNewTrashEntry returns the newly created Trash item whose .trashinfo
// names clean as its original path, or "" when no matching item is found.
// The caller uses the path to make the trash action undoable; an empty
// result leaves the action successful but not undoable.
func findNewTrashEntry(clean string, before map[string]bool) string {
	for _, root := range trashRootsOf(clean) {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		infoDir, infoErr := openTrashInfoDir(root)
		found := ""
		if infoErr == nil {
			for _, entry := range entries {
				path := filepath.Join(root, entry.Name())
				if before[path] {
					continue
				}
				info, ok := readTrashInfoAt(infoDir, entry.Name(), root)
				if ok && info.OriginalPath == clean {
					found = path
					break
				}
			}
			infoDir.Close()
		}
		if found != "" {
			return found
		}
	}
	return ""
}
