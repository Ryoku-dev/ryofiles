// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// files_space tells what takes the room. files_trash plans moving files to the
// Trash. Both find what could go the same way, so their numbers agree.

package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// What files_trash can pick on its own, in the order it is looked for. Copies
// come last, so the one that stays is nothing that goes.
var trashWhat = []string{"unpacked", "installers", "unfinished", "copies"}

const (
	installerAge  = 30 * 24 * time.Hour
	unfinishedAge = 7 * 24 * time.Hour
	unpackedLooks = 30 // archives listed, the largest
)

var (
	installerName = regexp.MustCompile(`(?i)\.(deb|rpm|appimage|iso|exe|pkg\.tar\.zst)$`)
	copyName      = regexp.MustCompile(`(?i)\(\d+\)|(^|[^\pL])(copy|kopie|copia|copie)([^\pL]|$)`)
)

// trashFound is one thing that could go.
type trashFound struct {
	path, like, why string
	size            int64 // what it takes on the disk
}

// taking is what a file gives back when it is gone: nothing while it has
// another name, and only its data when it has holes.
func taking(path string) int64 {
	var st unix.Stat_t
	if unix.Lstat(path, &st) != nil || st.Nlink > 1 {
		return 0
	}
	return min(st.Size, st.Blocks*512)
}

// userFolder is where Downloads or the Desktop are under this person's names.
func userFolder(key, usual string) string { return userFolderIn(realHome(), key, usual) }

func userFolderIn(home, key, usual string) string {
	config := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(config) {
		config = filepath.Join(home, ".config")
	}
	// every start waits for this: a pipe or /dev/zero in its place would never end
	var data []byte
	file := filepath.Join(config, "user-dirs.dirs")
	if info, err := os.Stat(file); err == nil && info.Mode().IsRegular() && info.Size() < 1<<20 {
		data, _ = os.ReadFile(file)
	}
	for _, line := range strings.Split(string(data), "\n") {
		value, ok := strings.CutPrefix(strings.TrimSpace(line), "XDG_"+key+"_DIR=")
		if !ok {
			continue
		}
		// a remark may follow the closing mark
		if inside, quoted := strings.CutPrefix(value, `"`); quoted {
			value, _, _ = strings.Cut(inside, `"`)
		}
		if rest, found := strings.CutPrefix(value, "$HOME/"); found {
			value = filepath.Join(home, rest)
		}
		if filepath.IsAbs(value) && filepath.Clean(value) != home {
			return filepath.Clean(value)
		}
	}
	return filepath.Join(home, usual)
}

// looseBelow lists the plain files below dir, outside hidden folders, projects,
// folders that programs fill and other disks.
func looseBelow(ctx context.Context, dir string) map[string]fs.FileInfo {
	mounts := map[string]bool{}
	if data, err := os.ReadFile(mountinfoPath); err == nil {
		mounts = otherDisks(parseMounts(data), dir)
	}
	files := map[string]fs.FileInfo{}
	_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case err != nil:
			return nil // what cannot be read stays
		case path == dir:
			return nil
		case entry.IsDir():
			if leftAlone(path, entry.Name()) || mounts[path] || slices.ContainsFunc(projectMarks, func(mark string) bool {
				_, err := os.Lstat(filepath.Join(path, mark))
				return err == nil
			}) {
				return fs.SkipDir
			}
		case entry.Type().IsRegular() && !strings.HasPrefix(entry.Name(), "."):
			if info, err := entry.Info(); err == nil {
				files[path] = info
			}
		}
		return nil
	})
	return files
}

// findTrash finds what could go from below dir. gone holds what goes already
// and gets what is found.
func findTrash(ctx context.Context, here jobHere, dir string, what []string, gone map[string]bool) (map[string][]trashFound, error) {
	found := map[string][]trashFound{}
	if jobProject(dir) {
		return found, nil
	}
	going := func(path string) bool {
		for at := path; at != "/" && at != "."; at = filepath.Dir(at) {
			if gone[at] {
				return true
			}
		}
		return false
	}
	mayGo := func(path string) bool {
		_, why := jobMayTouch(here, path)
		return why == "" && !going(path)
	}
	take := func(kind string, one trashFound) {
		if mayGo(one.path) {
			gone[one.path] = true
			one.size = taking(one.path)
			found[kind] = append(found[kind], one)
		}
	}
	files := looseBelow(ctx, dir)
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	older := func(path string, age time.Duration) bool {
		info := files[path]
		return info != nil && time.Since(info.ModTime()) > age
	}
	for _, kind := range trashWhat {
		if !slices.Contains(what, kind) {
			continue
		}
		switch kind {
		case "unpacked":
			var archives []string
			for _, path := range paths {
				name := filepath.Base(path)
				if k := sortKind(name); k == len(sortKinds) || sortKinds[k].kind != "archive" || installerName.MatchString(name) {
					continue
				}
				if info, err := os.Lstat(filepath.Join(filepath.Dir(path), archiveStem(name))); err == nil && info.IsDir() {
					archives = append(archives, path)
				}
			}
			slices.SortStableFunc(archives, func(a, b string) int { return cmp.Compare(files[b].Size(), files[a].Size()) })
			for _, path := range archives[:min(unpackedLooks, len(archives))] {
				listed, apiErr := listArchive(ctx, path)
				// one squeezed file tells no size and no count worth trusting
				if apiErr != nil || listed.Files == 0 || listed.Size < 0 {
					continue
				}
				beside := filepath.Join(filepath.Dir(path), archiveStem(filepath.Base(path)))
				if there, apiErr := spaceOf(ctx, beside); apiErr == nil && there.Files >= listed.Files {
					take(kind, trashFound{path: path, why: "unpacked beside it"})
				}
			}
		case "installers":
			downloads := userFolder("DOWNLOAD", "Downloads")
			for _, path := range paths {
				// only those lying loose there: elsewhere it may be a program in use
				if filepath.Dir(path) == downloads && installerName.MatchString(path) && older(path, installerAge) {
					take(kind, trashFound{path: path, why: "installer"})
				}
			}
		case "unfinished":
			for _, path := range paths {
				base := downloadBase(path)
				if base == "" || !older(path, unfinishedAge) {
					continue
				}
				info := files[base]
				control := strings.EqualFold(filepath.Ext(path), ".aria2")
				if control && info != nil && !older(base, unfinishedAge) {
					continue // it is being written
				}
				take(kind, trashFound{path: path, why: "unfinished download"})
				// the half file beside it, which looks whole without its mark
				if info != nil && older(base, unfinishedAge) && (control || info.Size() == 0) {
					take(kind, trashFound{path: base, why: "unfinished download"})
				}
			}
		case "copies":
			copies, apiErr := copiesFrom(ctx, dir, true)
			if apiErr != nil {
				return nil, errors.New(apiErr.Message)
			}
			places := []string{userFolder("DOWNLOAD", "Downloads"), userFolder("DESKTOP", "Desktop")}
			project := map[string]bool{}
			for _, group := range copies.Groups {
				var same []SpaceFile
				for _, file := range group.Files {
					var st unix.Stat_t
					// changed since it was read, or one file under several names
					if unix.Lstat(file.Path, &st) != nil || st.Nlink > 1 || st.Size != group.Size || st.Mtim.Sec != file.Modified {
						continue
					}
					folder := filepath.Dir(file.Path)
					if _, seen := project[folder]; !seen {
						project[folder] = jobProject(folder)
					}
					if !project[folder] && mayGo(file.Path) {
						same = append(same, file)
					}
				}
				worse := func(f SpaceFile) (marked, loose int) {
					name := filepath.Base(f.Path)
					if copyName.MatchString(strings.TrimSuffix(name, filepath.Ext(name))) {
						marked = 1
					}
					if slices.ContainsFunc(places, func(place string) bool { return within(f.Path, place) }) {
						loose = 1
					}
					return marked, loose
				}
				slices.SortFunc(same, func(a, b SpaceFile) int {
					am, al := worse(a)
					bm, bl := worse(b)
					return cmp.Or(am-bm, al-bl, cmp.Compare(a.Modified, b.Modified), cmp.Compare(a.Path, b.Path))
				})
				for _, file := range same[min(1, len(same)):] {
					take(kind, trashFound{path: file.Path, like: same[0].Path, why: sameAs + seenFrom(dir, same[0].Path)})
				}
			}
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return found, nil
}

const sameAs = "the same as "

// seenFrom names a file as somebody in dir would.
func seenFrom(dir, path string) string {
	if rel, err := filepath.Rel(dir, path); err == nil && within(path, dir) {
		return oneLine(rel)
	}
	return oneLine(plainPlace(path))
}

// shownName is the name of a file or folder in a sentence. The home folder is
// called after the account, so it is only "Home".
func shownName(path string) string {
	if path == realHome() {
		return "Home"
	}
	if slices.Contains(ownDrives(), path) {
		return "your drives"
	}
	return filepath.Base(path)
}

// placeName is the whole way to a place, and means that place alone. The account
// is "~" in it, on a drive as well (/run/media/~/STICK/a.jpg): a model must not
// learn its name.
func placeName(path string) string {
	if home := realHome(); path == home {
		return "~"
	} else if within(path, home) {
		return "~/" + strings.Join(cleaned(strings.Split(path[len(home)+1:], "/"), false, false), "/")
	}
	if jobRoot(path) == "" {
		return shownName(path)
	}
	parts := strings.Split(path[1:], "/")
	plain := "/" + strings.Join(cleaned(parts, true, false), "/")
	for _, name := range []string{plain, "/" + strings.Join(cleaned(parts, true, true), "/")} {
		if places, _ := toldPlaces(name); len(places) == 1 && places[0] == path {
			return name
		}
	}
	return plain // "NAME" beside "Name": refused, never the other one
}

// cleaned puts "~" for the account's folders. A folder really called "~" is told
// as "./~", and with exact the account's own is "~/.": both are ways that lead
// there, and that toldPlaces tells apart.
func cleaned(parts []string, account, exact bool) (names []string) {
	for i, part := range parts {
		if tail, ok := accountPart(part); ok && account && i > 0 && holdsAccounts(parts[i-1]) {
			names = append(names, "~"+tail)
			if exact {
				names = append(names, ".")
			}
			continue
		}
		if _, ok := cleanPart(part); ok {
			names = append(names, ".")
		}
		names = append(names, part)
	}
	return names
}

// accountNames are what a system or Ryoni takes for the account's name.
func accountNames() (names []string) {
	if me, err := user.Current(); err == nil {
		names = append(names, me.Username)
	}
	names = append(names, filepath.Base(realHome()))
	return slices.DeleteFunc(names, func(name string) bool { return name == "" || name == "." || strings.Contains(name, "/") })
}

// accountPart tells of a file or folder called like the account, in any capitals,
// or whose name begins with it: "NAME@pc", "NAME CV.pdf". tail is what follows.
func accountPart(part string) (tail string, ok bool) {
	for _, name := range accountNames() {
		if len(part) >= len(name) && strings.EqualFold(part[:len(name)], name) && !nameGoesOn.MatchString(part[len(name):]) {
			return part[len(name):], true
		}
	}
	return "", false
}

// accountOwn tells of the account's name and tail, not "NAME@pc" or "~" with it.
func accountOwn(path, tail string) bool {
	at, ok := accountPart(filepath.Base(path))
	return ok && at == tail
}

// cleanPart is accountPart for one with "~" in place of the name: "~ CV.pdf".
func cleanPart(part string) (tail string, ok bool) {
	tail, ok = strings.CutPrefix(part, "~")
	return tail, ok && !nameGoesOn.MatchString(tail)
}

// nameGoesOn tells that a longer name only starts the same, "NAME2" or "NAME.pdf":
// Ryoni leaves that as it is (homeless in its context.ts). It drops a hostPart.
var (
	nameGoesOn = regexp.MustCompile(`^(?:[\w\-\x{c0}-\x{1fff}\x{2070}-\x{2fff}\x{3040}-\x{fefe}]|\.\w)`)
	hostPart   = regexp.MustCompile(`^@[\w-]+(?:\.[\w-]+)*`)
)

// holdsAccounts tells of a folder with one folder for each account. Ryoni takes
// the name out after the same ones (`above` in its context.ts).
func holdsAccounts(part string) bool {
	return slices.ContainsFunc([]string{"home", "media", "mnt", "users", "mail"}, func(name string) bool { return strings.EqualFold(part, name) })
}

// plainPlace is a place as the person would write it: a drive by its name.
func plainPlace(path string) string {
	if root := jobRoot(path); root != "" && root != realHome() {
		return strings.TrimPrefix(path, root+"/")
	}
	return placeName(path)
}

// toldPlaces are the places a whole way can mean, the way back from placeName and
// from what Ryoni makes of the person's own words. told is false for a name that
// is no whole way.
func toldPlaces(name string) (places []string, told bool) {
	home := realHome()
	switch {
	case name == "~" || strings.HasPrefix(name, "~/"):
		return placesBelow(home, name[1:], false), true
	case !filepath.IsAbs(name):
		return nil, false
	case name == home || strings.HasPrefix(name, home+"/"):
		return placesBelow(home, name[len(home):], false), true
	}
	return placesBelow("/", name, true), true
}

func isTold(name string) bool {
	_, told := toldPlaces(strings.TrimSpace(name))
	return told
}

// placesBelow are the places a way from root can mean. A part "~" is a folder
// called so or any that stands for the account, looked up where it stands. With
// turned a part with the account's name is too: Ryoni up to 0.6.22 puts it in for
// "~" without a look.
func placesBelow(root, way string, turned bool) []string {
	for strings.Contains(way, "//") { // no more than one: ".//~" is "./~"
		way = strings.ReplaceAll(way, "//", "/")
	}
	places, parts := []string{root}, strings.Split(way, "/")
	for i := 0; i < len(parts); i++ {
		part, exact := parts[i], i+1 < len(parts) && parts[i+1] == "."
		tail, account := accountPart(part)
		account = account && turned && i > 0 && holdsAccounts(parts[i-1])
		if rest, ok := cleanPart(part); ok {
			tail, account = rest, true
		}
		if i > 0 && parts[i-1] == "." && part != "" && part[0] == '~' {
			account = false // "./~" is a folder called so
		}
		var next []string
		for _, place := range places {
			switch {
			case !account:
				next = append(next, filepath.Join(place, part))
			case !exact:
				found := accountFolders(place, tail)
				// "~ CV.pdf" is "NAME CV.pdf". When that is gone, "NAME@pc CV.pdf" or one
				// really called "~ CV.pdf" is not it. Office alone calls files "~$Report.docx"
				if tail != "" && !strings.HasPrefix(tail, "$") && !slices.ContainsFunc(found, func(path string) bool { return accountOwn(path, tail) }) {
					found = nil
				}
				next = append(next, found...)
			default: // "~/." is the account's own: not one called so, and not "NAME@pc"
				next = append(next, slices.DeleteFunc(accountFolders(place, tail), func(path string) bool { return !accountOwn(path, tail) })...)
			}
		}
		slices.Sort(next)
		places = slices.Compact(next)
	}
	return places
}

func isThere(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// accountFolders are what "~" can stand for in dir, or "~" with a tail. Ryoni also
// makes that of "NAME@pc" with the tail.
func accountFolders(dir, tail string) (found []string) {
	entries, err := os.ReadDir(dir)
	if err != nil { // its list may be closed where the person's own folder is not
		for _, name := range append(accountNames(), "~") {
			if path := filepath.Join(dir, name+tail); isThere(path) {
				found = append(found, path)
			}
		}
		return found
	}
	for _, entry := range entries {
		at, ok := accountPart(entry.Name())
		if ok && (at == tail || hostPart.ReplaceAllString(at, "") == tail) || entry.Name() == "~"+tail {
			found = append(found, filepath.Join(dir, entry.Name()))
		}
	}
	return found
}

// drivePlaces are the places on a drive that a name without the way can mean.
func drivePlaces(name string) (may []string) {
	if slices.Contains(strings.Split(name, "/"), "..") {
		return nil
	}
	for _, base := range driveBases() {
		for _, path := range placesBelow(base, name, false) {
			if jobRoot(path) == base {
				may = append(may, path)
			}
		}
	}
	return may
}

var trashTool = jobTool{
	name:  "files_trash",
	title: "Move to the Trash",
	says: "Plans moving files to the Trash, never deleting. Give files, or what: copies (same file twice, one stays), " +
		"unpacked (archives already unpacked), installers (old ones in Downloads), unfinished (old downloads).",
	schema: object(map[string]any{
		"files":  list("string", jobFilesSay),
		"folder": text("Folder to work in, if not the open one"),
		"what": map[string]any{"type": "array", "description": "What to look for in the folder and below",
			"items": map[string]any{"type": "string", "enum": trashWhat}},
	}),
	run: planTrash,
}

func planTrash(ctx context.Context, here jobHere, raw json.RawMessage) (jobAnswer, error) {
	var a struct {
		Files  []string `json:"files"`
		Folder string   `json:"folder"`
		What   []string `json:"what"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return jobAnswer{}, misfit(err)
	}
	for _, what := range a.What {
		if !slices.Contains(trashWhat, what) {
			return jobAnswer{}, fmt.Errorf("what is one of: %s", strings.Join(trashWhat, ", "))
		}
	}
	dir, away, err := here.folder(a.Folder)
	if err != nil {
		return jobAnswer{}, err
	}
	// never the whole folder unasked: files, what is chosen, or what
	names := a.Files
	if len(names) == 0 && len(a.What) == 0 {
		if !here.picks(dir, a.Folder) {
			return jobAnswer{}, errors.New("say which files, or what: " + strings.Join(trashWhat, ", "))
		}
		names = here.Chosen // files takes them by itself
	}
	plan := &JobPlan{Tool: "files_trash", Folder: dir, Away: away, Yes: "Move to Trash"}
	var paths []string
	if len(names) > 0 {
		if paths, err = here.files(dir, a.Folder, a.Files); err != nil {
			return jobAnswer{}, err
		}
	}
	if len(paths) > maxRenames {
		return jobAnswer{}, fmt.Errorf("that is more than %d files, name fewer", maxRenames)
	}
	var named []string
	gone := map[string]bool{}
	for _, path := range paths {
		real, why := jobMayTouch(here, path)
		if why != "" {
			plan.Left = append(plan.Left, JobLeft{Path: path, Why: why})
		} else if !gone[real] {
			gone[real] = true
			named = append(named, real)
		}
	}

	var files, folders, inside, big int
	var project bool
	add := func(c JobChange, size int64) {
		plan.Changes = append(plan.Changes, c)
		plan.Frees += size
	}
	for _, path := range named {
		// what lies in a named folder goes with it
		held := false
		for at := filepath.Dir(path); at != "/" && at != "."; at = filepath.Dir(at) {
			held = held || gone[at]
		}
		if held {
			continue
		}
		info, err := os.Lstat(path)
		if err != nil {
			plan.Left = append(plan.Left, JobLeft{Path: path, Why: "is not there"})
			continue
		}
		c := JobChange{Do: jobTrash, Path: path}
		var size int64
		switch {
		case info.IsDir():
			// what goes to another place has to be writable itself
			if lockedWhy(path) != "" {
				plan.Left = append(plan.Left, JobLeft{Path: path, Why: "is a locked folder"})
				continue
			}
			there, apiErr := spaceOf(ctx, path)
			if apiErr != nil {
				plan.Left = append(plan.Left, JobLeft{Path: path, Why: "cannot be opened"})
				continue
			}
			folders++
			inside += there.Files
			big = max(big, there.Files)
			size = there.Size
			c.Why = counted(there.Files, "file", "files") + ", " + sizeText(size)
		case info.Mode().IsRegular():
			files++
			size = taking(path)
		default:
			files++
		}
		project = project || jobProject(filepath.Dir(path)) || info.IsDir() && jobProject(path)
		add(c, size)
	}

	found, err := findTrash(ctx, here, dir, a.What, gone)
	if err != nil {
		return jobAnswer{}, err
	}
	for _, kind := range trashWhat {
		for _, one := range found[kind] {
			if len(plan.Changes) == maxRenames {
				plan.Notes = append(plan.Notes, "There is more than one job takes. Ask again after this one")
				break
			}
			files++
			add(JobChange{Do: jobTrash, Path: one.path, Like: one.like, Why: one.why}, one.size)
		}
	}
	if len(plan.Changes) == 0 {
		return jobAnswer{Plan: plan}, nil
	}

	var things []string
	if files > 0 {
		things = append(things, counted(files, "file", "files"))
	}
	if folders > 0 {
		things = append(things, counted(folders, "folder", "folders"))
	}
	verb := "move"
	if files+folders == 1 {
		verb = "moves"
	}
	plan.Says = strings.Join(things, " and ") + " " + verb + " to the Trash"
	if plan.Frees > 0 {
		plan.Notes = append(plan.Notes, "Frees "+sizeText(plan.Frees)+" once you empty the Trash")
	}
	if total := files + inside; total > 1000 || big > 1000 {
		plan.Notes = append(plan.Notes, fmt.Sprintf("That is %d files", total))
	}
	if len(found["installers"])+len(found["unfinished"]) > 0 {
		plan.Notes = append(plan.Notes, "Old installers and unfinished downloads are guesses by their date and ending")
	}
	if len(found["unpacked"]) > 0 {
		plan.Notes = append(plan.Notes, "An archive counts as unpacked when the folder beside it holds as many files")
	}
	if project {
		plan.Notes = append(plan.Notes, "Some of this belongs to a project. Programs may look for it")
	}
	return jobAnswer{Plan: plan}, nil
}

var spaceTool = jobTool{
	name:  "files_space",
	title: "What takes the room",
	says: "Tells what takes the room in a folder: free space, the largest things, copies, unpacked archives, " +
		"old installers, unfinished downloads and the Trash. Changes nothing.",
	schema: object(map[string]any{"folder": text("Folder to look at, if not the open one")}),
	run:    tellSpace,
}

var spaceTitles = map[string]string{
	"unpacked":   "Archives already unpacked",
	"installers": "Installers older than 30 days",
	"unfinished": "Unfinished downloads older than 7 days",
	"copies":     "Same file twice, spare copies",
}

func tellSpace(ctx context.Context, here jobHere, raw json.RawMessage) (jobAnswer, error) {
	var a struct {
		Folder string `json:"folder"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return jobAnswer{}, misfit(err)
	}
	dir, _, err := here.folder(a.Folder)
	if err != nil {
		return jobAnswer{}, err
	}
	all, apiErr := spaceOf(ctx, dir)
	if apiErr != nil {
		return jobAnswer{}, errors.New(apiErr.Message)
	}
	var lines []string
	var disk unix.Statfs_t
	if unix.Statfs(dir, &disk) == nil {
		lines = append(lines, fmt.Sprintf("Free on this disk: %s of %s", sizeText(int64(disk.Bavail)*disk.Bsize), sizeText(int64(disk.Blocks)*disk.Bsize)))
	}
	title := fmt.Sprintf("%q holds %s", shownName(dir), sizeText(all.Size))
	lines = append(lines, fmt.Sprintf("%q holds %s. Largest first:", here.place(dir, dir), sizeText(all.Size)))
	show := &JobShow{Title: title, Items: []JobShowItem{}}
	var hidden int64
	for _, part := range all.Parts {
		// their names say things about a person, their room is enough
		if strings.HasPrefix(part.Name, ".") {
			hidden += part.Size
			continue
		}
		if part.Size == 0 || len(show.Items) == 10 {
			continue
		}
		label, detail, told := part.Name, sizeText(part.Size), here.place(dir, filepath.Join(dir, part.Name))
		if part.Kind == KindDir {
			label, told, detail = label+"/", told+"/", detail+", "+counted(part.Files, "file", "files")
		}
		lines = append(lines, detail+"  "+oneLine(told))
		show.Items = append(show.Items, JobShowItem{Label: label, Detail: detail, Target: filepath.Join(dir, part.Name)})
	}

	if hidden > 0 {
		lines = append(lines, "Hidden files and folders: "+sizeText(hidden))
	}

	found, err := findTrash(ctx, here, dir, trashWhat, map[string]bool{})
	if err != nil {
		return jobAnswer{}, err
	}
	for _, kind := range trashWhat {
		var size int64
		for _, one := range found[kind] {
			size += one.size
		}
		if n := len(found[kind]); n > 0 {
			lines = append(lines, fmt.Sprintf("%s: %s, %s. For files_trash: what %q", spaceTitles[kind], counted(n, "file", "files"), sizeText(size), kind))
		}
	}
	var trashed int64
	for _, root := range trashRoots() {
		if _, err := os.Lstat(root); err != nil {
			continue
		}
		if there, apiErr := spaceOf(ctx, root); apiErr == nil {
			trashed += there.Size
		}
	}
	lines = append(lines, "In the Trash already: "+sizeText(trashed))
	return jobAnswer{Text: strings.Join(lines, "\n"), Show: show}, ctx.Err()
}
