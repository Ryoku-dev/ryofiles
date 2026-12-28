// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/unix"
)

const (
	searchMaxResults      = 500
	searchContentMaxBytes = 8 << 20
	searchBinaryProbe     = 8192
	// searchContentReaders is how many workers may hold a content buffer grown
	// past a megabyte at once: each holds up to the cap above in memory, so
	// more than four would cost more than the wait ever saves.
	searchContentReaders = 4
)

// walkPause runs for every folder a search is about to read. It is nil in the app;
// a test uses it to make a walk slow enough to catch a notice.
var walkPause func(dir string)

// searchFiles walks a folder without following symlinks. It filters by name,
// type, size, modified time and text content, and stops at a bounded result
// count so a broad query cannot produce an unbounded reply. The walk is
// cancellable through ctx. Folders are read several at once, and the answer
// holds the same names, in the same order, as one thread reading them.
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

	needsInfo := req.MinSize > 0 || req.MaxSize > 0
	needsInfo = needsInfo || req.ModifiedAfter > 0 || req.ModifiedBefore > 0 || content != ""

	// "What changed lately" means the newest, so a date search walks on past the
	// limit and drops the oldest at the end. A search by name keeps what comes
	// first in the walk and can stop as soon as it holds the answer.
	f := &finder{
		req:       req,
		root:      actualRoot,
		asked:     clean,
		gap:       above(actualRoot),
		query:     newNameQuery(query),
		filter:    filterType,
		hidden:    req.ShowHidden,
		needsInfo: needsInfo,
		newest:    req.ModifiedAfter > 0,
		free:      make(chan struct{}, searchContentReaders),
	}
	f.recent = f.newest && query == "" && content == ""
	workers := walkReaders()
	f.slots = make([][]byte, workers)
	if content != "" {
		f.seek = newTextSearch(content)
		f.reads = make([]*textReader, workers)
		for i := range f.reads {
			f.reads[i] = &textReader{big: f.free}
		}
	}
	f.pace = newFound(ctx, f.list)
	defer f.pace.stop()

	var files func(context.Context, int, string, int, []string)
	if f.seek != nil {
		files = f.contents
	}
	if err := walkFolders(ctx, actualRoot, workers, f.look, files, f.skip); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return SearchResult{}, apiError(errCancelled, msgCancelled)
		}
		return SearchResult{}, apiError(errReadFailed, msgCouldNotOpenFolder)
	}

	entries := f.ordered()
	// what a link leads to is only asked for the answer, never for a name that
	// was dropped on the way
	for i := range entries {
		if entries[i].Kind == KindLink {
			entries[i].LinkKind = targetKindOf(entries[i].Path)
		}
	}
	return SearchResult{
		Path:           clean,
		Entries:        entries,
		Truncated:      f.truncated(len(entries)),
		ContentSkipped: int(f.skipped.Load()),
	}, nil
}

// above is the folder with a step at its end, so cutting it off a path leaves a
// name and not a slash. The top has one already.
func above(dir string) string {
	return strings.TrimSuffix(dir, string(filepath.Separator)) + string(filepath.Separator)
}

// pick is one match the answer holds: where it lies below the folder it was
// searched, when it last changed, and the row it turns into.
type pick struct {
	rel   string
	nanos int64
	row   Entry
}

// finder is what the workers share: the filters, the best matches so far in a
// heap with the worst on top, and the farthest path the answer still cares about.
type finder struct {
	req       Request
	root      string
	asked     string
	gap       string
	query     nameQuery
	seek      *textSearch
	reads     []*textReader
	filter    string
	hidden    bool
	needsInfo bool
	newest    bool
	recent    bool
	free      chan struct{}
	slots     [][]byte
	pace      *foundPace

	mu      sync.Mutex
	kept    []pick
	over    bool
	skipped atomic.Int64
	worst   atomic.Pointer[string]
}

// look is the search's answer to one entry of one folder. The checks come in the
// cheap order: the first byte of the name, the name, the type, and only a match
// that survived them all costs a metadata call.
//
// It answers whether the walk may open a folder. A folder that is not itself a
// match holds matches, so the filters that only pick what to record let it
// through: the walk stops at a hidden name, at the kernel's own trees, at a
// folder the tools made, and at the farthest name the answer has no room past.
func (f *finder) look(worker int, dir string, fd int, name []byte, mode fs.FileMode) bool {
	folder := mode&fs.ModeDir != 0
	var path string
	if folder {
		path = under(dir, string(name))
		if searchSkipVirtualDir(f.root, path, true) {
			return false
		}
		if f.recent && madeByTools(path) {
			return false
		}
	}
	if name[0] == '.' && !f.hidden {
		return false
	}
	if len(f.query.words) > 0 && !nameHolds(f.query, name, &f.slots[worker]) {
		return folder
	}
	kind := kindOfModeName(mode, string(name))
	if !searchTypeMatches(f.filter, kind, string(name)) {
		return folder
	}
	if path == "" {
		path = under(dir, string(name))
	}
	rel := strings.TrimPrefix(path, f.gap)
	if best := f.worst.Load(); best != nil && walkOrder(rel, *best) > 0 {
		return false
	}

	var st unix.Stat_t
	if f.needsInfo {
		if err := lookAt(fd, string(name), &st); err != nil {
			return folder
		}
		if f.req.MinSize > 0 && st.Size < f.req.MinSize {
			return folder
		}
		if f.req.MaxSize > 0 && st.Size > f.req.MaxSize {
			return folder
		}
		seen, _ := st.Mtim.Unix()
		if f.req.ModifiedAfter > 0 && seen < f.req.ModifiedAfter {
			return folder
		}
		if f.req.ModifiedBefore > 0 && seen > f.req.ModifiedBefore {
			return folder
		}
	}
	if f.seek != nil {
		// the walk hands the regular files of a folder to f.contents in lists of
		// their names, so what stands here is a folder, a link, or a thing no
		// text lives in
		return folder
	}

	seen, nsec := st.Mtim.Unix()
	f.keep(pick{rel: rel, nanos: seen*1e9 + int64(nsec), row: Entry{
		Name:     string(name),
		Path:     filepath.Join(f.asked, rel),
		Kind:     kind,
		Relative: rel,
	}})
	return folder
}

// contents goes through one list of the regular files of a folder, on the
// worker's own number and its own buffer. The checks come in the cheap order of
// look, and a stop is felt before every file, not only at every folder.
func (f *finder) contents(ctx context.Context, worker int, dir string, fd int, names []string) {
	read := f.reads[worker]
	for _, name := range names {
		if ctx.Err() != nil {
			return
		}
		if name[0] == '.' && !f.hidden {
			continue
		}
		if len(f.query.words) > 0 && !nameHolds(f.query, []byte(name), &f.slots[worker]) {
			continue
		}
		kind := kindOfModeName(0, name)
		if !searchTypeMatches(f.filter, kind, name) {
			continue
		}
		rel := strings.TrimPrefix(under(dir, name), f.gap)
		if best := f.worst.Load(); best != nil && walkOrder(rel, *best) > 0 {
			continue
		}
		var st unix.Stat_t
		if lookAt(fd, name, &st) != nil {
			continue
		}
		if f.req.MinSize > 0 && st.Size < f.req.MinSize {
			continue
		}
		if f.req.MaxSize > 0 && st.Size > f.req.MaxSize {
			continue
		}
		seen, nsec := st.Mtim.Unix()
		if f.req.ModifiedAfter > 0 && seen < f.req.ModifiedAfter {
			continue
		}
		if f.req.ModifiedBefore > 0 && seen > f.req.ModifiedBefore {
			continue
		}
		if st.Size > searchContentMaxBytes {
			f.skipped.Add(1)
			continue
		}
		matched, passed, wrong := read.hold(ctx, fd, name, f.seek)
		if wrong {
			continue
		}
		if passed {
			f.skipped.Add(1)
			continue
		}
		if !matched {
			continue
		}
		f.keep(pick{rel: rel, nanos: seen*1e9 + int64(nsec), row: Entry{
			Name:     name,
			Path:     filepath.Join(f.asked, rel),
			Kind:     kind,
			Relative: rel,
		}})
	}
}

// skip is asked for every folder right before it is opened: once the answer is
// full, a folder that comes after its worst name holds nothing the answer wants.
func (f *finder) skip(dir string) bool {
	if walkPause != nil {
		walkPause(dir)
	}
	if f.newest {
		return false
	}
	best := f.worst.Load()
	if best == nil {
		return false
	}
	rel := strings.TrimPrefix(dir, f.gap)
	return rel != dir && walkOrder(rel, *best) > 0
}

// keep puts a match in the answer, and takes the worst out when there is no room.
func (f *finder) keep(it pick) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.kept) < searchMaxResults {
		f.kept = append(f.kept, it)
		f.up(len(f.kept) - 1)
		if len(f.kept) == searchMaxResults {
			f.mark()
		}
		f.pace.grew()
		return
	}
	if f.newest {
		f.over = true
	}
	if !f.worse(f.kept[0], it) {
		return
	}
	f.kept[0] = it
	f.down(0)
	f.mark()
	f.pace.grew()
}

// worse says which of two matches the answer would rather let go: the older one
// of a date search, and in every other the one that comes later in the walk.
func (f *finder) worse(a, b pick) bool {
	if f.newest && a.nanos != b.nanos {
		return a.nanos < b.nanos
	}
	return walkOrder(a.rel, b.rel) > 0
}

// mark tells the workers the name the answer has no room past.
func (f *finder) mark() {
	if f.newest {
		return
	}
	worst := f.kept[0].rel
	f.worst.Store(&worst)
}

// up and down keep the heap: the answer's worst always stands at the front.
func (f *finder) up(i int) {
	for i > 0 {
		parent := (i - 1) / 2
		if !f.worse(f.kept[i], f.kept[parent]) {
			return
		}
		f.kept[parent], f.kept[i] = f.kept[i], f.kept[parent]
		i = parent
	}
}

func (f *finder) down(i int) {
	for {
		worst, left, right := i, 2*i+1, 2*i+2
		if left < len(f.kept) && f.worse(f.kept[left], f.kept[worst]) {
			worst = left
		}
		if right < len(f.kept) && f.worse(f.kept[right], f.kept[worst]) {
			worst = right
		}
		if worst == i {
			return
		}
		f.kept[i], f.kept[worst] = f.kept[worst], f.kept[i]
		i = worst
	}
}

// ordered is the answer in the order it is told: the walk's own order, and for
// the date search the newest first with the walk's order for a tie.
func (f *finder) ordered() []Entry {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.rows()
}

// rows builds the rows of the answer. The lock is held.
func (f *finder) rows() []Entry {
	sorted := slices.Clone(f.kept)
	slices.SortFunc(sorted, func(a, b pick) int {
		if f.newest && a.nanos != b.nanos {
			return cmp.Compare(b.nanos, a.nanos)
		}
		return walkOrder(a.rel, b.rel)
	})
	rows := make([]Entry, 0, len(sorted))
	for _, it := range sorted {
		rows = append(rows, it.row)
	}
	return rows
}

// truncated says whether the answer holds less than the folder had to give.
func (f *finder) truncated(kept int) bool {
	if f.newest {
		return f.over
	}
	return kept == searchMaxResults
}

// list is the answer so far, for a notice while the walk runs. A link's target
// is not asked for: it would wait on the disk for a row that may yet go away.
func (f *finder) list() SearchResult {
	f.mu.Lock()
	defer f.mu.Unlock()
	return SearchResult{
		Path:           f.asked,
		Entries:        f.rows(),
		Truncated:      f.truncated(len(f.kept)),
		ContentSkipped: int(f.skipped.Load()),
	}
}

// walkOrder compares two paths the way a walk of a folder tells them: names byte
// by byte, and everything a folder holds before what stands beside it, so the
// step between two names sorts before every byte of a name.
func walkOrder(a, b string) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		x, y := walkMark(a[i]), walkMark(b[i])
		if x != y {
			return cmp.Compare(x, y)
		}
	}
	return cmp.Compare(len(a), len(b))
}

// walkMark is one byte of a path as the walk sees it.
func walkMark(c byte) int {
	if c == '/' {
		return -1
	}
	return int(c)
}

// nameQuery is what a name must hold: each word, in any order. A word with a *
// or a ? in it can also stand for a whole name, as in *.pdf, and so can all the
// words together, as in My photo*.jpg.
type nameQuery struct {
	words [][]byte
	all   string
}

func newNameQuery(query string) nameQuery {
	query = string(joinLetters([]byte(strings.ToLower(query))))
	asked := nameQuery{all: query}
	for _, word := range strings.Fields(query) {
		asked.words = append(asked.words, []byte(word))
	}
	return asked
}

var onlyStars = strings.NewReplacer(`\`, `\\`, `[`, `\[`)

func nameFits(pattern string, name []byte) bool {
	if !strings.ContainsAny(pattern, "*?") {
		return false
	}
	fits, _ := path.Match(onlyStars.Replace(pattern), string(name))
	return fits
}

// nameHolds says whether a name carries every word of the query, in any order. A
// name of bytes under 128 is lowercased into the worker's own buffer and looked
// at there; one with a byte over 127 goes the long way, as it did, since lowering
// is not the same in every alphabet.
func nameHolds(query nameQuery, name []byte, scratch *[]byte) bool {
	var flat []byte
	if slices.ContainsFunc(name, func(c byte) bool { return c > 127 }) {
		flat = bytes.ToLower(name)
		if whole := joinLetters(flat); len(whole) != len(flat) && query.fits(whole) {
			return true
		}
	} else {
		flat = append((*scratch)[:0], name...)
		*scratch = flat
		for i, c := range flat {
			if c >= 'A' && c <= 'Z' {
				flat[i] = c + ('a' - 'A')
			}
		}
	}
	return query.fits(flat)
}

func (q nameQuery) fits(name []byte) bool {
	for _, word := range q.words {
		if !bytes.Contains(name, word) && !nameFits(string(word), name) {
			return nameFits(q.all, name)
		}
	}
	return true
}

// Everywhere starts at the filesystem root. Skip the kernel's virtual trees
// there so a broad search does not walk /proc, /sys, /dev or /run.
func searchSkipVirtualDir(actualRoot, path string, isDir bool) bool {
	if actualRoot != string(filepath.Separator) || !isDir {
		return false
	}
	if filepath.Dir(path) != string(filepath.Separator) {
		return false
	}
	switch filepath.Base(path) {
	case "proc", "sys", "dev", "run":
		return true
	default:
		return false
	}
}

// madeByTools tells folders that programs fill by themselves: packages they
// fetched and what they built. Nobody looks for those under what changed lately.
// A search by name still finds everything in them.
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

// papers are the endings a sort by kind puts with the documents.
var papers = strings.Fields(sortKinds[kindNamed("document")].endings)

func searchTypeMatches(filter string, kind Kind, name string) bool {
	switch filter {
	case "any":
		return true
	case "file":
		return kind != KindDir && kind != KindLink
	case string(KindDocument):
		// only a PDF is drawn as a document, but a letter or a sheet is one too
		return kind == KindDocument || kind == KindFile &&
			slices.Contains(papers, strings.ToLower(strings.TrimPrefix(filepath.Ext(name), ".")))
	default:
		return string(kind) == filter
	}
}
