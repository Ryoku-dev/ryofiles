// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// datedJPEG is the start of a JPEG that holds the day it was taken.
func datedJPEG(when string) []byte {
	le := binary.LittleEndian
	tiff := []byte("II*\x00\x08\x00\x00\x00")
	tiff = le.AppendUint16(tiff, 1)
	tiff = le.AppendUint16(tiff, 0x0132)
	tiff = le.AppendUint16(tiff, 2)
	tiff = le.AppendUint32(tiff, uint32(len(when)+1))
	tiff = le.AppendUint32(tiff, 26)
	tiff = le.AppendUint32(tiff, 0)
	tiff = append(append(tiff, when...), 0)
	body := append([]byte("Exif\x00\x00"), tiff...)
	out := binary.BigEndian.AppendUint16([]byte{0xff, 0xd8, 0xff, 0xe1}, uint16(len(body)+2))
	return append(append(out, body...), 0xff, 0xd9)
}

func TestRenameNames(t *testing.T) {
	for name, c := range map[string]struct {
		files []string
		args  map[string]any
		want  []string // "old>new"
	}{
		"numbers, padded, in natural order": {
			[]string{"IMG_10.JPG", "IMG_2.jpg", "IMG_1.jpg"}, map[string]any{"pattern": "Trip {n}", "start": 9},
			[]string{"IMG_1.jpg>Trip 09.jpg", "IMG_2.jpg>Trip 10.jpg", "IMG_10.JPG>Trip 11.JPG"},
		},
		"as many digits as were asked for": {
			[]string{"a.jpg", "b.jpg"}, map[string]any{"pattern": "Trip {nn}"},
			[]string{"a.jpg>Trip 01.jpg", "b.jpg>Trip 02.jpg"},
		},
		"a pattern without name or number gets a number": {
			[]string{"a.txt", "b.tar.gz"}, map[string]any{"pattern": "note"},
			[]string{"a.txt>note 1.txt", "b.tar.gz>note 2.tar.gz"},
		},
		"find and replace takes no notice of capitals": {
			[]string{"Old report.pdf", "old.old.pdf"}, map[string]any{"find": "OLD", "replace": "new $1"},
			[]string{"Old report.pdf>new $1 report.pdf", "old.old.pdf>new $1.new $1.pdf"},
		},
		"a space that was spelled out": {
			[]string{"about us.html"}, map[string]any{"find": "{space}", "replace": "_"},
			[]string{"about us.html>about_us.html"},
		},
		"names, with the files said twice over": {
			[]string{"a.txt", "b.txt"}, map[string]any{"files": []string{"a.txt", "b.txt"}, "names": []map[string]string{{"file": "a.txt", "name": "Beach.txt"}}, "order": "name"},
			[]string{"a.txt>Beach.txt"},
		},
		"regex groups": {
			[]string{"2024-07 trip.md"}, map[string]any{"find": `(\d+)-(\d+)`, "replace": "$2.$1x$$", "regex": true},
			[]string{"2024-07 trip.md>07.2024x$ trip.md"},
		},
		"title letters": {
			[]string{"the_big-DAY (one).MP4"}, map[string]any{"letters": "title"},
			[]string{"the_big-DAY (one).MP4>The_Big-Day (one).MP4"},
		},
		"belonging files share a stem": {
			[]string{"a.jpg", "a.raw", "a.jpg.xmp", "b.jpg"}, map[string]any{"pattern": "p{n}"},
			[]string{"a.jpg>p1.jpg", "a.raw>p1.raw", "a.jpg.xmp>p1.jpg.xmp", "b.jpg>p2.jpg"},
		},
		"one name from a pattern is numbered": {
			[]string{"x1.txt", "x2.txt"}, map[string]any{"find": `x\d`, "replace": "y", "regex": true},
			[]string{"x1.txt>y.txt", "x2.txt>y (1).txt"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			b := newJobBox(t)
			b.write(c.files...)
			plan, err := b.renamePlan(jobHere{}, c.args)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, change := range plan.Changes {
				got = append(got, filepath.Base(change.Path)+">"+filepath.Base(change.To))
			}
			slices.Sort(got)
			slices.Sort(c.want)
			if !slices.Equal(got, c.want) {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestRenameTakenNamesAndRings(t *testing.T) {
	b := newJobBox(t)
	b.write("d/one.txt", "d/two.txt", "d/right.txt", "d/new.txt")
	here := jobHere{Folder: b.path("d"), Chosen: []string{b.path("d/one.txt"), b.path("d/two.txt"), b.path("d/right.txt")}}
	list := func(pairs ...string) map[string]any {
		var names []map[string]string
		for i := 0; i < len(pairs); i += 2 {
			names = append(names, map[string]string{"file": pairs[i], "name": pairs[i+1]})
		}
		return map[string]any{"names": names}
	}

	// taken by one outside the job: numbered, and it says so
	plan, err := b.renamePlan(here, list("one.txt", "new", "right.txt", "right.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Changes) != 1 || filepath.Base(plan.Changes[0].To) != "new (1).txt" || len(plan.Left) != 1 || len(plan.Notes) != 1 {
		t.Fatalf("%+v", plan)
	}

	// an ending that is changed or missing is put back
	plan, err = b.renamePlan(here, list("one.txt", "uno.pdf", "two.txt", "St. Moritz"))
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(plan.Changes[0].To) != "uno.txt" || filepath.Base(plan.Changes[1].To) != "St. Moritz.txt" {
		t.Fatalf("%+v", plan.Changes)
	}

	// two names that swap
	plan, err = b.renamePlan(here, list("one.txt", "two.txt", "two.txt", "one.txt"))
	if err != nil {
		t.Fatal(err)
	}
	before := b.tree()
	if _, apiErr := applyJob(context.Background(), plan.ID); apiErr != nil {
		t.Fatal(apiErr)
	}
	if b.read("d/one.txt") != "content of d/two.txt" || b.read("d/two.txt") != "content of d/one.txt" {
		t.Fatal(b.tree())
	}
	if _, apiErr := backJob(context.Background(), plan.ID); apiErr != nil || b.tree() != before {
		t.Fatal(apiErr, b.tree())
	}

	for name, args := range map[string]any{
		"both one name":     list("one.txt", "z", "two.txt", "z"),
		"a slash":           list("one.txt", "../z"),
		"blank":             list("one.txt", "  "),
		"too long":          list("one.txt", strings.Repeat("é", 130)),
		"not there":         list("nine.txt", "z"),
		"above":             list("../d/one.txt", "z"),
		"twice":             list("one.txt", "y", "one.txt", "z"),
		"made up":           map[string]any{"pattern": "x", "recursive": true},
		"both ways":         map[string]any{"pattern": "x", "names": []any{map[string]string{"file": "one.txt", "name": "z"}}},
		"no rule":           map[string]any{},
		"slash pattern":     map[string]any{"pattern": "a/{name}"},
		"bad regex":         map[string]any{"find": "(", "regex": true},
		"like that already": map[string]any{"pattern": "{name}"},
	} {
		if plan, err := b.renamePlan(here, args); err == nil {
			t.Errorf("%s: %+v", name, plan.Changes)
		}
	}
}

func TestRenameByDate(t *testing.T) {
	b := newJobBox(t)
	b.write("IMG_20240714_153012.png", "PXL_20240714_153059123.jpg", "Screenshot_2024-07-15-08-05-00.png", "plain.jpg", "exif.jpg", "exif2.jpg")
	mtime := time.Date(2023, 1, 2, 3, 4, 0, 0, time.Local)
	for _, name := range []string{"exif.jpg", "exif2.jpg"} {
		os.WriteFile(b.path(name), datedJPEG("2022:05:06 07:08:09"), 0o600)
	}
	for _, name := range []string{"plain.jpg", "exif.jpg", "exif2.jpg", "IMG_20240714_153012.png"} {
		os.Chtimes(b.path(name), mtime, mtime)
	}
	plan := func() string {
		plan, err := b.renamePlan(jobHere{}, map[string]any{"pattern": "{date} {time}", "order": "date"})
		if err != nil {
			t.Fatal(err)
		}
		var lines []string
		for _, c := range plan.Changes {
			lines = append(lines, filepath.Base(c.Path)+">"+filepath.Base(c.To)+" "+c.Why)
		}
		return strings.Join(append(lines, plan.Notes...), "\n")
	}
	first := plan()
	for _, want := range []string{
		"exif.jpg>2022-05-06 07.08 1.jpg \n", "exif2.jpg>2022-05-06 07.08 2.jpg",
		"plain.jpg>2023-01-02 03.04.jpg date it last changed",
		"IMG_20240714_153012.png>2024-07-14 15.30 1.png date from the name",
		"PXL_20240714_153059123.jpg>2024-07-14 15.30 2.jpg date from the name",
		"Screenshot_2024-07-15-08-05-00.png>2024-07-15 08.05.png",
		"1 file holds no date, so the day it last changed is used",
	} {
		if !strings.Contains(first, want) {
			t.Errorf("no %q in:\n%s", want, first)
		}
	}
	if again := plan(); again != first {
		t.Errorf("another plan:\n%s", again)
	}
	for name, want := range map[string]bool{"2024-07-14": true, "20240431": false, "123456789012": false, "2024-07_14": false, "v2024": false} {
		if _, _, ok := dateInName(name); ok != want {
			t.Errorf("date in %q = %v", name, ok)
		}
	}
}

// Beside a date the numbers begin again each day, in the order the photos were taken.
func TestRenameCountsEachDay(t *testing.T) {
	for pattern, want := range map[string]string{
		"{date}-{n}": "b.jpg>2022-05-06-1.jpg c.jpg>2022-05-06-2.jpg a.jpg>2022-05-07-1.jpg",
		"{date}":     "b.jpg>2022-05-06 1.jpg c.jpg>2022-05-06 2.jpg a.jpg>2022-05-07.jpg",
		"Trip {n}":   "a.jpg>Trip 1.jpg b.jpg>Trip 2.jpg c.jpg>Trip 3.jpg",
	} {
		b := newJobBox(t)
		for name, when := range map[string]string{"a.jpg": "2022:05:07 10:00:00", "b.jpg": "2022:05:06 09:00:00", "c.jpg": "2022:05:06 11:00:00"} {
			os.WriteFile(b.path(name), datedJPEG(when), 0o600)
		}
		plan, err := b.renamePlan(jobHere{}, map[string]any{"pattern": pattern})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, c := range plan.Changes {
			got = append(got, filepath.Base(c.Path)+">"+filepath.Base(c.To))
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %s", pattern, strings.Join(got, " "))
		}
	}
}

// A folder that is locked is refused before the person is asked.
func TestLockedFolderGetsNoPlan(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may write anywhere")
	}
	b := newJobBox(t)
	b.write("d/a.txt")
	os.Chmod(b.path("d"), 0o500)
	t.Cleanup(func() { os.Chmod(b.path("d"), 0o700) })
	for tool, args := range map[string]string{"files_rename": `{"pattern":"x {n}"}`, "files_trash": `{"files":["a.txt"]}`, "files_sort": `{"by":"kind"}`} {
		if _, err := runTool(t.Context(), jobHere{Folder: b.path("d")}, tool, json.RawMessage(args)); err == nil || !strings.Contains(err.Error(), "may not change anything in \"~/d\"") {
			t.Error(tool, err)
		}
		server := &mcpServer{here: func() (jobHere, error) { return jobHere{Folder: b.path("d")}, nil }}
		said, _ := json.Marshal(server.call(t.Context(), tool, json.RawMessage(args)))
		if !strings.Contains(string(said), "No plan was made and nothing will change. Say this to the person") {
			t.Error(string(said))
		}
	}
}

// A folder leaves its place only when it can be written itself, and what is
// refused says why, with nothing untrue before it.
func TestRefusalsSayOnlyWhatIsTrue(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may write anywhere")
	}
	b := newJobBox(t)
	b.write("d/a.txt", "d/shut/b.txt")
	_ = os.Mkdir(b.path("empty"), 0o700)
	os.Chmod(b.path("d/shut"), 0o500)
	t.Cleanup(func() { os.Chmod(b.path("d/shut"), 0o700) })
	for _, c := range [][4]string{
		{"d", "files_trash", `{"files":["shut"]}`, "Left alone, is a locked folder: 1 (~/d/shut)"},
		{"d", "files_trash", `{"files":["shut/b.txt"]}`, "Left alone, lies in a locked folder: 1 (~/d/shut/b.txt)"},
		{"d", "files_rename", `{"names":[{"file":"shut/b.txt","name":"c"}]}`, "Left alone, lies in a locked folder: 1 (~/d/shut/b.txt)"},
		{"d", "files_rename", `{"find":"zzz","replace":"y","files":["a.txt"]}`, "Left alone, has that name already: 1 (~/d/a.txt)"},
		{"d", "files_smaller", `{"files":["a.txt"],"to_mb":1}`, "Left alone, is small enough already: 1 (~/d/a.txt)"},
		{"d", "files_trash", `{"what":["copies"]}`, "There is nothing like that here to throw away."},
		{"empty", "files_rename", `{"pattern":"x {n}"}`, "There is no file here to rename."},
		{"empty", "files_sort", `{"by":"kind"}`, "There is no file here to sort."},
		{"empty", "files_smaller", `{"to_mb":1}`, "There is no file here to make smaller."},
	} {
		if _, err := runTool(t.Context(), jobHere{Folder: b.path(c[0])}, c[1], json.RawMessage(c[2])); err == nil || err.Error() != c[3] {
			t.Errorf("%s %s: %v", c[1], c[2], err)
		}
	}
	answer, err := runTool(t.Context(), jobHere{Folder: b.path("d")}, "files_trash", json.RawMessage(`{"files":["a.txt","shut"]}`))
	if err != nil || len(answer.Plan.Changes) != 1 {
		t.Fatal(answer.Text, err)
	}
	if _, err := applyJob(t.Context(), answer.Plan.ID); err != nil {
		t.Fatal("offered and then refused:", err)
	}
}

// One locked folder below does not stop what can be done beside it.
func TestLockedFolderBelowIsLeftAlone(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may write anywhere")
	}
	b := newJobBox(t)
	b.write("d/a.txt", "d/in/b.txt")
	os.Chmod(b.path("d/in"), 0o500)
	t.Cleanup(func() { os.Chmod(b.path("d/in"), 0o700) })
	answer, err := runTool(t.Context(), jobHere{Folder: b.path("d")}, "files_trash", json.RawMessage(`{"files":["a.txt","in/b.txt"]}`))
	if err != nil || len(answer.Plan.Changes) != 1 || !strings.Contains(answer.Text, "Left alone, lies in a locked folder: 1 (~/d/in/b.txt)") {
		t.Fatal(err, answer.Text)
	}
}

func TestRenamePlanTextIsShort(t *testing.T) {
	b := newJobBox(t)
	for i := range 60 {
		b.write("f" + strings.Repeat("i", i+1))
	}
	b.write("p/go.mod")
	answer, err := runTool(context.Background(), jobHere{}, "files_rename", json.RawMessage(`{"pattern":"n {n}"}`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(answer.Text, "\n") > 14 || !strings.Contains(answer.Text, "and 52 more") || !strings.Contains(answer.Text, "Nothing has changed") {
		t.Fatal(answer.Text)
	}
	view := planView(answer.Plan)
	if len(view["rows"].([]map[string]string)) != planRows || view["total"] != 60 || view["yes"] != "Rename" {
		t.Fatalf("%+v", view)
	}
}

func (b *jobBox) renamePlan(here jobHere, args any) (*JobPlan, error) {
	raw, err := json.Marshal(args)
	if err != nil {
		b.t.Fatal(err)
	}
	answer, err := runTool(context.Background(), here, "files_rename", raw)
	return answer.Plan, err
}

// "The pictures" is said in one word, by any of its names, and the films, papers
// and folders beside them are left alone. A file or folder of that name comes first.
func TestRenameOneKind(t *testing.T) {
	b := newJobBox(t)
	b.write("d/a.jpg", "d/b.PNG", "d/c.pdf", "d/d.mp4", "d/.e.jpg", "d/In.jpg/x")
	for _, word := range []string{"pictures", "Picture", "photos", "images"} {
		answer, err := b.tool("files_rename", "d", nil, map[string]any{"pattern": "Trip {n}", "files": []string{word}})
		if err != nil {
			t.Fatal(word, err)
		}
		if got := b.planned(answer.Plan); !slices.Equal(got, []string{"d/a.jpg>d/Trip 1.jpg", "d/b.PNG>d/Trip 2.PNG"}) {
			t.Errorf("%s: %q", word, got)
		}
	}
	if _, err := b.tool("files_rename", "d", nil, map[string]any{"pattern": "{n}", "files": []string{"sounds"}}); err == nil {
		t.Error("a kind of which there is none made a plan")
	}
	b.write("d/pictures")
	answer, err := b.tool("files_rename", "d", nil, map[string]any{"pattern": "x", "files": []string{"pictures"}})
	if err != nil || !slices.Equal(b.planned(answer.Plan), []string{"d/pictures>d/x"}) {
		t.Errorf("%v %v", answer.Plan, err)
	}
}

// The folders in a folder are nobody's business when its files get new names;
// one that was chosen is told.
func TestFoldersThatStayAreToldOnlyWhenChosen(t *testing.T) {
	b := newJobBox(t)
	b.write("d/a.jpg", "d/sub/x", "d/other/x")
	answer, err := b.tool("files_rename", "d", nil, map[string]any{"pattern": "Trip"})
	if err != nil || planView(answer.Plan)["note"] != "" {
		t.Fatalf("%v %v", answer.Plan, err)
	}
	answer, err = b.tool("files_sort", "d", []string{"d/a.jpg", "d/sub"}, map[string]any{"by": "kind"})
	if err != nil || planView(answer.Plan)["note"] != "1 item stays as it is." {
		t.Fatalf("%v %v", answer.Plan, err)
	}
}
