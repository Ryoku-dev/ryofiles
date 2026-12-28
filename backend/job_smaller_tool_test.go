// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// smallerBox is a job box with a cache of its own and the real maker.
func smallerBox(t *testing.T) *jobBox {
	t.Helper()
	b := newJobBox(t)
	t.Setenv("XDG_CACHE_HOME", b.path(".cache"))
	if err := os.Mkdir(b.path("d"), 0o755); err != nil {
		t.Fatal(err)
	}
	return b
}

func (b *jobBox) film(name string, seconds, rate string, more ...string) {
	b.t.Helper()
	args := []string{"-f", "lavfi", "-i", "testsrc2=s=640x360:r=30,noise=alls=30:allf=t", "-t", seconds,
		"-c:v", "libx264", "-preset", "ultrafast", "-b:v", rate}
	makeInput(b.t, b.path(name), append(args, more...)...)
}

func (b *jobBox) smallerPlan(args any) (jobAnswer, error) {
	raw, err := json.Marshal(args)
	if err != nil {
		b.t.Fatal(err)
	}
	return runTool(context.Background(), jobHere{Folder: b.path("d")}, "files_smaller", raw)
}

func TestSmallerJobFromPlanToUndo(t *testing.T) {
	needMedia(t)
	b := smallerBox(t)
	b.film("d/clip.mp4", "3", "6M")
	putFile(t, b.path("d/photo.png"), pngBytes(t, noise(700, 500, 255)))
	b.write("d/notes.txt")
	putFile(t, b.path("d/photo smaller.jpg"), []byte("mine"))
	before := b.tree()

	answer, err := b.smallerPlan(map[string]any{"to_mb": 0.3})
	if err != nil {
		t.Fatal(err)
	}
	plan := answer.Plan
	if plan.Says != "2 smaller copies, each at most 0.3 MB" || plan.Yes != "Make smaller" || len(plan.Changes) != 2 ||
		plan.Notes[0] != "The files you have stay as they are" {
		t.Fatalf("%q %q %+v %v", plan.Says, plan.Yes, plan.Changes, plan.Notes)
	}
	to := map[string]string{}
	for _, c := range plan.Changes {
		to[filepath.Base(c.Path)] = filepath.Base(c.To)
	}
	if to["clip.mp4"] != "clip smaller.mp4" || to["photo.png"] != "photo smaller (2).jpg" {
		t.Fatal(to)
	}
	if !strings.Contains(answer.Text, "notes.txt") || b.tree() != before {
		t.Fatal(answer.Text)
	}

	code, out := b.ask("", "apply", plan.ID)
	if code != 0 || !strings.Contains(out, `"said":"2 smaller copies made, `) {
		t.Fatal(code, out)
	}
	for _, name := range []string{"d/clip smaller.mp4", "d/photo smaller (2).jpg"} {
		if size := sizeOf(t, b.path(name)); size == 0 || size > 300_000 {
			t.Errorf("%s is %d bytes", name, size)
		}
	}
	if code, out = b.ask("", "undo", plan.ID); code != 0 || b.tree() != before || !strings.Contains(out, " in the Trash") {
		t.Fatal(out, b.tree())
	}
}

// The film's own progress moves the line, the count stays one for each file.
func TestSmallerJobTellsItsPercent(t *testing.T) {
	needMedia(t)
	b := smallerBox(t)
	b.film("d/clip.mp4", "6", "4M")
	answer, err := b.smallerPlan(map[string]any{"to_mb": 0.5})
	if err != nil {
		t.Fatal(err)
	}
	was := progressPause
	progressPause = 0
	defer func() { progressPause = was }()
	code, out := b.ask("", "apply", answer.Plan.ID)
	if code != 0 || !strings.Contains(out, `"done":0,"text":"clip.mp4 `) || !strings.Contains(out, `"total":0}`) {
		t.Fatal(code, out)
	}
}

// The person reads the name of a file in a note, short enough that the other notes
// stay; the model reads the whole place. A cleaned place is never for a person.
func TestSmallerNotesNameFilesForTheirReader(t *testing.T) {
	b := smallerBox(t)
	folder := "d/" + strings.Repeat("A long name of a holiday/", 8) + "in the mountains"
	long := strings.Repeat("n", 200) + ".zip"
	b.write(folder + "/" + long)
	putFile(t, b.path(folder+"/big.jpg"), jpegBytes(t, noise(800, 600, 255), 1))
	if err := os.Truncate(b.path(folder+"/"+long), 3_000_000); err != nil {
		t.Fatal(err)
	}
	b.write("open/x.txt")
	answer, err := b.tool("files_smaller", "open", nil, map[string]any{"folder": b.path(folder), "files": []string{"big.jpg", long}, "to_mb": 0.3, "together": true})
	if err != nil {
		t.Fatal(err)
	}
	note := planView(answer.Plan)["note"].(string)
	if strings.Contains(note, "/") || !strings.Contains(note, "Not everything fits: nnn") || !strings.Contains(note, "nnn.zip is not counted") || !strings.Contains(note, "not in the folder you have open") {
		t.Errorf("the person reads %q", note)
	}
	if want := "Not everything fits: ~/" + folder + "/" + long + " is not counted"; !strings.Contains(answer.Text, want) {
		t.Errorf("the model reads:\n%s", answer.Text)
	}
}

func TestSmallerJobSharesOneLimit(t *testing.T) {
	b := smallerBox(t)
	putFile(t, b.path("d/big.jpg"), jpegBytes(t, noise(800, 600, 255), 1))
	putFile(t, b.path("d/mid.jpg"), jpegBytes(t, noise(600, 400, 255), 1))
	putFile(t, b.path("d/tiny.jpg"), jpegBytes(t, noise(40, 30, 255), 1))
	b.write("d/notes.txt")
	putFile(t, b.path("d/huge.zip"), make([]byte, 3_000_000))

	answer, err := b.smallerPlan(map[string]any{"to_mb": 0.3, "together": true})
	if err != nil {
		t.Fatal(err)
	}
	plan := answer.Plan
	total := sizeOf(t, b.path("d/tiny.jpg")) + sizeOf(t, b.path("d/notes.txt"))
	most := map[string]int64{}
	for _, c := range plan.Changes {
		total += c.Most
		most[filepath.Base(c.Path)] = c.Most
	}
	if len(plan.Changes) != 2 || total > 300_000 || total < 299_000 || most["big.jpg"] <= most["mid.jpg"] {
		t.Fatal(total, most)
	}
	if plan.Says != "2 smaller copies, all files together at most 0.3 MB" || !strings.Contains(strings.Join(plan.Notes, "."), "huge.zip") {
		t.Fatal(plan.Says, plan.Notes)
	}
	// email shares its limit over several files by itself, another place does not
	for _, name := range []string{"d/one.zip", "d/two.zip"} {
		b.write(name)
		if err := os.Truncate(b.path(name), 10_000_000); err != nil {
			t.Fatal(err)
		}
	}
	for place, want := range map[string]string{"email": "does not fit", "whatsapp": "small enough"} {
		_, err := b.smallerPlan(map[string]any{"place": place, "files": []string{"one.zip", "two.zip"}})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", place, err)
		}
	}
	for _, args := range []map[string]any{{}, {"to_mb": 1, "place": "email"}, {"to_mb": -1}, {"place": "pigeon"}} {
		if _, err := b.smallerPlan(args); err == nil {
			t.Errorf("%v was taken", args)
		}
	}
	if _, err := b.smallerPlan(map[string]any{"to_mb": 5, "files": []string{"notes.txt"}}); err == nil ||
		!strings.Contains(err.Error(), "small enough") {
		t.Errorf("nothing to make: %v", err)
	}
}

// Shared by size the photo beside a long film would get 0.2 MB.
func TestShareLimitLeavesAPhotoEnough(t *testing.T) {
	film, photo := &smallerItem{path: "/a.mp4", size: 547_000_000}, &smallerItem{path: "/b.jpg", size: 10_300_000}
	shareLimit([]*smallerItem{film, photo}, 18_000_000, func(path, why string) { t.Error(path, why) })
	if photo.most < 2_000_000 || film.most < 15_000_000 || film.most+photo.most > 18_000_000 {
		t.Fatal(film.most, photo.most)
	}
}

// A film that was cut short fails, the picture beside it is made.
func TestSmallerJobOneFailsBesideAGoodOne(t *testing.T) {
	needMedia(t)
	b := smallerBox(t)
	b.film("d/cut.mp4", "8", "2M", "-movflags", "+faststart")
	if err := os.Truncate(b.path("d/cut.mp4"), sizeOf(t, b.path("d/cut.mp4"))/2); err != nil {
		t.Fatal(err)
	}
	putFile(t, b.path("d/photo.jpg"), jpegBytes(t, noise(700, 500, 255), 1))
	answer, err := b.smallerPlan(map[string]any{"to_mb": 0.3})
	if err != nil {
		t.Fatal(err)
	}
	code, out := b.ask("", "apply", answer.Plan.ID)
	if code != 0 || !strings.Contains(out, ` KB. 1 copy could not be made"`) {
		t.Fatal(code, out)
	}
	if names := listNames(t, b.path("d")); strings.Contains(names, stagePrefix) || strings.Contains(names, "cut smaller") {
		t.Fatal(names)
	}
}

// stopAtPercent sends the signal the window sends, once a film is under way.
type stopAtPercent struct {
	out  strings.Builder
	sent bool
}

func (s *stopAtPercent) Write(p []byte) (int, error) {
	if !s.sent && strings.Contains(string(p), "%") {
		s.sent = true
		_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
	}
	return s.out.Write(p)
}

func TestSmallerJobStoppedDuringAFilm(t *testing.T) {
	needMedia(t)
	b := smallerBox(t)
	b.film("d/clip.mp4", "20", "4M")
	answer, err := b.smallerPlan(map[string]any{"to_mb": 3})
	if err != nil {
		t.Fatal(err)
	}
	was := progressPause
	progressPause = 0
	defer func() { progressPause = was }()
	before := b.tree()
	stop := &stopAtPercent{}
	code := ask([]string{"apply", answer.Plan.ID}, strings.NewReader(""), stop, io.Discard)
	out := strings.TrimSpace(stop.out.String())
	last := out[strings.LastIndexByte(out, '\n')+1:]
	if !stop.sent || code != 1 || last != `{"ok":false,"code":"failed","said":"Stopped. Nothing was changed","undo":""}` {
		t.Fatal(code, out)
	}
	if b.tree() != before || listNames(t, b.path("d")) != "clip.mp4" {
		t.Fatal(b.tree())
	}
}
