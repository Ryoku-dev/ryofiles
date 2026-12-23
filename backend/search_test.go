// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeSearchFile(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

func searchNames(entries []Entry) map[string]Entry {
	names := make(map[string]Entry, len(entries))
	for _, entry := range entries {
		names[entry.Relative] = entry
	}
	return names
}

func TestSearchNameRecursive(t *testing.T) {
	dir := t.TempDir()
	writeSearchFile(t, filepath.Join(dir, "report.txt"), []byte("hello"))
	writeSearchFile(t, filepath.Join(dir, "sub", "report-deep.md"), []byte("deep"))
	writeSearchFile(t, filepath.Join(dir, "sub", "other.txt"), []byte("other"))
	writeSearchFile(t, filepath.Join(dir, ".secret", "report-hidden.txt"), []byte("hidden"))

	result, apiErr := searchFiles(context.Background(), Request{Path: dir, Query: "REPORT"})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if result.Path != dir || result.Truncated {
		t.Fatalf("result = %+v", result)
	}
	names := searchNames(result.Entries)
	if len(names) != 2 {
		t.Fatalf("entries = %+v", result.Entries)
	}
	if names["report.txt"].Kind != KindText || names["report.txt"].Path != filepath.Join(dir, "report.txt") {
		t.Fatalf("root entry = %+v", names["report.txt"])
	}
	if names["sub/report-deep.md"].Kind != KindText || names["sub/report-deep.md"].Name != "report-deep.md" {
		t.Fatalf("nested entry = %+v", names["sub/report-deep.md"])
	}

	withHidden, apiErr := searchFiles(context.Background(), Request{Path: dir, Query: "report", ShowHidden: true})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(searchNames(withHidden.Entries)) != 3 {
		t.Fatalf("hidden entries = %+v", withHidden.Entries)
	}
}

func TestSearchTypeFilter(t *testing.T) {
	dir := t.TempDir()
	writeSearchFile(t, filepath.Join(dir, "photo.png"), []byte("png"))
	writeSearchFile(t, filepath.Join(dir, "notes.txt"), []byte("txt"))
	writeSearchFile(t, filepath.Join(dir, "sub", "deep.txt"), []byte("txt"))
	if err := os.Symlink(filepath.Join(dir, "notes.txt"), filepath.Join(dir, "shortcut")); err != nil {
		t.Fatal(err)
	}

	images, apiErr := searchFiles(context.Background(), Request{Path: dir, FilterType: "image"})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if names := searchNames(images.Entries); len(names) != 1 || names["photo.png"].Kind != KindImage {
		t.Fatalf("images = %+v", images.Entries)
	}

	dirs, apiErr := searchFiles(context.Background(), Request{Path: dir, FilterType: "dir"})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if names := searchNames(dirs.Entries); len(names) != 1 || names["sub"].Kind != KindDir {
		t.Fatalf("dirs = %+v", dirs.Entries)
	}

	files, apiErr := searchFiles(context.Background(), Request{Path: dir, FilterType: "file"})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if names := searchNames(files.Entries); len(names) != 3 || names["shortcut"].Path != "" {
		t.Fatalf("files = %+v", files.Entries)
	}

	links, apiErr := searchFiles(context.Background(), Request{Path: dir, FilterType: "link"})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if names := searchNames(links.Entries); len(names) != 1 || names["shortcut"].Kind != KindLink {
		t.Fatalf("links = %+v", links.Entries)
	}
}

func TestSearchSizeAndDateFilters(t *testing.T) {
	dir := t.TempDir()
	small := filepath.Join(dir, "small-report.txt")
	large := filepath.Join(dir, "large-report.txt")
	writeSearchFile(t, small, []byte("short"))
	writeSearchFile(t, large, []byte(strings.Repeat("a", 100)))
	old := time.Unix(1000000000, 0)
	recent := time.Unix(1700000000, 0)
	if err := os.Chtimes(small, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(large, recent, recent); err != nil {
		t.Fatal(err)
	}

	byMin, apiErr := searchFiles(context.Background(), Request{Path: dir, Query: "report", MinSize: 50})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if names := searchNames(byMin.Entries); len(names) != 1 || names["large-report.txt"].Path == "" {
		t.Fatalf("min size = %+v", byMin.Entries)
	}

	byMax, apiErr := searchFiles(context.Background(), Request{Path: dir, Query: "report", MaxSize: 50})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if names := searchNames(byMax.Entries); len(names) != 1 || names["small-report.txt"].Path == "" {
		t.Fatalf("max size = %+v", byMax.Entries)
	}

	after, apiErr := searchFiles(context.Background(), Request{Path: dir, Query: "report", ModifiedAfter: 1600000000})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if names := searchNames(after.Entries); len(names) != 1 || names["large-report.txt"].Path == "" {
		t.Fatalf("modified after = %+v", after.Entries)
	}

	before, apiErr := searchFiles(context.Background(), Request{Path: dir, Query: "report", ModifiedBefore: 1600000000})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if names := searchNames(before.Entries); len(names) != 1 || names["small-report.txt"].Path == "" {
		t.Fatalf("modified before = %+v", before.Entries)
	}
}

func TestSearchContent(t *testing.T) {
	dir := t.TempDir()
	writeSearchFile(t, filepath.Join(dir, "match.txt"), []byte("A hidden Needle here"))
	writeSearchFile(t, filepath.Join(dir, "plain.txt"), []byte("nothing to see"))
	writeSearchFile(t, filepath.Join(dir, "binary.bin"), []byte{0, 'N', 'e', 'e', 'd', 'l', 'e'})
	writeSearchFile(t, filepath.Join(dir, "large.txt"), []byte(strings.Repeat("x", searchContentMaxBytes+10)))
	if err := os.Symlink(filepath.Join(dir, "match.txt"), filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}

	result, apiErr := searchFiles(context.Background(), Request{Path: dir, Content: "needle"})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	names := searchNames(result.Entries)
	if len(names) != 1 || names["match.txt"].Path == "" {
		t.Fatalf("content matches = %+v", result.Entries)
	}
	if result.ContentSkipped != 1 {
		t.Fatalf("content skipped = %d, want 1", result.ContentSkipped)
	}
}

func TestSearchDoesNotFollowSymlinks(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	writeSearchFile(t, filepath.Join(outside, "outside.txt"), []byte("needle"))
	writeSearchFile(t, filepath.Join(dir, "inside.txt"), []byte("needle"))
	if err := os.Symlink(outside, filepath.Join(dir, "linkdir")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "outside.txt"), filepath.Join(dir, "linkfile")); err != nil {
		t.Fatal(err)
	}

	result, apiErr := searchFiles(context.Background(), Request{Path: dir, Query: "outside"})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(result.Entries) != 0 {
		t.Fatalf("followed symlink dir: %+v", result.Entries)
	}
	links, apiErr := searchFiles(context.Background(), Request{Path: dir, Query: "linkdir"})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if names := searchNames(links.Entries); len(names) != 1 || names["linkdir"].Kind != KindLink {
		t.Fatalf("link entry = %+v", links.Entries)
	}
	content, apiErr := searchFiles(context.Background(), Request{Path: dir, Content: "needle"})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if names := searchNames(content.Entries); len(names) != 1 || names["inside.txt"].Path == "" {
		t.Fatalf("content followed symlink: %+v", content.Entries)
	}
}

func TestSearchRootSymlink(t *testing.T) {
	realDir := t.TempDir()
	writeSearchFile(t, filepath.Join(realDir, "sub", "report.txt"), []byte("x"))
	link := filepath.Join(t.TempDir(), "linked")
	if err := os.Symlink(realDir, link); err != nil {
		t.Fatal(err)
	}
	result, apiErr := searchFiles(context.Background(), Request{Path: link, Query: "report"})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if result.Path != link || len(result.Entries) != 1 {
		t.Fatalf("result = %+v", result)
	}
	if result.Entries[0].Path != filepath.Join(link, "sub", "report.txt") {
		t.Fatalf("path = %q", result.Entries[0].Path)
	}
}

func TestSearchTruncatedAtLimit(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < searchMaxResults+5; i++ {
		name := filepath.Join(dir, "match-"+string(rune('a'+i%26))+strings.Repeat("x", i/26)+".txt")
		writeSearchFile(t, name, []byte("x"))
	}
	result, apiErr := searchFiles(context.Background(), Request{Path: dir, Query: "match-"})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(result.Entries) != searchMaxResults || !result.Truncated {
		t.Fatalf("entries = %d truncated = %v", len(result.Entries), result.Truncated)
	}
}

func TestSearchRejectsBadRequests(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file.txt")
	writeSearchFile(t, file, []byte("x"))
	cases := []struct {
		name string
		req  Request
		code string
		msg  string
	}{
		{"empty", Request{Path: dir}, errBadRequest, msgSearchEmpty},
		{"bad type", Request{Path: dir, FilterType: "bogus"}, errBadRequest, msgBadSearch},
		{"negative size", Request{Path: dir, MinSize: -1}, errBadRequest, msgBadSearch},
		{"size range", Request{Path: dir, MinSize: 10, MaxSize: 5}, errBadRequest, msgBadSearch},
		{"date range", Request{Path: dir, ModifiedAfter: 20, ModifiedBefore: 10}, errBadRequest, msgBadSearch},
		{"missing root", Request{Path: filepath.Join(dir, "missing"), Query: "x"}, errReadFailed, msgCouldNotOpenFolder},
		{"file root", Request{Path: file, Query: "x"}, errReadFailed, msgCouldNotOpenFolder},
		{"trash", Request{Path: trashLocation, Query: "x"}, errBadPath, msgBadPath},
	}
	for _, tc := range cases {
		_, apiErr := searchFiles(context.Background(), tc.req)
		if apiErr == nil || apiErr.Code != tc.code || apiErr.Message != tc.msg {
			t.Fatalf("%s: got %+v", tc.name, apiErr)
		}
	}
}

func TestSearchCancelled(t *testing.T) {
	dir := t.TempDir()
	writeSearchFile(t, filepath.Join(dir, "a.txt"), []byte("x"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, apiErr := searchFiles(ctx, Request{Path: dir, Query: "a"})
	if apiErr == nil || apiErr.Code != errCancelled {
		t.Fatalf("expected cancelled, got %+v", apiErr)
	}
}

func TestSearchThroughHandler(t *testing.T) {
	dir := t.TempDir()
	writeSearchFile(t, filepath.Join(dir, "find-me.txt"), []byte("x"))
	result, apiErr := Handle(Request{Cmd: "search", Path: dir, Query: "find"})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	search, ok := result.(SearchResult)
	if !ok || len(search.Entries) != 1 || search.Entries[0].Name != "find-me.txt" {
		t.Fatalf("result = %#v", result)
	}
}

type searchTestEntry struct {
	name string
	dir  bool
}

func (e searchTestEntry) Name() string { return e.name }
func (e searchTestEntry) IsDir() bool  { return e.dir }
func (e searchTestEntry) Type() fs.FileMode {
	if e.dir {
		return fs.ModeDir
	}
	return 0
}
func (e searchTestEntry) Info() (fs.FileInfo, error) { return nil, fs.ErrNotExist }

func TestSearchSkipsVirtualDirsAtRoot(t *testing.T) {
	for _, name := range []string{"proc", "sys", "dev", "run"} {
		if !searchSkipVirtualDir("/", "/"+name, searchTestEntry{name: name, dir: true}) {
			t.Fatalf("%s at root should be skipped", name)
		}
		if searchSkipVirtualDir("/", "/"+name, searchTestEntry{name: name}) {
			t.Fatalf("file %s at root should not be skipped", name)
		}
		if searchSkipVirtualDir("/", "/home/"+name, searchTestEntry{name: name, dir: true}) {
			t.Fatalf("%s below root should not be skipped", name)
		}
		if searchSkipVirtualDir("/tmp", "/"+name, searchTestEntry{name: name, dir: true}) {
			t.Fatalf("%s should not be skipped when the root is not /", name)
		}
	}
	if searchSkipVirtualDir("/", "/home", searchTestEntry{name: "home", dir: true}) {
		t.Fatal("home should not be skipped")
	}
}

// "Modified today" must show today's download even when thousands of older
// matches come first in the walk.
func TestDateSearchKeepsTheNewest(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().Add(-time.Hour)
	for i := 0; i < searchMaxResults+5; i++ {
		name := filepath.Join(dir, fmt.Sprintf("a-%04d", i))
		writeSearchFile(t, name, []byte("x"))
		if err := os.Chtimes(name, old, old); err != nil {
			t.Fatal(err)
		}
	}
	writeSearchFile(t, filepath.Join(dir, "z-download"), []byte("x"))
	result, apiErr := searchFiles(context.Background(), Request{Path: dir, ModifiedAfter: old.Unix() - 60})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(result.Entries) != searchMaxResults || !result.Truncated || result.Entries[0].Name != "z-download" {
		t.Fatalf("entries = %d truncated = %v first = %q", len(result.Entries), result.Truncated, result.Entries[0].Name)
	}
}

// Home and the clock in the sidebar show what changed lately. A build or a
// fetched package writes thousands of files, which hid the reader's own.
func TestRecentFilesLeaveOutWhatToolsMade(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"letter.txt", "go/pkg/mod/cache/v1.info", "site/node_modules/a/letter.js", "app/target/debug/letter.o", "app/src/mod/main.rs"} {
		writeSearchFile(t, filepath.Join(dir, filepath.FromSlash(name)), []byte("x"))
	}
	writeSearchFile(t, filepath.Join(dir, "app", "target", "CACHEDIR.TAG"), []byte("Signature: 8a477f597d28d172789f06886806bc55"))

	recent, apiErr := searchFiles(context.Background(), Request{Path: dir, FilterType: "file", ModifiedAfter: 1})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	names := searchNames(recent.Entries)
	if _, own := names["letter.txt"]; !own || len(names) != 2 {
		t.Errorf("recent files = %v", names)
	}
	named, apiErr := searchFiles(context.Background(), Request{Path: dir, Query: "letter", ModifiedAfter: 1})
	if apiErr != nil || len(named.Entries) != 3 {
		t.Errorf("a search by name finds %v, %v", named.Entries, apiErr)
	}
}
