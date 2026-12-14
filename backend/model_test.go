// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"io/fs"
	"testing"
)

type fakeEntry struct {
	name string
	dir  bool
	mode fs.FileMode
}

func (e fakeEntry) Name() string               { return e.name }
func (e fakeEntry) IsDir() bool                { return e.dir }
func (e fakeEntry) Type() fs.FileMode          { return e.mode }
func (e fakeEntry) Info() (fs.FileInfo, error) { return nil, nil }

func TestKindOf(t *testing.T) {
	for _, test := range []struct {
		name string
		dir  bool
		mode fs.FileMode
		want Kind
	}{
		{"Documents", true, 0, KindDir},
		{"photo.PNG", false, 0, KindImage},
		{"notes.md", false, 0, KindText},
		{"song.flac", false, 0, KindAudio},
		{"clip.mkv", false, 0, KindVideo},
		{"archive.tar.gz", false, 0, KindArchive},
		{"unknown.xyz", false, 0, KindFile},
		{"folder-link", false, fs.ModeSymlink, KindLink},
		{"photo-link.png", false, fs.ModeSymlink, KindLink},
	} {
		got := kindOf(fakeEntry{name: test.name, dir: test.dir, mode: test.mode})
		if got != test.want {
			t.Errorf("kindOf(%q) = %q, want %q", test.name, got, test.want)
		}
	}
}
