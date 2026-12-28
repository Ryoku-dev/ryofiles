// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Many people keep Downloads or Pictures on a second disk, behind a shortcut.
func TestFolderBehindAShortcutTakesFiles(t *testing.T) {
	home, _ := trashTestHome(t)
	disk := t.TempDir()
	makeTree(t, home, "one", "two", "three")
	must(t, os.Mkdir(filepath.Join(disk, "sub"), 0o755))
	downloads := filepath.Join(home, "Downloads")
	must(t, os.Symlink(disk, downloads))
	jobs := map[string]Request{
		"one":     {Cmd: "copy", Path: filepath.Join(home, "one"), Target: downloads},
		"two":     {Cmd: "move", Path: filepath.Join(home, "two"), Target: downloads},
		"three":   {Cmd: "link", Path: filepath.Join(home, "three"), Target: downloads},
		"folder":  {Cmd: "createFolder", Path: downloads, Name: "folder"},
		"file":    {Cmd: "createFile", Path: downloads, Name: "file"},
		"sub/new": {Cmd: "createFolder", Path: filepath.Join(downloads, "sub"), Name: "new"},
	}
	for name, job := range jobs {
		if _, apiErr := HandleContext(testCtx, job); apiErr != nil {
			t.Errorf("%s %s: %v", job.Cmd, name, apiErr)
		} else if _, err := os.Lstat(filepath.Join(disk, name)); err != nil {
			t.Error(err)
		}
	}
	// a folder may not go into itself through its own shortcut
	if _, apiErr := copyEntry(testCtx, disk, downloads); apiErr == nil || apiErr.Message != msgOutsideSource {
		t.Errorf("copied into itself: %v", apiErr)
	}
}

// The name may be swapped after it was followed, so only where it led counts.
func TestASwappedShortcutStillLeadsIntoHidden(t *testing.T) {
	home := t.TempDir()
	makeTree(t, home, ".config/", "plain/", "plain/sub/")
	must(t, os.Symlink(home, filepath.Join(home, "up")))
	for _, one := range []struct {
		asked, real string
		want        bool
	}{
		{"plain", ".config", true}, // it was a shortcut when it was followed
		{"plain", "plain", false},
		{"up/plain/sub", "plain/sub", false},
		{"up/.config", ".config", false},
	} {
		if got := leadsIntoHidden(filepath.Join(home, one.asked), filepath.Join(home, one.real)); got != one.want {
			t.Errorf("%s to %s: %v", one.asked, one.real, got)
		}
	}
}
