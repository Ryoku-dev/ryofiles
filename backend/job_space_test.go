// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// twice writes the same megabyte under each name, a day apart, oldest first.
func (b *jobBox) twice(fill byte, names ...string) {
	b.t.Helper()
	for i, name := range names {
		path := b.path(name)
		when := time.Date(2024, 5, 1+i, 12, 0, 0, 0, time.Local)
		err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, bytes.Repeat([]byte{fill}, copiesLeast), 0o640), os.Chtimes(path, when, when))
		if err != nil {
			b.t.Fatal(err)
		}
	}
}

func TestTrashCopies(t *testing.T) {
	b := newJobBox(t)
	// which one stays: no mark in the name, then not in Downloads, then the oldest
	b.twice('a', "Documents/report copy.pdf", "Documents/report (1).pdf", "Documents/report.pdf")
	b.twice('b', "Downloads/photo.jpg", "Pictures/photo.jpg")
	b.twice('c', "d/first.bin", "d/second.bin")
	// none of these is picked or counted
	b.twice('d', "d/.hidden/x.bin", "d/code/x.bin", "d/code/.git/x.bin", "d/node_modules/x.bin", "d/x.bin")
	b.twice('e', "d/linked.bin")
	if err := os.Link(b.path("d/linked.bin"), b.path("d/linked again.bin")); err != nil {
		t.Fatal(err)
	}
	answer, err := b.tool("files_trash", "", nil, map[string]any{"what": []string{"copies"}})
	if err != nil {
		t.Fatal(err)
	}
	plan := answer.Plan
	want := []string{"trash Documents/report (1).pdf", "trash Documents/report copy.pdf", "trash Downloads/photo.jpg", "trash d/second.bin"}
	if got := b.planned(plan); !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
	for _, c := range plan.Changes {
		if c.Like == "" || !strings.HasPrefix(c.Why, "the same as ") {
			t.Errorf("%s does not name what stays", c.Path)
		}
	}
	if plan.Says != "4 files move to the Trash" || plan.Frees != 4*copiesLeast || !slices.Contains(plan.Notes, "Frees 4.2 MB once you empty the Trash") {
		t.Errorf("%q %d %q", plan.Says, plan.Frees, plan.Notes)
	}
	if !strings.Contains(answer.Text, "Trash, the same as ") {
		t.Errorf("the words leave out what stays: %s", answer.Text)
	}
	b.whole(plan)
}

// Who sees two of a small picture side by side means those too, but not the
// small files that programs keep further down.
func TestTrashSmallCopies(t *testing.T) {
	b := newJobBox(t)
	same := func(names ...string) {
		for i, name := range names {
			b.write(name)
			when := time.Now().Add(time.Duration(i-9) * time.Hour)
			if err := errors.Join(os.WriteFile(b.path(name), []byte("one small picture"), 0o600), os.Chtimes(b.path(name), when, when)); err != nil {
				t.Fatal(err)
			}
		}
	}
	same("d/a.jpg", "d/a (1).jpg", "d/WhatsApp picture.jpg", "d/deep/a.jpg")
	answer, err := b.tool("files_trash", "d", nil, map[string]any{"what": "copies"})
	if err != nil {
		t.Fatal(err)
	}
	if got := b.planned(answer.Plan); !slices.Equal(got, []string{"trash d/WhatsApp picture.jpg", "trash d/a (1).jpg"}) {
		t.Fatalf("got %q", got)
	}
}

func TestTrashOldDownloads(t *testing.T) {
	b := newJobBox(t)
	b.write("Downloads/a.deb", "Downloads/b.AppImage", "Downloads/c.pkg.tar.zst", "Downloads/game/game.exe", "Documents/d.iso",
		"Downloads/half.iso", "Downloads/half.iso.aria2", "Downloads/x.crdownload", "Downloads/new.rpm", "Downloads/new.part")
	for _, name := range []string{"Downloads/new.rpm", "Downloads/new.part"} {
		if err := os.Chtimes(b.path(name), time.Now(), time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	answer, err := b.tool("files_trash", "", nil, map[string]any{"what": []string{"installers", "unfinished"}})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"trash Downloads/a.deb", "trash Downloads/b.AppImage", "trash Downloads/c.pkg.tar.zst",
		"trash Downloads/half.iso", "trash Downloads/half.iso.aria2", "trash Downloads/x.crdownload"}
	if got := b.planned(answer.Plan); !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
	if !strings.Contains(strings.Join(answer.Plan.Notes, " "), "guesses") {
		t.Errorf("notes %q", answer.Plan.Notes)
	}
	b.whole(answer.Plan)
}

func (b *jobBox) zip(name string, files ...string) {
	b.t.Helper()
	var data bytes.Buffer
	w := zip.NewWriter(&data)
	for _, file := range files {
		if _, err := w.Create(file); err != nil {
			b.t.Fatal(err)
		}
	}
	if err := errors.Join(w.Close(), os.MkdirAll(filepath.Dir(b.path(name)), 0o755), os.WriteFile(b.path(name), data.Bytes(), 0o600)); err != nil {
		b.t.Fatal(err)
	}
}

func TestTrashUnpacked(t *testing.T) {
	needUnpacker(t)
	b := newJobBox(t)
	b.zip("d/whole.zip", "a", "b")
	b.zip("d/half.zip", "a", "b")
	b.zip("d/packed.zip", "a")
	b.write("d/whole/a", "d/whole/b", "d/half/a")
	answer, err := b.tool("files_trash", "d", nil, map[string]any{"what": []string{"unpacked"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := b.planned(answer.Plan); !slices.Equal(got, []string{"trash d/whole.zip"}) {
		t.Fatalf("got %q", got)
	}
	b.whole(answer.Plan)
}

func TestTrashNamed(t *testing.T) {
	b := newJobBox(t)
	b.write("d/old/deep/file.txt", "d/old/two.txt", "d/keep.txt", "d/go.txt", "Documents/x")
	answer, err := b.tool("files_trash", "d", []string{"d/old", "d/go.txt"}, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	plan := answer.Plan
	if got := b.planned(plan); !slices.Equal(got, []string{"trash d/go.txt", "trash d/old"}) {
		t.Fatalf("chosen: %q", got)
	}
	if plan.Says != "1 file and 1 folder move to the Trash" || !strings.Contains(answer.Text, "2 files, ") {
		t.Errorf("%q\n%s", plan.Says, answer.Text)
	}
	b.whole(plan)
	// a file inside a named folder goes with it
	answer, err = b.tool("files_trash", "d", nil, map[string]any{"files": []string{"old/two.txt", "old"}})
	if err != nil || !slices.Equal(b.planned(answer.Plan), []string{"trash d/old"}) {
		t.Fatalf("nested: %v", err)
	}
	for name, args := range map[string]map[string]any{
		"nothing said":      {},
		"a standard folder": {"files": []string{b.path("Documents")}},
		"home":              {"files": []string{b.path("")}},
		"the system":        {"files": []string{"/etc/hosts"}},
		"a way out":         {"files": []string{"../d/keep.txt"}},
		"an unknown kind":   {"what": []string{"everything"}},
	} {
		if _, err := b.tool("files_trash", "d", nil, args); err == nil {
			t.Errorf("%s was planned", name)
		}
	}
}

func TestSpaceTellsWhatTakesRoom(t *testing.T) {
	b := newJobBox(t)
	b.twice('a', "Downloads/film.bin", "Downloads/film (1).bin")
	b.write("Downloads/a.deb", "Downloads/x.part", ".local/share/Trash/files/gone")
	before := b.tree()
	answer, err := b.tool("files_space", "Downloads", nil, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Free on this disk", "film.bin", `what "copies"`, `what "installers"`, `what "unfinished"`, "In the Trash already: "} {
		if !strings.Contains(answer.Text, want) {
			t.Errorf("no %q in:\n%s", want, answer.Text)
		}
	}
	if answer.Plan != nil || len(answer.Show.Items) != 4 || answer.Show.Items[0].Target != "~/Downloads/film (1).bin" || b.tree() != before {
		t.Errorf("show %+v", answer.Show)
	}
}
