// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// files_sort: the loose files of one folder into folders, as a plan.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A file that changed this lately may still be in the making. A var for tests.
var jobSettle = 10 * time.Second

// sortKinds are the folders of a sort by kind. Their order says which file
// leads when files that belong together are of different kinds.
var sortKinds = []struct{ kind, folder, endings, also string }{
	{"film", "Films", "mp4 mkv webm avi mov m4v wmv mpg mpeg flv", "videos movies"},
	{"sound", "Sound", "mp3 flac ogg wav m4a opus aac wma", "music audio"},
	{"picture", "Pictures", "png jpg jpeg gif webp bmp avif svg heic heif tif tiff raw dng cr2 cr3 nef arw raf orf rw2 pef srw", "images photos"},
	{"document", "Documents", "pdf txt md csv rtf doc docx odt xls xlsx ods ppt pptx odp epub mobi azw3 fb2 djvu", ""},
	{"archive", "Archives", "zip tar gz 7z rar xz zst bz2 tgz tbz2 txz tzst lz4 lzma cab cpio", ""},
	{"program", "Programs", "appimage deb rpm flatpakref exe iso", ""},
}

// kindNamed is the place in sortKinds of a kind by any of its names, or -1.
func kindNamed(word string) int {
	word = strings.TrimSuffix(strings.ToLower(word), "s")
	return slices.IndexFunc(sortKinds, func(k struct{ kind, folder, endings, also string }) bool {
		return word == k.kind || slices.ContainsFunc(strings.Fields(k.also), func(also string) bool { return word == strings.TrimSuffix(also, "s") })
	})
}

// sortKind is the place in sortKinds of a name, or len(sortKinds).
func sortKind(name string) int {
	ending := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	for i, k := range sortKinds {
		if ending != "" && slices.Contains(strings.Fields(k.endings), ending) {
			return i
		}
	}
	return len(sortKinds)
}

var downloadEndings = []string{".part", ".crdownload", ".download", ".partial", ".aria2"}

// downloadBase is the name a running or broken download will have, or "".
func downloadBase(name string) string {
	ending := filepath.Ext(name)
	if !slices.Contains(downloadEndings, strings.ToLower(ending)) {
		return ""
	}
	return strings.TrimSuffix(name, ending)
}

type sortGroup struct {
	Folder string   `json:"folder"`
	Match  []string `json:"match"`
	Kinds  []string `json:"kinds"`
	Files  []string `json:"files"`
	named  []string // Files as whole paths
}

// takes tells whether a file belongs to the group: it is listed, or its name
// and its kind fit whatever the group asks of them.
func (g *sortGroup) takes(path string) bool {
	if slices.Contains(g.named, path) {
		return true
	}
	if len(g.Match) == 0 && len(g.Kinds) == 0 {
		return false
	}
	name := strings.ToLower(filepath.Base(path))
	if len(g.Match) > 0 && !slices.ContainsFunc(g.Match, func(m string) bool {
		m = strings.ToLower(m)
		if pattern := namePattern(m); pattern != "" {
			ok, _ := filepath.Match(pattern, name)
			return ok
		}
		return m != "" && strings.Contains(name, m)
	}) {
		return false
	}
	kind := sortKind(name)
	return len(g.Kinds) == 0 || kind < len(sortKinds) && slices.Contains(g.Kinds, sortKinds[kind].kind)
}

var sortTool = jobTool{
	name:  "files_sort",
	title: "Sort files into folders",
	says: "Plans moving the loose files of one folder into folders in it. Give by (kind, month, year) or groups. " +
		"Folders and what is in them stay. Without files it takes the chosen ones, else all.",
	schema: object(map[string]any{
		"files":  list("string", jobFilesSay),
		"folder": text("Folder to sort, if not the open one"),
		"by":     choice("One folder for each kind of file, month or year", "kind", "month", "year"),
		"groups": map[string]any{"type": "array", "description": "Own folders. The first group that fits a file takes it",
			"items": object(map[string]any{
				"folder": text("Name of the folder"),
				"match":  list("string", "Words or patterns like *invoice* in the name"),
				"kinds":  list("string", "picture, film, sound, document, archive, program"),
				"files":  list("string", jobFilesSay),
			})},
		"rest": text("Where the others go: stay, or a folder's name"),
	}),
	run: planSort,
}

func folderName(name string) error {
	if strings.TrimSpace(name) != name || name == "" || name == ".." || strings.HasPrefix(name, ".") ||
		strings.ContainsAny(name, "/\\\x00") || disguises(name) || len(name) > maxNameBytes {
		return fmt.Errorf("%q cannot be the name of a folder", name)
	}
	return nil
}

// sortTarget is the folder a wanted name stands for: the one that is there, also
// in other capitals or under another obvious name, else one to be made.
func sortTarget(dir, wanted string, entries []fs.DirEntry) (path string, isNew bool, err error) {
	names := []string{wanted}
	for _, k := range sortKinds {
		if k.folder == wanted {
			names = append(names, strings.Fields(k.also)...)
		}
	}
	for _, name := range names {
		found := ""
		for _, entry := range entries {
			if !strings.EqualFold(entry.Name(), name) {
				continue
			}
			if entry.IsDir() && (found == "" || entry.Name() == name) {
				found = entry.Name()
			} else if !entry.IsDir() && name == wanted {
				return "", false, fmt.Errorf("there is a file called %q, so no folder of that name can be made", entry.Name())
			}
		}
		if found != "" {
			return filepath.Join(dir, found), false, nil
		}
	}
	return filepath.Join(dir, wanted), true, nil
}

const (
	whyNoFolder = "fits no folder"
	// the person or the model named files, and this one was not among them
	whyNamesake = "has the name of a file that moves, but was not asked for"
)

// sortUnit is the files that go together: one stem, one folder.
type sortUnit struct {
	paths []string
	lead  string // the one whose kind and date count
	stays string // why none of them moves
}

func planSort(ctx context.Context, here jobHere, raw json.RawMessage) (jobAnswer, error) {
	var a struct {
		Files  []string    `json:"files"`
		Folder string      `json:"folder"`
		By     string      `json:"by"`
		Groups []sortGroup `json:"groups"`
		Rest   string      `json:"rest"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return jobAnswer{}, misfit(err)
	}
	if len(a.Groups) > 0 {
		a.By = "" // folders said one by one say more than a kind
	}
	switch {
	case a.By == "" && len(a.Groups) == 0:
		return jobAnswer{}, errors.New("give by or groups")
	case !slices.Contains([]string{"", "kind", "month", "year"}, a.By):
		return jobAnswer{}, errors.New("by is kind, month or year")
	}
	if a.Rest == "stay" {
		a.Rest = ""
	}
	dir, away, err := here.folder(a.Folder)
	if err != nil {
		return jobAnswer{}, err
	}
	folderIn := func(said string) (string, error) {
		name, ok := here.onlyName(dir, strings.TrimSuffix(said, "/"))
		if !ok && isTold(said) {
			return "", fmt.Errorf("%q is not in %q, and sorting stays inside it. Send only the name of a folder there", said, here.place(dir, dir))
		} else if !ok {
			name = said
		}
		return name, folderName(name)
	}
	if a.Rest != "" {
		if a.Rest, err = folderIn(a.Rest); err != nil {
			return jobAnswer{}, err
		}
	}
	if jobProject(dir) {
		return jobAnswer{}, fmt.Errorf("%q belongs to a project, and programs expect its files where they are", placeName(dir))
	}
	for i := range a.Groups {
		g := &a.Groups[i]
		if g.Folder, err = folderIn(g.Folder); err != nil {
			return jobAnswer{}, err
		}
		// a whole place in match: a pattern there, or that one file and no other
		match := g.Match
		g.Match = nil
		for _, m := range match {
			name, ok := here.onlyName(dir, m)
			switch {
			case !ok:
				return jobAnswer{}, fmt.Errorf("%q is not in %q. match looks at the names of its files, so send only a name or a pattern like *.jpg", m, here.place(dir, dir))
			case name == m || strings.Contains(name, "*"):
				g.Match = append(g.Match, name)
			default:
				g.Files = append(g.Files, m)
			}
		}
		if len(match) > 0 && len(g.Match) == 0 {
			g.Kinds = nil // they narrowed match, and one named file is exact
		}
		if len(g.Match)+len(g.Kinds)+len(g.Files) == 0 {
			return jobAnswer{}, fmt.Errorf("the group %q says nothing about which files it takes", g.Folder)
		}
		for n, kind := range g.Kinds {
			at := kindNamed(kind)
			if at < 0 {
				return jobAnswer{}, errors.New("kinds are picture, film, sound, document, archive and program")
			}
			g.Kinds[n] = sortKinds[at].kind
		}
		if len(g.Files) > 0 {
			if g.named, err = here.files(dir, a.Folder, g.Files); err != nil {
				return jobAnswer{}, err
			}
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return jobAnswer{}, fmt.Errorf("the folder %q cannot be opened", placeName(dir))
	}
	// all of them, hidden ones too, so that what stays is named
	picked := len(a.Files) > 0 || here.picks(dir, a.Folder)
	var paths []string
	if picked {
		if paths, err = here.files(dir, a.Folder, a.Files); err != nil {
			return jobAnswer{}, err
		}
	} else {
		for _, entry := range entries {
			if !entry.IsDir() {
				paths = append(paths, filepath.Join(dir, entry.Name()))
			}
		}
	}
	// a download that runs, and the file it is writing beside it
	running := map[string]bool{}
	for _, entry := range entries {
		if base := downloadBase(entry.Name()); base != "" {
			running[entry.Name()], running[base] = true, true
		}
	}

	plan := &JobPlan{Tool: "files_sort", Folder: dir, Away: away, Yes: "Move"}
	leave := func(path, why string) { plan.Left = append(plan.Left, JobLeft{Path: path, Why: why}) }
	slices.SortFunc(paths, naturally)
	var units []*sortUnit
	together := map[string]*sortUnit{}
	for _, path := range paths {
		real, why := jobMayTouch(here, path)
		if why != "" {
			leave(path, why)
			continue
		}
		info, err := os.Lstat(real)
		switch {
		case err != nil:
			leave(real, "is not there")
			continue
		case filepath.Dir(real) != dir:
			leave(real, "is not loose in this folder")
			continue
		case info.IsDir():
			leave(real, folderStays(picked))
			continue
		case info.Mode()&fs.ModeSymlink != 0:
			leave(real, whyShortcut)
			continue
		case !info.Mode().IsRegular():
			leave(real, whyNotPlain)
			continue
		}
		stem, ending := splitName(info.Name(), false)
		key := stem
		if ending == "" {
			key = info.Name() + "/"
		}
		// a file that a group names goes there for itself, and takes no other along
		if at := slices.IndexFunc(a.Groups, func(g sortGroup) bool { return slices.Contains(g.named, real) }); at >= 0 {
			key += "/" + strconv.Itoa(at)
		}
		unit := together[key]
		if unit == nil {
			unit = &sortUnit{lead: real}
			together[key], units = unit, append(units, unit)
		}
		unit.paths = append(unit.paths, real)
		if sortKind(real) < sortKind(unit.lead) {
			unit.lead = real
		}
		switch {
		case running[info.Name()]:
			unit.stays = "is a download that is not finished"
		case time.Since(info.ModTime()) < jobSettle:
			unit.stays = "changed just now"
		}
	}

	// the name of the folder a unit goes to, "" for none
	wants := func(u *sortUnit) string {
		switch a.By {
		case "kind":
			if k := sortKind(u.lead); k < len(sortKinds) {
				return sortKinds[k].folder
			}
		case "month":
			return sortDate(u).Format("2006-01")
		case "year":
			return sortDate(u).Format("2006")
		default:
			for i := range a.Groups {
				if slices.ContainsFunc(u.paths, a.Groups[i].takes) {
					return a.Groups[i].Folder
				}
			}
		}
		return a.Rest
	}

	targets := map[string]string{} // wanted folder name to its path
	var along []string             // go only because of the name they share
	taken, numbered := map[string]bool{}, 0
	folders := map[string]bool{}
	for _, u := range units {
		if ctx.Err() != nil {
			return jobAnswer{}, ctx.Err()
		}
		if u.stays != "" {
			for _, path := range u.paths {
				leave(path, u.stays)
			}
			continue
		}
		wanted := wants(u)
		if wanted == "" {
			for _, path := range u.paths {
				leave(path, whyNoFolder)
			}
			continue
		}
		to := targets[wanted]
		if to == "" {
			var isNew bool
			if to, isNew, err = sortTarget(dir, wanted, entries); err != nil {
				return jobAnswer{}, err
			}
			targets[wanted] = to
			if isNew && !folders[to] {
				plan.Changes = append(plan.Changes, JobChange{Do: jobFolder, To: to})
			}
		}
		folders[to] = true
		// one number for all of them, so that they keep one stem
		var names []string
		for n := 0; n < 10000; n++ {
			names = names[:0]
			for _, path := range u.paths {
				stem, ending := splitName(filepath.Base(path), false)
				tail := ending
				if n > 0 {
					tail = " (" + strconv.Itoa(n) + ")" + ending
				}
				target := filepath.Join(to, trimNameBytes(stem, maxNameBytes-len(tail))+tail)
				if _, err := os.Lstat(target); !errors.Is(err, fs.ErrNotExist) || taken[target] {
					break
				}
				names = append(names, target)
			}
			if len(names) == len(u.paths) {
				break
			}
		}
		for i, path := range u.paths {
			if len(names) != len(u.paths) {
				leave(path, "no free name was found")
				continue
			}
			c := JobChange{Do: jobMove, Path: path, To: names[i]}
			if filepath.Base(names[i]) != filepath.Base(path) {
				c.Why, numbered = "numbered, the name was not free", numbered+1
			}
			if len(u.paths) > 1 && wants(&sortUnit{paths: []string{path}, lead: path}) != wanted {
				along = append(along, path)
			}
			taken[names[i]] = true
			plan.Changes = append(plan.Changes, c)
		}
	}

	moved, into, went := 0, map[string]bool{}, map[string]bool{}
	for _, c := range plan.Changes {
		if c.Do == jobMove {
			moved++
			into[filepath.Dir(c.To)] = true
			stem, _ := splitName(filepath.Base(c.Path), false)
			went[stem] = true
		}
	}
	// what shares its name with one that moves is told, so that it can be asked for
	for i, left := range plan.Left {
		if stem, _ := splitName(filepath.Base(left.Path), false); left.Why == whyNoFolder && went[stem] {
			plan.Left[i].Why = whyNamesake
		}
	}
	if picked {
		for _, entry := range entries {
			path := filepath.Join(dir, entry.Name())
			if stem, _ := splitName(entry.Name(), false); went[stem] && !entry.IsDir() && !slices.Contains(paths, path) {
				leave(path, whyNamesake)
			}
		}
	}
	if moved == 0 {
		plan.Changes = nil
		return jobAnswer{Plan: plan}, nil
	}
	if len(plan.Changes) > maxRenames {
		return jobAnswer{}, fmt.Errorf("that is more than %d changes, name fewer files", maxRenames)
	}
	verb := "move"
	if moved == 1 {
		verb = "moves"
	}
	plan.Says = fmt.Sprintf("%s %s into %s", counted(moved, "file", "files"), verb, counted(len(into), "folder", "folders"))
	if numbered > 0 {
		plan.Notes = append(plan.Notes, counted(numbered, "name is taken already, so a number is added", "names are taken already, so a number is added"))
	}
	if len(along) > 0 {
		var some []string
		for _, path := range along[:min(3, len(along))] {
			some = append(some, noteFile(path))
		}
		if len(along) > 3 {
			some = append(some, "...")
		}
		plan.Notes = append(plan.Notes, counted(len(along), "file goes along with another of the same name: ", "files go along with others of the same name: ")+strings.Join(some, ", "))
	}
	return jobAnswer{Plan: plan}, nil
}

// sortDate is when a unit is from: for a picture or film the day it was taken,
// if that can be told, else the day it last changed.
func sortDate(u *sortUnit) time.Time {
	var best time.Time
	from := dateChanged + 1
	for _, path := range u.paths {
		if !pictureOrFilm(filepath.Ext(path)) {
			continue
		}
		if when, how, _ := dateOf(path, false); how < from {
			best, from = when, how
		}
	}
	if from > dateChanged {
		best, _, _ = dateOf(u.lead, true)
	}
	return best
}
