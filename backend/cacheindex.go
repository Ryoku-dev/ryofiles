// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// cacheIndex tracks one cache area in memory so eviction does not scan the
// directory on every write. It is an optimization only: a hit or a write adds
// an entry the index has not seen, and an entry whose file is gone is dropped
// when eviction reaches it. A missing index costs a scan, never correctness.
type cacheIndex struct {
	mu      sync.Mutex
	dir     string
	limits  cacheLimits
	entries map[string]cacheIndexEntry
	total   int64
	loaded  bool
}

type cacheIndexEntry struct {
	size     int64
	lastUsed time.Time
}

// cacheFile is one PNG in a cache area, as found by scanCacheDir.
type cacheFile struct {
	name  string
	path  string
	size  int64
	mtime time.Time
}

// scanCacheDir lists the PNG entries of one cache area. It skips directories,
// dotfiles and non-PNG names, so a temp file left mid-render and another app's
// files are never counted. An unreadable directory or entry is skipped.
func scanCacheDir(dir string) []cacheFile {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	files := make([]cacheFile, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".png") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, cacheFile{
			name:  name,
			path:  filepath.Join(dir, name),
			size:  info.Size(),
			mtime: info.ModTime(),
		})
	}
	return files
}

func newCacheIndex(dir string, limits cacheLimits) *cacheIndex {
	return &cacheIndex{dir: dir, limits: limits, entries: make(map[string]cacheIndexEntry)}
}

// touch records that an entry was just served. Serving a thumbnail is a use,
// so the least recently used entries are the ones eviction removes first.
func (index *cacheIndex) touch(key string, size int64) {
	index.mu.Lock()
	defer index.mu.Unlock()
	index.touchLocked(key, size)
}

func (index *cacheIndex) touchLocked(key string, size int64) {
	now := time.Now()
	entry, ok := index.entries[key]
	if !ok {
		index.entries[key] = cacheIndexEntry{size: size, lastUsed: now}
		index.total += size
		return
	}
	// A replaced cache file can change size, so the stat value wins.
	index.total += size - entry.size
	entry.size = size
	entry.lastUsed = now
	index.entries[key] = entry
}

// record adds a freshly written entry and evicts when the area is over a cap.
// Eviction runs down to a low water mark, so a full cache does not sort on
// every single write.
func (index *cacheIndex) record(key string, size int64) {
	index.mu.Lock()
	defer index.mu.Unlock()
	if !index.loaded {
		index.loadLocked()
	}
	index.touchLocked(key, size)
	index.pruneLocked()
}

// loadLocked reads the directory once. Entries already touched this session
// keep their newer use time and size.
func (index *cacheIndex) loadLocked() {
	index.loaded = true
	for _, file := range scanCacheDir(index.dir) {
		key := strings.TrimSuffix(file.name, ".png")
		if _, ok := index.entries[key]; ok {
			continue
		}
		index.entries[key] = cacheIndexEntry{size: file.size, lastUsed: file.mtime}
		index.total += file.size
	}
}

func (index *cacheIndex) overLocked() bool {
	return len(index.entries) > index.limits.entries ||
		(index.limits.bytes > 0 && index.total > index.limits.bytes)
}

func (index *cacheIndex) underLowWaterLocked() bool {
	if len(index.entries) > index.limits.entries*9/10 {
		return false
	}
	if index.limits.bytes > 0 && index.total > index.limits.bytes*9/10 {
		return false
	}
	return true
}

// pruneLocked removes the least recently used entries until both caps are
// under their low water mark. A file that is already gone still frees its
// entry, so drift repairs itself.
func (index *cacheIndex) pruneLocked() {
	if !index.overLocked() {
		return
	}
	order := make([]string, 0, len(index.entries))
	for key := range index.entries {
		order = append(order, key)
	}
	sort.Slice(order, func(i, j int) bool {
		return index.entries[order[i]].lastUsed.Before(index.entries[order[j]].lastUsed)
	})
	for _, key := range order {
		if index.underLowWaterLocked() {
			return
		}
		path, ok := cachePath(index.dir, key)
		if !ok {
			delete(index.entries, key)
			continue
		}
		if err := os.Remove(path); err == nil || os.IsNotExist(err) {
			index.total -= index.entries[key].size
			delete(index.entries, key)
		}
	}
}

// larger names the entries of one source that are above size, largest first:
// the most pixels give the sharpest result. base is the source's key at the
// default size, the others add "-<size>". Each size the window can ask for is
// looked up, because a walk of the index at every miss held up small pictures.
func (index *cacheIndex) larger(base string, size int) []string {
	index.mu.Lock()
	defer index.mu.Unlock()
	if !index.loaded {
		index.loadLocked()
	}
	var keys []string
	for has := thumbnailMaxSize; has > size; has -= thumbnailStep {
		key := base + "-" + strconv.Itoa(has)
		if _, ok := index.entries[key]; ok {
			keys = append(keys, key)
		}
	}
	return keys
}

func (index *cacheIndex) remove(key string) {
	index.mu.Lock()
	defer index.mu.Unlock()
	if entry, ok := index.entries[key]; ok {
		index.total -= entry.size
		delete(index.entries, key)
	}
}

func (index *cacheIndex) clear() {
	index.mu.Lock()
	defer index.mu.Unlock()
	index.entries = make(map[string]cacheIndexEntry)
	index.total = 0
	index.loaded = true
}

// cacheIndexes keeps one index per cache directory, so tests with separate
// directories never share state and the app keeps a single index.
var cacheIndexes sync.Map // directory -> *cacheIndex

func cacheIndexFor(dir string, limits cacheLimits) *cacheIndex {
	if index, ok := cacheIndexes.Load(dir); ok {
		return index.(*cacheIndex)
	}
	index := newCacheIndex(dir, limits)
	actual, _ := cacheIndexes.LoadOrStore(dir, index)
	return actual.(*cacheIndex)
}
