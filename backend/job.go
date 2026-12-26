// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

// What a change of a job does. A rename stays in its folder, a move leaves it
// and may bring a new name, make puts a new file beside an old one that stays
// as it is, and folder is a folder that has to be made first.
const (
	jobFolder = "folder"
	jobRename = "rename"
	jobMove   = "move"
	jobMake   = "make"
	jobTrash  = "trash"
)

const (
	jobPlanned = "planned"
	jobRunning = "running" // also one whose backend was killed halfway
	jobDone    = "done"
	jobBack    = "back" // put back
)

// jobStamp tells whether a file is still the one that was planned with.
type jobStamp struct {
	Dev  uint64 `json:"dev,omitempty"`
	Ino  uint64 `json:"ino,omitempty"`
	Size int64  `json:"size,omitempty"`
	Time int64  `json:"time,omitempty"` // changed, in nanoseconds
}

// jobHeld tells whether something deep in a folder is new or changed, which the
// folder's own stamp does not show.
type jobHeld struct {
	Count int   `json:"count,omitempty"`
	Size  int64 `json:"size,omitempty"`
	Time  int64 `json:"time,omitempty"` // the newest
}

func heldIn(dir string) (held jobHeld) {
	_ = filepath.WalkDir(dir, func(path string, _ fs.DirEntry, _ error) error {
		if at, mode, err := stampAt(path); err == nil {
			held.Count, held.Time = held.Count+1, max(held.Time, at.Time)
			if mode == unix.S_IFREG {
				held.Size += at.Size
			}
		}
		return nil
	})
	return held
}

// JobChange is one thing a job does, and after it what is needed to undo it.
type JobChange struct {
	Do   string `json:"do"`
	Path string `json:"path,omitempty"` // the file as it is now, whole path; empty for a folder
	To   string `json:"to,omitempty"`   // where it will be, whole path; empty for the Trash
	Kind Kind   `json:"kind,omitempty"`
	Size int64  `json:"size,omitempty"` // as it is now
	Most int64  `json:"most,omitempty"` // make: the new file is never larger
	Why  string `json:"why,omitempty"`  // in a few plain words, when it is not obvious
	Like string `json:"like,omitempty"` // trash: the same file that stays

	How     *JobMaking `json:"how,omitempty"`
	Was     jobStamp   `json:"was,omitzero"`
	Held    jobHeld    `json:"held,omitzero"` // trash: what was in the folder
	LikeWas jobStamp   `json:"likeWas,omitzero"`

	Done   bool     `json:"done,omitempty"`
	Back   bool     `json:"back,omitempty"`   // it was done and is put back
	Now    string   `json:"now,omitempty"`    // where it went in the Trash
	Made   jobStamp `json:"made,omitzero"`    // the file that was made
	Failed string   `json:"failed,omitempty"` // why it could not be done or put back
}

// JobMaking says how a smaller file is made. It is worked out with the plan, so
// that the work does what was shown.
type JobMaking struct {
	What    string  `json:"what"` // picture, video, sound, pdf
	Wide    int     `json:"wide,omitempty"`
	High    int     `json:"high,omitempty"`
	Seconds float64 `json:"seconds,omitempty"`
	Video   int     `json:"video,omitempty"` // kilobits a second
	Sound   int     `json:"sound,omitempty"`
}

// JobLeft is a file the job leaves alone, and why.
type JobLeft struct {
	Path string `json:"path"`
	Why  string `json:"why"`
}

// JobPlan is what a tool worked out, and later the record of what was done.
type JobPlan struct {
	ID      string      `json:"id"`
	Tool    string      `json:"tool"`
	State   string      `json:"state"`
	Folder  string      `json:"folder"`          // the folder it works in
	Away    bool        `json:"away,omitempty"`  // that is not the one the person has open
	Says    string      `json:"says"`            // one line: "48 files get new names"
	Yes     string      `json:"yes,omitempty"`   // the word on the button: "Rename"
	Notes   []string    `json:"notes,omitempty"` // what the person should know before a yes
	Frees   int64       `json:"frees,omitempty"` // bytes, once the Trash is empty
	Planned int64       `json:"planned"`         // Unix seconds
	Applied int64       `json:"applied,omitempty"`
	Changes []JobChange `json:"changes"`
	Left    []JobLeft   `json:"left,omitempty"`
	Window  string      `json:"window,omitempty"` // the token of the window that was asked from
	Drawn   bool        `json:"drawn,omitempty"`  // that window draws it, so nobody lists it
	Asks    string      `json:"asks,omitempty"`   // a question to the person instead of changes
	Again   bool        `json:"again,omitempty"`  // Redo made it: the yes was given with it
}

// jobHere is where the person is: the open folder and what is chosen in it.
type jobHere struct {
	Folder string   `json:"folder"`
	Chosen []string `json:"chosen"`
	Window string   `json:"-"` // the asking window's token
	Draws  bool     `json:"-"` // it can draw a plan where it is now
	named  bool     // the call names a folder: a file is in that one, not on a drive
}

// ── Plans on disk ──

const (
	jobsKept     = 100
	jobUnused    = 24 * time.Hour // a plan nobody applied is forgotten
	jobPlanBytes = 64 << 20
)

var jobIDPattern = regexp.MustCompile(`^[A-Z2-7]{12}$`)

// jobsDir holds the plans. They are private: they name the person's files.
func jobsDir() (string, error) {
	state := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(state) {
		home, err := os.UserHomeDir()
		if err != nil || !filepath.IsAbs(home) {
			return "", errors.New("no home folder")
		}
		state = filepath.Join(home, ".local", "state")
	}
	dir := filepath.Join(state, "ryofiles", "jobs")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, os.Chmod(dir, 0o700)
}

// savePlan writes beside and renames, so a plan is whole or the old one.
func savePlan(plan *JobPlan) error {
	if !jobIDPattern.MatchString(plan.ID) {
		return errors.New("bad plan number")
	}
	dir, err := jobsDir()
	if err != nil {
		return err
	}
	data, err := json.Marshal(plan)
	if err != nil {
		return err
	}
	if len(data) > jobPlanBytes {
		return errors.New("plan too large")
	}
	file, err := os.CreateTemp(dir, ".plan-*") // 0600
	if err != nil {
		return err
	}
	defer os.Remove(file.Name()) // nothing is left there after the rename
	_, err = file.Write(data)
	if err = errors.Join(err, file.Sync(), file.Close()); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), filepath.Join(dir, plan.ID+".json")); err != nil {
		return err
	}
	folder, err := os.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(folder.Sync(), folder.Close())
}

// jobLine is one change that is done, so a killed backend can still put back.
type jobLine struct {
	I    int      `json:"i"`
	Now  string   `json:"now,omitempty"`
	Made jobStamp `json:"made,omitzero"`
}

func readPlan(dir, id string) (*JobPlan, error) {
	file, err := os.Open(filepath.Join(dir, id+".json"))
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var plan JobPlan
	if err := json.NewDecoder(io.LimitReader(file, jobPlanBytes)).Decode(&plan); err != nil {
		return nil, err
	}
	if plan.ID != id {
		return nil, errors.New("plan under another number")
	}
	return &plan, nil
}

// loadPlan reads a plan. While it is running the log knows more than the plan.
func loadPlan(id string) (*JobPlan, *APIError) {
	gone := apiError(errJobGone, msgJobGone)
	if !jobIDPattern.MatchString(id) {
		return nil, gone
	}
	dir, err := jobsDir()
	if err != nil {
		return nil, apiError(errOperation, msgJobRecord)
	}
	plan, err := readPlan(dir, id)
	if err != nil {
		return nil, gone
	}
	if plan.State != jobRunning {
		return plan, nil
	}
	log, err := os.ReadFile(filepath.Join(dir, id+".log"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, apiError(errOperation, msgJobRecord)
	}
	for _, raw := range bytes.Split(log, []byte("\n")) {
		var line jobLine
		// the last line of a killed backend may be cut short
		if json.Unmarshal(raw, &line) != nil || line.I < 0 || line.I >= len(plan.Changes) {
			continue
		}
		change := &plan.Changes[line.I]
		change.Done, change.Now, change.Made = true, line.Now, line.Made
	}
	return plan, nil
}

// lockJob keeps one job from being worked on twice. The lock sits on the log,
// which is only ever added to and so stays the same file.
func lockJob(id string) (*os.File, *APIError) {
	if _, err := loadPlan(id); err != nil {
		return nil, err
	}
	dir, err := jobsDir()
	if err != nil {
		return nil, apiError(errOperation, msgJobRecord)
	}
	log, err := os.OpenFile(filepath.Join(dir, id+".log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, apiError(errOperation, msgJobRecord)
	}
	if unix.Flock(int(log.Fd()), unix.LOCK_EX|unix.LOCK_NB) != nil {
		log.Close()
		return nil, apiError(errBusy, msgJobBusy)
	}
	return log, nil
}

func removeJob(dir, id string) {
	_ = os.Remove(filepath.Join(dir, id+".json"))
	_ = os.Remove(filepath.Join(dir, id+".log"))
}

// prunePlans forgets old plans. A record that may still be running stays.
func prunePlans(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var plans []*JobPlan
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok || !jobIDPattern.MatchString(id) {
			continue
		}
		if plan, err := readPlan(dir, id); err == nil {
			plans = append(plans, plan)
		}
	}
	slices.SortFunc(plans, func(a, b *JobPlan) int { return int(max(b.Applied, b.Planned) - max(a.Applied, a.Planned)) })
	// counted apart: a helper that plans and plans must not push out what can be undone
	count := map[bool]int{}
	for _, plan := range plans {
		unused := plan.State == jobPlanned
		count[unused]++
		old := unused && time.Since(time.Unix(plan.Planned, 0)) > jobUnused
		if !old && (count[unused] <= jobsKept || plan.State == jobRunning) {
			continue
		}
		log, lockErr := lockJob(plan.ID)
		if lockErr != nil {
			continue
		}
		// looked at again under the lock: it may have started meanwhile
		if now, err := readPlan(dir, plan.ID); err == nil && now.State == plan.State {
			removeJob(dir, plan.ID)
		}
		log.Close()
	}
}

// stampAt looks at a file itself, never at what a link points to.
func stampAt(path string) (jobStamp, uint32, error) {
	var st unix.Stat_t
	if err := unix.Lstat(path, &st); err != nil {
		return jobStamp{}, 0, err
	}
	return jobStamp{Dev: uint64(st.Dev), Ino: st.Ino, Size: st.Size, Time: st.Mtim.Nano()}, st.Mode & unix.S_IFMT, nil
}

// newPlan numbers a plan, notes how each file is right now and keeps it.
func newPlan(plan *JobPlan) error {
	if !trashComesBack(plan) {
		return errors.New(msgTrashUnseen)
	}
	if swapsAlike(plan) {
		return errors.New("some of these files would swap names, and they have the same size and date, so on this drive they could not be told apart again. Give them names that none of them has now")
	}
	for i := range plan.Changes {
		change := &plan.Changes[i]
		if change.Path != "" {
			was, mode, err := stampAt(change.Path)
			if err != nil {
				return fmt.Errorf("%s is not there any more", shownName(change.Path))
			}
			if change.Was == (jobStamp{}) {
				change.Was = was
			}
			switch {
			case mode == unix.S_IFDIR:
				change.Kind = KindDir
				if change.Do == jobTrash {
					change.Held = heldIn(change.Path)
				}
			case mode == unix.S_IFLNK:
				change.Kind = KindLink
			default:
				change.Kind = kindOfName(change.Path)
				change.Size = was.Size
			}
		}
		if change.Like != "" && change.LikeWas == (jobStamp{}) {
			was, _, err := stampAt(change.Like)
			if err != nil {
				return fmt.Errorf("%s is not there any more", shownName(change.Like))
			}
			change.LikeWas = was
		}
	}
	if err := checkPlan(plan); err != nil {
		return err
	}
	plan.ID, plan.State, plan.Planned = rand.Text()[:12], jobPlanned, time.Now().Unix()
	if err := savePlan(plan); err != nil {
		return errors.New("the plan could not be kept")
	}
	if dir, err := jobsDir(); err == nil {
		prunePlans(dir)
	}
	return nil
}

// trashComesBack tells whether all a plan puts in the Trash can be found there
// again. A job that cannot be undone is never offered.
func trashComesBack(plan *JobPlan) bool {
	seen := map[string]bool{}
	for _, c := range plan.Changes {
		if dir := filepath.Dir(c.Path); c.Do == jobTrash && !seen[dir] {
			if seen[dir] = true; !trashInSight(dir) {
				return false
			}
		}
	}
	return true
}

// swapsAlike tells of files on a plain drive that take each other's names in a
// ring while another file of the job has the same size and date. There a file is
// known only by those: a job cut off halfway could not say which one is which,
// and would call wrong names put back.
func swapsAlike(plan *JobPlan) bool {
	type look struct{ size, time int64 }
	to, looks, count := map[string]string{}, map[string]look{}, map[look]int{}
	for _, c := range plan.Changes {
		if c.Do != jobRename || !plainDrive(c.Path) {
			continue
		}
		now, _, err := stampAt(c.Path)
		if err != nil {
			continue
		}
		// such a drive keeps no a.jpg beside A.jpg
		at, goes := strings.ToLower(c.Path), strings.ToLower(c.To)
		looks[at] = look{now.Size, now.Time}
		count[looks[at]]++
		if goes != at {
			to[at] = goes
		}
	}
	for path := range to {
		next, ring := to[path], false
		for range to {
			if ring = next == path; ring || next == "" {
				break
			}
			next = to[next]
		}
		if ring && count[looks[path]] > 1 {
			return true
		}
	}
	return false
}

// checkPlan refuses a plan whose changes would get in each other's way, or
// reach a place no job may. It is asked when a plan is made and again before
// it is done.
func checkPlan(plan *JobPlan) error {
	if len(plan.Changes) == 0 || len(plan.Changes) > maxRenames {
		return fmt.Errorf("a job takes 1 to %d changes", maxRenames)
	}
	moving, renamed, targets := map[string]bool{}, map[string]bool{}, map[string]bool{}
	fixed := lookFixed()
	for _, c := range plan.Changes {
		hasPath, hasTo := c.Path != "", c.To != ""
		ok := false
		switch c.Do {
		case jobFolder:
			ok = !hasPath && hasTo
		case jobRename:
			ok = hasPath && hasTo && filepath.Dir(c.Path) == filepath.Dir(c.To)
		case jobMove, jobMake:
			ok = hasPath && hasTo && c.Path != c.To
		case jobTrash:
			ok = hasPath && !hasTo
		}
		if !ok || !inReach(plan, &c) {
			return errors.New("the plan reaches a place a job may not")
		}
		if c.Do == jobRename || c.Do == jobMove || c.Do == jobTrash {
			if moving[c.Path] {
				return fmt.Errorf("%s is named twice", shownName(c.Path))
			}
			if why := fixed.why(c.Path); why != "" {
				return fmt.Errorf("%s %s", shownName(c.Path), why)
			}
			moving[c.Path], renamed[c.Path] = true, c.Do == jobRename
		}
		if hasTo {
			name := filepath.Base(c.To)
			if targets[c.To] || len(name) > maxNameBytes || strings.HasPrefix(name, ".") && (!hasPath || !strings.HasPrefix(filepath.Base(c.Path), ".")) {
				return fmt.Errorf("%s cannot be used as a new name", name)
			}
			targets[c.To] = true
		}
	}
	inMoving := func(path string) bool {
		for dir := filepath.Dir(path); dir != "/" && dir != "."; dir = filepath.Dir(dir) {
			if moving[dir] {
				return true
			}
		}
		return false
	}
	for _, c := range plan.Changes {
		for _, path := range []string{c.Path, c.To, c.Like} {
			if path != "" && inMoving(path) {
				return errors.New("a folder and something in it cannot change in one job")
			}
		}
		// Only a rename may take a name that another rename gives up.
		if moving[c.To] && !(c.Do == jobRename && renamed[c.To]) {
			return errors.New("one change needs a name another is still using")
		}
		if c.Do == jobMake && moving[c.Path] || c.Like != "" && moving[c.Like] {
			return errors.New("a file that stays cannot also change")
		}
	}
	return nil
}

// inReach tells whether all of a change is in places a job may go.
func inReach(plan *JobPlan, c *JobChange) bool {
	return !slices.ContainsFunc([]string{c.Path, c.To, c.Like}, func(path string) bool {
		return path != "" && (!filepath.IsAbs(path) || filepath.Clean(path) != path ||
			jobPlaceWhy(path) != "" || jobHiddenWhy(plan.Folder, path) != "")
	})
}

// ── Where a job may go ──

func realHome() string {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return ""
	}
	// asked several times for each file of a job, and it does not move
	if real, ok := homeReal.Load(home); ok {
		return real.(string)
	}
	if real, err := filepath.EvalSymlinks(home); err == nil {
		homeReal.Store(home, real)
		return real
	}
	return filepath.Clean(home)
}

var homeReal sync.Map // $HOME to where it really is

// ownDrives are the folders of drives that carry the account's name.
func ownDrives() []string {
	me, err := user.Current()
	if err != nil || me.Username == "" || strings.Contains(me.Username, "/") {
		return nil
	}
	return []string{filepath.Join(drivesAt, "run/media", me.Username), filepath.Join(drivesAt, "media", me.Username)}
}

var drivesAt = "/" // a test has its own

// driveBases are where the person's own drives are mounted. Their own ones are in
// front: a place is told from its base on, and never with the account's name.
func driveBases() []string {
	return append(ownDrives(), filepath.Join(drivesAt, "media"), filepath.Join(drivesAt, "mnt"))
}

// jobRoot is the home folder or drive place that holds path, or "".
func jobRoot(path string) string {
	if home := realHome(); home != "" && home != "/" && within(path, home) {
		return home
	}
	for _, base := range driveBases() {
		if path == base {
			return "" // a list of drives is no place to work in
		}
		if within(path, base) {
			return base
		}
	}
	return ""
}

// jobPlaceWhy says why no job may reach path, or "".
func jobPlaceWhy(path string) string {
	if !utf8.ValidString(path) || strings.ContainsRune(path, utf8.RuneError) || strings.ContainsRune(path, 0) {
		return "has characters Ryofiles cannot read"
	}
	if jobRoot(path) == "" {
		return "is outside your home folder and drives"
	}
	for _, data := range []string{filepath.Join(realHome(), ".local", "share"), os.Getenv("XDG_DATA_HOME")} {
		if filepath.IsAbs(data) && within(path, filepath.Join(data, "Trash")) {
			return "is in the Trash"
		}
	}
	for _, part := range strings.Split(path, "/") {
		if part == ".Trash" || strings.HasPrefix(part, ".Trash-") {
			return "is in the Trash"
		}
	}
	return ""
}

// standardFolders are Documents, Downloads and the like, under the names this
// person's system gives them.
func standardFolders(home string) map[string]bool {
	folders := map[string]bool{}
	for _, name := range []string{"Desktop", "Documents", "Downloads", "Music", "Pictures", "Videos", "Public", "Templates"} {
		folders[filepath.Join(home, name)] = true
	}
	config := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(config) {
		config = filepath.Join(home, ".config")
	}
	data, _ := os.ReadFile(filepath.Join(config, "user-dirs.dirs"))
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || !strings.HasPrefix(key, "XDG_") {
			continue
		}
		value = strings.Trim(value, `"`)
		if rest, found := strings.CutPrefix(value, "$HOME/"); found {
			value = filepath.Join(home, rest)
		}
		if filepath.IsAbs(value) {
			folders[filepath.Clean(value)] = true
		}
	}
	// one that is a link counts where it really is too
	for _, folder := range slices.Collect(maps.Keys(folders)) {
		if real, err := filepath.EvalSymlinks(folder); err == nil {
			folders[real] = true
		}
	}
	return folders
}

// jobFixedWhy says why path itself is never renamed, moved or trashed, though
// what lies in it may be.
func jobFixedWhy(path string) string {
	// asked for each file of a plan; a plan is held against a new look before
	// it is kept, and again before it is done (checkPlan)
	fixedSeen.Lock()
	defer fixedSeen.Unlock()
	if home := realHome(); fixedSeen.home != home || fixedSeen.table != mountinfoPath || time.Since(fixedSeen.at) > time.Second {
		fixedSeen.fixedPlaces, fixedSeen.table, fixedSeen.at = lookFixed(), mountinfoPath, time.Now()
	}
	return fixedSeen.why(path)
}

var fixedSeen struct {
	sync.Mutex
	fixedPlaces
	table string // where the mounts were read
	at    time.Time
}

// fixedPlaces is what jobFixedWhy goes by, looked up once for many files.
type fixedPlaces struct {
	home     string
	standard map[string]bool
	mounts   []string
}

func lookFixed() fixedPlaces {
	f := fixedPlaces{home: realHome()}
	f.standard = standardFolders(f.home)
	if data, err := os.ReadFile(mountinfoPath); err == nil {
		f.mounts = parseMountPoints(data)
	}
	return f
}

func (f fixedPlaces) why(path string) string {
	home := f.home
	if path == home {
		return "is your home folder"
	}
	for folder := range f.standard {
		if folder == path {
			return "is one of your standard folders"
		}
		if folder != home && within(folder, path) {
			return "holds one of your standard folders"
		}
	}
	for _, base := range driveBases() {
		if filepath.Dir(path) == base {
			return "is a drive"
		}
	}
	if within(home, path) {
		return "holds your home folder"
	}
	// A folder with a drive mounted in it takes the drive along to the Trash,
	// and emptying that would empty the drive.
	for _, point := range f.mounts {
		if within(point, path) {
			return "is a drive or holds one"
		}
	}
	return ""
}

// jobHiddenWhy keeps jobs out of hidden files, except in a hidden folder the
// person has open.
func jobHiddenWhy(open, path string) string {
	root := jobRoot(path)
	at := root
	rest, err := filepath.Rel(root, path)
	if err != nil || rest == "." {
		return ""
	}
	for _, part := range strings.Split(rest, "/") {
		at = filepath.Join(at, part)
		if strings.HasPrefix(part, ".") && !within(open, at) {
			return "is hidden"
		}
	}
	return ""
}

// jobResolve follows the links on the way to a file, never the file itself.
func jobResolve(path string) (string, error) {
	path = filepath.Clean(path)
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, filepath.Base(path)), nil
}

// disguises tells whether a name holds what makes it read as another: a line
// break, or a mark that turns the letters around.
func disguises(name string) bool {
	return strings.ContainsFunc(name, func(r rune) bool {
		return unicode.IsControl(r) || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069
	})
}

// jobMayTouch is the one guard every planner uses before it changes a file. It
// answers with where the file really is, or with why it stays.
func jobMayTouch(here jobHere, path string) (real, why string) {
	if !filepath.IsAbs(path) {
		return "", "has no whole path"
	}
	real, err := jobResolve(path)
	if err != nil {
		return "", "is not there"
	}
	for _, check := range []func() string{
		func() string { return jobPlaceWhy(real) },
		func() string { return jobFixedWhy(real) },
		func() string { return jobHiddenWhy(here.open(), real) },
		func() string {
			if lockedWhy(filepath.Dir(real)) != "" {
				return "lies in a locked folder"
			}
			return ""
		},
	} {
		if why = check(); why != "" {
			return real, why
		}
	}
	return real, ""
}

var projectMarks = []string{".git", ".hg", ".svn", ".obsidian", "package.json", "go.mod", "Cargo.toml",
	"Makefile", "CMakeLists.txt", "pyproject.toml", "setup.py", "pom.xml", "build.gradle", "meson.build",
	"composer.json", "Gemfile", "flake.nix"}

// jobProject tells whether a folder belongs to a project that programs expect
// to find as it is. The home folder's own files do not make all of it one.
func jobProject(folder string) bool {
	root, home := jobRoot(folder), realHome()
	for at := folder; at != home && root != "" && within(at, root); at = filepath.Dir(at) {
		for _, mark := range projectMarks {
			if _, err := os.Lstat(filepath.Join(at, mark)); err == nil {
				return true
			}
		}
		if at == root {
			break
		}
	}
	return false
}

// ── Where the person is ──

// open is the folder the person has open, with the links followed.
func (h jobHere) open() string {
	folder := h.Folder
	if folder == "" {
		return realHome()
	}
	if real, err := filepath.EvalSymlinks(folder); err == nil && filepath.IsAbs(real) {
		return real
	}
	return ""
}

// folder is the folder a tool works in: the one named, else the open one. away
// means the plan has to say it is elsewhere.
func (h jobHere) folder(arg string) (dir string, away bool, err error) {
	open := h.open()
	if dir = open; arg != "" {
		if dir, err = h.onePlace(open, arg, h.foldersCalled(arg)); err != nil {
			return "", false, err
		}
	}
	if dir != "" {
		dir, err = filepath.EvalSymlinks(dir)
	}
	info, statErr := os.Stat(dir)
	if dir == "" || err != nil || statErr != nil || !info.IsDir() {
		if arg == "" {
			return "", false, errors.New("what is open is not a folder, so name one with \"folder\"")
		}
		err = fmt.Errorf("there is no folder called %q", arg)
		for _, way := range nearWays(arg) {
			if near, _ := h.onePlace(open, way, h.foldersCalled(way)); near != "" {
				err = fmt.Errorf("%w. %q is another folder: name it like that only if the person means that one", err, h.place(open, near))
				break
			}
		}
		return "", false, err
	}
	if slices.Contains(driveBases(), dir) {
		return "", false, errors.New("that is the list of your drives. Name one of them")
	}
	why := jobPlaceWhy(dir)
	if why == "" {
		why = jobHiddenWhy(open, dir)
	}
	if why != "" {
		return "", false, fmt.Errorf("the folder %q %s, so it is left alone", placeName(dir), why)
	}
	return dir, dir != open, nil
}

// files are what a tool works on: the ones named, else the chosen ones when the
// folder is the open one, else what lies directly in it without hidden ones.
func (h jobHere) files(dir, folderArg string, names []string) ([]string, error) {
	h.named = folderArg != ""
	var chosen []string
	picked := map[string]bool{}
	if h.picks(dir, folderArg) {
		for _, path := range h.Chosen {
			// one that went away since is told as such by the tool, not hidden here
			if real, err := jobResolve(path); err == nil {
				path = real
			}
			if !picked[path] {
				picked[path] = true
				chosen = append(chosen, path)
			}
		}
	}
	if len(names) == 0 && len(chosen) > 0 {
		return chosen, nil
	}
	if len(names) == 0 {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, fmt.Errorf("the folder %q cannot be opened", placeName(dir))
		}
		var paths []string
		for _, entry := range entries {
			if !strings.HasPrefix(entry.Name(), ".") {
				paths = append(paths, filepath.Join(dir, entry.Name()))
			}
		}
		return paths, nil
	}
	paths := make([]string, 0, len(names))
	seen := map[string]bool{}
	for _, name := range names {
		found := []string{}
		path, err := h.jobFile(dir, name)
		if err == nil {
			found = append(found, path)
		} else if matched := jobMatches(dir, name); len(matched) > 0 {
			found = matched
			// "the pictures" are the chosen ones, if there are any among them
			if kindNamed(name) >= 0 {
				if both := slices.DeleteFunc(slices.Clone(matched), func(p string) bool { return !picked[p] }); len(both) > 0 {
					found = both
				}
			}
		} else {
			return nil, err
		}
		for _, path := range found {
			if !seen[path] {
				seen[path] = true
				paths = append(paths, path)
			}
		}
	}
	return paths, nil
}

// Why a folder stays when a tool works on files. Only one that somebody named
// or chose is counted for the person.
const (
	leftFolder   = "is a folder"
	chosenFolder = "is a folder, only files are taken"
)

func folderStays(picked bool) string {
	if picked {
		return chosenFolder
	}
	return leftFolder
}

// jobMatches finds what a pattern like *.jpg or a kind like "pictures" stands for
// in one folder, so a model need not name a thousand files. Capitals make no
// difference.
func jobMatches(dir, pattern string) []string {
	kind, match := kindNamed(pattern), namePattern(strings.ToLower(pattern))
	if kind < 0 && match == "" || strings.Contains(pattern, "/") {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var paths []string
	for _, entry := range entries {
		ok, err := filepath.Match(match, strings.ToLower(entry.Name()))
		if kind >= 0 {
			ok = !entry.IsDir() && sortKind(entry.Name()) == kind
		}
		if ok && err == nil && !strings.HasPrefix(entry.Name(), ".") {
			paths = append(paths, filepath.Join(dir, entry.Name()))
		}
	}
	return paths
}

// namePattern is name for filepath.Match, "" for a plain one. Only "*" makes a
// pattern, as a model is told: "Report [1].pdf" and "Who?.mp4" are names of files,
// and when one is gone "Report 1.pdf" is not meant.
func namePattern(name string) string {
	if !strings.Contains(name, "*") {
		return ""
	}
	return strings.NewReplacer(`\`, `\\`, "[", `\[`, "?", `\?`).Replace(name)
}

// picks tells whether what is chosen is what a tool without names works on. A
// model that names the open folder still means the chosen files.
func (h jobHere) picks(dir, folderArg string) bool {
	return len(h.Chosen) > 0 && (folderArg == "" || dir == h.open())
}

// foldersCalled are the folders a model can mean by a name: one in the open
// folder, the open folder or the home folder by its own name, or a drive.
func (h jobHere) foldersCalled(name string) []string {
	may, told := toldPlaces(name)
	if open := h.open(); !told {
		if open != "" {
			may = append(may, placesBelow(open, name, false)...)
		}
		for _, known := range []string{open, realHome()} {
			if known != "" && strings.TrimSuffix(name, "/") == shownName(known) {
				may = append(may, known)
			}
		}
		if open == "" || !cutShort(open, name) {
			may = append(may, drivePlaces(name)...)
		}
	}
	var folders []string
	for _, path := range may {
		if real, err := filepath.EvalSymlinks(path); err == nil && isFolder(real) {
			folders = append(folders, real)
		}
	}
	return folders
}

func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// filesCalled are the files a model can mean by a name while it works in dir. One
// that is no whole place is in dir and nowhere else. With a way in front, and no
// folder named, it may start on a drive as well.
func (h jobHere) filesCalled(dir, name string) []string {
	if slices.Contains(strings.Split(name, "/"), "..") {
		return nil
	}
	may, told := toldPlaces(name)
	if !told && dir != "" {
		may = placesBelow(dir, name, false)
		if !h.named && dir == h.open() && strings.Contains(strings.TrimSuffix(name, "/"), "/") && !cutShort(dir, name) {
			may = append(may, drivePlaces(name)...)
		}
	}
	return areThere(may)
}

// cutShort tells of a way that begins with a folder of dir and is not there. It
// means that folder, so a drive called the same is not looked at.
func cutShort(dir, name string) bool {
	first, _, _ := strings.Cut(strings.TrimPrefix(name, "./"), "/")
	return len(areThere(placesBelow(dir, first, false))) > 0 && len(areThere(placesBelow(dir, name, false))) == 0
}

// nearWays are other ways to say a name that leads nowhere, for the refusal: one of
// "~" where a folder really called so was said ("./~"), and the other way round.
func nearWays(name string) (ways []string) {
	if way := strings.ReplaceAll(name, "./~", "~"); way != name {
		ways = append(ways, strings.TrimPrefix(way, "./"))
	}
	parts := strings.Split(name, "/")
	for i, part := range parts {
		if tail, ok := cleanPart(part); ok && tail != "" && (i == 0 || parts[i-1] != ".") {
			parts[i] = "./" + part
		}
	}
	if way := strings.Join(parts, "/"); way != name {
		ways = append(ways, way)
	}
	return ways
}

// onlyName is the name in what was said where only a name is wanted. A model may
// send the whole place: ok is false when the way there does not lead to dir.
func (h jobHere) onlyName(dir, said string) (name string, ok bool) {
	at := strings.LastIndex(said, "/")
	if at < 0 {
		return said, true
	}
	way, name := cmp.Or(said[:at], "/"), said[at+1:]
	if name == "" || slices.Contains(strings.Split(way, "/"), "..") {
		return name, false
	}
	may, told := toldPlaces(way)
	if !told {
		may = placesBelow(dir, way, false)
	}
	path, err := h.onePlace(dir, way, areThere(may))
	if err == nil && path != "" {
		path, err = filepath.EvalSymlinks(path)
	}
	return name, err == nil && path == dir
}

// openHas is the file of the open folder that a name fits, or "". A word for many
// files is no name.
func (h jobHere) openHas(name string) string {
	if h.open() == "" || kindNamed(name) >= 0 || strings.Contains(name, "*") || strings.Contains(name, "..") {
		return ""
	}
	if _, told := toldPlaces(name); told {
		return ""
	}
	if there := areThere([]string{filepath.Join(h.open(), name)}); len(there) > 0 {
		return there[0]
	}
	return ""
}

func areThere(may []string) (files []string) {
	for _, path := range may {
		if real, err := jobResolve(path); err == nil && isThere(real) {
			files = append(files, real)
		}
	}
	return files
}

// onePlace is the only place in may, "" for none. A name that fits two is never
// guessed: the wrong files would stand in the plan.
func (h jobHere) onePlace(dir, name string, may []string) (string, error) {
	slices.Sort(may)
	switch may = slices.Compact(may); len(may) {
	case 0:
		return "", nil
	case 1:
		if may = append(may, alsoHome(may[0], name, dir, h.open())...); len(may) == 1 {
			return may[0], nil
		}
	}
	var places []string
	for _, path := range may {
		if said := strconv.Quote(h.place(dir, path)); jobRoot(path) != "" {
			places = append(places, said)
		} else { // "NAME@pc" beside "NAME": it has no name here, but was perhaps meant
			places = append(places, "a place outside the home folder and drives")
		}
	}
	if len(slices.Compact(slices.Clone(places))) == 1 {
		return "", fmt.Errorf("%q can mean two places that are called almost the same. The person has to open the right one first", name)
	}
	return "", fmt.Errorf("%q can mean %s. Say which one, written like that", name, strings.Join(places, " or "))
}

// place is placeName for a model that has open folder and dir before it. In a
// folder with one called "~", or one of accounts, "~/a.txt" can also be the end of
// a place there. The home folder's own is then "~/./a.txt".
func (h jobHere) place(dir, path string) string {
	name := placeName(path)
	if len(alsoHome(path, name, dir, h.open())) > 0 {
		return "~/." + name[1:]
	}
	return name
}

// alsoHome are the places in or above dirs that one in the home folder, name of
// path, can mean as well: the end of /run/media/~/home/~/a.txt is "~/a.txt" too. On
// a drive it need not be there, it may be the one that is gone.
func alsoHome(path, name string, dirs ...string) (also []string) {
	rest, home := strings.CutPrefix(name, "~/")
	if !home { // Ryoni up to 0.6.22 writes the home folder out
		rest, home = strings.CutPrefix(name, realHome()+"/")
	}
	if !home || strings.HasPrefix(rest, "./") {
		return nil
	}
	for _, dir := range dirs {
		for ; jobRoot(dir) != ""; dir = filepath.Dir(dir) {
			homes := areThere([]string{filepath.Join(dir, "~")})
			if holdsAccounts(filepath.Base(dir)) {
				homes = accountFolders(dir, "")
			}
			for _, other := range homes {
				for _, place := range placesBelow(other, rest, false) {
					if place != path && (jobRoot(dir) != realHome() || isThere(place)) && !slices.Contains(also, place) {
						also = append(also, place)
					}
				}
			}
			if jobRoot(dir) == realHome() {
				break // there "~/" is the usual word for it, so only the folder itself counts
			}
		}
	}
	return also
}

// jobFile finds one named file. One that is not there is told, never skipped, and
// never another one that is called the same: the answer may name that, no more. "."
// is dir itself, all that is in it, and so no file.
func (h jobHere) jobFile(dir, name string) (string, error) {
	if filepath.Clean(name) == "." {
		return "", nameless(fmt.Errorf("there is no file called %q in %q", name, h.place(dir, dir)))
	}
	path, err := h.onePlace(dir, name, h.filesCalled(dir, name))
	if err == nil && path == "" {
		err = fmt.Errorf("there is no file called %q", name)
		other := ""
		if _, whole := toldPlaces(name); !whole {
			err = fmt.Errorf("%w in %q", err, h.place(dir, dir))
			if dir != h.open() {
				other = h.openHas(name)
			}
		}
		for _, way := range nearWays(name) {
			if near, _ := h.onePlace(dir, way, h.filesCalled(dir, way)); other == "" {
				other = near
			}
		}
		if other != "" {
			err = fmt.Errorf("%w. %q is another file: name it like that only if the person means that one", err, h.place(dir, other))
		}
	}
	if err != nil {
		return "", nameless(err)
	}
	return path, nil
}
