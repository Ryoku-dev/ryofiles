// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestCopiesIn(t *testing.T) {
	dir := t.TempDir()
	put := func(name string, data []byte, day int) string {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		when := time.Date(2026, 5, day, 12, 0, 0, 0, time.UTC)
		if err := os.Chtimes(path, when, when); err != nil {
			t.Fatal(err)
		}
		return path
	}
	one := bytes.Repeat([]byte("one"), 700000)
	// the same length, and only the last sign differs
	other := append(slices.Clone(one[:len(one)-1]), '!')
	big := bytes.Repeat([]byte("big"), 1500000)
	first := put("a/first.bin", one, 1)
	second := put("b/copy of first.bin", one, 3)
	put("b/almost.bin", other, 2)
	put("c/x.mkv", big, 5)
	put("c/d/y.mkv", big, 4)
	put("c/d/z.mkv", big, 6)
	// small, hidden, or made by a program
	put("s1.txt", []byte("small"), 1)
	put("s2.txt", []byte("small"), 1)
	put(".cache/first.bin", one, 1)
	put("web/node_modules/p/first.bin", one, 1)
	// another name for a file and a link to it take no room
	if err := os.Link(first, filepath.Join(dir, "a", "again.bin")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(first, filepath.Join(dir, "a", "link.bin")); err != nil {
		t.Fatal(err)
	}

	var told []int64
	ctx := withProgress(context.Background(), func(done, total int64) { told = append(told, done, total) })
	got, apiErr := copiesIn(ctx, dir)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(got.Groups) != 2 || got.Spare != int64(2*len(big)+len(one)) {
		t.Fatalf("got %+v", got)
	}
	var names []string
	for _, file := range got.Groups[0].Files {
		names = append(names, filepath.Base(file.Path))
	}
	if !slices.Equal(names, []string{"y.mkv", "x.mkv", "z.mkv"}) {
		t.Errorf("the oldest is not first: %v", names)
	}
	if files := got.Groups[1].Files; len(files) != 2 || files[1].Path != second || filepath.Dir(files[0].Path) != filepath.Dir(first) {
		t.Errorf("files = %+v", files)
	}
	if len(told) == 0 || told[1] < int64(3*len(big)) {
		t.Errorf("progress = %v", told)
	}

	stopped, stop := context.WithCancel(context.Background())
	stop()
	if _, apiErr = copiesIn(stopped, dir); apiErr == nil || apiErr.Code != errCancelled {
		t.Errorf("stopped: %v", apiErr)
	}
}

func TestAlikeAmong(t *testing.T) {
	dir := t.TempDir()
	put := func(name string, data []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	long := bytes.Repeat([]byte("one"), 70000)
	almost := append(slices.Clone(long[:len(long)-1]), '!')
	a, b, c := put("IMG_1.jpg", long), put("Lisbon 1.jpg", long), put("almost.jpg", almost)
	d, e := put("note.txt", []byte("small")), put("note 2.txt", []byte("small"))
	link := filepath.Join(dir, "link.jpg")
	if err := os.Symlink(a, link); err != nil {
		t.Fatal(err)
	}
	got, apiErr := alikeAmong(context.Background(), []string{c, b, d, link, a, e, b, filepath.Join(dir, "none"), dir})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(got.Groups) != 2 || !slices.Equal(got.Groups[0], []string{b, a}) || !slices.Equal(got.Groups[1], []string{d, e}) {
		t.Errorf("groups = %v", got.Groups)
	}
	stopped, stop := context.WithCancel(context.Background())
	stop()
	if _, apiErr = alikeAmong(stopped, []string{a, b}); apiErr == nil || apiErr.Code != errCancelled {
		t.Errorf("stopped: %v", apiErr)
	}
	for _, bad := range [][]string{nil, make([]string, alikeMost+1)} {
		if _, apiErr = alikeAmong(context.Background(), bad); apiErr == nil {
			t.Errorf("%d paths were read", len(bad))
		}
	}
}
