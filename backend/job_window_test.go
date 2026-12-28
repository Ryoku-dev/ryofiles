// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// fakeProgram puts a shell script of this name first on PATH.
func fakeProgram(t *testing.T, name, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// asked sets the environment a tool server gets from a window's context.
func asked(t *testing.T, context []byte) jobHere {
	t.Helper()
	t.Setenv("RYOKU_ASK_CONTEXT", string(context))
	here, err := askHere()
	if err != nil {
		t.Fatal(err)
	}
	return here
}

func windowSays(t *testing.T, req Request) []byte {
	t.Helper()
	raw, err := bubbleContext(windowToken, req)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func (b *jobBox) rename(here jobHere, args string) (jobAnswer, map[string]any) {
	b.t.Helper()
	answer, err := runTool(context.Background(), here, "files_rename", json.RawMessage(args))
	if err != nil {
		b.t.Fatal(err)
	}
	return answer, planView(answer.Plan)
}

func TestJobAskTellsTheHelper(t *testing.T) {
	b := newJobBox(t)
	b.write("d/a.txt", "d/b.txt")
	got := b.path("got")
	fakeProgram(t, "oni-helper", `[ "$1 $2" = "ask files" ] || exit 9; cat > `+got+`; echo "no screen" >&2; exit ${FAKE_CODE:-0}`)
	req := Request{Cmd: "jobAsk", Path: b.path("d"), Paths: []string{b.path("d/a.txt")}, Text: "by date",
		Name: strings.Repeat("w", 100) + "\n", Mode: "draws", Box: []float64{1179.6, 12, 32, 32}}
	for code, want := range map[string]AskResult{"0": {Status: "open"}, "3": {Status: "off"}, "1": {Status: "failed", Said: "no screen"}} {
		t.Setenv("FAKE_CODE", code)
		if result, err := Handle(req); err != nil || result != want {
			t.Fatal(code, result, err)
		}
	}
	// one that does not know ask answers with how it is called
	bin := os.Getenv("PATH")
	fakeProgram(t, "oni-helper", `echo "oni-helper: Usage: oni-helper serve | toggle | open" >&2; exit 2`)
	if result, _ := Handle(req); !strings.HasPrefix(result.(AskResult).Said, "Oni Helper is too old for this. ") {
		t.Fatal(result)
	}
	t.Setenv("PATH", bin)
	raw, err := os.ReadFile(got)
	if err != nil {
		t.Fatal(err)
	}
	var c askContext
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	if utf8.RuneCountInString(c.Where) != 80 || strings.Contains(c.Where, "\n") || c.About != "a.txt" || c.Question != "by date" ||
		*c.Button != (askButton{1180, 12, 32, 32}) || c.Data.Window != windowToken || !c.Data.Draws {
		t.Fatalf("%s", raw)
	}
	info, err := os.Stat(c.Data.Here)
	dir, dirErr := os.Stat(filepath.Dir(c.Data.Here))
	if err != nil || dirErr != nil || info.Mode().Perm() != 0o600 || dir.Mode().Perm() != 0o700 {
		t.Fatal(info, dir, err)
	}
	here := asked(t, raw)
	if here.Window != windowToken || !here.Draws || here.Folder != b.path("d") || !slices.Equal(here.Chosen, []string{b.path("d/a.txt")}) {
		t.Fatalf("%+v", here)
	}

	// a large choice stays out of the context
	req.Paths = slices.Repeat([]string{b.path("d/" + strings.Repeat("&", 200))}, 5000)
	req.Text = strings.Repeat("\x01", 1<<20)
	raw = windowSays(t, req)
	if len(raw) >= 64<<10 || !strings.Contains(string(raw), `"about":"5000 chosen"`) || len(asked(t, raw).Chosen) != 5000 {
		t.Fatal(len(raw))
	}

	// the Trash is not a folder a tool works in
	here = asked(t, windowSays(t, Request{Path: trashLocation}))
	if _, _, err := here.folder(""); err == nil || !strings.Contains(err.Error(), "not a folder") {
		t.Fatal(err)
	}
}

func TestJobAskWithoutTheHelper(t *testing.T) {
	b := newJobBox(t)
	bin, said := b.path("bin"), b.path("said")
	b.write("bin/.keep")
	t.Setenv("PATH", bin)
	if result, _ := Handle(Request{Cmd: "jobAsk"}); result != (AskResult{Status: "missing", Said: "Oni Helper is not installed"}) {
		t.Fatal(result)
	}
	if err := os.WriteFile(filepath.Join(bin, "ryoku-shell"), []byte("#!/bin/sh\necho \"$*\" > "+said+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	// Enter after a search is no wish to install anything
	if result, _ := Handle(Request{Cmd: "jobAsk", Text: "xyzzy", Entered: true}); result != (AskResult{Status: "missing"}) {
		t.Fatal(result)
	}
	if _, err := os.Stat(said); err == nil {
		t.Fatal("Enter opened the page of Oni Helper")
	}
	if result, _ := Handle(Request{Cmd: "jobAsk"}); result != (AskResult{Status: "missing"}) || b.read("said") != "hub open oni-helper\n" {
		t.Fatal(result, b.read("said"))
	}
}

// Ryoni, which brings Oni Helper, has only an Arch package: elsewhere the page
// with "Install Ryoni" leads nowhere.
func TestJobAskWhereRyoniIsNotOffered(t *testing.T) {
	b := newJobBox(t)
	page := AskResult{Status: "missing"}
	fedora := AskResult{Status: "missing", Said: "Ask needs Ryoni, and Ryoni is not available for Fedora yet."}
	void := AskResult{Status: "missing", Said: "Ask needs Ryoni, and Ryoni is not available for Void Linux yet."}
	for name, box := range map[string]struct {
		programs string
		want     AskResult
	}{
		"fedora":           {"rpm dnf", fedora},
		"fedora-dnf5":      {"rpm dnf5", fedora},
		"void":             {"xbps-install", void},
		"arch":             {"pacman", page},
		"arch-with-dnf":    {"pacman rpm dnf", page},
		"arch-with-xbps":   {"pacman xbps-install", page},
		"rpm-alone":        {"rpm", page},
		"another":          {"", page},
		"fedora-own-ryoni": {"rpm dnf ryoku-ryoni", page}, // from Ryoni's own installer
	} {
		bin, said := b.path(name), b.path(name+"/said")
		b.write(name + "/.keep")
		for _, program := range append(strings.Fields(box.programs), "ryoku-shell") {
			if err := os.WriteFile(filepath.Join(bin, program), []byte("#!/bin/sh\necho \"$*\" > "+said+"\n"), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("PATH", bin)
		result, err := Handle(Request{Cmd: "jobAsk"})
		_, opened := os.Stat(said)
		if err != nil || result != box.want || (opened == nil) != (box.want == page) {
			t.Error(name, result, err, opened)
		}
	}
}

func TestAskContextAsksTheWindow(t *testing.T) {
	b := newJobBox(t)
	b.write("d/a.txt")
	args := b.path("args")
	wait := windowWait
	t.Cleanup(func() { windowWait = wait })
	windowWait = 5 * time.Second
	t.Setenv("RYOKU_QS", "")
	answer := `{"path":"` + b.path("d") + `","paths":[],"name":"d","mode":"","box":[1,2,3,4],"window":"ABCDEFGHIJKL"}`
	fakeProgram(t, "qs", `echo "$@" > `+args+`; echo "${FAKE_SAYS-`+strings.ReplaceAll(answer, `"`, `\"`)+`}"`)
	code, out := b.ask("", "context")
	if code != 0 || !strings.Contains(out, `"window":"ABCDEFGHIJKL"`) || !strings.Contains(out, `"where":"d"`) || !strings.Contains(out, `"draws":false`) ||
		!strings.Contains(out, `"button":{"x":1,"y":2,"w":3,"h":4}`) { // the key opens the bubble under it, as a press does
		t.Fatal(code, out)
	}
	if said := b.read("args"); !strings.HasPrefix(said, "ipc -p ") || !strings.HasSuffix(said, "/quickshell call files context\n") {
		t.Fatal(said)
	}
	if here := asked(t, []byte(out)); here.Folder != b.path("d") || here.Window != "ABCDEFGHIJKL" {
		t.Fatalf("%+v", here)
	}
	for _, says := range []string{"", "not json", `{"window":"../../x"}`} {
		t.Setenv("FAKE_SAYS", says)
		if code, out := b.ask("", "context"); code != 1 || strings.Count(out, "\n") != 1 {
			t.Fatal(says, code, out)
		}
	}
	windowWait = wait
	fakeProgram(t, "qs", "sleep 2")
	start := time.Now()
	if code, _ := b.ask("", "context"); code != 1 || time.Since(start) > 300*time.Millisecond {
		t.Fatal(code, time.Since(start))
	}
}

func TestJobDrawnAndViewed(t *testing.T) {
	b := newJobBox(t)
	b.write("d/a.txt", "d/b\nb.txt", "d/sub/c.txt", "e/f.txt")
	here := jobHere{Folder: b.path("d"), Window: windowToken, Draws: true}
	answer, view := b.rename(here, `{"pattern":"z {n}"}`)
	if view["drawn"] != true || answer.Plan.Window != windowToken {
		t.Fatal(view)
	}
	// shown in one place: by the window, also for files below the folder and in
	// another folder, else by the bubble
	at := func(here jobHere, file, folder string) bool {
		t.Helper()
		_, view := b.rename(here, `{"files":["`+b.path(file)+`"],"pattern":"z","folder":"`+folder+`"}`)
		return view["drawn"] == true
	}
	away := jobHere{Folder: b.path("e"), Draws: true}
	if !at(here, "d/sub/c.txt", here.Folder) || !at(away, "d/a.txt", here.Folder) || at(jobHere{Folder: here.Folder}, "d/a.txt", here.Folder) {
		t.Fatal("not one place for a plan")
	}
	if at(here, "e/f.txt", here.Folder) {
		t.Fatal("a file outside the folder cannot be drawn")
	}
	home := os.Getenv("HOME")
	t.Setenv("HOME", b.path("d"))
	if at(away, "d/a.txt", here.Folder) || !at(here, "d/a.txt", here.Folder) {
		t.Fatal("the Home page has no files to draw on")
	}
	t.Setenv("HOME", home)

	result, err := Handle(Request{Cmd: "jobView", Name: answer.Plan.ID})
	if err != nil {
		t.Fatal(err)
	}
	got := result.(JobView)
	if got.State != jobPlanned || got.Folder != here.Folder || got.Total != len(answer.Plan.Changes) || len(got.Marks) != got.Total ||
		got.Marks[0].Do != jobRename || got.Marks[0].Name == "" || got.Stays == nil || !got.Drawn ||
		!slices.ContainsFunc(got.Marks, func(m JobMark) bool { return m.Path == b.path("d/b\nb.txt") }) {
		t.Fatalf("%+v", got)
	}

	id := b.plan(folder("d/new"), move("d/a.txt", "d/new/a 2.txt"),
		JobChange{Do: jobTrash, Path: "d/b\nb.txt", Like: "d/sub/c.txt", Why: "the same as sub/c.txt"},
		JobChange{Do: jobTrash, Path: "e/f.txt"},
		JobChange{Do: jobMake, Path: "d/sub/c.txt", To: "d/sub/c smaller.txt", Most: 10e6})
	plan, _ := loadPlan(id)
	plan.Folder, plan.Window = b.path("d"), windowToken
	if err := savePlan(plan); err != nil {
		t.Fatal(err)
	}
	result, err = Handle(Request{Cmd: "jobView", Name: id})
	if err != nil {
		t.Fatal(err)
	}
	got = result.(JobView)
	want := []JobMark{
		{Path: b.path("d/a.txt"), Do: jobMove, Name: "a 2.txt", Into: "new", IsNew: true},
		{Path: b.path("d/b\nb.txt"), Do: jobTrash, Note: "the same as sub/c.txt", Like: b.path("d/sub/c.txt")},
		{Path: b.path("d/sub/c.txt"), Do: jobMake, Name: "c smaller.txt", Note: "at most 10 MB"},
	}
	// the file outside the folder is counted and not named
	if got.Total != 4 || !slices.Equal(got.Marks, want) || !slices.Equal(got.Stays, []string{b.path("d/sub/c.txt")}) {
		t.Fatalf("%+v", got)
	}

	// done, all but one: that one is not told as done
	plan.State = jobDone
	for i := range plan.Changes {
		plan.Changes[i].Done = plan.Changes[i].Do != jobMake
	}
	if err := savePlan(plan); err != nil {
		t.Fatal(err)
	}
	result, _ = Handle(Request{Cmd: "jobView", Name: id})
	if got = result.(JobView); got.Total != 3 || !slices.Equal(got.Marks, want[:2]) {
		t.Fatalf("%+v", got)
	}

	plan.Window = "ANOTHERWINDO"
	if err := savePlan(plan); err != nil {
		t.Fatal(err)
	}
	if _, err := Handle(Request{Cmd: "jobView", Name: id}); err == nil || err.Code != errJobGone {
		t.Fatal("another window's plan was shown", err)
	}
	for _, cmd := range []string{"jobUndo", "jobAgain"} {
		result, _ := Handle(Request{Cmd: cmd, Name: id})
		if raw, _ := json.Marshal(result); !bytes.Contains(raw, []byte(`"ok":false,"code":"gone"`)) {
			t.Fatal(cmd, string(raw))
		}
	}
}

func TestJobUndoAndAgain(t *testing.T) {
	b := newJobBox(t)
	b.write("d/a.txt", "d/b.txt")
	here := jobHere{Folder: b.path("d"), Window: windowToken}
	answer, _ := b.rename(here, `{"pattern":"z {n}"}`)
	id := answer.Plan.ID
	before := b.tree()
	again := func(id string) AgainResult {
		result, err := Handle(Request{Cmd: "jobAgain", Name: id})
		if err != nil {
			t.Fatal(err)
		}
		return result.(AgainResult)
	}
	undo := func(id string) UndoResult {
		result, err := Handle(Request{Cmd: "jobUndo", Name: id})
		if err != nil {
			t.Fatal(err)
		}
		return result.(UndoResult)
	}
	if _, err := applyJob(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	after := b.tree()
	if got := again(id); got.OK || got.Code != "gone" {
		t.Fatal("only what was put back is done again", got)
	}
	if got := undo(id); got != (UndoResult{OK: true, Said: "2 files are back", Undone: 2}) || b.tree() != before {
		t.Fatal(got)
	}
	got := again(id)
	if !got.OK || got.Said != "2 files renamed" || got.ID == id || got.ID == "" || b.tree() != after {
		t.Fatal(got, b.tree())
	}
	if undone := undo(got.ID); !undone.OK || b.tree() != before {
		t.Fatal(undone)
	}

	// a file written since is not the one that was agreed to
	if err := os.WriteFile(b.path("d/a.txt"), []byte("something else"), 0o640); err != nil {
		t.Fatal(err)
	}
	changed, plans := b.tree(), jobCount(t)
	if stale := again(got.ID); stale.OK || stale.Code != "stale" || stale.ID != "" || b.tree() != changed || jobCount(t) != plans {
		t.Fatal(stale, b.tree())
	}

	// a new name taken meanwhile refuses too, and leaves no plan behind
	b.write("d/a.txt")
	answer, _ = b.rename(here, `{"pattern":"y {n}"}`)
	if _, err := applyJob(context.Background(), answer.Plan.ID); err != nil {
		t.Fatal(err)
	}
	undo(answer.Plan.ID)
	b.write("d/" + filepath.Base(answer.Plan.Changes[0].To))
	plans = jobCount(t)
	if stale := again(answer.Plan.ID); stale.OK || stale.Code != "stale" || jobCount(t) != plans {
		t.Fatal(stale, jobCount(t))
	}
}

func jobCount(t *testing.T) int {
	t.Helper()
	dir, err := jobsDir()
	if err != nil {
		t.Fatal(err)
	}
	found, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	return len(found)
}

func TestServeTellsOfItsOwnPlans(t *testing.T) {
	b := newJobBox(t)
	b.write("d/a.txt")
	in, send := io.Pipe()
	receive, out := io.Pipe()
	done := make(chan struct{})
	go func() {
		serve(in, out, HandleContext)
		out.Close()
		close(done)
	}()
	lines := make(chan string, 100)
	go func() {
		for scan := bufio.NewScanner(receive); scan.Scan(); {
			lines <- scan.Text()
		}
		close(lines)
	}()
	ping := func() {
		_, _ = io.WriteString(send, `{"id":1,"cmd":"ping"}`+"\n")
		if line := <-lines; !strings.Contains(line, `"window":"`+windowToken+`"`) {
			t.Fatal(line)
		}
	}
	ping() // the watch is up before the first request is read
	wait := func(id, state string) {
		t.Helper()
		select {
		case line := <-lines:
			if line != `{"id":0,"event":"job","job":"`+id+`","state":"`+state+`"}` {
				t.Fatal("want", id, state, "got", line)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("no event for", state)
		}
	}
	quiet := func() {
		t.Helper()
		select {
		case line := <-lines:
			t.Fatal("unasked", line)
		case <-time.After(250 * time.Millisecond):
		}
	}

	b.rename(jobHere{Folder: b.path("d"), Window: "ANOTHERWINDO"}, `{"pattern":"x"}`)
	dir, _ := jobsDir()
	if err := os.WriteFile(filepath.Join(dir, "AAAAAAAAAAAA.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	quiet()
	answer, _ := b.rename(jobHere{Folder: b.path("d"), Window: windowToken}, `{"pattern":"z"}`)
	id := answer.Plan.ID
	wait(id, jobPlanned)
	plan, _ := loadPlan(id)
	if err := savePlan(plan); err != nil {
		t.Fatal(err)
	}
	quiet() // the same state is not told twice
	for _, state := range []string{jobRunning, jobDone, jobBack} {
		plan.State = state
		if err := savePlan(plan); err != nil {
			t.Fatal(err)
		}
		wait(id, state)
	}
	removeJob(dir, id)
	wait(id, "gone")

	// one that is refused at the yes is over, though it was never done
	answer, _ = b.rename(jobHere{Folder: b.path("d"), Window: windowToken}, `{"pattern":"w"}`)
	wait(answer.Plan.ID, jobPlanned)
	b.write("d/" + filepath.Base(answer.Plan.Changes[0].To))
	if _, err := applyJob(context.Background(), answer.Plan.ID); err == nil {
		t.Fatal("a taken name was not refused")
	}
	wait(answer.Plan.ID, "gone")
	quiet()

	windowSays(t, Request{Path: b.path("d")})
	here, _ := herePath(windowToken)
	send.Close()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("serve did not end")
	}
	if _, err := os.Lstat(here); !os.IsNotExist(err) {
		t.Fatal("the snapshot stayed", err)
	}
}

func TestPlanViewStaysWithinTheEnginesBounds(t *testing.T) {
	long := strings.Repeat("é", 120) + ".txt" // 244 bytes
	name := strings.Repeat("n", 251) + ".txt"
	plan := &JobPlan{ID: "p", Folder: "/d", Says: strings.Repeat("s", 90) + "\n", Yes: strings.Repeat("y", 30),
		Changes: []JobChange{
			{Do: jobRename, Path: "/d/" + name, To: "/d/" + long},
			{Do: jobRename, Path: "/d/a\nb\x01", To: "/d/c"},
		}}
	for range 20 {
		plan.Notes = append(plan.Notes, strings.Repeat("note ", 12)+"\n")
	}
	view := planView(plan)
	words := func(value string, most int) {
		t.Helper()
		if n := utf8.RuneCountInString(value); n > most || strings.ContainsFunc(value, func(r rune) bool { return r < 32 }) {
			t.Errorf("%d over %d: %q", n, most, value)
		}
	}
	words(view["title"].(string), 80)
	words(view["yes"].(string), 24)
	note := view["note"].(string)
	words(note, 300)
	if !strings.HasSuffix(note, ".") || !strings.HasPrefix(note, "note note") || len(note) < 200 {
		t.Error("whole sentences", note)
	}
	for _, row := range view["rows"].([]map[string]string) {
		words(row["label"], 200)
		words(row["to"], 200)
		if row["label"] == "" {
			t.Error("a row needs a label")
		}
	}
	if first := view["rows"].([]map[string]string)[0]["label"]; !strings.HasSuffix(first, "nn.txt") || !strings.Contains(first, "…") {
		t.Error("the middle goes, not the ending", first)
	}
	show := showView(&JobShow{Title: strings.Repeat("t", 100), Items: []JobShowItem{
		{Label: name, Detail: "a\nb", Target: "/d/" + name},
		{Label: "deep", Target: "/d" + strings.Repeat("/"+long, 9)},
		{Label: "broken", Target: "/d/a\nb"},
	}})
	words(show.Title, 80)
	if len(show.Items) != 1 || show.Items[0].Target != "/d/"+name || show.Items[0].Detail != "a b" {
		t.Errorf("%+v", show)
	}
	words(show.Items[0].Label, 200)
}

// Two chosen files get new names, and the next question in the same bubble still
// means them: also after a row in which each takes the next one's name, a sort,
// and back again. What went to the Trash is told by its name alone.
func TestChosenFilesAreFollowed(t *testing.T) {
	b := newJobBox(t)
	t.Setenv("XDG_RUNTIME_DIR", b.path("run"))
	if err := os.Mkdir(b.path("run"), 0o700); err != nil {
		t.Fatal(err)
	}
	b.write("d/1.jpg", "d/2.jpg", "d/other.jpg", "d/p.pdf")
	file, err := saveHere(windowToken, jobHere{Folder: b.path("d"), Chosen: []string{b.path("d/1.jpg"), b.path("d/2.jpg"), b.path("d/p.pdf")}})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"data": map[string]any{"here": file, "window": windowToken, "draws": true}})
	t.Setenv("RYOKU_ASK_CONTEXT", string(raw))
	plan := func(tool, args string) (*JobPlan, error) {
		here, err := askHere()
		if err != nil {
			t.Fatal(err)
		}
		answer, err := runTool(context.Background(), here, tool, json.RawMessage(args))
		return answer.Plan, err
	}
	do := func(tool, args string, want ...string) string {
		t.Helper()
		p, err := plan(tool, args)
		if err != nil {
			t.Fatal(err)
		}
		if got := b.planned(p); !slices.Equal(got, want) {
			t.Fatalf("%s %s: %q", tool, args, got)
		}
		if _, err := applyJob(context.Background(), p.ID); err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	// said of all of them, and of a kind among them, never of the picture beside them
	row := do("files_rename", `{"names":[{"file":"1.jpg","name":"2.jpg"},{"file":"2.jpg","name":"3.jpg"}]}`, "d/1.jpg>d/2.jpg", "d/2.jpg>d/3.jpg")
	trip := do("files_rename", `{"pattern":"Trip {n}","files":["pictures"]}`, "d/2.jpg>d/Trip 1.jpg", "d/3.jpg>d/Trip 2.jpg")
	sort := do("files_sort", `{"by":"kind"}`, "d/Trip 1.jpg>d/Pictures/Trip 1.jpg", "d/Trip 2.jpg>d/Pictures/Trip 2.jpg", "d/p.pdf>d/Documents/p.pdf", "new d/Documents", "new d/Pictures")
	sorted, _ := askHere()
	if want := []string{b.path("d/Pictures/Trip 1.jpg"), b.path("d/Pictures/Trip 2.jpg"), b.path("d/Documents/p.pdf")}; !slices.Equal(sorted.Chosen, want) {
		t.Fatalf("after the sort %q", sorted.Chosen)
	}
	for _, id := range []string{sort, trip, row} {
		if _, err := backJob(context.Background(), id); err != nil {
			t.Fatal(err)
		}
	}
	if here, _ := askHere(); !slices.Equal(here.Chosen, []string{b.path("d/1.jpg"), b.path("d/2.jpg"), b.path("d/p.pdf")}) {
		t.Fatalf("back again %q", here.Chosen)
	}
	for _, name := range []string{"d/1.jpg", "d/2.jpg", "d/p.pdf"} {
		if err := os.Remove(b.path(name)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := plan("files_rename", `{"pattern":"x {n}"}`); err == nil || !strings.Contains(err.Error(), "is not there: 3 (~/d/1.jpg, ~/d/2.jpg, ~/d/p.pdf)") {
		t.Fatalf("%v", err)
	}
}

// What an independent reviewer found in the window's half.
func TestWindowAfterTrouble(t *testing.T) {
	mine := func(b *jobBox, id string) {
		p, _ := loadPlan(id)
		p.Window = windowToken
		if savePlan(p) != nil {
			t.Fatal("not saved")
		}
	}
	ctx := context.Background()

	t.Run("redo makes no copy that was stopped", func(t *testing.T) {
		b := newJobBox(t)
		b.write("a", "b")
		id := b.plan(shrink("a", "a.s"), shrink("b", "b.s"))
		mine(b, id)
		stop, cancel := context.WithCancel(ctx)
		makeSmaller = func(_ context.Context, c JobChange) (string, *APIError) {
			if c.To == b.path("b.s") && stop.Err() == nil {
				cancel()
				return "", apiError(errCancelled, msgCancelled)
			}
			_ = os.WriteFile(c.To, []byte("s"), 0o600)
			return c.To, nil
		}
		_, _ = applyJob(stop, id)
		if u, _ := jobUndo(ctx, id); !u.(UndoResult).OK {
			t.Fatalf("undo: %+v", u)
		}
		again, _ := jobAgain(ctx, id)
		if _, err := os.Stat(b.path("b.s")); err == nil || !again.(AgainResult).OK || b.read("a.s") != "s" {
			t.Fatalf("%+v, b.s %v", again, err)
		}
	})

	t.Run("a job nobody works on is halted", func(t *testing.T) {
		b := newJobBox(t)
		b.write("d/x")
		id := b.plan(trash("d/x"))
		mine(b, id)
		useFakeGio(t, func(_ context.Context, args ...string) error { return os.Remove(args[2]) })
		during := ""
		log, _ := lockJob(id)
		p, _ := loadPlan(id)
		p.State = jobRunning
		_ = savePlan(p)
		if v, err := jobView(id); err == nil {
			during = v.(JobView).State
		}
		log.Close()
		p.State = jobPlanned
		_ = savePlan(p)
		_, _ = applyJob(ctx, id)
		v, err := jobView(id)
		if err != nil || during != jobRunning || v.(JobView).State != "halted" {
			t.Fatalf("%v, during %q, after %+v", err, during, v)
		}
	})

	t.Run("a backend started again tells the old ones as old", func(t *testing.T) {
		b := newJobBox(t)
		b.write("a", "b")
		done, open := b.plan(rename("a", "z")), b.plan(rename("b", "y"))
		mine(b, done)
		mine(b, open)
		if _, err := applyJob(ctx, done); err != nil {
			t.Fatal(err)
		}
		again := b.plan(rename("b", "x")) // Redo, and the backend died before it began
		mine(b, again)
		p, _ := loadPlan(again)
		p.Again = true
		_ = savePlan(p)
		told, old := make(chan string, 9), map[string]string{}
		w := watchJobs(windowToken, true, func(e jobEvent) {
			if e.Old {
				old[e.Job] = e.State
			} else {
				told <- e.Job + e.State
			}
		})
		defer w.close()
		if len(old) != 2 || old[done] != jobDone || old[open] != jobPlanned {
			t.Fatal("told as old: ", old)
		}
		if _, err := loadPlan(again); err == nil {
			t.Fatal("the Redo still waits for a yes")
		}
		for _, id := range []string{done, open} { // touched, and still as they were
			p, _ := loadPlan(id)
			_ = savePlan(p)
		}
		if _, err := applyJob(ctx, open); err != nil {
			t.Fatal(err)
		}
		for got := ""; got != open+jobDone; {
			select {
			case got = <-told:
				if strings.HasPrefix(got, done) {
					t.Fatal("told again of ", got)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("not told that the open one is done")
			}
		}
	})

	t.Run("refused at the yes while nobody listened", func(t *testing.T) {
		b := newJobBox(t)
		b.write("a")
		id := b.plan(rename("a", "z"))
		mine(b, id)
		_ = os.Remove(b.path("a"))
		if _, err := applyJob(ctx, id); err == nil {
			t.Fatal("done without its file")
		}
		if view, err := jobView(id); err == nil || err.Code != errJobGone {
			t.Fatal("still open:", view)
		}
	})

	t.Run("a plan that is too old goes", func(t *testing.T) {
		b := newJobBox(t)
		b.write("a")
		id := b.plan(rename("a", "z"))
		mine(b, id)
		p, _ := loadPlan(id)
		p.Planned -= int64(jobFresh/time.Second) + 1
		_ = savePlan(p)
		var states []string
		dir, _ := jobsDir()
		seen := &jobsSeen{dir: dir, window: windowToken, states: map[string]string{}, emit: func(e jobEvent) { states = append(states, e.State) }}
		seen.look(id)
		if _, err := applyJob(ctx, id); err == nil || err.Code != errJobGone {
			t.Fatal(err)
		}
		if seen.look(id); strings.Join(states, " ") != "planned gone" || b.read("a") == "" {
			t.Fatal(states)
		}
	})

	t.Run("the token goes on, but not to other apps", func(t *testing.T) {
		t.Setenv("RYOFILES_WINDOW", "ABCDEFGHIJKL")
		if got := tokenOf(os.Getenv("RYOFILES_WINDOW")); got != "ABCDEFGHIJKL" || os.Getenv("RYOFILES_WINDOW") != "" {
			t.Fatal(got)
		}
		if got := tokenOf("../x"); !jobIDPattern.MatchString(got) {
			t.Fatal(got)
		}
	})

	t.Run("no account name as the place", func(t *testing.T) {
		newJobBox(t)
		drives := ownDrives()
		if len(drives) == 0 {
			t.Skip("no account name here")
		}
		raw, err := bubbleContext(windowToken, Request{Path: drives[0], Name: filepath.Base(drives[0])})
		if err != nil || !strings.Contains(string(raw), `"where":"your drives"`) {
			t.Fatalf("%s %v", raw, err)
		}
	})
}
