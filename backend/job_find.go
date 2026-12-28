// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// files_look and files_find. Both only read. Their answers name files and never
// quote what a file says.

package main

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

const (
	lookNames    = 30
	lookMost     = 100
	findTerms    = 20
	findWorkers  = 4
	findPages    = "20"
	findTextMost = 1 << 20  // text taken from one PDF
	findZipMost  = 64 << 20 // an office file larger than this is not opened
	findZipFiles = 10000
	findZipParts = 100
	findZipText  = 4 << 20 // unpacked, from all parts of one file
)

// searchMaxVisited is how many names one answer of files_look may read. The Find
// bar has no such ceiling: it walks to the end, so a home with a million files
// does not hide everything past the first two hundred thousand names.
const searchMaxVisited = 200000

// findTime is how long files are read for; a test makes it short.
var findTime = 6 * time.Second

// findGlance is how long, when only names were asked for.
const findGlance = 1500 * time.Millisecond

var lookTool = jobTool{
	name:  "files_look",
	title: "Look in a folder",
	says:  "Tells what is in a folder: counts, sizes, dates and names, newest first.",
	schema: object(map[string]any{
		"folder": text("Folder, if not the open one"),
		"match":  text("Only names with this part, or a pattern like *.pdf"),
		"most":   map[string]any{"type": "integer", "description": "Names to list, 30 if not given, at most 100"},
	}),
	run: runLook,
}

var findTool = jobTool{
	name:  "files_find",
	title: "Find files",
	says: "Finds files a person describes, by name, folder, kind, date and size. " +
		"In words add other words for the same thing, also in the person's language.",
	schema: object(map[string]any{
		"words":   list("string", "Words to look for; any of them may match"),
		"kind":    choice("Kind of file", "picture", "film", "sound", "document", "archive", "folder", "any"),
		"after":   text("Changed on or after this day, as YYYY-MM-DD"),
		"before":  text("Changed before this day"),
		"larger":  map[string]any{"type": "number", "description": "Larger than this many MB"},
		"smaller": map[string]any{"type": "number", "description": "Smaller than this many MB"},
		"inside":  map[string]any{"type": "boolean", "description": "Look for the words in what documents say too, whole words only"},
		"folder":  text("Folder, if not the open one. ~ is everywhere"),
	}),
	run: runFind,
}

// ── Words and kinds ──

var folded = func() map[rune]string {
	m := map[rune]string{'ß': "ss", 'æ': "ae", 'œ': "oe", 'ﬁ': "fi", 'ﬂ': "fl", 'ﬀ': "ff"}
	for base, forms := range map[string]string{
		"a": "àáâãäåāăą", "c": "çćĉċč", "d": "ďđð", "e": "èéêëēĕėęě", "g": "ĝğġģ", "h": "ĥħ",
		"i": "ìíîïĩīĭįı", "j": "ĵ", "k": "ķ", "l": "ĺļľŀł", "n": "ñńņňŉ", "o": "òóôõöøōŏő",
		"r": "ŕŗř", "s": "śŝşšș", "t": "ţťŧț", "u": "ùúûüũūŭůűų", "w": "ŵ", "y": "ýÿŷ", "z": "źżž",
	} {
		for _, r := range forms {
			m[r] = base
		}
	}
	return m
}()

// fold drops capitals and accents, also those kept as a mark of their own.
func fold(s string) string {
	var out strings.Builder
	out.Grow(len(s))
	for _, r := range s {
		r = unicode.ToLower(r)
		if to, ok := folded[r]; ok {
			out.WriteString(to)
		} else if !unicode.Is(unicode.Mn, r) {
			out.WriteRune(r)
		}
	}
	return out.String()
}

func inWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) }

// holds says whether a name has the word at all, and whether it stands alone.
func holds(text, word string) (part, whole bool) {
	for from := 0; ; {
		at := strings.Index(text[from:], word)
		if at < 0 {
			return part, false
		}
		at += from
		before, _ := utf8.DecodeLastRuneInString(text[:at])
		after, _ := utf8.DecodeRuneInString(text[at+len(word):])
		part = true
		if (at == 0 || !inWord(before)) && (at+len(word) == len(text) || !inWord(after)) {
			return true, true
		}
		from = at + 1
	}
}

// standsAlone says whether text has the word as a whole. What hangs together with
// a digit in it, as passwords and account numbers do, counts only in full: by
// its parts it could be read out bit by bit, a few guesses at a time.
func standsAlone(text, word string) bool {
	sign := func(r rune) bool { return !inWord(r) }
	bare := strings.TrimFunc(word, sign)
	if bare == "" {
		return false
	}
	for from := 0; ; {
		at := strings.Index(text[from:], word)
		if at < 0 {
			return false
		}
		at += from
		end := at + len(word)
		before, _ := utf8.DecodeLastRuneInString(text[:at])
		after, _ := utf8.DecodeRuneInString(text[end:])
		if (at == 0 || !inWord(before)) && (end == len(text) || !inWord(after)) {
			start, stop := at, end
			for start > 0 {
				r, n := utf8.DecodeLastRuneInString(text[:start])
				if unicode.IsSpace(r) {
					break
				}
				start -= n
			}
			for stop < len(text) {
				r, n := utf8.DecodeRuneInString(text[stop:])
				if unicode.IsSpace(r) {
					break
				}
				stop += n
			}
			run := strings.TrimFunc(text[start:stop], sign)
			if run == bare || !strings.ContainsFunc(run, unicode.IsDigit) {
				return true
			}
		}
		from = at + 1
	}
}

var documentEndings = map[string]bool{
	".pdf": true, ".docx": true, ".odt": true, ".xlsx": true, ".pptx": true, ".doc": true, ".xls": true,
	".ppt": true, ".ods": true, ".odp": true, ".rtf": true, ".txt": true, ".md": true, ".csv": true,
	".tex": true, ".org": true, ".eml": true, ".html": true, ".htm": true, ".epub": true,
}

// plainEndings are read as they are; .log and settings are text people search too.
var plainEndings = map[string]bool{
	".txt": true, ".md": true, ".csv": true, ".tex": true, ".org": true, ".eml": true, ".html": true,
	".htm": true, ".rtf": true, ".log": true, ".json": true, ".yaml": true, ".yml": true, ".toml": true, ".xml": true,
}

var officeParts = map[string][]string{
	".docx": {"word/document.xml", "word/header*.xml", "word/footer*.xml", "word/footnotes.xml"},
	".odt":  {"content.xml"},
	".xlsx": {"xl/sharedStrings.xml", "xl/worksheets/*.xml"},
	".pptx": {"ppt/slides/*.xml", "ppt/notesSlides/*.xml"},
}

// sortOf is the kind a person would name.
func sortOf(name string, mode fs.FileMode) string {
	ending := strings.ToLower(filepath.Ext(name))
	switch {
	case mode.IsDir():
		return "folder"
	case mode&fs.ModeSymlink != 0:
		return "other"
	case documentEndings[ending]:
		return "document"
	}
	switch kindOfName(name) {
	case KindVideo:
		return "film"
	case KindAudio:
		return "sound"
	case KindArchive:
		return "archive"
	}
	if pictureOrFilm(ending) {
		return "picture"
	}
	return "other"
}

// sizeText counts as the window does: two sizes of one file side by side would
// look like a mistake. Limits (sizeWords) are what a person or a site means by MB.
func sizeText(size int64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", max(0, size))
	}
	value, unit := float64(size)/1024, 0
	for value >= 1024 && unit < 3 {
		value, unit = value/1024, unit+1
	}
	name := []string{"KB", "MB", "GB", "TB"}[unit]
	if value < 10 {
		return fmt.Sprintf("%.1f %s", value, name)
	}
	return fmt.Sprintf("%.0f %s", math.Round(value), name)
}

// ── files_look ──

func runLook(ctx context.Context, here jobHere, raw json.RawMessage) (jobAnswer, error) {
	var a struct {
		Folder string `json:"folder"`
		Match  string `json:"match"`
		Most   int    `json:"most"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return jobAnswer{}, misfit(err)
	}
	dir, _, err := here.folder(a.Folder)
	if err != nil {
		return jobAnswer{}, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return jobAnswer{}, fmt.Errorf("the folder %q cannot be opened", placeName(dir))
	}
	most := min(a.Most, lookMost)
	if most <= 0 {
		most = lookNames
	}
	match := fold(a.Match)
	pattern := namePattern(match)

	type found struct {
		name, kind string
		size       int64
		when       time.Time
	}
	var all []found
	hidden := 0
	for _, entry := range entries {
		if ctx.Err() != nil {
			return jobAnswer{}, ctx.Err()
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			hidden++
			continue
		}
		if pattern != "" {
			if ok, err := filepath.Match(pattern, fold(name)); !ok || err != nil {
				continue
			}
		} else if !strings.Contains(fold(name), match) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		it := found{name: name, kind: sortOf(name, info.Mode()), when: info.ModTime().Local()}
		if info.Mode().IsRegular() {
			it.size = info.Size()
		}
		all = append(all, it)
	}
	slices.SortFunc(all, func(x, y found) int { return cmp.Or(y.when.Compare(x.when), naturally(x.name, y.name)) })

	count, size := map[string]int{}, map[string]int64{}
	for _, it := range all {
		count[it.kind]++
		size[it.kind] += it.size
	}
	folders := count["folder"]
	head := fmt.Sprintf("%q: %s and %s", here.place(dir, dir), counted(len(all)-folders, "file", "files"), counted(folders, "folder", "folders"))
	if a.Match != "" {
		head += fmt.Sprintf(" matching %q", a.Match)
	}
	if hidden > 0 {
		head += fmt.Sprintf(", %d hidden not counted here", hidden)
	}
	lines := []string{head + "."}
	var kinds []string
	for _, kind := range []struct{ of, many string }{{"picture", "pictures"}, {"film", "films"}, {"sound", "sounds"},
		{"document", "documents"}, {"archive", "archives"}, {"other", "other"}} {
		if n := count[kind.of]; n > 0 {
			kinds = append(kinds, fmt.Sprintf("%s %d (%s)", kind.many, n, sizeText(size[kind.of])))
		}
	}
	if len(kinds) > 0 {
		lines = append(lines, strings.Join(kinds, ", "))
	}
	if len(all) > 0 {
		lines = append(lines, "Dated "+all[len(all)-1].when.Format(time.DateOnly)+" to "+all[0].when.Format(time.DateOnly)+". Newest first:")
	}
	for _, it := range all[:min(most, len(all))] {
		line := oneLine(here.place(dir, filepath.Join(dir, it.name)))
		if it.kind == "folder" {
			line += "/"
		} else {
			line += ", " + sizeText(it.size)
		}
		lines = append(lines, line+", "+it.when.Format(time.DateOnly))
	}
	if more := len(all) - most; more > 0 {
		lines = append(lines, fmt.Sprintf("and %d more", more))
	}
	return jobAnswer{Text: strings.Join(lines, "\n")}, nil
}

// ── files_find ──

type findArgs struct {
	Words   []string `json:"words"`
	Kind    string   `json:"kind"`
	After   string   `json:"after"`
	Before  string   `json:"before"`
	Larger  float64  `json:"larger"`
	Smaller float64  `json:"smaller"`
	Inside  *bool    `json:"inside"`
	Folder  string   `json:"folder"`
}

type findHit struct {
	path, rel, name string
	dir, read       bool // read: what it says has to be looked at
	size            int64
	when            time.Time
	score           []int // for each word, the best place it was met
}

func (h *findHit) total() (sum int) {
	for _, s := range h.score {
		sum += s
	}
	return sum
}

// Where a word was met, the best first.
const (
	metWhole  = 8
	metPart   = 6
	metFolder = 4
	metInside = 3
)

// What the model is to say when nothing was found.
const (
	notThere = "If it stays so, say only that it is not there."
	notRead  = "If it stays so, say that it was not found, and that some documents could not be looked into."
)

func findDay(name, value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	day, err := time.ParseInLocation(time.DateOnly, value, time.Local)
	if err != nil {
		return day, fmt.Errorf("%s is a day written as YYYY-MM-DD", name)
	}
	return day, nil
}

// runFind looks, and once more without the days when nothing is from then: people
// remember the year of a letter wrong, and models guess it wrong.
func runFind(ctx context.Context, here jobHere, raw json.RawMessage) (jobAnswer, error) {
	var a findArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return jobAnswer{}, misfit(err)
	}
	found, err := findFiles(ctx, here, a)
	if err != nil || found.Show != nil || found.Plan != nil || a.After == "" && a.Before == "" || len(a.Words) == 0 {
		return found, err
	}
	a.After, a.Before = "", ""
	if other, err := findFiles(ctx, here, a); err == nil && other.Show != nil {
		other.Text = "Nothing is from those days. From other days: " + other.Text
		return other, nil
	}
	return found, nil
}

func findFiles(ctx context.Context, here jobHere, a findArgs) (jobAnswer, error) {
	after, err := findDay("after", a.After)
	if err != nil {
		return jobAnswer{}, err
	}
	before, err := findDay("before", a.Before)
	if err != nil {
		return jobAnswer{}, err
	}
	if !slices.Contains([]string{"", "any", "picture", "film", "sound", "document", "archive", "folder"}, a.Kind) {
		return jobAnswer{}, errors.New("kind is picture, film, sound, document, archive, folder or any")
	}
	if a.Kind == "any" {
		a.Kind = ""
	}
	// the word as given is what is told back, the folded one is looked for
	var words, seek []string
	for _, given := range a.Words {
		for _, word := range strings.Fields(given) {
			if f := fold(word); utf8.RuneCountInString(f) > 1 && !slices.Contains(seek, f) && len(seek) < findTerms {
				words, seek = append(words, word), append(seek, f)
			}
		}
	}
	filtered := a.Kind != "" || a.After != "" || a.Before != "" || a.Larger > 0 || a.Smaller > 0
	if len(seek) == 0 && !filtered {
		return jobAnswer{}, errors.New("say what to look for: words, kind, after, before, larger or smaller")
	}
	dir, _, err := here.folder(a.Folder)
	if err != nil {
		return jobAnswer{}, err
	}
	allowed, asked := documentsInside()
	told := a.Inside != nil && *a.Inside
	if told && len(seek) > 0 && !asked {
		return askDocuments(here)
	}
	shut := told && len(seek) > 0 && !allowed
	// With the person's yes, the documents of one folder are looked into unless told not
	// to: a scan says nothing by its name, and asking again takes seconds.
	inside, forReading := allowed && len(seek) > 0 && (told || a.Inside == nil && dir != realHome()), findTime
	if !told {
		forReading = min(findTime, findGlance)
	}

	deadline, stop := context.WithTimeout(ctx, forReading)
	defer stop()
	var mounts map[string]bool
	if data, err := os.ReadFile(mountinfoPath); err == nil {
		mounts = otherDisks(parseMounts(data), dir)
	}
	var hits []*findHit
	visited, all := 0, true
	err = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if path == dir {
				return err
			}
			return nil
		}
		if path == dir {
			return nil
		}
		name := entry.Name()
		if entry.IsDir() && (strings.HasPrefix(name, ".") || mounts[path] || madeByTools(path)) {
			return fs.SkipDir
		}
		// links and pipes are left out: a link may lead anywhere
		if strings.HasPrefix(name, ".") || !entry.IsDir() && !entry.Type().IsRegular() {
			return nil
		}
		if visited++; visited > searchMaxVisited {
			all = false
			return fs.SkipAll
		}
		if a.Kind != "" && sortOf(name, entry.Type()) != a.Kind {
			return nil
		}
		hit := &findHit{path: path, name: name, dir: entry.IsDir(), score: make([]int, len(seek))}
		hit.rel, _ = filepath.Rel(dir, path)
		folded, above := fold(name), ""
		if at := strings.LastIndexByte(hit.rel, '/'); at >= 0 {
			above = fold(hit.rel[:at])
		}
		met := false
		for i, word := range seek {
			part, whole := holds(folded, word)
			switch {
			case whole:
				hit.score[i] = metWhole
			case part:
				hit.score[i] = metPart
			case !hit.dir && strings.Contains(above, word):
				hit.score[i] = metFolder
			}
			met = met || hit.score[i] > 0
		}
		ending := strings.ToLower(filepath.Ext(name))
		hit.read = inside && !hit.dir && (plainEndings[ending] || officeParts[ending] != nil || ending == ".pdf") &&
			slices.Contains(hit.score, 0)
		if len(seek) > 0 && !met && !hit.read {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		hit.when = info.ModTime().Local()
		if !hit.dir {
			hit.size = info.Size()
		}
		if !after.IsZero() && hit.when.Before(after) || !before.IsZero() && !hit.when.Before(before) {
			return nil
		}
		if a.Larger > 0 && (hit.dir || float64(hit.size) <= a.Larger*(1<<20)) ||
			a.Smaller > 0 && (hit.dir || float64(hit.size) >= a.Smaller*(1<<20)) {
			return nil
		}
		hits = append(hits, hit)
		return nil
	})
	if ctx.Err() != nil {
		return jobAnswer{}, ctx.Err()
	}
	if err != nil {
		return jobAnswer{}, fmt.Errorf("the folder %q cannot be opened", placeName(dir))
	}
	newer := func(x, y *findHit) int { return cmp.Or(y.when.Compare(x.when), cmp.Compare(x.path, y.path)) }
	slices.SortFunc(hits, newer)
	unread := readHits(deadline, dir, hits, seek)
	if ctx.Err() != nil {
		return jobAnswer{}, ctx.Err()
	}
	if len(seek) > 0 {
		hits = slices.DeleteFunc(hits, func(h *findHit) bool { return h.total() == 0 })
	}
	slices.SortStableFunc(hits, func(x, y *findHit) int { return cmp.Compare(y.total(), x.total()) })

	var notes []string
	if unread == 1 {
		notes = append(notes, "1 document was not looked into.")
	} else if unread > 1 {
		notes = append(notes, fmt.Sprintf("%d documents were not looked into.", unread))
	}
	if shut {
		notes = append(notes, "Only names were looked at: the person does not let documents be looked into. Ryofiles' settings can change that.")
	}
	if !all {
		notes = append(notes, "Too many files to look at all of them.")
	}
	where := oneLine(here.place(dir, dir))
	if len(hits) == 0 {
		hint, by := "Try other words.", ""
		if len(seek) > 0 {
			by = " by name"
		}
		if inside {
			by += " or by the words in documents"
		}
		if dir != realHome() && len(seek) > 0 {
			// then everywhere, at once: that is what would be asked next
			a.Folder = "~"
			wide, err := findFiles(ctx, here, a)
			for i, note := range notes {
				notes[i] = fmt.Sprintf("In %q: ", where) + note
			}
			if unread > 0 {
				wide.Text = strings.Replace(wide.Text, notThere, notRead, 1)
			}
			wide.Text = strings.Join(append([]string{fmt.Sprintf("Nothing found in %q%s. ", where, by) + wide.Text}, notes...), "\n")
			return wide, err
		}
		switch {
		case dir != realHome():
			hint = `"folder":"~" looks everywhere.`
		// everywhere by name first, before the person is asked anything
		case len(seek) > 0 && !told && (allowed || !asked):
			hint = `"inside":true also looks for the words in documents.`
		case filtered && len(seek) > 0:
			hint = "Try without kind, dates or size."
		case filtered:
			hint = "Try other dates, sizes or another kind."
		}
		last := notThere
		if unread > 0 {
			last = notRead
		}
		lines := append([]string{fmt.Sprintf("Nothing found in %q%s. %s", where, by, hint)}, append(notes, last)...)
		return jobAnswer{Text: strings.Join(lines, "\n")}, nil
	}

	head := fmt.Sprintf("Found %d in %q.", len(hits), where)
	if len(hits) > showItems {
		head = fmt.Sprintf("Found %d in %q, the best %d:", len(hits), where, showItems)
	}
	lines := []string{head}
	show := &JobShow{Title: counted(len(hits), "file found", "files found")}
	for _, hit := range hits[:min(showItems, len(hits))] {
		facts := hit.when.Format("2 January 2006") + ", "
		if hit.dir {
			facts += "folder"
		} else {
			facts += sizeText(hit.size)
		}
		var met []string
		for i, score := range hit.score {
			if score > 0 {
				met = append(met, words[i])
			}
		}
		line := oneLine(here.place(dir, hit.path)) + ", " + facts
		if len(met) > 0 {
			line += ", holds: " + strings.Join(met, ", ")
		}
		lines = append(lines, line)
		if above := filepath.Dir(hit.rel); above != "." {
			facts = oneLine(above) + ", " + facts
		}
		show.Items = append(show.Items, JobShowItem{Label: oneLine(hit.name), Detail: facts, Target: hit.path})
	}
	notes = append(notes, "The person sees this list. Say in one short sentence which one fits, without its date or place.")
	return jobAnswer{Text: strings.Join(append(lines, notes...), "\n"), Show: show}, nil
}

// readHits looks into the documents, newest first and a few side by side, until
// the time is up. It answers with how many it could not look into.
func readHits(ctx context.Context, dir string, hits []*findHit, seek []string) (unread int) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return 0
	}
	defer root.Close()
	var mu sync.Mutex
	var all sync.WaitGroup
	next := make(chan *findHit)
	for range findWorkers {
		all.Go(func() {
			for hit := range next {
				text, whole := readDocument(ctx, root, hit)
				// asked before folding: a key is told by its capitals
				secret := keepsSecret(hit.path, text, nil)
				text = fold(text)
				if secret || showsSecret(hit.name, text) {
					text, whole = "", false
				}
				for i, word := range seek {
					// only whole words: a part of one would let a text be read
					// out letter by letter
					if hit.score[i] == 0 && standsAlone(text, word) {
						hit.score[i] = metInside
					}
				}
				if !whole {
					mu.Lock()
					unread++
					mu.Unlock()
				}
			}
		})
	}
	left := 0
	for _, hit := range hits {
		if !hit.read {
			continue
		}
		if ctx.Err() == nil {
			select {
			case next <- hit:
				continue
			case <-ctx.Done():
			}
		}
		left++
	}
	close(next)
	all.Wait()
	return unread + left
}

// readDocument gives the words of one file. whole is false when some of it
// could not be looked at.
func readDocument(ctx context.Context, root *os.Root, hit *findHit) (words string, whole bool) {
	// a file that sounds like a secret is not opened, only its name counts
	if ctx.Err() != nil || keepsSecret(hit.path, "", nil) || soundsSecret(hit.path) {
		return "", false
	}
	file, err := root.OpenFile(filepath.FromSlash(hit.rel), os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return "", false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	switch ending := strings.ToLower(filepath.Ext(hit.name)); {
	case ending == ".pdf":
		start := make([]byte, len(pdfMagic))
		if _, err := io.ReadFull(file, start); err != nil || !bytes.Equal(start, pdfMagic) {
			return "", false
		}
		return pdfText(ctx, hit.path)
	case officeParts[ending] != nil:
		if info.Size() > findZipMost {
			return "", false
		}
		return officeText(ctx, file, info.Size(), officeParts[ending])
	default:
		if info.Size() > searchContentMaxBytes {
			return "", false
		}
		data, err := io.ReadAll(io.LimitReader(file, searchContentMaxBytes))
		if err != nil || bytes.IndexByte(data[:min(len(data), searchBinaryProbe)], 0) >= 0 {
			return "", false
		}
		return string(data), true
	}
}

// firstBytes keeps the start of what a program writes and drops the rest.
type firstBytes struct{ bytes.Buffer }

func (b *firstBytes) Write(p []byte) (int, error) {
	b.Buffer.Write(p[:min(len(p), max(0, findTextMost-b.Len()))])
	return len(p), nil
}

// pdfText asks pdftotext for the first pages, shut in the same sandbox as the
// other decoders.
func pdfText(ctx context.Context, source string) (string, bool) {
	if sandboxReady("pdftotext") != nil || !acquireSlot(ctx, sandboxSlots) {
		return "", false
	}
	defer func() { <-sandboxSlots }()
	cmd, err := sandboxCommand(ctx, "pdftotext", []string{"-f", "1", "-l", findPages, "-enc", "UTF-8", "-q", "/in", "-"}, source, "", findTextMost)
	if err != nil {
		return "", false
	}
	var out firstBytes
	cmd.Stdout, cmd.WaitDelay = &out, time.Second
	if runSandbox(cmd) != nil {
		return "", false
	}
	return out.String(), true
}

// officeText takes the words out of the XML inside an office file, with a limit
// on how much is unpacked: a small zip can hold gigabytes.
func officeText(ctx context.Context, file io.ReaderAt, size int64, parts []string) (string, bool) {
	archive, err := zip.NewReader(file, size)
	if err != nil || len(archive.File) > findZipFiles {
		return "", false
	}
	var out strings.Builder
	left, read, whole := int64(findZipText), 0, true
	for _, part := range archive.File {
		if !slices.ContainsFunc(parts, func(p string) bool { ok, _ := filepath.Match(p, part.Name); return ok }) {
			continue
		}
		if read++; read > findZipParts || left <= 0 || ctx.Err() != nil {
			return out.String(), false
		}
		data, err := part.Open()
		if err != nil {
			whole = false
			continue
		}
		rest := &io.LimitedReader{R: data, N: left}
		decoder := xml.NewDecoder(rest)
		for {
			token, err := decoder.RawToken()
			if err != nil {
				whole = whole && err == io.EOF && rest.N > 0
				break
			}
			switch t := token.(type) {
			case xml.CharData:
				out.Write(t)
			case xml.EndElement:
				// runs inside a word stay together, paragraphs and cells do not
				// a password often stands in the paragraph or cell after its name
				switch t.Name.Local {
				case "p", "h", "si", "c", "br", "line-break", "table-cell":
					out.WriteByte('\n')
				case "tab", "s":
					out.WriteByte(' ')
				}
			}
		}
		left = rest.N
		data.Close()
	}
	return out.String(), whole
}
