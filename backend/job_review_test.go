// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// What a fresh reviewer broke in the file jobs on 2026-12-26, one test each.

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func (b *jobBox) apply(id string) {
	b.t.Helper()
	if _, err := applyJob(context.Background(), id); err != nil {
		b.t.Fatal(err)
	}
}

func TestPlanSaysWhenAFileIsElsewhere(t *testing.T) {
	b := newJobBox(t)
	b.write("open/a.txt", "Other/deep/report.txt", "open/sub/c.txt")
	args := map[string]any{"names": []map[string]string{{"file": b.path("Other/deep/report.txt"), "name": "gone.txt"}}}
	answer, err := b.tool("files_rename", "open", nil, args)
	if err != nil {
		t.Fatal(err)
	}
	if !answer.Plan.Away || !strings.Contains(answer.Text, "Not all of this is in the folder you have open") ||
		!strings.Contains(answer.Text, "~/Other/deep/report.txt -> ~/Other/deep/gone.txt") {
		t.Fatal(answer.Text)
	}
	answer, err = b.tool("files_trash", "open", nil, map[string]any{"files": []string{"sub/c.txt"}})
	if err != nil || answer.Plan.Away || !strings.Contains(answer.Text, "sub/c.txt -> Trash") {
		t.Fatal(err, answer.Text)
	}
}

func TestManyPlansKeepWhatCanBeUndone(t *testing.T) {
	b := newJobBox(t)
	b.write("a")
	done := b.plan(rename("a", "b"))
	b.apply(done)
	for range jobsKept + 5 {
		b.plan(rename("b", "c"))
	}
	if _, err := backJob(context.Background(), done); err != nil || b.read("a") == "" {
		t.Fatal(err, b.tree())
	}
	dir, _ := jobsDir()
	if left, _ := filepath.Glob(filepath.Join(dir, "*.json")); len(left) != jobsKept+1 {
		t.Fatal(len(left), "plans kept")
	}
}

// A ring of names is put back over a name of its own, and was killed there.
func TestUndoFindsAFileAKilledUndoPutAside(t *testing.T) {
	b := newJobBox(t)
	b.write("a", "b")
	before := b.tree()
	id := b.plan(rename("a", "b"), rename("b", "a"))
	b.apply(id)
	os.Rename(b.path("b"), b.path(".ryofiles-name-KILLED"))
	os.Rename(b.path("a"), b.path("b"))
	if plan, err := backJob(context.Background(), id); err != nil || b.tree() != before {
		t.Fatalf("%v %+v\n%s", err, plan.Changes, b.tree())
	}
}

func TestEditedPlanReachesNoHiddenPlace(t *testing.T) {
	b := newJobBox(t)
	b.write("a", "b", ".ssh/key")
	id := b.plan(trash("a"))
	plan, _ := loadPlan(id)
	plan.Changes[0].Path = b.path(".ssh/key")
	plan.Changes[0].Was, _, _ = stampAt(b.path(".ssh/key"))
	if err := savePlan(plan); err != nil {
		t.Fatal(err)
	}
	if _, err := applyJob(context.Background(), id); err == nil || b.read(".ssh/key") == "" {
		t.Fatal("a hidden file went to the Trash")
	}

	id = b.plan(rename("b", "c"))
	b.apply(id)
	plan, _ = loadPlan(id)
	outside := filepath.Join(t.TempDir(), "b")
	plan.Changes[0].Path = outside
	if err := savePlan(plan); err != nil {
		t.Fatal(err)
	}
	if _, err := backJob(context.Background(), id); err == nil || b.read("c") == "" {
		t.Fatal("undo moved a file out of the home folder")
	}
}

func TestTrashStopsWhenSomethingIsNew(t *testing.T) {
	b := newJobBox(t)
	b.write("proj/sub/old", "first", "second", "x")
	id := b.plan(trash("proj"))
	b.write("proj/sub/new")
	if _, err := applyJob(context.Background(), id); err == nil || err.Code != errChanged || b.read("proj/sub/new") == "" {
		t.Fatal("a file nobody saw went to the Trash")
	}

	// written while the job already runs, just before its turn
	b.write("many/x")
	var changes []JobChange
	for i := range trashGroup + 1 {
		name := "many/" + strings.Repeat("f", i+1)
		b.write(name)
		changes = append(changes, trash(name))
	}
	id = b.plan(changes...)
	last := changes[trashGroup].Path
	b.trashed = func() { os.WriteFile(last, []byte("new words"), 0o600) }
	_, err := applyJob(context.Background(), id)
	b.trashed = nil
	if err == nil || err.Code != errChanged {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(last); string(data) != "new words" || b.read("many/f") == "" {
		t.Fatal(b.tree())
	}
}

// The copy was there, its line in the log was not.
func TestUndoFindsACopyMadeJustBeforeAKill(t *testing.T) {
	b := newJobBox(t)
	b.write("photo.jpg")
	id := b.plan(shrink("photo.jpg", "photo smaller.jpg"))
	before := b.tree()
	plan, _ := loadPlan(id)
	plan.State, plan.Applied = jobRunning, plan.Planned
	if err := savePlan(plan); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(b.path("photo smaller.jpg"), []byte("small"), 0o600)
	if code, out := b.ask("", "undo", id); code != 0 || !strings.Contains(out, "1 copy is in the Trash") || b.tree() != before {
		t.Fatal(out, b.tree())
	}
}

func TestStandardFolderBehindALink(t *testing.T) {
	b := newJobBox(t)
	b.write("data/Documents/a")
	if err := os.Symlink(b.path("data/Documents"), b.path("Documents")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"data/Documents", "data"} {
		if _, err := b.tool("files_trash", "", nil, map[string]any{"files": []string{name}}); err == nil || !strings.Contains(err.Error(), "standard folders") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestUndoLeavesAnotherFileUnderTheNewName(t *testing.T) {
	b := newJobBox(t)
	b.write("x", "keep/k")
	id := b.plan(rename("x", "y"))
	b.apply(id)
	os.Rename(b.path("y"), b.path("keep/y"))
	b.write("other")
	os.Rename(b.path("other"), b.path("y"))
	if _, err := backJob(context.Background(), id); err == nil || b.read("y") != "content of other" || b.read("x") != "" {
		t.Fatal(err, b.tree())
	}
}

func TestSpaceNamesNoHiddenFolder(t *testing.T) {
	b := newJobBox(t)
	b.write(".therapy/notes", "Music/a.mp3")
	answer, err := b.tool("files_space", "", nil, nil)
	if err != nil || strings.Contains(answer.Text, "therapy") || !strings.Contains(answer.Text, "Hidden files and folders: ") {
		t.Fatal(err, answer.Text)
	}
	for _, item := range answer.Show.Items {
		if strings.HasPrefix(item.Label, ".") {
			t.Error(item.Label)
		}
	}
}

func TestNewNameCannotDisguiseAFile(t *testing.T) {
	b := newJobBox(t)
	b.write("a.sh", "b.jpg")
	for _, name := range []string{"photo\u202egpj", "one\ntwo", "a\u2066b"} {
		if _, err := b.tool("files_rename", "", nil, map[string]any{"files": []string{"a.sh"}, "pattern": name}); err == nil {
			t.Errorf("%q was taken as a name", name)
		}
		groups := []map[string]any{{"folder": name, "match": []string{"*.jpg"}}}
		if _, err := b.tool("files_sort", "", nil, map[string]any{"groups": groups}); err == nil {
			t.Errorf("%q was taken as a folder", name)
		}
	}
	// what people do write
	for _, name := range []string{"خانه\u200cها", "Familie 👨\u200d👩\u200d👧"} {
		if _, err := b.tool("files_rename", "", nil, map[string]any{"files": []string{"a.sh"}, "pattern": name}); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
}

func TestStoppedCopiesHaveNotFailed(t *testing.T) {
	plan := &JobPlan{Changes: []JobChange{{Do: jobMake, Done: true}, {Do: jobMake, Failed: "broken"}, {Do: jobMake}, {Do: jobMake}}}
	if said := saidDone(plan); said != "1 smaller copy made. 1 copy could not be made" {
		t.Fatal(said)
	}
}

// Small models say one word where a list is wanted, and a number as a word.
func TestToolsTakeLooseArguments(t *testing.T) {
	b := newJobBox(t)
	b.write("d/a.jpg", "d/b.jpg", "d/c.pdf")
	answer, err := b.tool("files_rename", "d", nil, map[string]any{"pattern": "p{n}", "files": "pictures", "start": "7"})
	if err != nil || len(answer.Plan.Changes) != 2 || answer.Plan.Changes[0].To != b.path("d/p7.jpg") {
		t.Fatalf("%v %+v", err, answer.Plan)
	}
	for _, args := range []map[string]any{{"pattern": "p{n}", "start": "NaN"}, {"pattern": map[string]any{"a": 1}}} {
		if _, err := b.tool("files_rename", "d", nil, args); err == nil || strings.Contains(err.Error(), "json") || !strings.Contains(err.Error(), " cannot be a ") {
			t.Fatal(err)
		}
	}
}
