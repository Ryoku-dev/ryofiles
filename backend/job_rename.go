// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// New names for many files at once, as a plan. The rules are those of
// quickshell/lib/names.js: the ending of a name is never touched.

package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
)

var renameTool = jobTool{
	name:  "files_rename",
	title: "Rename files",
	says: "Plans new names for files. Endings stay. Give either a rule (pattern, find and replace, letters) " +
		"or names, one for each file. Without files it takes the chosen ones, else all files in the folder.",
	schema: object(map[string]any{
		"files":     list("string", jobFilesSay),
		"folder":    text("Folder to work in, if not the open one"),
		"pattern":   text("New name without ending. May hold {name} {n} {date} {time} {year} {month} {day}. {date} is 2026-08-14, {day} only 14. {nn} is 01. Beside a date {n} counts anew for each day"),
		"find":      text("Words to replace in the old names. A space is written {space}"),
		"replace":   text("What to put there instead"),
		"regex":     map[string]any{"type": "boolean", "description": "find is a regular expression"},
		"letters":   choice("Change the letters", "lower", "upper", "title"),
		"start":     map[string]any{"type": "integer", "description": "First number for {n}"},
		"order":     choice("Order of the numbers", "name", "date"),
		"date_from": choice("Which date {date} means. taken: the photo's", "taken", "changed"),
		"names": map[string]any{"type": "array", "description": "Only when no rule fits, and then no rule",
			"items": object(map[string]any{"file": text("The file now"), "name": text("Its new name")})},
	}),
	run: planRename,
}

var numberWord = regexp.MustCompile(`\{n+\}`)

type renameArgs struct {
	Files    []string `json:"files"`
	Folder   string   `json:"folder"`
	Pattern  string   `json:"pattern"`
	Find     string   `json:"find"`
	Replace  string   `json:"replace"`
	Regex    bool     `json:"regex"`
	Letters  string   `json:"letters"`
	Start    *int     `json:"start"`
	Order    string   `json:"order"`
	DateFrom string   `json:"date_from"`
	Names    []struct {
		File string `json:"file"`
		Name string `json:"name"`
	} `json:"names"`
}

// Where a date came from, the best first.
const (
	dateExif = iota
	dateName
	dateChanged
)

type renameItem struct {
	path, name, stem, ending string
	to                       string // the new whole path
	given                    string // the new name the model gave
}

// renameUnit is the files that get one stem: a picture, its raw and its notes.
type renameUnit struct {
	items []*renameItem
	stem  string
	when  time.Time
	from  int
	timed bool
}

var (
	endingPattern = regexp.MustCompile(`(?i)^(.+?)(\.tar\.[a-z0-9]{1,4}|\.[^. ]{1,8})$`)
	// IMG_20240714_153012, 2024-07-14, PXL_20240714_153012123, Screenshot_2024-07-14-15-30-12
	namedDate   = regexp.MustCompile(`(?:^|[^0-9])((?:19|20)\d\d)([-_.]?)(0[1-9]|1[0-2])([-_.]?)(0[1-9]|[12]\d|3[01])(?:(?:[ _T-]|[ _]at[ _])([01]\d|2[0-3])[-.:h]?([0-5]\d)(?:[-.:]?[0-5]\d)?|$|[^0-9])`)
	titleStarts = regexp.MustCompile(`(^|[\s_\-(.])(\S)`)
	jsGroup     = regexp.MustCompile(`\$(\$|&|\d+)?`)
)

var sidecars = map[string]bool{".xmp": true, ".aae": true, ".pp3": true}

// splitName takes the ending off a name. A folder has none.
func splitName(name string, folder bool) (stem, ending string) {
	if folder {
		return name, ""
	}
	found := endingPattern.FindStringSubmatch(name)
	if found == nil {
		return name, ""
	}
	stem, ending = found[1], found[2]
	// a.jpg.xmp belongs to a.jpg
	if sidecars[strings.ToLower(ending)] {
		if inner := endingPattern.FindStringSubmatch(stem); inner != nil && pictureOrFilm(inner[2]) {
			return inner[1], inner[2] + ending
		}
	}
	return stem, ending
}

func pictureOrFilm(ending string) bool {
	switch strings.ToLower(ending) {
	case ".heic", ".tif", ".tiff", ".raw", ".dng", ".cr2", ".cr3", ".nef", ".arw", ".raf", ".orf", ".rw2", ".pef", ".srw":
		return true
	}
	kind := kindOfName("x" + ending)
	return kind == KindImage || kind == KindVideo
}

func dateInName(name string) (when time.Time, timed, ok bool) {
	m := namedDate.FindStringSubmatch(name)
	if m == nil || m[2] != m[4] {
		return when, false, false
	}
	n := func(i int) int { v, _ := strconv.Atoi(m[i]); return v }
	when = time.Date(n(1), time.Month(n(3)), n(5), n(6), n(7), 0, 0, time.Local)
	if when.Day() != n(5) { // there is no 31 April
		return when, false, false
	}
	return when, m[6] != "", true
}

func exifDate(path string) (time.Time, bool) {
	if ext := strings.ToLower(filepath.Ext(path)); ext != ".jpg" && ext != ".jpeg" {
		return time.Time{}, false
	}
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return time.Time{}, false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return time.Time{}, false
	}
	when, err := time.ParseInLocation("2006:01:02 15:04:05", exifInfo(file, info.Size()).Date, time.Local)
	return when, err == nil && when.Year() > 1900
}

// dateOf is when a file was made, as well as it can be told, or when it last
// changed if that is what was asked.
func dateOf(path string, changed bool) (when time.Time, from int, timed bool) {
	var mtime time.Time
	if info, err := os.Lstat(path); err == nil {
		mtime = info.ModTime().Local()
	}
	if changed {
		return mtime, dateChanged, true
	}
	if when, ok := exifDate(path); ok {
		return when, dateExif, true
	}
	if when, timed, ok := dateInName(filepath.Base(path)); ok {
		// the name holds the day only: the time of that same day is as good
		if !timed && mtime.Format(time.DateOnly) == when.Format(time.DateOnly) {
			return mtime, dateName, true
		}
		return when, dateName, timed
	}
	return mtime, dateChanged, true
}

// naturally puts 2 before 10 and takes no notice of capitals.
func naturally(a, b string) int {
	x, y := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	for i, j := 0, 0; ; {
		if i == len(x) || j == len(y) {
			return cmp.Or(cmp.Compare(len(x)-i, len(y)-j), cmp.Compare(a, b))
		}
		if unicode.IsDigit(x[i]) && unicode.IsDigit(y[j]) {
			m, n := i, j
			for m < len(x) && unicode.IsDigit(x[m]) {
				m++
			}
			for n < len(y) && unicode.IsDigit(y[n]) {
				n++
			}
			p, q := strings.TrimLeft(string(x[i:m]), "0"), strings.TrimLeft(string(y[j:n]), "0")
			if c := cmp.Or(cmp.Compare(len(p), len(q)), cmp.Compare(p, q)); c != 0 {
				return c
			}
			i, j = m, n
			continue
		}
		if x[i] != y[j] {
			return cmp.Compare(x[i], y[j])
		}
		i, j = i+1, j+1
	}
}

// replacer does find and replace on a stem. Without regex, capitals make no
// difference and both texts are taken letter for letter.
func replacer(a renameArgs) (func(string) string, error) {
	if a.Find == "" {
		return func(s string) string { return s }, nil
	}
	if !a.Regex {
		seek := regexp.MustCompile("(?i)" + regexp.QuoteMeta(a.Find))
		return func(s string) string { return seek.ReplaceAllLiteralString(s, a.Replace) }, nil
	}
	seek, err := regexp.Compile(a.Find)
	if err != nil {
		return nil, fmt.Errorf("find is not a regular expression that works: %v", err)
	}
	// $1, $& and $$ as the window reads them; any other $ is itself
	into := jsGroup.ReplaceAllStringFunc(a.Replace, func(m string) string {
		switch m {
		case "$$", "$":
			return "$$"
		case "$&":
			return "${0}"
		}
		return "${" + m[1:] + "}"
	})
	return func(s string) string { return seek.ReplaceAllString(s, into) }, nil
}

func changeLetters(s, how string) string {
	switch how {
	case "lower":
		return strings.ToLower(s)
	case "upper":
		return strings.ToUpper(s)
	case "title":
		return titleStarts.ReplaceAllStringFunc(strings.ToLower(s), func(m string) string {
			runes := []rune(m)
			runes[len(runes)-1] = unicode.ToUpper(runes[len(runes)-1])
			return string(runes)
		})
	}
	return s
}

// badName says why a new name cannot be, or "".
func badName(name, stem, old string) string {
	switch {
	case strings.TrimSpace(stem) == "":
		return "the new name would be blank"
	case strings.ContainsAny(name, "/\\\x00"):
		return "a name cannot hold / or \\"
	case disguises(name):
		return "the name would hold signs that nobody can see"
	case len(name) > maxNameBytes:
		return "the new name would be too long"
	case strings.HasPrefix(name, ".") && !strings.HasPrefix(old, "."):
		return "the new name would hide it"
	}
	return ""
}

// givenName keeps the old ending on a name the model gave. kept is worth telling:
// another ending was asked for.
func givenName(given, ending string) (name string, kept bool) {
	given = strings.TrimSpace(given)
	if ending == "" {
		return given, false
	}
	if n := len(given) - len(ending); n >= 0 && strings.EqualFold(given[n:], ending) {
		return given[:n] + ending, false
	}
	// another ending that means a kind of file goes; a dot in a title stays
	if _, other := splitName(given, false); other != "" && knownEnding(other) {
		given, kept = strings.TrimSuffix(given, other), true
	}
	return given + ending, kept
}

func knownEnding(ending string) bool {
	switch strings.ToLower(ending) {
	case ".doc", ".docx", ".odt", ".xlsx", ".ods", ".pptx", ".odp", ".rtf", ".html", ".iso", ".exe", ".deb", ".rpm":
		return true
	}
	return pictureOrFilm(ending) || kindOfName("x"+ending) != KindFile
}

const notInAName = "a name cannot hold / or \\. To move files, use files_sort"

func planRename(ctx context.Context, here jobHere, raw json.RawMessage) (jobAnswer, error) {
	var a renameArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return jobAnswer{}, misfit(err)
	}
	listed := len(a.Names) > 0
	ruled := a.Pattern != "" || a.Find != "" || a.Letters != ""
	switch {
	// what only fits a rule says nothing here, and models like to fill it in
	case listed && ruled:
		return jobAnswer{}, errors.New("names or a rule, one of the two")
	case a.Find == "" && a.Replace != "" && !listed:
		return jobAnswer{}, errors.New("say in find what to replace. A space is written {space}")
	case !listed && !ruled:
		return jobAnswer{}, errors.New("say what the new names should be: pattern, find and replace, letters, or names")
	case !slices.Contains([]string{"", "lower", "upper", "title"}, a.Letters):
		return jobAnswer{}, errors.New("letters is lower, upper or title")
	case !slices.Contains([]string{"", "name", "date"}, a.Order):
		return jobAnswer{}, errors.New("order is name or date")
	case !slices.Contains([]string{"", "taken", "changed"}, a.DateFrom):
		return jobAnswer{}, errors.New("date_from is taken or changed")
	case strings.ContainsAny(a.Replace, "/\\\x00"), !a.Regex && strings.Contains(a.Find, "/"), a.Regex && isTold(a.Find):
		return jobAnswer{}, errors.New("a name cannot hold / or \\, so send only the part of the name to change. To move files, use files_sort")
	case strings.ContainsAny(a.Pattern, "\\\x00"):
		return jobAnswer{}, errors.New(notInAName)
	case a.Start != nil && (*a.Start < 0 || *a.Start > 1<<30):
		return jobAnswer{}, errors.New("start is 0 or more")
	}
	// a lone space gets lost on the way from some models
	a.Find, a.Replace = strings.ReplaceAll(a.Find, "{space}", " "), strings.ReplaceAll(a.Replace, "{space}", " ")
	replace, err := replacer(a)
	if err != nil {
		return jobAnswer{}, err
	}
	dir, away, err := here.folder(a.Folder)
	if err != nil {
		return jobAnswer{}, err
	}
	plan := &JobPlan{Tool: "files_rename", Folder: dir, Away: away, Yes: "Rename"}
	leave := func(path, why string) { plan.Left = append(plan.Left, JobLeft{Path: path, Why: why}) }
	newItem := func(path string) *renameItem {
		real, why := jobMayTouch(here, path)
		if why != "" {
			leave(path, why)
			return nil
		}
		info, err := os.Lstat(real)
		if err != nil {
			leave(real, "is not there")
			return nil
		}
		it := &renameItem{path: real, name: filepath.Base(real)}
		it.stem, it.ending = splitName(it.name, info.IsDir())
		return it
	}

	var units []*renameUnit
	var endingsKept int
	if listed {
		here.named = a.Folder != ""
		seen, wanted := map[string]bool{}, map[string]bool{}
		for _, n := range a.Names {
			path, err := here.jobFile(dir, n.File)
			if err != nil {
				return jobAnswer{}, err
			}
			if seen[path] {
				return jobAnswer{}, fmt.Errorf("%q is listed twice", n.File)
			}
			seen[path] = true
			it := newItem(path)
			if it == nil {
				continue
			}
			given, ok := here.onlyName(filepath.Dir(it.path), strings.TrimSpace(n.Name))
			if !ok {
				if given != "" && isTold(n.Name) {
					return jobAnswer{}, fmt.Errorf("%q leads to another folder: send only the new name, %q. To move the file, use files_sort", n.Name, given)
				}
				given = n.Name // which cannot be a name, as is said below
			}
			name, kept := givenName(given, it.ending)
			if kept {
				endingsKept++
			}
			if why := badName(name, strings.TrimSuffix(name, it.ending), it.name); why != "" {
				return jobAnswer{}, fmt.Errorf("%q cannot be the name of %q: %s", n.Name, n.File, why)
			}
			to := filepath.Join(filepath.Dir(it.path), name)
			if wanted[to] {
				return jobAnswer{}, fmt.Errorf("two files would both be called %q. Give each its own name", name)
			}
			wanted[to] = true
			it.given = name
			units = append(units, &renameUnit{items: []*renameItem{it}, stem: strings.TrimSuffix(name, it.ending)})
		}
		if len(a.Files) > 0 {
			paths, err := here.files(dir, a.Folder, a.Files)
			if err != nil {
				return jobAnswer{}, err
			}
			for _, path := range paths {
				if !seen[path] {
					leave(path, "got no name in names")
				}
			}
		}
	} else {
		paths, err := here.files(dir, a.Folder, a.Files)
		if err != nil {
			return jobAnswer{}, err
		}
		if len(paths) > maxRenames {
			return jobAnswer{}, fmt.Errorf("that is more than %d files, name fewer", maxRenames)
		}
		// folders are renamed only when somebody picked them
		picked := len(a.Files) > 0 || here.picks(dir, a.Folder)
		together := map[string]*renameUnit{}
		for _, path := range paths {
			if ctx.Err() != nil {
				return jobAnswer{}, ctx.Err()
			}
			it := newItem(path)
			if it == nil {
				continue
			}
			info, err := os.Lstat(it.path)
			if err != nil {
				continue
			}
			if info.IsDir() && !picked {
				leave(it.path, leftFolder)
				continue
			}
			key := it.path
			if !info.IsDir() {
				key = filepath.Join(filepath.Dir(it.path), it.stem) + "\x00"
			}
			if unit := together[key]; unit != nil {
				unit.items = append(unit.items, it)
				continue
			}
			together[key] = &renameUnit{items: []*renameItem{it}}
			units = append(units, together[key])
		}
	}

	pattern := a.Pattern
	for _, u := range units {
		if !strings.Contains(a.Pattern, "/") {
			break
		}
		for _, it := range u.items {
			var ok bool
			if pattern, ok = here.onlyName(filepath.Dir(it.path), a.Pattern); !ok && isTold(a.Pattern) {
				return jobAnswer{}, fmt.Errorf("%q does not lead to the folder of %q: send only the new name, %q. To move files, use files_sort", a.Pattern, here.place(dir, it.path), pattern)
			} else if !ok {
				return jobAnswer{}, errors.New(notInAName)
			}
		}
	}
	if strings.TrimSpace(pattern) == "" {
		pattern = "{name}"
	}
	added := len(units) > 1 && !strings.Contains(pattern, "{name}") && !numberWord.MatchString(pattern)
	if added {
		pattern = strings.TrimRightFunc(pattern, unicode.IsSpace) + " {n}"
	}
	dated := slices.ContainsFunc([]string{"{date}", "{time}", "{year}", "{month}", "{day}"}, func(word string) bool { return strings.Contains(pattern, word) })
	if !listed {
		if dated || a.Order == "date" {
			for _, u := range units {
				if ctx.Err() != nil {
					return jobAnswer{}, ctx.Err()
				}
				u.from = dateChanged + 1
				for _, it := range u.items {
					when, from, timed := dateOf(it.path, a.DateFrom == "changed")
					if from < u.from {
						u.when, u.from, u.timed = when, from, timed
					}
				}
			}
		}
		byName := func(x, y *renameUnit) int {
			return cmp.Or(naturally(x.items[0].name, y.items[0].name), cmp.Compare(x.items[0].path, y.items[0].path))
		}
		switch {
		case a.Order == "date", a.Order == "" && dated && len(a.Files) == 0:
			slices.SortStableFunc(units, func(x, y *renameUnit) int { return cmp.Or(x.when.Compare(y.when), byName(x, y)) })
		case a.Order == "name" || len(a.Files) == 0:
			slices.SortStableFunc(units, byName)
		}
	}

	start := 1
	if a.Start != nil {
		start = *a.Start
	}
	width := 1
	pattern = numberWord.ReplaceAllStringFunc(pattern, func(word string) string {
		width = max(width, min(len(word)-2, 9)) // as many digits as it has letters
		return "{n}"
	})
	// Beside a date the count begins again with every other one: a 5 after the 12th
	// would say nothing, and look like an hour.
	dates := func(u *renameUnit) []string {
		w := u.when
		return []string{"{date}", w.Format(time.DateOnly), "{time}", w.Format("15.04"),
			"{year}", w.Format("2006"), "{month}", w.Format("01"), "{day}", w.Format("02")}
	}
	numbers, keys, counted := make([]int, len(units)), make([]string, len(units)), map[string]int{}
	for i, u := range units {
		if dated {
			keys[i] = strings.NewReplacer(dates(u)...).Replace(pattern)
		}
		numbers[i] = start + counted[keys[i]]
		counted[keys[i]]++
		width = max(width, len(strconv.Itoa(numbers[i])))
	}
	var fromName, fromChanged int
	if !listed {
		kept := units[:0]
		for i, u := range units {
			if dated && strings.Contains(pattern, "{time}") && !u.timed {
				for _, it := range u.items {
					leave(it.path, "holds a date but no time of day")
				}
				continue
			}
			first := u.items[0]
			words := []string{"{name}", changeLetters(replace(first.stem), a.Letters), "{n}", fmt.Sprintf("%0*d", width, numbers[i])}
			if dated {
				words = append(words, dates(u)...)
			}
			shape := pattern
			if added && counted[keys[i]] == 1 {
				shape = strings.TrimSuffix(pattern, " {n}") // the only one of its day needs no number
			}
			u.stem = strings.TrimSpace(strings.NewReplacer(words...).Replace(shape))
			items := u.items[:0]
			for _, it := range u.items {
				if why := badName(u.stem+it.ending, u.stem, it.name); why != "" {
					leave(it.path, why)
				} else {
					items = append(items, it)
				}
			}
			u.items = items
			if len(items) > 0 {
				kept = append(kept, u)
				if dated && u.from == dateName && a.DateFrom != "changed" {
					fromName += len(items)
				}
				if dated && u.from == dateChanged && a.DateFrom != "changed" {
					fromChanged += len(items)
				}
			}
		}
		units = kept
	}

	twice, taken := placeNames(units, leave)
	for _, u := range units {
		why := ""
		if dated && a.DateFrom != "changed" && u.from == dateName {
			why = "date from the name"
		} else if dated && a.DateFrom != "changed" && u.from == dateChanged {
			why = "date it last changed"
		}
		for _, it := range u.items {
			if it.to == "" {
				continue
			}
			c := JobChange{Do: jobRename, Path: it.path, To: it.to, Why: why}
			if filepath.Base(it.to) != u.stem+it.ending {
				c.Why = "numbered, the name was not free"
			}
			plan.Changes = append(plan.Changes, c)
		}
	}
	if len(plan.Changes) == 1 {
		plan.Says = "1 file gets a new name"
	} else {
		plan.Says = fmt.Sprintf("%d files get new names", len(plan.Changes))
	}
	note := func(n int, one, many string) {
		if n == 1 {
			plan.Notes = append(plan.Notes, "1 "+one)
		} else if n > 1 {
			plan.Notes = append(plan.Notes, strconv.Itoa(n)+" "+many)
		}
	}
	note(fromName, "file has no photo date, so the date in its name is used", "files have no photo date, so the date in their name is used")
	note(fromChanged, "file holds no date, so the day it last changed is used", "files hold no date, so the day they last changed is used")
	note(twice, "file would get the same name as another, so a number is added", "files would get the same name as another, so a number is added")
	note(taken, "name is taken already, so a number is added", "names are taken already, so a number is added")
	note(endingsKept, "name keeps the ending it had", "names keep the ending they had")
	if jobProject(dir) {
		plan.Notes = append(plan.Notes, "This folder belongs to a project. Programs may look for the old names")
	}
	return jobAnswer{Plan: plan}, nil
}

// placeNames gives every file its new path, with a number where the name is not
// free. It counts those numbered for another file of the job, and for one that
// is already there.
func placeNames(units []*renameUnit, leave func(path, why string)) (twice, taken int) {
	at := func(it *renameItem, stem string, n int) string {
		tail := it.ending
		if n > 0 {
			tail = " (" + strconv.Itoa(n) + ")" + it.ending
		}
		return filepath.Join(filepath.Dir(it.path), trimNameBytes(stem, maxNameBytes-len(tail))+tail)
	}
	// a file that has its name already stays, and keeps the name from others
	going := map[string]bool{}
	for _, u := range units {
		items := u.items[:0]
		for _, it := range u.items {
			if at(it, u.stem, 0) == it.path {
				leave(it.path, "has that name already")
				continue
			}
			going[it.path] = true
			items = append(items, it)
		}
		u.items = items
	}
	there, read := map[string]bool{}, map[string]bool{}
	for _, u := range units {
		for _, it := range u.items {
			dir := filepath.Dir(it.path)
			if read[dir] {
				continue
			}
			read[dir] = true
			entries, _ := os.ReadDir(dir)
			for _, entry := range entries {
				there[filepath.Join(dir, entry.Name())] = true
			}
		}
	}
	claimed := map[string]bool{}
	for _, u := range units {
		if len(u.items) == 0 {
			continue
		}
		var outside, inside bool
		n := 0
		for ; n < 10000; n++ {
			free := true
			for _, it := range u.items {
				to := at(it, u.stem, n)
				if claimed[to] {
					free, inside = false, true
				} else if there[to] && !going[to] && to != it.path {
					free, outside = false, true
				}
			}
			if free {
				break
			}
		}
		if n == 10000 {
			for _, it := range u.items {
				leave(it.path, "no free name was found")
			}
			continue
		}
		for _, it := range u.items {
			to := at(it, u.stem, n)
			claimed[to] = true
			switch {
			case to == it.path:
				leave(it.path, "has that name already")
				continue
			case !there[to]:
				// not listed yet found: the drive takes no notice of capitals
				if _, err := os.Lstat(to); err == nil {
					leave(it.path, "only the capitals differ, which this drive cannot tell apart")
					continue
				}
			}
			it.to = to
			if n > 0 && outside {
				taken++
			} else if n > 0 && inside {
				twice++
			}
		}
	}
	return twice, taken
}
