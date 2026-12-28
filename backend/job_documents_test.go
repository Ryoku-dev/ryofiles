// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

// readsDocuments is the person's yes to looking inside documents.
func (b *jobBox) readsDocuments() {
	b.t.Helper()
	if err := keepDocumentsInside(true); err != nil {
		b.t.Fatal(err)
	}
}

const zebraInside = `{"words":["zebra"],"inside":true}`

func TestDocumentsAreOpenedOnlyAfterTheYes(t *testing.T) {
	b := newJobBox(t)
	b.put("Documents/note.txt", []byte("a zebra"), "2025-01-01")

	plain := b.looked("files_find", `{"words":["zebra"]}`)
	if plain.Plan != nil || plain.Show != nil {
		t.Fatal("asked or opened although only names were wanted:", plain.Text)
	}
	question := b.looked("files_find", zebraInside)
	if question.Plan == nil || question.Show != nil || strings.Contains(question.Text, "note.txt") {
		t.Fatal(question.Text)
	}
	view := planView(question.Plan)
	if len(view["title"].(string)) > 80 || view["yes"] != "Allow" || view["total"] != 0 || view["drawn"] != true || question.Plan.Drawn ||
		!strings.Contains(view["note"].(string), "which of its words are in which.") || !strings.HasSuffix(view["note"].(string), "under Ask.") || len(view["note"].(string)) > 300 {
		t.Fatalf("%v", view)
	}
	if _, asked := documentsInside(); asked {
		t.Fatal("asking is not an answer")
	}
	// the window's way to run a plan is no answer either
	if _, err := applyJob(t.Context(), question.Plan.ID); err == nil || err.Code != errJobGone {
		t.Fatal(err)
	}

	code, out := b.ask("", "apply", question.Plan.ID)
	if code != 0 || out != `{"ok":true,"said":"Documents are looked into from now on. Ask again","undo":"","again":true}`+"\n" {
		t.Fatal(code, out)
	}
	if got := found(b.looked("files_find", zebraInside)); got != "note.txt" {
		t.Fatal(got)
	}
	// the yes counts from now on, in one folder without being told to
	if got := found(b.looked("files_find", `{"words":["zebra"]}`)); got != "note.txt" {
		t.Fatal(got)
	}
	for _, names := range []string{`{"words":["zebra"],"inside":false}`, `{"words":["zebra"],"folder":"~"}`} {
		if got := b.looked("files_find", names); got.Show != nil {
			t.Fatal("opened although only names were wanted:", got.Text)
		}
	}
	// the answer counts once: an old question cannot bring a yes back
	if _, err := documentsSetting("off"); err != nil {
		t.Fatal(err)
	}
	if code, out := b.ask("", "apply", question.Plan.ID); code != 1 || !strings.Contains(out, `"code":"gone"`) {
		t.Fatal(code, out)
	}
	if yes, _ := documentsInside(); yes {
		t.Fatal("a used question said yes again")
	}
}

func TestDocumentsStayShutAfterANo(t *testing.T) {
	b := newJobBox(t)
	b.put("Documents/note.txt", []byte("a zebra"), "2025-01-01")
	id := b.looked("files_find", zebraInside).Plan.ID
	b.ask("", "drop", id)
	if yes, asked := documentsInside(); yes || !asked {
		t.Fatal(yes, asked)
	}
	if code, _ := b.ask("", "apply", id); code != 1 {
		t.Fatal("a yes after the no")
	}
	again := b.looked("files_find", zebraInside)
	if again.Plan != nil || again.Show != nil || !strings.Contains(again.Text, "the person does not let documents be looked into") {
		t.Fatal(again.Text)
	}
	// the switch in the settings opens and shuts them
	for _, step := range []struct {
		mode string
		want bool
	}{{"", false}, {"on", true}, {"", true}, {"off", false}} {
		got, err := HandleContext(t.Context(), Request{Cmd: "documents", Mode: step.mode})
		if err != nil || got != (DocumentsResult{Inside: step.want}) {
			t.Fatal(step, got, err)
		}
	}
	if _, err := documentsSetting("yes"); err == nil {
		t.Fatal("taken: yes")
	}
}

func TestDocumentsNeedAClearYes(t *testing.T) {
	b := newJobBox(t)
	b.put("Documents/note.txt", []byte("a zebra"), "2025-01-01")
	b.readsDocuments()
	path, _ := documentsFile()
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatal(info, err)
	}
	for _, kept := range []string{"", "{", "{}", "true", `{"inside":"true"}`, `{"inside":null}`, `{"inside":1}`} {
		if err := os.WriteFile(path, []byte(kept), 0o600); err != nil {
			t.Fatal(err)
		}
		if answer := b.looked("files_find", zebraInside); answer.Plan == nil || answer.Show != nil {
			t.Errorf("%q counts as a yes: %s", kept, answer.Text)
		}
	}
	// a question that was left lying says nothing
	plan := b.looked("files_find", zebraInside).Plan
	plan.Planned = time.Now().Add(-jobFresh - time.Minute).Unix()
	if err := savePlan(plan); err != nil {
		t.Fatal(err)
	}
	if code, out := b.ask("", "apply", plan.ID); code != 1 || !strings.Contains(out, `"code":"gone"`) {
		t.Fatal(code, out)
	}
	if _, asked := documentsInside(); asked {
		t.Fatal("answered by an old question")
	}
	// a plan for files is no question, and no tool takes the answer as an argument
	b.write("d/a.txt")
	id := b.plan(JobChange{Do: jobRename, Path: "d/a.txt", To: "d/b.txt"})
	if err := answerDocuments(id, true); err == nil {
		t.Fatal("a rename answered for the documents")
	}
	for _, tool := range jobTools {
		if schema, _ := json.Marshal(tool.schema); strings.Contains(string(schema), "allow") {
			t.Error(tool.name, string(schema))
		}
	}
}
