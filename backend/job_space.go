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
func userFolder(key, usual string) string {
	home := realHome()
	config := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(config) {
		config = filepath.Join(home, ".config")
	}
	data, _ := os.ReadFile(filepath.Join(config, "user-dirs.dirs"))
	for _, line := range strings.Split(string(data), "\n") {
		value, ok := strings.CutPrefix(strings.TrimSpace(line), "XDG_"+key+"_DIR=")
		if !ok {
			continue
		}
		value = strings.Trim(value, `"`)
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

// told is what an answer calls a folder: by its name where that leads back to it
// alone, else with the way to it.
func (h jobHere) told(dir string) string {
	name := shownName(dir)
	may := append(h.foldersCalled(name), h.filesCalled(h.open(), name)...)
	if one, err := onePlace(name, may); err == nil && one == dir {
		return name
	}
	return placeName(dir)
}

// placeName is the whole way to a place, and means that place alone. The account
// is "~" in it, on a drive as well (/run/media/~/STICK/a.jpg): a model must not
// learn its name.
func placeName(path string) string {
	home := realHome()
	if path == home {
		return "~"
	}
	if within(path, home) {
		return "~/" + strings.TrimPrefix(path, home+"/")
	}
	if jobRoot(path) == "" {
		return shownName(path)
	}
	for _, own := range accountFolders() {
		if within(path, own) {
			return filepath.Dir(own) + "/~" + strings.TrimPrefix(path, own)
		}
	}
	return path
}

// plainPlace is a place as the person would write it: a drive by its name.
func plainPlace(path string) string {
	if root := jobRoot(path); root != "" && root != realHome() {
		return strings.TrimPrefix(path, root+"/")
	}
	return placeName(path)
}

// toldPlaces are the places a whole way can mean, the way back from placeName.
// told is false for a name that is no whole way.
func toldPlaces(name string) (may []string, told bool) {
	if name == "~" || strings.HasPrefix(name, "~/") {
		return []string{filepath.Join(realHome(), name[1:])}, true
	}
	if !filepath.IsAbs(name) {
		return nil, false
	}
	name = filepath.Clean(name)
	may = []string{name}
	for _, own := range accountFolders() {
		if short := filepath.Dir(own) + "/~"; within(name, short) {
			may = append(may, own+strings.TrimPrefix(name, short))
		}
	}
	return may, true
}

// drivePlaces are the places on a drive that a name without the way can mean.
func drivePlaces(name string) (may []string) {
	if slices.Contains(strings.Split(name, "/"), "..") {
		return nil
	}
	for _, base := range driveBases() {
		if path := filepath.Join(base, name); jobRoot(path) == base {
			may = append(may, path)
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
	lines = append(lines, fmt.Sprintf("%q holds %s. Largest first:", here.told(dir), sizeText(all.Size)))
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
		label, detail, told := part.Name, sizeText(part.Size), here.called(filepath.Join(dir, part.Name))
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
