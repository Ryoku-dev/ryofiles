// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The tools a helper may call. They look or plan; none changes a file.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

type jobTool struct {
	name, title, says string
	schema            map[string]any
	run               func(ctx context.Context, here jobHere, raw json.RawMessage) (jobAnswer, error)
}

// jobAnswer is what a tool says: words for the model, and for the person a plan
// (not yet numbered, run keeps it) or things to show.
type jobAnswer struct {
	Text string
	Plan *JobPlan
	Show *JobShow
}

type JobShow struct {
	Title string        `json:"title"`
	Items []JobShowItem `json:"items"`
}

type JobShowItem struct {
	Label  string `json:"label"`
	Detail string `json:"detail"`
	Target string `json:"target"` // for `ask open`, as placeName writes it
}

var jobTools = []jobTool{lookTool, findTool, renameTool, smallerTool, sortTool, spaceTool, trashTool}

const jobFilesSay = "Which files, when not all are meant: pictures, films, documents, patterns like *.jpg, names, or whole paths"

const (
	planRows  = 50
	showItems = 20
)

// The schema helpers keep a tool's list of arguments short to write.
func object(properties map[string]any) map[string]any {
	return map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
}
func text(says string) map[string]any {
	return map[string]any{"type": "string", "description": says}
}
func list(of, says string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": of}, "description": says}
}
func choice(says string, of ...string) map[string]any {
	return map[string]any{"type": "string", "enum": of, "description": says}
}

// misfit says which argument is wrong, not what Go thinks of it.
func misfit(err error) error {
	var wrong *json.UnmarshalTypeError
	if errors.As(err, &wrong) && wrong.Field != "" {
		return fmt.Errorf("%s cannot be a %s", wrong.Field, wrong.Value)
	}
	return errors.New("the arguments do not fit")
}

// runTool calls one tool and keeps the plan it made.
func runTool(ctx context.Context, here jobHere, name string, raw json.RawMessage) (jobAnswer, error) {
	at := slices.IndexFunc(jobTools, func(t jobTool) bool { return t.name == name })
	if at < 0 {
		return jobAnswer{}, fmt.Errorf("there is no tool %q", name)
	}
	tool := jobTools[at]
	if len(raw) == 0 || string(raw) == "null" {
		raw = json.RawMessage("{}")
	}
	var given map[string]json.RawMessage
	if err := json.Unmarshal(raw, &given); err != nil {
		return jobAnswer{}, errors.New("the arguments are not a JSON object")
	}
	// small models make up arguments, and a dropped one changes what is asked
	known, _ := tool.schema["properties"].(map[string]any)
	for _, key := range slices.Sorted(maps.Keys(given)) {
		if _, ok := known[key]; !ok {
			return jobAnswer{}, fmt.Errorf("%s has no argument %q. It takes: %s", name, key, strings.Join(slices.Sorted(maps.Keys(known)), ", "))
		}
		// they also say one word where a list is wanted, and 10 as "10"
		kind, _ := known[key].(map[string]any)["type"].(string)
		value, word := bytes.TrimSpace(given[key]), ""
		switch isWord := json.Unmarshal(value, &word) == nil && value[0] == '"'; {
		case kind == "array" && isWord && word == "":
			given[key] = json.RawMessage("[]")
		case kind == "array" && isWord:
			given[key] = slices.Concat([]byte("["), value, []byte("]"))
		case (kind == "integer" || kind == "number") && isWord:
			if json.Valid([]byte(word)) {
				given[key] = json.RawMessage(word)
			}
		case kind == "boolean" && (word == "true" || word == "false"):
			given[key] = json.RawMessage(word)
		}
	}
	raw, _ = json.Marshal(given)
	answer, err := tool.run(ctx, here, raw)
	if err != nil {
		return jobAnswer{}, nameless(err)
	}
	if show := answer.Show; show != nil {
		show.Items = show.Items[:min(showItems, len(show.Items))]
		// here for every tool: a whole path would tell a model the account's name
		for i := range show.Items {
			show.Items[i].Target = (jobHere{}).place("", show.Items[i].Target) // openTarget reads it so
		}
	}
	if plan := answer.Plan; plan != nil && plan.Asks == "" {
		if len(plan.Changes) == 0 {
			if why := lockedWhy(plan.Folder); why != "" {
				return jobAnswer{}, plainWhy(why)
			}
			// this is said as it stands: the reason of each file, or that there was none
			if left := leftText(plan, func(path string) string { return here.place(plan.Folder, path) }); left != "" {
				return jobAnswer{}, plainWhy(left)
			}
			return jobAnswer{}, plainWhy(map[string]string{"files_rename": "There is no file here to rename.", "files_sort": "There is no file here to sort.",
				"files_smaller": "There is no file here to make smaller.", "files_trash": "There is nothing like that here to throw away."}[tool.name])
		}
		if err := mayChange(plan); err != nil {
			return jobAnswer{}, err
		}
		if plan.Yes == "" {
			plan.Yes = map[string]string{jobRename: "Rename", jobMove: "Move", jobFolder: "Move", jobMake: "Make smaller", jobTrash: "Move to Trash"}[plan.Changes[0].Do]
		}
		plan.Window, plan.Drawn = here.Window, drawnHere(plan, here)
		sayWhere(plan, here.open())
		if err := newPlan(plan); err != nil {
			return jobAnswer{}, err
		}
		answer.Text = planText(plan, here)
	}
	return answer, nil
}

// plainWhy is a reason for the person, not a mistake of the model.
type plainWhy string

func (w plainWhy) Error() string { return string(w) }

// mayChange refuses a plan that goes into a folder that is locked: a yes that
// cannot be kept is not asked for.
func mayChange(plan *JobPlan) error {
	seen := map[string]bool{}
	for _, c := range plan.Changes {
		for _, path := range []string{c.Path, c.To} {
			dir := filepath.Dir(path)
			if path == "" || path == c.Path && c.Do == jobMake || seen[dir] {
				continue
			}
			seen[dir] = true
			if why := lockedWhy(dir); why != "" {
				return plainWhy(why)
			}
		}
	}
	return nil
}

// lockedWhy says that nothing can be changed in a folder, or "" when it can.
func lockedWhy(dir string) string {
	switch unix.Access(dir, unix.W_OK|unix.X_OK) {
	case unix.EACCES, unix.EPERM:
		return fmt.Sprintf("You may not change anything in %q.", placeName(dir))
	case unix.EROFS:
		return fmt.Sprintf("%q can only be read, nothing can be changed there.", placeName(dir))
	}
	return ""
}

const theseAreIn = "These files are in "

// sayWhere notes when a plan works outside the folder the person has open.
func sayWhere(plan *JobPlan, open string) {
	beside, outside := false, false // of the plan's folder, of the open one
	for _, c := range plan.Changes {
		if c.Path != "" {
			beside = beside || !within(c.Path, plan.Folder)
			outside = outside || !within(c.Path, open)
		}
	}
	switch {
	case plan.Away && !beside && plan.Drawn:
		plan.Notes = append(plan.Notes, fmt.Sprintf(theseAreIn+"%q", shownName(plan.Folder)))
	case plan.Away && !beside:
		plan.Notes = append(plan.Notes, fmt.Sprintf(theseAreIn+"%q, not in the folder you have open", shownName(plan.Folder)))
	case outside:
		plan.Away = true
		plan.Notes = append(plan.Notes, "Not all of this is in the folder you have open")
	}
}

// drawnHere decides the one place a plan is shown in: the window, when it can
// show every file of it, else the bubble, which lists it. The window goes to the
// plan's folder for that, but not to the home folder, which it may show as the
// Home page without files.
func drawnHere(plan *JobPlan, here jobHere) bool {
	return here.Draws && len(plan.Changes) <= viewMarks && (plan.Folder == here.open() || plan.Folder != realHome()) &&
		!slices.ContainsFunc(plan.Changes, func(c JobChange) bool { return c.Path != "" && !within(c.Path, plan.Folder) })
}

// fit makes words the Helper's engine takes, which drops a whole answer for one
// that is too long: one line, at most n characters. The middle goes, so a name
// keeps its ending.
func fit(words string, n int) string {
	words = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, words)
	all := []rune(words)
	if len(all) <= n {
		return words
	}
	head := (n - 1) / 2
	return string(all[:head]) + "…" + string(all[len(all)-(n-1-head):])
}

const targetMost = 1024

// showView keeps what `ask open` can be given back as it is: a path that is too
// long or does not fit on one line is left out.
func showView(show *JobShow) *JobShow {
	view := &JobShow{Title: fit(show.Title, 80), Items: []JobShowItem{}}
	for _, item := range show.Items {
		if utf8.ValidString(item.Target) && utf8.RuneCountInString(item.Target) <= targetMost && fit(item.Target, targetMost) == item.Target {
			view.Items = append(view.Items, JobShowItem{Label: fit(item.Label, 200), Detail: fit(item.Detail, 200), Target: item.Target})
		}
	}
	return view
}

// mostWords is the size a smaller copy keeps under.
func mostWords(most int64) string { return fmt.Sprintf("at most %.3g MB", float64(most)/1e6) }

// oneLine keeps a file name on its own line, whatever it holds.
func oneLine(name string) string {
	if strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) && r != ' ' }) {
		return strconv.Quote(name)
	}
	return name
}

// row is one change as the person knows it.
func row(plan *JobPlan, c JobChange) (label, to string) {
	if label = filepath.Base(c.Path); c.Path != "" && filepath.Dir(c.Path) != plan.Folder {
		label = seenFrom(plan.Folder, c.Path)
	}
	switch c.Do {
	case jobFolder:
		label, to = filepath.Base(c.To), "new folder"
	case jobRename:
		to = filepath.Base(c.To)
	case jobMove:
		to, _ = filepath.Rel(plan.Folder, c.To)
	case jobTrash:
		// what stays behind, or what a folder holds
		if to = "Trash"; c.Why != "" {
			to += ", " + c.Why
		}
	case jobMake:
		to = filepath.Base(c.To)
		if c.Most > 0 {
			to += ", " + mostWords(c.Most)
		}
	}
	return oneLine(label), oneLine(to)
}

// leftText groups what stays by why, with a few names for each.
func leftText(plan *JobPlan, name func(path string) string) string {
	var order []string
	names := map[string][]string{}
	for _, left := range plan.Left {
		if names[left.Why] == nil {
			order = append(order, left.Why)
		}
		names[left.Why] = append(names[left.Why], oneLine(name(left.Path)))
	}
	var lines []string
	for _, why := range order {
		group := names[why]
		some := strings.Join(group[:min(3, len(group))], ", ")
		if len(group) > 3 {
			some += ", ..."
		}
		lines = append(lines, fmt.Sprintf("Left alone, %s: %d (%s)", why, len(group), some))
	}
	return strings.Join(lines, "\n")
}

// noteFile stands for a file in a note. The person reads its name there, the model
// the name that leads back to it. No path holds the sign around it.
func noteFile(path string) string { return "\x00" + path + "\x00" }

// noteText is a note with its files named by name.
func noteText(note string, name func(path string) string) string {
	parts := strings.Split(note, "\x00")
	for i := 1; i < len(parts); i += 2 {
		parts[i] = oneLine(name(parts[i]))
	}
	return strings.Join(parts, "")
}

// planText is what a model reads. Every file has a name in it that leads back to
// that file alone. It is short whatever the size of the plan: every word of it
// is paid for.
func planText(plan *JobPlan, here jobHere) string {
	lines := []string{"Plan " + plan.ID + ": " + plan.Says}
	for _, note := range plan.Notes {
		note = noteText(note, func(path string) string { return here.place(plan.Folder, path) })
		lines = append(lines, "Note: "+strings.Replace(note, theseAreIn+strconv.Quote(shownName(plan.Folder)), theseAreIn+strconv.Quote(here.place(plan.Folder, plan.Folder)), 1))
	}
	for _, c := range plan.Changes[:min(8, len(plan.Changes))] {
		label, to := row(plan, c)
		if c.Path != "" {
			label = oneLine(here.place(plan.Folder, c.Path))
		}
		switch c.Do {
		case jobFolder:
			label = oneLine(here.place(plan.Folder, c.To))
		case jobTrash:
			if c.Like != "" {
				to = "Trash, " + sameAs + oneLine(here.place(plan.Folder, c.Like))
			}
		default:
			if to = oneLine(here.place(plan.Folder, c.To)); c.Most > 0 {
				to += ", " + mostWords(c.Most)
			}
		}
		lines = append(lines, label+" -> "+to)
	}
	if more := len(plan.Changes) - 8; more > 0 {
		lines = append(lines, fmt.Sprintf("and %d more", more))
	}
	if left := leftText(plan, func(path string) string { return here.place(plan.Folder, path) }); left != "" {
		lines = append(lines, left)
	}
	lines = append(lines, "Nothing has changed yet. The person sees this plan and decides.")
	return strings.Join(lines, "\n")
}

// planView is the plan as the Helper's bubble and the window take it.
func planView(plan *JobPlan) map[string]any {
	rows := []map[string]string{}
	for _, c := range plan.Changes[:min(planRows, len(plan.Changes))] {
		label, to := row(plan, c)
		rows = append(rows, map[string]string{"label": fit(label, 200), "from": "", "to": fit(to, 200)})
	}
	var notes []string
	for _, note := range plan.Notes {
		notes = append(notes, noteText(note, func(path string) string { return fit(shownName(path), 60) }))
	}
	n := 0
	for _, left := range plan.Left {
		if left.Why != leftFolder { // nobody asked for the folders
			n++
		}
	}
	if n == 1 {
		notes = append(notes, "1 item stays as it is")
	} else if n > 1 {
		notes = append(notes, fmt.Sprintf("%d items stay as they are", n))
	}
	note := ""
	for _, one := range notes {
		// whole sentences only: one that does not fit is left out
		next := strings.TrimSpace(note + " " + fit(one, 299) + ".")
		if utf8.RuneCountInString(next) <= 300 {
			note = next
		}
	}
	// "drawn" tells the bubble to show no rows; without any it takes no plan that is not drawn
	return map[string]any{"id": plan.ID, "title": fit(plan.Says, 80), "yes": fit(plan.Yes, 24),
		"rows": rows, "total": len(plan.Changes), "note": note, "drawn": plan.Drawn || plan.Asks != ""}
}

// nameless takes the account's name out of an error that holds a whole path: the
// home folder, and the folder of the account on a drive or in an older home. A
// path that only holds the same words further on keeps them.
func nameless(err error) error {
	said := err.Error()
	for _, name := range accountNames() {
		above := regexp.MustCompile(`(?i)(/(?:home|media|mnt|users|mail)/)` + regexp.QuoteMeta(name) + `((?:@[\w.-]+)?(?:[^\w.@-]|$))`)
		home := regexp.MustCompile(`(^|[^\w~./-])` + regexp.QuoteMeta(realHome()) + `([^\w.-]|$)`)
		for range 2 { // two in a row share a slash
			said = above.ReplaceAllString(home.ReplaceAllString(said, "${1}~${2}"), "${1}~${2}")
		}
	}
	if said == err.Error() {
		return err // what it wraps is still asked for
	}
	return errors.New(said)
}

func structured(answer jobAnswer) map[string]any {
	switch {
	case answer.Plan != nil:
		return map[string]any{"plan": planView(answer.Plan)}
	case answer.Show != nil:
		return map[string]any{"show": showView(answer.Show)}
	}
	return nil
}
