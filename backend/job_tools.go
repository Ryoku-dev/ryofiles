// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The tools a helper may call. They look or plan; none changes a file.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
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

const jobFilesSay = "Names in the folder, patterns like *.jpg, or whole paths"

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
	}
	answer, err := tool.run(ctx, here, raw)
	if err != nil {
		return jobAnswer{}, err
	}
	if show := answer.Show; show != nil {
		show.Items = show.Items[:min(showItems, len(show.Items))]
		// here for every tool: a whole path would tell a model the account's name
		for i := range show.Items {
			show.Items[i].Target = placeName(show.Items[i].Target)
		}
	}
	if plan := answer.Plan; plan != nil && plan.Asks == "" {
		if len(plan.Changes) == 0 {
			return jobAnswer{}, errors.New(strings.TrimSpace("There is nothing to do. " + leftText(plan)))
		}
		if plan.Yes == "" {
			plan.Yes = map[string]string{jobRename: "Rename", jobMove: "Move", jobFolder: "Move", jobMake: "Make smaller", jobTrash: "Move to Trash"}[plan.Changes[0].Do]
		}
		sayWhere(plan, here.open())
		if err := newPlan(plan); err != nil {
			return jobAnswer{}, err
		}
		answer.Text = planText(plan)
	}
	return answer, nil
}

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
	case plan.Away && !beside:
		plan.Notes = append(plan.Notes, fmt.Sprintf("These files are in %q, not in the folder you have open", shownName(plan.Folder)))
	case outside:
		plan.Away = true
		plan.Notes = append(plan.Notes, "Not all of this is in the folder you have open")
	}
}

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
			to += fmt.Sprintf(", at most %.3g MB", float64(c.Most)/1e6)
		}
	}
	return oneLine(label), oneLine(to)
}

// leftText groups what stays by why, with a few names for each.
func leftText(plan *JobPlan) string {
	var order []string
	names := map[string][]string{}
	for _, left := range plan.Left {
		if names[left.Why] == nil {
			order = append(order, left.Why)
		}
		names[left.Why] = append(names[left.Why], oneLine(shownName(left.Path)))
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

// planText is short whatever the size of the plan: every word of it is paid for.
func planText(plan *JobPlan) string {
	lines := []string{"Plan " + plan.ID + ": " + plan.Says}
	for _, note := range plan.Notes {
		lines = append(lines, "Note: "+note)
	}
	for _, c := range plan.Changes[:min(8, len(plan.Changes))] {
		label, to := row(plan, c)
		lines = append(lines, label+" -> "+to)
	}
	if more := len(plan.Changes) - 8; more > 0 {
		lines = append(lines, fmt.Sprintf("and %d more", more))
	}
	if left := leftText(plan); left != "" {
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
		rows = append(rows, map[string]string{"label": label, "from": "", "to": to})
	}
	notes := slices.Clone(plan.Notes)
	if n := len(plan.Left); n == 1 {
		notes = append(notes, "1 file stays as it is")
	} else if n > 1 {
		notes = append(notes, fmt.Sprintf("%d files stay as they are", n))
	}
	note := strings.Join(notes, ". ")
	if note != "" {
		note += "."
	}
	title := []rune(plan.Says)
	return map[string]any{"id": plan.ID, "title": string(title[:min(80, len(title))]), "yes": plan.Yes,
		"rows": rows, "total": len(plan.Changes), "note": note, "drawn": plan.Asks == ""}
}

func structured(answer jobAnswer) map[string]any {
	switch {
	case answer.Plan != nil:
		return map[string]any{"plan": planView(answer.Plan)}
	case answer.Show != nil:
		return map[string]any{"show": answer.Show}
	}
	return nil
}
