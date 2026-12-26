// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The window's side of a plan: hearing that one of its own changed, drawing it,
// putting it back and doing it again.

package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

const viewMarks = 5000

// ── Watching ──

type jobEvent struct {
	ID    int    `json:"id"`
	Event string `json:"event"`
	Job   string `json:"job"`
	State string `json:"state"`
	Old   bool   `json:"old,omitempty"` // from before this backend, the window may know it
}

// jobsSeen remembers each plan's state, so that only the file an event names is
// read, and a plan of another window only once.
type jobsSeen struct {
	mu     sync.Mutex
	dir    string
	window string
	states map[string]string // id to state, "" for another window's
	emit   func(jobEvent)
	old    bool // the plans that were there are being read
}

const otherWindow = ""

func (s *jobsSeen) look(id string) {
	state, known := s.states[id]
	if known && state == otherWindow {
		return
	}
	plan, err := readPlan(s.dir, id)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		delete(s.states, id)
		if known {
			s.emit(jobEvent{Event: "job", Job: id, State: "gone"})
		}
	case err != nil:
		// a file that is no plan says nothing
	case plan.Window != s.window:
		s.states[id] = otherWindow
	case plan.State == jobPlanned && plan.Applied != 0:
		// refused at the yes, or taken back halfway: nothing is left to decide
		s.states[id] = otherWindow
		if known {
			s.emit(jobEvent{Event: "job", Job: id, State: "gone"})
		}
	case s.old && plan.Again && plan.State == jobPlanned:
		// the backend that Redo was pressed in died before it began: no yes comes for it
		dropJob(id)
		s.states[id] = otherWindow
	case plan.State != state && slices.Contains([]string{jobPlanned, jobRunning, jobDone, jobBack}, plan.State):
		s.states[id] = plan.State
		s.emit(jobEvent{Event: "job", Job: id, State: plan.State, Old: s.old})
	}
}

// changed takes the names one event of the folder told of. None, or as many as
// are told at most, means some may be missing.
func (s *jobsSeen) changed(names []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lookAt(names)
}

func (s *jobsSeen) lookAt(names []string) {
	if len(names) == 0 || len(names) >= maxWatchNames {
		for id := range s.states {
			s.look(id)
		}
		entries, _ := os.ReadDir(s.dir)
		names = nil
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
	}
	for _, name := range names {
		if id, ok := strings.CutSuffix(name, ".json"); ok && jobIDPattern.MatchString(id) {
			s.look(id)
		}
	}
}

// watchJobs tells of the plans that carry this window's token. Without a jobs
// folder there is nothing to tell. again: the window had a backend before. The plans
// that are there are told as old ones, for it to take those it never heard of, and
// that before it can ask for the open ones: what changes after its answer is told.
func watchJobs(window string, again bool, emit func(jobEvent)) *dirWatcher {
	dir, err := jobsDir()
	seen := &jobsSeen{dir: dir, window: window, states: map[string]string{}, emit: emit}
	seen.mu.Lock()
	defer seen.mu.Unlock()
	w := newDirWatcher(func(ev dirEvent) { seen.changed(ev.Names) })
	if err == nil {
		_, _ = w.watch(dir)
	}
	if again {
		seen.old = true
		seen.lookAt(nil)
		seen.old = false
	}
	return w
}

// ── Drawing ──

type JobMark struct {
	Path  string `json:"path"`
	Do    string `json:"do"`
	Name  string `json:"name"`
	Into  string `json:"into"`
	IsNew bool   `json:"isNew"`
	Note  string `json:"note"`
	Like  string `json:"like"`
}

// JobView is a plan as the window draws it on its files. Names are as they are:
// the window escapes them.
type JobView struct {
	ID     string    `json:"id"`
	State  string    `json:"state"`
	Tool   string    `json:"tool"`
	Says   string    `json:"says"`
	Yes    string    `json:"yes"`
	Folder string    `json:"folder"`
	Total  int       `json:"total"`
	Frees  int64     `json:"frees"`
	Marks  []JobMark `json:"marks"`
	Stays  []string  `json:"stays"`
	Left   int       `json:"left"`
	Drawn  bool      `json:"drawn"`
}

// windowPlan is a plan this window asked for, and no other.
func windowPlan(id string) (*JobPlan, *APIError) {
	plan, err := loadPlan(id)
	if err == nil && plan.Window != windowToken {
		return nil, apiError(errJobGone, msgJobGone)
	}
	return plan, err
}

// jobView answers with what is planned, and once it is done with what was.
func jobView(id string) (any, *APIError) {
	plan, err := windowPlan(id)
	if err != nil {
		return nil, err
	}
	if plan.State == jobPlanned && plan.Applied != 0 {
		return nil, apiError(errJobGone, msgJobGone) // refused at the yes
	}
	made := map[string]bool{}
	for _, c := range plan.Changes {
		if c.Do == jobFolder {
			made[c.To] = true
		}
	}
	state := plan.State
	if state == jobRunning {
		// nobody holds its lock: it was killed, or could not put everything back
		if log, err := lockJob(id); err == nil {
			log.Close()
			state = "halted"
		}
	}
	view := JobView{ID: plan.ID, State: state, Tool: plan.Tool, Says: plan.Says, Yes: plan.Yes, Folder: plan.Folder,
		Frees: plan.Frees, Marks: []JobMark{}, Stays: []string{}, Left: len(plan.Left), Drawn: plan.Drawn}
	stays := map[string]bool{}
	for _, c := range plan.Changes {
		if c.Do == jobFolder || plan.State == jobDone && !c.Done {
			continue
		}
		view.Total++
		// nothing outside the plan's folder is named to the window
		if len(view.Marks) == viewMarks || !within(c.Path, plan.Folder) {
			continue
		}
		mark := JobMark{Path: c.Path, Do: c.Do, Note: c.Why}
		if c.Like != "" {
			if !within(c.Like, plan.Folder) {
				mark.Note = ""
			} else if mark.Like = c.Like; !stays[c.Like] {
				stays[c.Like] = true
				view.Stays = append(view.Stays, c.Like)
			}
		}
		switch c.Do {
		case jobRename, jobMake:
			mark.Name = filepath.Base(c.To)
			if c.Do == jobMake && c.Most > 0 {
				mark.Note = mostWords(c.Most)
			}
		case jobMove:
			if name := filepath.Base(c.To); name != filepath.Base(c.Path) {
				mark.Name = name
			}
			to := filepath.Dir(c.To)
			if into, err := filepath.Rel(plan.Folder, to); err == nil && into != "." {
				mark.Into = into
			}
			mark.IsNew = made[to]
		}
		view.Marks = append(view.Marks, mark)
	}
	return view, nil
}

// ── Back, and again ──

// UndoResult answers jobUndo. Undone counts the files that are back.
type UndoResult struct {
	OK     bool   `json:"ok"`
	Code   string `json:"code"`
	Said   string `json:"said"`
	Undone int    `json:"undone"`
}

// AgainResult answers jobAgain. ID is the new plan's, when something was done.
type AgainResult struct {
	OK   bool   `json:"ok"`
	Code string `json:"code"`
	Said string `json:"said"`
	ID   string `json:"id"`
}

func jobUndo(ctx context.Context, id string) (any, *APIError) {
	if _, err := windowPlan(id); err != nil {
		return UndoResult{Code: "gone", Said: "There is nothing to put back"}, nil
	}
	result, undone := undoJob(ctx, id)
	return UndoResult{OK: result.OK, Code: result.Code, Said: result.Said, Undone: undone}, nil
}

const saidChanged = "The files are not as they were. Nothing was done"

// jobAgain does a job that was put back once more, as a new plan. Pressing Redo
// is the person's yes, and it holds only for the same files.
func jobAgain(ctx context.Context, id string) (any, *APIError) {
	gone := AgainResult{Code: "gone", Said: "There is nothing to do again"}
	if _, err := windowPlan(id); err != nil {
		return gone, nil
	}
	log, lockErr := lockJob(id)
	if lockErr != nil {
		return AgainResult{Code: "failed", Said: lockErr.Message}, nil
	}
	defer log.Close()
	old, loadErr := windowPlan(id)
	if loadErr != nil || old.State != jobBack {
		return gone, nil
	}
	plan := *old
	// only what was done and put back: a copy one stopped is not made after all
	plan.Applied, plan.Changes = 0, slices.DeleteFunc(slices.Clone(old.Changes), func(c JobChange) bool { return !c.Back })
	for i := range plan.Changes {
		c := &plan.Changes[i]
		if !sameAsPlanned(c) {
			return AgainResult{Code: "stale", Said: saidChanged}, nil
		}
		c.Was, c.Held, c.LikeWas, c.Made = jobStamp{}, jobHeld{}, jobStamp{}, jobStamp{}
		c.Done, c.Back, c.Now, c.Failed = false, false, "", ""
	}
	plan.Again = true
	if newPlan(&plan) != nil {
		return AgainResult{Code: "failed", Said: msgJobRefused}, nil
	}
	done, err := applyJob(ctx, plan.ID)
	if err != nil {
		result := refusal(&done, err)
		if result.Undo == "" {
			dropJob(plan.ID) // a spent plan is not one to draw
		}
		return AgainResult{Code: result.Code, Said: result.Said, ID: result.Undo}, nil
	}
	return AgainResult{OK: true, Said: saidDone(&done), ID: plan.ID}, nil
}

// sameAsPlanned tells whether the files of a change are still the ones it was
// first planned with.
func sameAsPlanned(c *JobChange) bool {
	return (c.Path == "" || unchanged(c.Path, c.Was, c.Kind == KindDir)) &&
		(c.Held == (jobHeld{}) || heldIn(c.Path) == c.Held) &&
		(c.Like == "" || unchanged(c.Like, c.LikeWas, false))
}
