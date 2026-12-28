// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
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

// Words may stand apart and in any order, and *.pdf means every PDF.
func TestSearchWordsAndPatterns(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"report_final-2024.txt", "2024 Report.PDF", "report.txt", "pdf notes.txt", "why?.txt", "Größe [1].pdf"} {
		writeSearchFile(t, filepath.Join(dir, name), nil)
	}
	for query, want := range map[string][]string{
		"report 2024":  {"2024 Report.PDF", "report_final-2024.txt"},
		"*.pdf":        {"2024 Report.PDF", "Größe [1].pdf"},
		"2024 *.pdf":   {"2024 Report.PDF"},
		"r*2024.???":   {"report_final-2024.txt"},
		"why?":         {"why?.txt"},
		"GRÖßE [1]*":   {"Größe [1].pdf"},
		"report *.odt": nil,
	} {
		got, apiErr := searchFiles(context.Background(), Request{Path: dir, Query: query})
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		var names []string
		for _, entry := range got.Entries {
			names = append(names, entry.Name)
		}
		if !slices.Equal(names, want) {
			t.Errorf("%s: %q, want %q", query, names, want)
		}
	}
}

// A letter or a sheet is a document too, and plain text stays Text.
func TestSearchFindsEveryDocument(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.pdf", "b.docx", "c.ODT", "d.xlsx", "e.epub", "f.txt", "g.md", "h.png", "i.zip", "j", "k.svg"} {
		writeSearchFile(t, filepath.Join(dir, name), []byte("words"))
	}
	for _, content := range []string{"", "words"} {
		got, apiErr := searchFiles(context.Background(), Request{Path: dir, FilterType: "document", Content: content})
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		names := ""
		for _, entry := range got.Entries {
			names += entry.Name + " "
		}
		if names != "a.pdf b.docx c.ODT d.xlsx e.epub " {
			t.Errorf("content %q: %s", content, names)
		}
	}
}

// A Mac writes an accent as a sign of its own. Both ways of writing find both.
func TestSearchFindsNamesFromAMac(t *testing.T) {
	for whole, parts := range map[string]string{
		"Café": "Cafe\u0301", "MÜLLER": "MU\u0308LLER", "Việt": "Vie\u0323\u0302t", "йога": "и\u0306ога",
		"がく": "か\u3099く", "한글 값": "\u1112\u1161\u11ab\u1100\u1173\u11af \u1100\u1161\u11b9",
	} {
		dir := t.TempDir()
		writeSearchFile(t, filepath.Join(dir, "1 "+whole+".txt"), []byte("so "+parts+" is"))
		writeSearchFile(t, filepath.Join(dir, "2 "+parts+".txt"), []byte("so "+whole+" is"))
		for _, ask := range []Request{{Query: whole}, {Query: parts}, {Content: whole}, {Content: parts}} {
			ask.Path = dir
			got, apiErr := searchFiles(context.Background(), ask)
			if apiErr != nil || len(got.Entries) != 2 {
				t.Errorf("%q %q: %+v %v", ask.Query, ask.Content, got.Entries, apiErr)
			}
		}
	}
	dir := t.TempDir()
	writeSearchFile(t, filepath.Join(dir, "Cafe\u0301.txt"), nil)
	if got, apiErr := searchFiles(context.Background(), Request{Path: dir, Query: "cafe"}); apiErr != nil || len(got.Entries) != 1 {
		t.Error("cafe:", got.Entries, apiErr)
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

// A folder on the way is swapped for a link right before the one inside it is
// opened. Neither words nor names may then come from where the link leads.
func TestSearchStaysInsideWhenAFolderBecomesALink(t *testing.T) {
	for _, ask := range []Request{{Content: "secret"}, {Query: "secret"}} {
		dir := t.TempDir()
		root, out := filepath.Join(dir, "w"), filepath.Join(dir, "out")
		for _, at := range []string{filepath.Join(root, "a", "b"), filepath.Join(out, "b")} {
			if err := os.MkdirAll(at, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(out, "b", "secret.txt"), []byte("secret"), 0o644); err != nil {
			t.Fatal(err)
		}
		swapped := false
		old := walkPause
		walkPause = func(folder string) {
			if filepath.Base(folder) != "b" {
				return
			}
			swapped = os.Rename(filepath.Join(root, "a"), filepath.Join(dir, "gone")) == nil &&
				os.Symlink(out, filepath.Join(root, "a")) == nil
		}
		ask.Path = root
		res, apiErr := searchFiles(context.Background(), ask)
		walkPause = old
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		if !swapped {
			t.Fatal("the folder was never swapped")
		}
		if len(res.Entries) != 0 {
			t.Fatalf("the search left its folder: %+v", res.Entries)
		}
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

func TestSearchSkipsVirtualDirsAtRoot(t *testing.T) {
	for _, name := range []string{"proc", "sys", "dev", "run"} {
		if !searchSkipVirtualDir("/", "/"+name, true) {
			t.Fatalf("%s at root should be skipped", name)
		}
		if searchSkipVirtualDir("/", "/"+name, false) {
			t.Fatalf("file %s at root should not be skipped", name)
		}
		if searchSkipVirtualDir("/", "/home/"+name, true) {
			t.Fatalf("%s below root should not be skipped", name)
		}
		if searchSkipVirtualDir("/tmp", "/"+name, true) {
			t.Fatalf("%s should not be skipped when the root is not /", name)
		}
	}
	if searchSkipVirtualDir("/", "/home", true) {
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

// oldSearch is searchFiles as it stood before the walk read many folders at
// once: one filepath.WalkDir, one thread, a ceiling of searchMaxVisited names,
// and a sort at the end. It is kept whole so the new answer can be weighed
// against the answer it replaced, not against an idea of it.
func oldSearch(ctx context.Context, req Request) (SearchResult, *APIError) {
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
		if searchSkipVirtualDir(actualRoot, path, entry.IsDir()) {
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
		if !searchTypeMatches(filterType, kind, entry.Name()) {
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
			matched, skipped := oldContains(contentRoot, rel, info.Size(), needle)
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

// treeParts are what a made-up name is built from. They lie close together in
// byte order and around the step between two names, and one of them is the
// Kelvin sign U+212A, which lowercases to the same letter as the plain K above it.
var treeParts = []string{"-", ".", " ", "A", "a", "\u00e9", "K", "\u212a"}

func randomName(rnd *rand.Rand) string {
	out := ""
	for n := 1 + rnd.Intn(4); n > 0; n-- {
		out += treeParts[rnd.Intn(len(treeParts))]
	}
	if rnd.Intn(4) == 0 {
		out = "." + out
	}
	if out == "." || out == ".." {
		out = "-x"
	}
	return out
}

// growTree makes files, folders and links, and returns how deep it may go still.
func growTree(t *testing.T, dir string, rnd *rand.Rand, depth int) {
	t.Helper()
	count := 3 + rnd.Intn(7)
	if depth <= 0 {
		count = 2 + rnd.Intn(3)
	}
	made := map[string]bool{}
	for i := 0; i < count; i++ {
		name := randomName(rnd)
		for tries := 0; tries < 8 && made[name]; tries++ {
			name = randomName(rnd)
		}
		if made[name] {
			continue
		}
		made[name] = true
		path := filepath.Join(dir, name)
		switch {
		case rnd.Intn(10) < 5:
			body := make([]byte, rnd.Intn(120))
			for j := range body {
				body[j] = byte('a' + rnd.Intn(26))
			}
			if rnd.Intn(3) == 0 {
				body = append(body, []byte("needle")...)
			}
			if err := os.WriteFile(path, body, 0o644); err != nil {
				t.Fatal(err)
			}
			when := time.Unix(1700000000+int64(rnd.Intn(90000)), int64(rnd.Intn(1e9)))
			if err := os.Chtimes(path, when, when); err != nil {
				t.Fatal(err)
			}
		case rnd.Intn(10) < 7:
			target := filepath.Join(dir, randomName(rnd))
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
		default:
			if err := os.Mkdir(path, 0o755); err != nil {
				t.Fatal(err)
			}
			growTree(t, path, rnd, depth-1)
		}
	}
}

// fillPastLimit puts more files that one name matches above the answer's limit,
// in the open folder and in two below it, so what is kept crosses folders.
func fillPastLimit(t *testing.T, root string, rnd *rand.Rand) {
	t.Helper()
	places := []string{root}
	for _, sub := range []string{"mid", "mid/deep"} {
		path := filepath.Join(root, sub)
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
		places = append(places, path)
	}
	for i := 0; i < searchMaxResults+60; i++ {
		dir := places[rnd.Intn(len(places))]
		name := "a" + randomName(rnd) + "-" + strconv.Itoa(1000+i)
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestSearchAnswersAsBefore is the promise of the new walk: the same answer, only
// sooner. Trees are seeded, so a failure can be made again on one machine.
func TestSearchAnswersAsBefore(t *testing.T) {
	cut := int64(1700045000)
	for seed := 0; seed < 40; seed++ {
		rnd := rand.New(rand.NewSource(int64(seed) + 7))
		dir := t.TempDir()
		growTree(t, dir, rnd, 6)
		if seed%3 == 0 {
			fillPastLimit(t, dir, rnd)
		}
		asks := []Request{
			{Query: "a"},
			{Query: "A", ShowHidden: true},
			{Query: "é"},
			{Query: "K", ShowHidden: true},
			{Query: "-"},
			{FilterType: "file"},
			{FilterType: "dir", ShowHidden: true},
			{MinSize: 20, MaxSize: 80},
			{ModifiedAfter: cut},
			{Query: "a", ModifiedAfter: cut},
			{ModifiedAfter: cut, FilterType: "file", ShowHidden: true},
			{Content: "needle", ShowHidden: true},
		}
		for _, ask := range asks {
			want, wantErr := oldSearch(context.Background(), Request{Path: dir, Query: ask.Query,
				Content: ask.Content, FilterType: ask.FilterType, MinSize: ask.MinSize,
				MaxSize: ask.MaxSize, ModifiedAfter: ask.ModifiedAfter, ModifiedBefore: ask.ModifiedBefore,
				ShowHidden: ask.ShowHidden})
			got, gotErr := searchFiles(context.Background(), Request{Path: dir, Query: ask.Query,
				Content: ask.Content, FilterType: ask.FilterType, MinSize: ask.MinSize,
				MaxSize: ask.MaxSize, ModifiedAfter: ask.ModifiedAfter, ModifiedBefore: ask.ModifiedBefore,
				ShowHidden: ask.ShowHidden})
			if (wantErr == nil) != (gotErr == nil) || wantErr != nil && *wantErr != *gotErr {
				t.Fatalf("seed %d ask %+v: errors differ, old %+v new %+v", seed, ask, wantErr, gotErr)
			}
			// a search that stopped early may pass over a large file the other has
			// not reached yet, so its count of them is not promised
			if want.Truncated {
				want.ContentSkipped, got.ContentSkipped = 0, 0
			}
			if !reflect.DeepEqual(want, got) {
				t.Fatalf("seed %d ask %+v: %d entries, want %d\nold %+v\nnew %+v", seed, ask,
					len(got.Entries), len(want.Entries), want.Entries, got.Entries)
			}
		}
	}
}

func TestWalkOrderSortsTheWayAWalkTells(t *testing.T) {
	// the step between two names must come before every other byte, so what a
	// folder holds stands before what lies beside it
	pairs := [][2]string{
		{"a", "a/z"}, {"a/z", "a/z/y"}, {"a/z/y", "a/z.txt"}, {"a/z.txt", "a-b"},
		{"a-b", "a.txt"}, {"a.txt", "b"}, {"a", "a-b"}, {"b", "mid/x"},
	}
	for _, pair := range pairs {
		if walkOrder(pair[0], pair[1]) >= 0 {
			t.Errorf("%q should come before %q", pair[0], pair[1])
		}
		if walkOrder(pair[1], pair[0]) <= 0 {
			t.Errorf("%q and %q do not compare the same both ways", pair[0], pair[1])
		}
	}

	list := []string{"b", "a/z/y", "a-b", "a.txt", "a/z.txt", "a", "a/z"}
	sort.Slice(list, func(i, j int) bool { return walkOrder(list[i], list[j]) < 0 })
	want := []string{"a", "a/z", "a/z/y", "a/z.txt", "a-b", "a.txt", "b"}
	if !reflect.DeepEqual(list, want) {
		t.Fatalf("order = %v, want %v", list, want)
	}

	// and it is the order a real walk of a real tree tells
	dir := t.TempDir()
	for _, name := range []string{"a", "b", "mid", "mid/x", "mid-a", "mid.txt"} {
		path := filepath.Join(dir, name)
		if name == "mid" {
			if err := os.Mkdir(path, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.WriteFile(path, []byte("a"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	told := []string(nil)
	if err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || path == dir {
			return nil
		}
		rel, relErr := filepath.Rel(dir, path)
		if relErr != nil {
			return relErr
		}
		told = append(told, rel)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// the order a walk really tells, which is what walkOrder has to agree with
	order := []string{"a", "b", "mid", "mid/x", "mid-a", "mid.txt"}
	if !reflect.DeepEqual(told, order) {
		t.Fatalf("the walk told %v, want %v", told, order)
	}
	for i := 1; i < len(told); i++ {
		if walkOrder(told[i-1], told[i]) >= 0 {
			t.Fatalf("a walk tells %q before %q", told[i-1], told[i])
		}
	}
}

func TestNameHoldsMatchesToLower(t *testing.T) {
	scratch := []byte(nil)
	for _, name := range []string{"Report.txt", "rEport", "KELVIN", "Kx", "a b",
		"\xff\xfeodd", "naïve", "ÉCLAT", "", "zzz"} {
		for _, query := range []string{"report", "k", "kx", "b", "odd", "éclat", "z"} {
			old := strings.Contains(strings.ToLower(name), strings.ToLower(query))
			fresh := append([]byte(nil), name...)
			if got := nameHolds(newNameQuery(query), fresh, &scratch); got != old {
				t.Errorf("name %q query %q: got %v, strings.ToLower gives %v", name, query, got, old)
			}
		}
	}
}

// The old search stopped counting at searchMaxVisited names, which hid the end of
// a home. The new one reads to the end and keeps no more than the answer.
func TestSearchReadsPastTheOldCeiling(t *testing.T) {
	if testing.Short() {
		t.Skip("250000 names take a while to make")
	}
	dir := t.TempDir()
	base, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer base.Close()
	const count = 250000
	for i := 0; i < count; i++ {
		name := "n" + strconv.Itoa(i) + ".txt"
		if err := unix.Mknodat(int(base.Fd()), name, 0o644, 0); err != nil {
			t.Fatalf("make %d names: %v", i, err)
		}
	}
	// a name that comes after every one of them, so only a walk to the end finds it
	if err := unix.Mknodat(int(base.Fd()), "nzz-final.txt", 0o644, 0); err != nil {
		t.Fatal(err)
	}

	late, apiErr := searchFiles(context.Background(), Request{Path: dir, Query: "nzz-final"})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(late.Entries) != 1 || late.Entries[0].Relative != "nzz-final.txt" || late.Truncated {
		t.Fatalf("far name = %+v truncated = %v", late.Entries, late.Truncated)
	}
	early, apiErr := oldSearch(context.Background(), Request{Path: dir, Query: "nzz-final"})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(early.Entries) != 0 || !early.Truncated {
		t.Fatalf("the old ceiling should have hidden it, got %d entries", len(early.Entries))
	}

	// and the answer's own memory must not grow with the tree
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	all, apiErr := searchFiles(context.Background(), Request{Path: dir, FilterType: "file"})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	if len(all.Entries) != searchMaxResults || !all.Truncated {
		t.Fatalf("every name = %d truncated = %v", len(all.Entries), all.Truncated)
	}
	if grew := int64(after.HeapAlloc) - int64(before.HeapAlloc); grew > 20<<20 {
		t.Errorf("the answer grew by %.1f MB for %d names", float64(grew)/(1<<20), count)
	}
}

// The heap in the finder keeps the best searchMaxResults of whatever it is shown,
// in whichever order it is shown them. Turned the other way round it holds the
// first names it met, which one folder walked in order would never show.
func TestSearchHeapKeepsTheBest(t *testing.T) {
	byName := &finder{}
	byDate := &finder{newest: true}
	rnd := rand.New(rand.NewSource(11))
	var all, times []string
	for i := 0; i < 3000; i++ {
		name := randomName(rnd) + "-" + strconv.Itoa(i)
		all = append(all, name)
		byName.keep(pick{rel: name})
		byDate.keep(pick{rel: name, nanos: int64(i)})
		times = append(times, name)
	}
	best := append([]string(nil), all...)
	sort.Slice(best, func(i, j int) bool { return walkOrder(best[i], best[j]) < 0 })
	best = best[:searchMaxResults]
	got := make([]string, 0, len(byName.kept))
	for _, p := range byName.kept {
		if walkOrder(p.rel, byName.kept[0].rel) > 0 {
			t.Fatalf("the front is %q while the answer holds the later %q", byName.kept[0].rel, p.rel)
		}
		got = append(got, p.rel)
	}
	sort.Strings(got)
	sort.Strings(best)
	if !reflect.DeepEqual(got, best) {
		t.Errorf("the name answer is not the %d best of %d", searchMaxResults, len(all))
	}
	// The date answer lets the oldest go, so its front is the oldest it holds.
	oldest := byDate.kept[0].nanos
	for _, p := range byDate.kept {
		if p.nanos < oldest {
			t.Fatalf("the front is %d while the answer holds the older %d", oldest, p.nanos)
		}
	}
	if len(byDate.kept) != searchMaxResults {
		t.Fatalf("the date answer holds %d, want %d", len(byDate.kept), searchMaxResults)
	}
	newest := append([]string(nil), times[len(times)-searchMaxResults:]...)
	kept := make([]string, 0, len(byDate.kept))
	for _, p := range byDate.kept {
		kept = append(kept, p.rel)
	}
	sort.Strings(kept)
	sort.Strings(newest[:searchMaxResults])
	if !reflect.DeepEqual(kept, newest[:searchMaxResults]) {
		t.Errorf("the date answer is not the %d newest of %d", searchMaxResults, len(times))
	}
}

// oldContains is the way the search read a file before it had its own buffers:
// the whole of it at once, lowered whole too. The reference search keeps it so
// TestSearchAnswersAsBefore compares against the old answer, not the new one.
func oldContains(root *os.Root, rel string, size int64, needle []byte) (matched, skipped bool) {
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
