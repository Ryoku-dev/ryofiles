// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"golang.org/x/sys/unix"
)

// Network and FUSE drives may answer EINTR to any look. Each name is refused
// once here, and nothing may be missing or stay behind for it.
func TestInterruptedLooksAreAskedAgain(t *testing.T) {
	var mu sync.Mutex
	asked := map[string]int{}
	first := func(name string) bool {
		mu.Lock()
		defer mu.Unlock()
		asked[name]++
		return asked[name] == 1
	}
	// looks that go around the two hooks would never be refused
	want := func(what string, least map[string]int) {
		t.Helper()
		for name, n := range least {
			if asked[name] < n {
				t.Errorf("%s: %s asked %d times, want %d", what, name, asked[name], n)
			}
		}
		asked = map[string]int{}
	}
	look, open, folder, stamp, copied := askEntry, askOpen, askFolder, askStamp, lookAtCopy
	t.Cleanup(func() { askEntry, askOpen, askFolder, askStamp, lookAtCopy = look, open, folder, stamp, copied })
	askEntry = func(fd int, name string, st *unix.Stat_t, flags int) error {
		if first(name) {
			return unix.EINTR
		}
		return look(fd, name, st, flags)
	}
	askOpen = func(fd int, name string, flags int, perm uint32) (int, error) {
		if first("open " + name) {
			return -1, unix.EINTR
		}
		return open(fd, name, flags, perm)
	}
	askFolder = func(fd int, name string, how *unix.OpenHow) (int, error) {
		if first("folder " + filepath.Base(name)) {
			return -1, unix.EINTR
		}
		return folder(fd, name, how)
	}
	askStamp = func(fd int, st *unix.Stat_t) error {
		if first(fmt.Sprint("stamp ", fd)) {
			return unix.EINTR
		}
		return stamp(fd, st)
	}
	lookAtCopy = func(fd int, name string, st *unix.Stat_t, flags int) error {
		if first("copied " + name) {
			return unix.EINTR
		}
		return copied(fd, name, st, flags)
	}

	dir := t.TempDir()
	makeTree(t, dir, "folder/one", "folder/sub/two", "to/x")
	must(t, os.Symlink("one", filepath.Join(dir, "folder", "link")))

	seen, apiErr := spaceOf(testCtx, filepath.Join(dir, "folder"))
	if apiErr != nil || seen.Files != 3 {
		t.Errorf("space counts %d files, %v", seen.Files, apiErr)
	}
	want("space", map[string]int{"one": 2, "two": 2, "link": 2})
	found, apiErr := searchFiles(context.Background(), Request{Path: filepath.Join(dir, "folder"), Content: "two", MinSize: 1})
	if apiErr != nil || len(found.Entries) != 1 {
		t.Errorf("the search in the words finds %v, %v", found.Entries, apiErr)
	}
	want("search", map[string]int{"two": 2, "open two": 2, "folder sub": 2})
	forceExdev(t)
	full, _, _, apiErr := moveEntryChecked(testCtx, filepath.Join(dir, "folder"), filepath.Join(dir, "to"), false, conflictRefuse, "")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	// copied, then looked at again before the original goes
	want("move", map[string]int{"folder": 3, "sub": 3, "link": 3, "one": 3, "open one": 2, "folder sub": 3, "copied one": 2})
	if _, err := os.Lstat(filepath.Join(dir, "folder")); !os.IsNotExist(err) {
		t.Error("the moved folder is still there too")
	}
	for _, name := range []string{"one", "link", "sub/two"} {
		if _, err := os.Lstat(filepath.Join(full, name)); err != nil {
			t.Error(err)
		}
	}
}

// The read says -1 beside its error, and that count once ended the program.
func TestAFailedReadCountsNothing(t *testing.T) {
	if n, eof, err := pull(testCtx, -1, make([]byte, 8)); n != 0 || eof || err == nil {
		t.Errorf("read %d, ended %v, %v", n, eof, err)
	}
}
