// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/sys/unix"
)

const (
	searchMaxResults      = 500
	searchMaxVisited      = 200000
	searchContentMaxBytes = 8 << 20
	searchBinaryProbe     = 8192
)

// searchFiles walks a folder without following symlinks. It filters by name,
// type, size, modified time and text content, and stops at a bounded result
// count so a broad query cannot produce an unbounded reply. The walk is
// cancellable through ctx.
func searchFiles(ctx context.Context, req Request) (SearchResult, *APIError) {
	if req.Path == trashLocation {
		return SearchResult{}, apiError(errBadPath, msgBadPath)
	}
	clean, pathErr := expandPath(req.Path)
	if pathErr != nil {
		return SearchResult{}, pathErr
	}

	query := strings.TrimSpace(req.Query)
	content := strings.TrimSpace(req.Content)
	filterType := strings.ToLower(strings.TrimSpace(req.FilterType))
	if filterType == "" {
		filterType = "any"
	}
	if !validSearchType(filterType) {
		return SearchResult{}, apiError(errBadRequest, msgBadSearch)
	}
	if req.MinSize < 0 || req.MaxSize < 0 || req.ModifiedAfter < 0 || req.ModifiedBefore < 0 {
		return SearchResult{}, apiError(errBadRequest, msgBadSearch)
	}
	if req.MaxSize > 0 && req.MinSize > req.MaxSize {
		return SearchResult{}, apiError(errBadRequest, msgBadSearch)
	}
	if req.ModifiedBefore > 0 && req.ModifiedAfter > req.ModifiedBefore {
		return SearchResult{}, apiError(errBadRequest, msgBadSearch)
	}
	if query == "" && content == "" && filterType == "any" &&
		req.MinSize == 0 && req.MaxSize == 0 &&
		req.ModifiedAfter == 0 && req.ModifiedBefore == 0 {
		return SearchResult{}, apiError(errBadRequest, msgSearchEmpty)
	}
	if err := ctx.Err(); err != nil {
		return SearchResult{}, apiError(errCancelled, msgCancelled)
	}

	actualRoot := clean
	linkInfo, err := os.Lstat(clean)
	if err != nil {
		return SearchResult{}, apiError(errReadFailed, msgCouldNotOpenFolder)
	}
	if linkInfo.Mode()&os.ModeSymlink != 0 {
		resolved, resolveErr := filepath.EvalSymlinks(clean)
		if resolveErr != nil {
			return SearchResult{}, apiError(errReadFailed, msgCouldNotOpenFolder)
		}
		actualRoot = resolved
	}
	rootInfo, err := os.Stat(actualRoot)
	if err != nil || !rootInfo.IsDir() {
		return SearchResult{}, apiError(errReadFailed, msgCouldNotOpenFolder)
	}

	lowerQuery := strings.ToLower(query)
	needle := []byte(strings.ToLower(content))
	needsInfo := req.MinSize > 0 || req.MaxSize > 0
	needsInfo = needsInfo || req.ModifiedAfter > 0 || req.ModifiedBefore > 0 || content != ""

	var contentRoot *os.Root
	if content != "" {
		contentRoot, err = os.OpenRoot(actualRoot)
		if err != nil {
			return SearchResult{}, apiError(errReadFailed, msgCouldNotOpenFolder)
		}
		defer contentRoot.Close()
	}

	result := SearchResult{Path: clean, Entries: make([]Entry, 0)}
	visited := 0
	// "What changed lately" means the newest, so a date search walks on past
	// the limit and drops the oldest at the end.
	newest := req.ModifiedAfter > 0
	recent := newest && lowerQuery == "" && content == ""
	changed := make(map[string]int64)
	walkErr := filepath.WalkDir(actualRoot, func(path string, entry fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			if path == actualRoot {
				return err
			}
			if entry != nil && entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if path == actualRoot {
			return nil
		}
		if searchSkipVirtualDir(actualRoot, path, entry) {
			return fs.SkipDir
		}

		rel, relErr := filepath.Rel(actualRoot, path)
		if relErr != nil {
			return nil
		}
		name := entry.Name()
		hidden := strings.HasPrefix(name, ".")
		if hidden && !req.ShowHidden {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}

		if recent && entry.IsDir() && madeByTools(path) {
			return fs.SkipDir
		}

		visited++
		if visited > searchMaxVisited {
			result.Truncated = true
			return fs.SkipAll
		}

		kind := kindOf(entry)
		if !searchTypeMatches(filterType, kind) {
			return nil
		}
		if lowerQuery != "" && !strings.Contains(strings.ToLower(name), lowerQuery) {
			return nil
		}

		var info os.FileInfo
		if needsInfo {
			info, err = entry.Info()
			if err != nil {
				return nil
			}
			if req.MinSize > 0 && info.Size() < req.MinSize {
				return nil
			}
			if req.MaxSize > 0 && info.Size() > req.MaxSize {
				return nil
			}
			if req.ModifiedAfter > 0 && info.ModTime().Unix() < req.ModifiedAfter {
				return nil
			}
			if req.ModifiedBefore > 0 && info.ModTime().Unix() > req.ModifiedBefore {
				return nil
			}
		}

		if content != "" {
			if kind == KindDir || kind == KindLink {
				return nil
			}
			if info == nil {
				info, err = entry.Info()
				if err != nil || !info.Mode().IsRegular() {
					return nil
				}
			} else if !info.Mode().IsRegular() {
				return nil
			}
			if info.Size() > searchContentMaxBytes {
				result.ContentSkipped++
				return nil
			}
			matched, skipped := fileContainsText(contentRoot, rel, info.Size(), needle)
			if skipped {
				result.ContentSkipped++
				return nil
			}
			if !matched {
				return nil
			}
		}

		reported := filepath.Join(clean, rel)
		row := Entry{
			Name:     name,
			Path:     reported,
			Kind:     kind,
			Relative: rel,
		}
		if kind == KindLink {
			row.LinkKind = targetKindOf(reported)
		}
		result.Entries = append(result.Entries, row)
		if newest {
			changed[reported] = info.ModTime().UnixNano()
			return nil
		}
		if len(result.Entries) >= searchMaxResults {
			result.Truncated = true
			return fs.SkipAll
		}
		return nil
	})
	if walkErr != nil {
		if errors.Is(walkErr, context.Canceled) || errors.Is(walkErr, context.DeadlineExceeded) {
			return SearchResult{}, apiError(errCancelled, msgCancelled)
		}
		return SearchResult{}, apiError(errReadFailed, msgCouldNotOpenFolder)
	}
	if newest {
		sort.SliceStable(result.Entries, func(a, b int) bool {
			return changed[result.Entries[a].Path] > changed[result.Entries[b].Path]
		})
		if len(result.Entries) > searchMaxResults {
			result.Entries = result.Entries[:searchMaxResults]
			result.Truncated = true
		}
	}
	return result, nil
}

// Everywhere starts at the filesystem root. Skip the kernel's virtual trees
// there so a broad search does not walk /proc, /sys, /dev or /run.
func searchSkipVirtualDir(actualRoot, path string, entry fs.DirEntry) bool {
	if actualRoot != string(filepath.Separator) || !entry.IsDir() {
		return false
	}
	if filepath.Dir(path) != string(filepath.Separator) {
		return false
	}
	switch entry.Name() {
	case "proc", "sys", "dev", "run":
		return true
	default:
		return false
	}
}

// madeByTools tells folders that programs fill by themselves: packages they
// fetched and what they built. Nobody looks for those under what changed
// lately. A search by name still finds everything in them.
func madeByTools(dir string) bool {
	switch filepath.Base(dir) {
	case "node_modules", "__pycache__", "site-packages":
		return true
	case "mod":
		return filepath.Base(filepath.Dir(dir)) == "pkg"
	}
	// the mark that Cargo and others leave, https://bford.info/cachedir/
	info, err := os.Lstat(filepath.Join(dir, "CACHEDIR.TAG"))
	return err == nil && info.Mode().IsRegular()
}

func validSearchType(filter string) bool {
	switch filter {
	case "any", "file", "dir", "link",
		string(KindText), string(KindImage), string(KindAudio),
		string(KindVideo), string(KindArchive), string(KindDocument):
		return true
	default:
		return false
	}
}

func searchTypeMatches(filter string, kind Kind) bool {
	switch filter {
	case "any":
		return true
	case "file":
		return kind != KindDir && kind != KindLink
	default:
		return string(kind) == filter
	}
}

// fileContainsText reads a regular file through an os.Root with O_NOFOLLOW so
// a planted link or special file is refused instead of read. Binary files and
// files over the content cap are not searched; a large file reports skipped.
func fileContainsText(root *os.Root, rel string, size int64, needle []byte) (matched, skipped bool) {
	if root == nil {
		return false, false
	}
	if size > searchContentMaxBytes {
		return false, true
	}
	file, err := root.OpenFile(filepath.FromSlash(rel),
		os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return false, false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return false, false
	}
	data, err := io.ReadAll(io.LimitReader(file, searchContentMaxBytes+1))
	if err != nil {
		return false, false
	}
	if int64(len(data)) > searchContentMaxBytes {
		return false, true
	}
	probe := len(data)
	if probe > searchBinaryProbe {
		probe = searchBinaryProbe
	}
	if bytes.IndexByte(data[:probe], 0) >= 0 {
		return false, false
	}
	return bytes.Contains(bytes.ToLower(data), needle), false
}
