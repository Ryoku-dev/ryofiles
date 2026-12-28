// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// A yes is only good for what the person has just seen. A var for tests.
var jobFresh = 15 * time.Minute

const trashGroup = 100

// makeSmaller makes change.To out of change.Path and answers where the new file
// landed. A var for tests.
var makeSmaller = makeSmallerFile

// jobOrder is the order the work is done in: folders first, parents before
// what is in them, then names, moves, the Trash and what is made.
func jobOrder(plan *JobPlan) []int {
	rank := map[string]int{jobFolder: 0, jobRename: 1, jobMove: 2, jobTrash: 3, jobMake: 4}
	order := make([]int, len(plan.Changes))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		x, y := plan.Changes[a], plan.Changes[b]
		if x.Do == jobFolder && y.Do == jobFolder {
			return len(x.To) - len(y.To)
		}
		return rank[x.Do] - rank[y.Do]
	})
	return order
}

// applyJob does a plan, once. Folders, names, moves and the Trash happen all or
// not at all.
func applyJob(ctx context.Context, id string) (JobPlan, *APIError) {
	log, lockErr := lockJob(id)
	if lockErr != nil {
		return JobPlan{}, lockErr
	}
	defer log.Close()
	plan, loadErr := loadPlan(id)
	if loadErr != nil {
		return JobPlan{}, loadErr
	}
	if plan.Asks != "" || plan.State != jobPlanned || plan.Applied != 0 || time.Since(time.Unix(plan.Planned, 0)) > jobFresh {
		if dir, err := jobsDir(); err == nil && plan.Asks == "" && plan.State == jobPlanned && plan.Applied == 0 {
			removeJob(dir, id) // too old: a window that still draws it hears of it
		}
		return *plan, apiError(errJobGone, msgJobGone)
	}
	plan.Applied = time.Now().Unix()
	// A plan that is refused now is spent too.
	refuse := func(err *APIError) (JobPlan, *APIError) {
		_ = savePlan(plan)
		return *plan, err
	}
	if checkPlan(plan) != nil {
		return refuse(apiError(errBadRequest, msgJobRefused))
	}
	if err := lookFirst(plan); err != nil {
		return refuse(err)
	}
	if ctx.Err() != nil {
		return refuse(apiError(errCancelled, msgCancelled))
	}
	plan.State = jobRunning
	if savePlan(plan) != nil {
		return *plan, apiError(errOperation, msgJobRecord)
	}

	run := &jobWork{plan: plan, log: log, far: progressOf(ctx)}
	before := jobPlaces(plan)
	defer func() { followChosen(plan, before) }()
	run.far.total.Store(int64(len(plan.Changes)) * 1000)
	failure := run.changes(ctx)
	if failure != nil {
		// put back what this run did, also after a cancel
		recoverDone(plan, false)
		// quietly: the count of what is done would only run backwards
		if undo(withProgress(context.WithoutCancel(ctx), nil), plan) > 0 {
			_ = savePlan(plan)
			if !slices.ContainsFunc(plan.Changes, func(c JobChange) bool { return c.Done && !lostInTrash(&c) }) {
				return *plan, apiError(errOperation, msgTrashLost)
			}
			return *plan, apiError(errOperation, msgJobPartly)
		}
		plan.State = jobPlanned
		_ = savePlan(plan)
		return *plan, failure
	}

	failure = run.makes(ctx)
	plan.State = jobDone
	if !slices.ContainsFunc(plan.Changes, func(c JobChange) bool { return c.Done }) {
		plan.State = jobPlanned
		if failure == nil {
			failure = apiError(errOperation, msgCannotMake)
		}
	}
	// Should this not be written, the record stays running and the log still
	// says what was done.
	_ = savePlan(plan)
	return *plan, failure
}

// lookFirst checks every file before the first change.
func lookFirst(plan *JobPlan) *APIError {
	given, made := map[string]bool{}, map[string]bool{}
	for i := range plan.Changes {
		c := &plan.Changes[i]
		c.Failed = ""
		if c.Do == jobRename {
			given[c.Path] = true
		}
		if c.Do == jobFolder {
			made[c.To] = true
		}
	}
	changed := false
	need := map[uint64]int64{}
	var full *APIError
	for i := range plan.Changes {
		c := &plan.Changes[i]
		wrong := func(why string) { c.Failed, changed = why, true }
		if c.Path != "" {
			if now, _, err := stampAt(c.Path); err != nil {
				wrong("is not there any more")
			} else if now != c.Was || c.Held != (jobHeld{}) && heldIn(c.Path) != c.Held {
				wrong("was changed in the meantime")
			} else if !realFolder(filepath.Dir(c.Path)) {
				wrong("is in another folder now")
			}
		}
		if c.Like != "" {
			if now, _, err := stampAt(c.Like); err != nil || now != c.LikeWas || !realFolder(filepath.Dir(c.Like)) {
				wrong("is the last copy now, the other one is gone or was changed")
			}
		}
		if c.To == "" {
			continue
		}
		if _, err := os.Lstat(c.To); !errors.Is(err, fs.ErrNotExist) && !(c.Do == jobRename && given[c.To]) {
			wrong("cannot get its new name, something else has it now")
		}
		dir := filepath.Dir(c.To)
		for made[dir] {
			dir = filepath.Dir(dir)
		}
		if !realFolder(dir) {
			wrong("cannot go there, that folder is gone or was changed")
			continue
		}
		at, _, err := stampAt(dir)
		if err != nil {
			wrong("cannot go there, that folder is gone or was changed")
			continue
		}
		if c.Do == jobMove && at.Dev != c.Was.Dev {
			c.Failed, full = "would have to go to another disk", apiError(errBadTarget, msgCrossDeviceMove)
		}
		if c.Do == jobMake {
			need[at.Dev] += c.Most
			var space unix.Statfs_t
			if unix.Statfs(dir, &space) == nil && uint64(need[at.Dev]) > space.Bavail*uint64(space.Bsize) {
				c.Failed, full = "does not fit on this disk", apiError(errOperation, msgNoSpace)
			}
		}
	}
	if changed {
		return apiError(errChanged, msgJobChanged)
	}
	if full == nil && !trashComesBack(plan) { // a drive's Trash can change too
		return apiError(errBadTarget, msgTrashUnseen)
	}
	return full
}

// realFolder tells whether dir is a folder reached through no link.
func realFolder(dir string) bool {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil || real != dir {
		return false
	}
	info, err := os.Lstat(dir)
	return err == nil && info.IsDir()
}

type jobWork struct {
	plan *JobPlan
	log  *os.File
	far  *progress
	done int64
}

// finished notes one change as done, in the log before anything else happens.
func (w *jobWork) finished(i int) *APIError {
	c := &w.plan.Changes[i]
	c.Done = true
	w.done++
	line, err := json.Marshal(jobLine{I: i, Now: c.Now, Made: c.Made})
	if err == nil {
		// in front too, so a line cut short earlier cannot take this one with it
		_, err = w.log.Write(append(append([]byte("\n"), line...), '\n'))
	}
	w.far.at(w.done * 1000)
	if err != nil {
		return apiError(errOperation, msgJobRecord)
	}
	return nil
}

// changes does everything that can be taken back as one.
func (w *jobWork) changes(ctx context.Context) *APIError {
	var renames, trash []int
	for _, i := range jobOrder(w.plan) {
		c := &w.plan.Changes[i]
		switch c.Do {
		case jobRename:
			renames = append(renames, i)
			continue
		case jobTrash:
			trash = append(trash, i)
			continue
		case jobMake:
			continue
		}
		if c.Do == jobMove && len(renames) > 0 {
			if err := w.renames(ctx, renames); err != nil {
				return err
			}
			renames = nil
		}
		if waitWhilePaused(ctx) != nil {
			return apiError(errCancelled, msgCancelled)
		}
		if c.Do == jobFolder {
			if err := makeFolder(c); err != nil {
				return err
			}
		} else if err := moveNoReplace(c.Path, c.To); err != nil {
			c.Failed = "could not be moved"
			return renameError(err)
		}
		if err := w.finished(i); err != nil {
			return err
		}
	}
	if len(renames) > 0 {
		if err := w.renames(ctx, renames); err != nil {
			return err
		}
	}
	for group := range slices.Chunk(trash, trashGroup) {
		if err := w.trash(ctx, group); err != nil {
			return err
		}
	}
	if ctx.Err() != nil {
		return apiError(errCancelled, msgCancelled)
	}
	return nil
}

func (w *jobWork) renames(ctx context.Context, at []int) *APIError {
	if waitWhilePaused(ctx) != nil {
		return apiError(errCancelled, msgCancelled)
	}
	paths, names := make([]string, len(at)), make([]string, len(at))
	for n, i := range at {
		paths[n], names[n] = w.plan.Changes[i].Path, filepath.Base(w.plan.Changes[i].To)
	}
	if _, err := renameAll(paths, names); err != nil {
		return err
	}
	var failure *APIError
	for _, i := range at {
		if err := w.finished(i); err != nil {
			failure = err
		}
	}
	return failure
}

// trash hands one group to gio and then looks once where they all went.
func (w *jobWork) trash(ctx context.Context, group []int) *APIError {
	if waitWhilePaused(ctx) != nil {
		return apiError(errCancelled, msgCancelled)
	}
	args := []string{"trash", "--"}
	want := map[string]bool{}
	for _, i := range group {
		// again, just before it goes: a long job leaves time for a change
		c := &w.plan.Changes[i]
		if now, _, err := stampAt(c.Path); err != nil || now != c.Was || c.Held != (jobHeld{}) && heldIn(c.Path) != c.Held {
			c.Failed = "was changed in the meantime"
			return apiError(errChanged, msgJobChanged)
		}
		args = append(args, c.Path)
		want[c.Path] = true
	}
	before := trashEntryPaths(trashRootsOf(slices.Collect(maps.Keys(want))...))
	// A cancel waits for the group: a gio killed halfway tells nothing.
	timed, stop := gioContext(context.WithValue(context.WithoutCancel(ctx), gioLock{}, w.log))
	defer stop()
	gioErr := gioRunner(timed, args...)
	found := lookInTrash(want, before)
	var all map[string][]string
	var failure *APIError
	for _, i := range group {
		c := &w.plan.Changes[i]
		if _, err := os.Lstat(c.Path); !errors.Is(err, fs.ErrNotExist) {
			c.Failed, failure = "could not be moved to the Trash", apiError(errOperation, msgJobTrash)
			continue
		}
		c.Now = sameAmong(found[c.Path], c.Was, c.Kind)
		if c.Now == "" {
			if all == nil {
				all = lookInTrash(want, nil)
			}
			c.Now = onlyAmong(all[c.Path], c.Was, c.Kind)
		}
		if err := w.finished(i); err != nil {
			failure = err
		}
		if c.Now == "" { // gone, and no undo could bring it back
			failure = apiError(errOperation, msgTrashLost)
		}
	}
	if failure == nil && gioErr != nil {
		failure = apiError(errOperation, msgJobTrash)
	}
	return failure
}

// lookInTrash finds the Trash items that came from one of these paths.
func lookInTrash(want, skip map[string]bool) map[string][]string {
	found := map[string][]string{}
	for _, root := range trashRootsOf(slices.Collect(maps.Keys(want))...) {
		info, err := openTrashInfoDir(root)
		if err != nil {
			continue
		}
		entries, _ := os.ReadDir(root)
		for _, entry := range entries {
			path := filepath.Join(root, entry.Name())
			if skip[path] {
				continue
			}
			if record, ok := readTrashInfoAt(info, entry.Name(), root); ok && want[record.OriginalPath] {
				found[record.OriginalPath] = append(found[record.OriginalPath], path)
			}
		}
		info.Close()
	}
	return found
}

// lostInTrash tells of a file that went to a Trash this program cannot see.
func lostInTrash(c *JobChange) bool { return c.Do == jobTrash && c.Now == "" }

// isIt tells whether the file at path is the one with that stamp, also after
// somebody wrote into it. A plain drive numbers its files anew each time it is
// mounted, and an old number may be another file's then, so there size and date
// decide. The device number changes with every mount and is never asked.
func isIt(path string, was jobStamp) bool {
	now, _, err := stampAt(path)
	if err != nil || was.Ino == 0 {
		return false
	}
	if plainDrive(path) {
		return alike(now, was)
	}
	return now.Ino == was.Ino
}

func alike(now, was jobStamp) bool { return now.Size == was.Size && now.Time == was.Time }

// unchanged is isIt for a file nobody wrote into since. A folder's own stamp
// says little about what is in it.
func unchanged(path string, was jobStamp, folder bool) bool {
	now, _, err := stampAt(path)
	return err == nil && isIt(path, was) && (folder || alike(now, was))
}

func sameAmong(paths []string, was jobStamp, kind Kind) string {
	for _, path := range paths {
		if unchanged(path, was, kind == KindDir) {
			return path
		}
	}
	return ""
}

// onlyAmong is for a file that lies under a name the Trash held before: an Undo set
// that name free while the file was on its way. Of two that look the same it takes none.
func onlyAmong(paths []string, was jobStamp, kind Kind) string {
	at := sameAmong(paths, was, kind)
	if at != "" && sameAmong(paths[slices.Index(paths, at)+1:], was, kind) != "" {
		return ""
	}
	return at
}

func makeFolder(c *JobChange) *APIError {
	parent, err := openDirNoSymlinks(filepath.Dir(c.To))
	if err != nil {
		return apiError(errBadTarget, msgBadFolder)
	}
	defer unix.Close(parent)
	if err := unix.Mkdirat(parent, filepath.Base(c.To), 0o777); err != nil {
		c.Failed = "the folder could not be made"
		return renameError(err)
	}
	c.Made, _, _ = stampAt(c.To)
	return nil
}

// moveNoReplace moves within a disk, through folders pinned against a swap.
func moveNoReplace(from, to string) error {
	source, err := openDirNoSymlinks(filepath.Dir(from))
	if err != nil {
		return err
	}
	defer unix.Close(source)
	target, err := openDirNoSymlinks(filepath.Dir(to))
	if err != nil {
		return err
	}
	defer unix.Close(target)
	return renameNoReplaceAt(source, filepath.Base(from), target, filepath.Base(to))
}

// makes does the new files, each on its own: one that fails is named and the
// others stay, since nothing old was touched.
func (w *jobWork) makes(ctx context.Context) *APIError {
	var first *APIError
	for _, i := range jobOrder(w.plan) {
		c := &w.plan.Changes[i]
		if c.Do != jobMake {
			continue
		}
		if waitWhilePaused(ctx) != nil {
			return apiError(errCancelled, msgCancelled)
		}
		// the file's own thousandths move the job's count within this one file
		own := withProgress(ctx, func(done, total int64) { w.far.at(w.done*1000 + min(999, done*1000/total)) })
		err := makeOne(own, w.plan, c)
		if ctx.Err() != nil && err != nil {
			return apiError(errCancelled, msgCancelled)
		}
		if err == nil {
			err = w.finished(i)
		} else {
			c.Failed = err.Message
			w.done++
			w.far.at(w.done * 1000)
		}
		if first == nil {
			first = err
		}
	}
	// some made and some not is a finished job, the record names the others
	if slices.ContainsFunc(w.plan.Changes, func(c JobChange) bool { return c.Done }) {
		return nil
	}
	return first
}

func makeOne(ctx context.Context, plan *JobPlan, c *JobChange) *APIError {
	if _, err := os.Lstat(c.To); !errors.Is(err, fs.ErrNotExist) {
		return apiError(errExists, msgExists)
	}
	landed, apiErr := makeSmaller(ctx, *c)
	if apiErr != nil {
		return apiErr
	}
	// Only a new file of our own beside the planned name is ever taken for it.
	made, mode, err := stampAt(landed)
	if err != nil || mode != unix.S_IFREG || filepath.Dir(landed) != filepath.Dir(c.To) || made.Ino == c.Was.Ino ||
		slices.ContainsFunc(plan.Changes, func(other JobChange) bool { return other.Path == landed }) {
		return apiError(errOperation, msgCannotMake)
	}
	if c.Most > 0 && made.Size > c.Most {
		_, _ = trashEntry(context.WithoutCancel(ctx), landed)
		return apiError(errOperation, msgCannotMake)
	}
	c.To, c.Made = landed, made
	return nil
}

// backJob puts a job back, as far as that can be done without losing anything
// the person did since. It can be tried again.
func backJob(ctx context.Context, id string) (JobPlan, *APIError) {
	log, lockErr := lockJob(id)
	if lockErr != nil {
		return JobPlan{}, lockErr
	}
	defer log.Close()
	plan, loadErr := loadPlan(id)
	if loadErr != nil {
		return JobPlan{}, loadErr
	}
	if plan.State != jobDone && plan.State != jobRunning {
		return *plan, apiError(errJobGone, msgJobGone)
	}
	if slices.ContainsFunc(plan.Changes, func(c JobChange) bool { return !inReach(plan, &c) }) {
		return *plan, apiError(errBadRequest, msgJobRefused)
	}
	if plan.State == jobRunning {
		recoverDone(plan, true)
	}
	before := jobPlaces(plan)
	left := undo(ctx, plan)
	followChosen(plan, before)
	plan.State = jobBack
	if left > 0 {
		plan.State = jobDone
	}
	if savePlan(plan) != nil {
		return *plan, apiError(errOperation, msgJobRecord)
	}
	if ctx.Err() != nil && left > 0 {
		return *plan, apiError(errCancelled, msgCancelled)
	}
	if left > 0 {
		return *plan, apiError(errChanged, msgJobStayed)
	}
	return *plan, nil
}

// recoverDone finds the changes that happened without a line in the log: a
// file that is where it was to go, and not where it was.
func recoverDone(plan *JobPlan, killed bool) {
	want := map[string]bool{}
	for _, c := range plan.Changes {
		if _, err := os.Lstat(c.Path); c.Do == jobTrash && !c.Done && errors.Is(err, fs.ErrNotExist) {
			want[c.Path] = true
		}
	}
	var trashed map[string][]string
	if len(want) > 0 {
		trashed = lookInTrash(want, nil)
	}
	for i := range plan.Changes {
		c := &plan.Changes[i]
		if c.Done {
			continue
		}
		switch c.Do {
		case jobRename, jobMove:
			if isBack(c, c.To) {
				continue
			}
			if isIt(c.To, c.Was) {
				c.Done = true
				continue
			}
			if aside := steppedAside(c); aside != "" {
				c.Done, c.Now = true, aside
			}
		case jobTrash:
			if at := sameAmong(trashed[c.Path], c.Was, c.Kind); at != "" {
				c.Done, c.Now = true, at
			}
		case jobFolder:
			// only an empty one is ever removed
			if info, err := os.Lstat(c.To); killed && err == nil && info.IsDir() {
				c.Done = true
			}
		case jobMake:
			// The name was free when the job began, so a file from after that is
			// the copy, made just before the kill.
			var at unix.Stat_t
			if killed && unix.Lstat(c.To, &at) == nil && at.Mode&unix.S_IFMT == unix.S_IFREG && at.Ctim.Sec >= plan.Applied &&
				(c.Most == 0 || at.Size <= c.Most) {
				c.Made, _, _ = stampAt(c.To)
				c.Done = true
			}
		}
	}
}

// isBack tells whether a file is under its old name, though the job was to put
// it at. On a plain drive another file of the job can have the same size and
// date and stand there now, so it counts only when at is empty.
func isBack(c *JobChange, at string) bool {
	return isIt(c.Path, c.Was) && (!plainDrive(c.Path) || !isIt(at, c.Was))
}

// steppedAside finds a file that a ring of new names put aside for a moment and
// that was left there by a kill, on the way there or back. Of two that look the
// same it takes neither: a wrong name is worse than one left to the person.
func steppedAside(c *JobChange) (aside string) {
	entries, _ := os.ReadDir(filepath.Dir(c.Path))
	for _, entry := range entries {
		at := filepath.Join(filepath.Dir(c.Path), entry.Name())
		if !strings.HasPrefix(entry.Name(), ".ryofiles-name-") || !isIt(at, c.Was) {
			continue
		}
		if aside != "" {
			return ""
		}
		aside = at
	}
	return aside
}

// undo takes back the done changes, newest first, and answers how many stay.
// What stays says why in Failed and keeps Done.
func undo(ctx context.Context, plan *JobPlan) (left int) {
	order := jobOrder(plan)
	slices.Reverse(order)
	far := progressOf(ctx)
	var total, done int64
	for _, c := range plan.Changes {
		if c.Done {
			total++
		}
	}
	far.total.Store(total * 1000)
	back := func(c *JobChange) {
		c.Done, c.Back, c.Failed, c.Now = false, true, "", ""
		done++
		far.at(done * 1000)
	}
	var renames []*JobChange
	var trashed map[string][]string
	want := map[string]bool{}
	for _, c := range plan.Changes {
		if c.Done && c.Do == jobTrash {
			want[c.Path] = true
		}
	}
	if len(want) > 0 {
		trashed = lookInTrash(want, nil)
	}
	renamed := func() {
		renameBack(ctx, renames, back)
		renames = nil
	}
	for _, i := range order {
		c := &plan.Changes[i]
		if !c.Done {
			continue
		}
		if waitWhilePaused(ctx) != nil {
			break
		}
		// a file under its old name is back already, from a try that was cut off
		if c.Path != "" && c.Do != jobMake {
			at := c.To
			if c.Do == jobTrash {
				at = c.Now
			}
			if isBack(c, at) {
				back(c)
				continue
			}
		}
		if c.Do == jobRename {
			if !isIt(c.To, c.Was) {
				if aside := steppedAside(c); aside != "" {
					c.Now = aside
				}
			}
			renames = append(renames, c)
			continue
		}
		if c.Do == jobFolder && len(renames) > 0 {
			renamed()
		}
		why := ""
		switch c.Do {
		case jobMake:
			why = unmake(ctx, c)
		case jobTrash:
			why = untrash(ctx, c, trashed[c.Path])
		case jobMove:
			why = unmove(c)
		case jobFolder:
			why = unfolder(c)
		}
		if why == "" {
			back(c)
		} else {
			c.Failed = why
		}
	}
	if len(renames) > 0 && ctx.Err() == nil {
		renamed()
	}
	for _, c := range plan.Changes {
		if c.Done {
			left++
		}
	}
	return left
}

// there tells why the file a change left behind cannot be taken back.
func there(c *JobChange, at string) string {
	info, err := os.Lstat(at)
	switch {
	case err != nil || !realFolder(filepath.Dir(at)):
		return "is not there any more"
	case info.IsDir() != (c.Kind == KindDir):
		return "something else has that name now"
	case movedAside(c, at):
		return "was given another name since"
	case !stillOurs(c, at):
		return "was changed since, so it stays"
	case !realFolder(filepath.Dir(c.Path)):
		return "the folder it was in is gone"
	}
	return ""
}

// stillOurs tells whether at is the file the job moved. Many editors save into a
// new file, which looks the same as another file put there: both stay. One that
// was copied away and back has another number, so size and date do too.
func stillOurs(c *JobChange, at string) bool {
	now, _, err := stampAt(at)
	return err == nil && (isIt(at, c.Was) || alike(now, c.Was))
}

// movedAside tells that another file has the new name and ours still lies
// beside it: the person shuffled them.
func movedAside(c *JobChange, at string) bool {
	if isIt(at, c.Was) {
		return false
	}
	entries, _ := os.ReadDir(filepath.Dir(at))
	for _, entry := range entries {
		if isIt(filepath.Join(filepath.Dir(at), entry.Name()), c.Was) && !strings.HasSuffix(entry.Name(), "~") {
			return true
		}
	}
	return false
}

// renameBack gives the old names back together, so chains and rings work.
func renameBack(ctx context.Context, renames []*JobChange, back func(*JobChange)) {
	at := func(c *JobChange) string {
		if c.Now != "" {
			return c.Now
		}
		return c.To
	}
	moving := map[string]*JobChange{}
	for _, c := range renames {
		if why := there(c, at(c)); why != "" {
			c.Failed = why
		} else {
			moving[at(c)] = c
		}
	}
	// One whose old name is taken stays, and then so does one that waits for it.
	for again := true; again; {
		again = false
		for from, c := range moving {
			if _, err := os.Lstat(c.Path); !errors.Is(err, fs.ErrNotExist) && moving[c.Path] == nil {
				c.Failed = "its old name is taken"
				delete(moving, from)
				again = true
			}
		}
	}
	var paths, names []string
	var going []*JobChange
	for _, c := range renames {
		if moving[at(c)] == c {
			paths, names, going = append(paths, at(c)), append(names, filepath.Base(c.Path)), append(going, c)
		}
	}
	if len(going) == 0 {
		return
	}
	if _, err := renameMany(paths, names); err != nil {
		for _, c := range going {
			c.Failed = "could not be renamed back"
		}
		return
	}
	for _, c := range going {
		back(c)
	}
}

func unmove(c *JobChange) string {
	if why := there(c, c.To); why != "" {
		return why
	}
	if err := moveNoReplace(c.To, c.Path); errors.Is(err, unix.EEXIST) {
		return "its old name is taken"
	} else if err != nil {
		return "could not be moved back"
	}
	return ""
}

func untrash(ctx context.Context, c *JobChange, found []string) string {
	if _, err := os.Lstat(c.Path); !errors.Is(err, fs.ErrNotExist) {
		return "something else has its name now"
	}
	at := sameAmong(append([]string{c.Now}, found...), c.Was, c.Kind)
	if at == "" || !slices.Contains(found, at) {
		return "is not in the Trash any more, or not in one Ryofiles can look into"
	}
	if !realFolder(filepath.Dir(c.Path)) {
		return "the folder it was in is gone"
	}
	if _, err := restoreTrashItem(context.WithoutCancel(ctx), at, conflictRefuse); err != nil {
		return "could not be brought back from the Trash"
	}
	return ""
}

// unmake sends a made file to the Trash, if it is still the one that was made.
func unmake(ctx context.Context, c *JobChange) string {
	_, _, err := stampAt(c.To)
	if errors.Is(err, unix.ENOENT) {
		return ""
	}
	if err != nil || !unchanged(c.To, c.Made, false) || !realFolder(filepath.Dir(c.To)) {
		return "was changed since, so it stays"
	}
	if _, err := trashEntry(context.WithoutCancel(ctx), c.To); err != nil {
		return "could not be moved to the Trash"
	}
	if _, err := os.Lstat(c.To); !errors.Is(err, fs.ErrNotExist) {
		return "could not be moved to the Trash"
	}
	return ""
}

// unfolder removes a folder the job made, only while it is empty.
func unfolder(c *JobChange) string {
	now, mode, err := stampAt(c.To)
	if errors.Is(err, unix.ENOENT) {
		return ""
	}
	if err != nil || mode != unix.S_IFDIR || !plainDrive(c.To) && c.Made.Ino != 0 && now.Ino != c.Made.Ino || !realFolder(filepath.Dir(c.To)) {
		return "something else has that name now"
	}
	parent, err := openDirNoSymlinks(filepath.Dir(c.To))
	if err != nil {
		return "could not be removed"
	}
	defer unix.Close(parent)
	if unix.Unlinkat(parent, filepath.Base(c.To), unix.AT_REMOVEDIR) != nil {
		return "has something in it now"
	}
	return ""
}

// dropJob forgets a plan that was not applied. A record of something done is
// never dropped.
func dropJob(id string) {
	if plan, err := loadPlan(id); err == nil && plan.Asks != "" {
		_ = answerDocuments(id, false)
		return
	}
	log, err := lockJob(id)
	if err != nil {
		return
	}
	defer log.Close()
	plan, err := loadPlan(id)
	if err != nil || plan.State != jobPlanned || slices.ContainsFunc(plan.Changes, func(c JobChange) bool { return c.Done }) {
		return
	}
	if dir, dirErr := jobsDir(); dirErr == nil {
		removeJob(dir, id)
	}
}
