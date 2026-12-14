// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCacheIndexEvictsLeastRecentlyUsed(t *testing.T) {
	dir := t.TempDir()
	index := newCacheIndex(dir, cacheLimits{entries: 10})
	index.loaded = true
	base := time.Now().Add(-time.Hour)
	for i := 0; i < 10; i++ {
		key := string(rune('a' + i))
		writeTestFile(t, filepath.Join(dir, key+".png"), "x")
		index.entries[key] = cacheIndexEntry{size: 1, lastUsed: base.Add(time.Duration(i) * time.Minute)}
		index.total++
	}
	// "b" was served, so the untouched "a" is now the oldest entry.
	index.touch("b", 1)
	writeTestFile(t, filepath.Join(dir, "k.png"), "x")
	index.record("k", 1)

	// A cap of ten with a low water mark of nine evicts "a" and "c".
	for _, key := range []string{"a", "c"} {
		if _, err := os.Stat(filepath.Join(dir, key+".png")); !os.IsNotExist(err) {
			t.Errorf("entry %s was not evicted", key)
		}
	}
	for _, key := range []string{"b", "k"} {
		if _, err := os.Stat(filepath.Join(dir, key+".png")); err != nil {
			t.Errorf("entry %s was evicted", key)
		}
	}
	if len(index.entries) != 9 || index.total != 9 {
		t.Fatalf("index holds %d entries and %d bytes, want 9 and 9", len(index.entries), index.total)
	}
}

func TestCacheIndexEnforcesByteCap(t *testing.T) {
	dir := t.TempDir()
	index := newCacheIndex(dir, cacheLimits{entries: 100, bytes: 250})
	for i := 0; i < 4; i++ {
		key := string(rune('a' + i))
		writeTestFile(t, filepath.Join(dir, key+".png"), strings.Repeat("x", 100))
		index.record(key, 100)
	}
	if len(index.entries) != 2 || index.total != 200 {
		t.Fatalf("index holds %d entries and %d bytes, want 2 and 200", len(index.entries), index.total)
	}
	for _, key := range []string{"c", "d"} {
		if _, err := os.Stat(filepath.Join(dir, key+".png")); err != nil {
			t.Errorf("entry %s was evicted", key)
		}
	}
}

func TestCacheIndexRepairsDrift(t *testing.T) {
	dir := t.TempDir()
	index := newCacheIndex(dir, cacheLimits{entries: 100, bytes: 100})
	writeTestFile(t, filepath.Join(dir, "a.png"), strings.Repeat("x", 60))
	index.record("a", 60)
	writeTestFile(t, filepath.Join(dir, "b.png"), strings.Repeat("x", 60))
	index.record("b", 60)
	if _, err := os.Stat(filepath.Join(dir, "a.png")); !os.IsNotExist(err) {
		t.Fatal("byte cap did not evict the oldest entry")
	}

	// Remove "b" behind the index's back, then write "c". Eviction must drop
	// the stale entry without charging its bytes twice.
	if err := os.Remove(filepath.Join(dir, "b.png")); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(dir, "c.png"), strings.Repeat("x", 60))
	index.record("c", 60)
	if len(index.entries) != 1 || index.total != 60 {
		t.Fatalf("index holds %d entries and %d bytes, want 1 and 60", len(index.entries), index.total)
	}
	if _, ok := index.entries["c"]; !ok {
		t.Fatal("new entry missing from the index")
	}
}

func TestCacheIndexTouchAddsMissedEntry(t *testing.T) {
	dir := t.TempDir()
	index := newCacheIndex(dir, cacheLimits{entries: 100, bytes: 1000})
	writeTestFile(t, filepath.Join(dir, "a.png"), strings.Repeat("x", 40))
	index.touch("a", 40)
	if len(index.entries) != 1 || index.total != 40 {
		t.Fatalf("index holds %d entries and %d bytes, want 1 and 40", len(index.entries), index.total)
	}
	// A replaced cache file can change size; the stat value wins.
	index.touch("a", 30)
	if index.total != 30 {
		t.Fatalf("index total = %d, want 30", index.total)
	}
}

func TestCacheIndexLoadSeesExistingEntries(t *testing.T) {
	dir := t.TempDir()
	base := time.Now().Add(-time.Hour)
	for i, key := range []string{"old", "new", "extra"} {
		path := filepath.Join(dir, key+".png")
		writeTestFile(t, path, "x")
		stamp := base.Add(time.Duration(i) * time.Minute)
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	index := newCacheIndex(dir, cacheLimits{entries: 3})
	writeTestFile(t, filepath.Join(dir, "third.png"), "x")
	index.record("third", 1)

	// The first write loads the directory. With four entries over a cap of
	// three, eviction drops the two oldest, including the pre-existing ones.
	if _, err := os.Stat(filepath.Join(dir, "old.png")); !os.IsNotExist(err) {
		t.Error("oldest pre-existing entry was not evicted")
	}
	if _, err := os.Stat(filepath.Join(dir, "new.png")); !os.IsNotExist(err) {
		t.Error("second oldest pre-existing entry was not evicted")
	}
	for _, key := range []string{"extra", "third"} {
		if _, err := os.Stat(filepath.Join(dir, key+".png")); err != nil {
			t.Errorf("entry %s was evicted", key)
		}
	}
}
