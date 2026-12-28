// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

// A batch is bounded so one request cannot make us stat an unbounded list.
const maxStatPaths = 2048

// checkBatch rejects an empty or oversized path batch. The two batch handlers
// return different result types, so the caller supplies its own empty value.
func checkBatch(paths []string) *APIError {
	if len(paths) == 0 {
		return apiError(errBadRequest, msgNoPaths)
	}
	if len(paths) > maxStatPaths {
		return apiError(errBadRequest, msgTooManyPaths)
	}
	return nil
}

// resolveBatchPath expands and lstats one path in a batch. Lstat keeps a
// symlink's own metadata instead of the target's, so a link is reported as a
// link. It returns the path and error message a result entry records; info is
// nil when rowErr is set. A bad entry is reported on its own row and never
// fails the batch.
func resolveBatchPath(path string) (string, os.FileInfo, string) {
	if strings.Contains(path, "\x00") {
		return path, nil, msgBadPath
	}
	clean, err := expandPath(path)
	if err != nil {
		return path, nil, err.Message
	}
	info, statErr := os.Lstat(clean)
	if statErr != nil {
		return clean, nil, msgCouldNotRead
	}
	return clean, info, ""
}

// statPaths reads metadata for a batch of paths in one request. One bad path
// is reported on that entry alone; it never fails the whole batch.
func statPaths(ctx context.Context, paths []string) (StatResult, *APIError) {
	if err := checkBatch(paths); err != nil {
		return StatResult{}, err
	}

	// Where trashed items came from is a file to read for each, slow on a stick.
	// The window asks for few when it needs that, and for hundreds in a list.
	var trash []string
	if len(paths) <= 100 && slices.ContainsFunc(paths, func(path string) bool { return strings.Contains(path, "Trash") }) {
		trash = trashRootsOf(paths...)
	}
	result := StatResult{Stats: make([]FileStat, 0, len(paths))}
	for _, path := range paths {
		// a batch for the tiles of a folder that was left, or one a press stopped
		if ctx.Err() != nil {
			return StatResult{}, apiError(errCancelled, msgCancelled)
		}
		clean, info, rowErr := resolveBatchPath(path)
		if rowErr != "" {
			result.Stats = append(result.Stats, FileStat{Path: clean, Mode: -1, Error: rowErr})
			continue
		}

		kind, named := "file", ""
		target, targetKind := "", ""
		if info.Mode()&os.ModeSymlink != 0 {
			kind = "link"
			target, targetKind = linkTarget(clean)
		} else if info.IsDir() {
			kind = "dir"
		} else {
			named = string(kindOfName(clean))
		}

		owner, group := ownerAndGroup(info)

		files, folders := 0, 0
		if info.IsDir() {
			entries, err := os.ReadDir(clean)
			if err != nil {
				result.Stats = append(result.Stats, FileStat{Path: clean,
					Mode:  -1,
					Error: msgCouldNotRead})
				continue
			}
			for _, entry := range entries {
				if entry.IsDir() {
					folders++
				} else {
					files++
				}
			}
		}

		result.Stats = append(result.Stats, FileStat{
			Path:        clean,
			Kind:        kind,
			Type:        named,
			Size:        info.Size(),
			Modified:    info.ModTime().Unix(),
			Owner:       owner,
			Group:       group,
			Permissions: info.Mode().String(),
			Mode:        int(info.Mode().Perm()),
			Files:       files,
			Folders:     folders,
			Target:      target,
			TargetKind:  targetKind,
			Disk:        diskOf(info),

			OriginalPath: trashedFrom(trash, clean),
		})
	}
	return result, nil
}

// diskOf is the file system info lies on, or 0 when it is not known.
func diskOf(info os.FileInfo) uint64 {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return uint64(stat.Dev)
	}
	return 0
}

// targetKindOf follows a link with one metadata call to learn what its target
// is. The caller decides whether that is worth doing; nothing is opened.
func targetKindOf(path string) Kind {
	followed, err := os.Stat(path)
	if err != nil {
		return ""
	}
	if followed.IsDir() {
		return KindDir
	}
	return KindFile
}

// linkTarget describes a symlink without changing what stat reports about the
// link itself. The stored target becomes absolute, lexically, so a relative
// link reads as a real path, and a broken link still reports where it points.
// TargetKind follows the chain for one metadata call; stat already followed
// links before they were reported as links.
func linkTarget(path string) (string, string) {
	stored, err := os.Readlink(path)
	if err != nil {
		return "", ""
	}
	if !filepath.IsAbs(stored) {
		stored = filepath.Join(filepath.Dir(path), stored)
	}
	return stored, string(targetKindOf(path))
}

// ownerAndGroup keeps a numeric id when there is no name to resolve, so a
// missing passwd or group entry still yields a useful, stable label.
func ownerAndGroup(info os.FileInfo) (string, string) {
	uid, gid := uint32(0), uint32(0)
	if sys, ok := info.Sys().(*syscall.Stat_t); ok {
		uid, gid = sys.Uid, sys.Gid
	}

	return cachedName(&ownerNames, uid, func(id string) string {
			if found, err := user.LookupId(id); err == nil {
				return found.Username
			}
			return ""
		}), cachedName(&groupNames, gid, func(id string) string {
			if found, err := user.LookupGroupId(id); err == nil {
				return found.Name
			}
			return ""
		})
}

// A lookup reads the account files again each time, which made sorting a big
// folder by size take a second. A handful of ids covers every file.
// ponytail: kept for the session; an account renamed meanwhile shows after a restart
var ownerNames, groupNames sync.Map

func cachedName(cache *sync.Map, id uint32, lookup func(string) string) string {
	if name, ok := cache.Load(id); ok {
		return name.(string)
	}
	name := strconv.FormatUint(uint64(id), 10)
	if found := lookup(name); found != "" {
		name = found
	}
	cache.Store(id, name)
	return name
}
