// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func (b *jobBox) tool(name, folder string, chosen []string, args map[string]any) (jobAnswer, error) {
	raw, err := json.Marshal(args)
	if err != nil {
		b.t.Fatal(err)
	}
	here := jobHere{Folder: b.path(folder)}
	for _, c := range chosen {
		here.Chosen = append(here.Chosen, b.path(c))
	}
	return runTool(context.Background(), here, name, raw)
}

// planned lists what a plan does, paths below home.
func (b *jobBox) planned(plan *JobPlan) (lines []string) {
	rel := func(path string) string { r, _ := filepath.Rel(b.home, path); return r }
	for _, c := range plan.Changes {
		switch c.Do {
		case jobFolder:
			lines = append(lines, "new "+rel(c.To))
		case jobTrash:
			lines = append(lines, "trash "+rel(c.Path))
		default:
			lines = append(lines, rel(c.Path)+">"+rel(c.To))
		}
	}
	slices.Sort(lines)
	return lines
}

// whole does a plan, checks the files are where it said, and puts it back.
func (b *jobBox) whole(plan *JobPlan) {
	b.t.Helper()
	before := b.tree()
	if _, err := applyJob(context.Background(), plan.ID); err != nil {
		b.t.Fatal(err)
	}
	for _, c := range plan.Changes {
		if c.Path != "" {
			if _, err := os.Lstat(c.Path); err == nil {
				b.t.Errorf("%s is still there", c.Path)
			}
		}
		if c.To != "" {
			if _, err := os.Lstat(c.To); err != nil {
				b.t.Errorf("%s is missing", c.To)
			}
		}
	}
	if _, err := backJob(context.Background(), plan.ID); err != nil {
		b.t.Fatal(err)
	}
	if after := b.tree(); after != before {
		b.t.Errorf("not as before:\n%s\nwas:\n%s", after, before)
	}
}

func (b *jobBox) left(plan *JobPlan) map[string]string {
	left := map[string]string{}
	for _, l := range plan.Left {
		left[filepath.Base(l.Path)] = l.Why
	}
	return left
}

func TestSortByKindFromPlanToUndo(t *testing.T) {
	b := newJobBox(t)
	b.write("d/a.jpg", "d/a.xmp", "d/film.mp4", "d/film.srt", "d/song.mp3", "d/letter.pdf", "d/tool.AppImage", "d/pack.zip",
		"d/odd.xyz", "d/.hidden", "d/half.iso", "d/half.iso.part", "d/videos/old.mp4", "d/Pictures/a.jpg", "d/sub/x.jpg", "d/now.txt")
	if err := os.Symlink("a.jpg", b.path("d/link.jpg")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(b.path("d/now.txt"), time.Now(), time.Now()); err != nil {
		t.Fatal(err)
	}
	answer, err := b.tool("files_sort", "d", nil, map[string]any{"by": "kind"})
	if err != nil {
		t.Fatal(err)
	}
	plan := answer.Plan
	want := []string{
		"d/a.jpg>d/Pictures/a (1).jpg", "d/a.xmp>d/Pictures/a (1).xmp", "d/film.mp4>d/videos/film.mp4", "d/film.srt>d/videos/film.srt",
		"d/letter.pdf>d/Documents/letter.pdf", "d/pack.zip>d/Archives/pack.zip", "d/song.mp3>d/Sound/song.mp3", "d/tool.AppImage>d/Programs/tool.AppImage",
		"new d/Archives", "new d/Documents", "new d/Programs", "new d/Sound",
	}
	if got := b.planned(plan); !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
	if plan.Says != "8 files move into 6 folders" || plan.Yes != "Move" {
		t.Errorf("says %q, %q", plan.Says, plan.Yes)
	}
	left := b.left(plan)
	for name, why := range map[string]string{"odd.xyz": "fits no folder", ".hidden": "is hidden", "half.iso": "is a download that is not finished",
		"half.iso.part": "is a download that is not finished", "link.jpg": whyShortcut, "now.txt": "changed just now"} {
		if left[name] != why {
			t.Errorf("%s: %q", name, left[name])
		}
	}
	b.whole(plan)
}

func TestSortByDate(t *testing.T) {
	b := newJobBox(t)
	b.write("d/a.txt", "d/IMG_20230505_101010.jpg", "d/2001-01-01 note.txt")
	if err := os.WriteFile(b.path("d/shot.jpg"), datedJPEG("2022:07:08 09:00:00"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2024, 3, 9, 12, 0, 0, 0, time.Local)
	if err := os.Chtimes(b.path("d/shot.jpg"), old, old); err != nil {
		t.Fatal(err)
	}
	answer, err := b.tool("files_sort", "d", nil, map[string]any{"by": "month"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"d/2001-01-01 note.txt>d/2024-03/2001-01-01 note.txt", "d/IMG_20230505_101010.jpg>d/2023-05/IMG_20230505_101010.jpg",
		"d/a.txt>d/2024-03/a.txt", "d/shot.jpg>d/2022-07/shot.jpg", "new d/2022-07", "new d/2023-05", "new d/2024-03"}
	if got := b.planned(answer.Plan); !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
	b.whole(answer.Plan)
	answer, err = b.tool("files_sort", "d", []string{"d/a.txt"}, map[string]any{"by": "year"})
	if err != nil || !slices.Equal(b.planned(answer.Plan), []string{"d/a.txt>d/2024/a.txt", "new d/2024"}) {
		t.Fatalf("chosen only: %v %q", err, b.planned(answer.Plan))
	}
}

func TestSortGroups(t *testing.T) {
	b := newJobBox(t)
	b.write("d/May invoice.pdf", "d/Rechnung 2.jpg", "d/invoice song.mp3", "d/scan.png", "d/b.txt")
	answer, err := b.tool("files_sort", "d", nil, map[string]any{"rest": "Other", "groups": []map[string]any{
		{"folder": "Invoices", "match": []string{"*invoice*.pdf", "rechnung"}},
		{"folder": "Sound", "match": []string{"invoice"}, "kinds": []string{"audio"}},
		{"folder": "Picked", "files": []string{"scan.png"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"d/May invoice.pdf>d/Invoices/May invoice.pdf", "d/Rechnung 2.jpg>d/Invoices/Rechnung 2.jpg", "d/b.txt>d/Other/b.txt",
		"d/invoice song.mp3>d/Sound/invoice song.mp3", "d/scan.png>d/Picked/scan.png", "new d/Invoices", "new d/Other", "new d/Picked", "new d/Sound"}
	if got := b.planned(answer.Plan); !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
	b.whole(answer.Plan)
}

func TestSortRefuses(t *testing.T) {
	b := newJobBox(t)
	b.write("code/.git/HEAD", "code/a.jpg", "d/a.jpg", "d/Pictures")
	for name, c := range map[string]struct {
		folder, say string
		args        map[string]any
	}{
		"a project":           {"code", "project", map[string]any{"by": "kind"}},
		"a file in the way":   {"d", "there is a file called", map[string]any{"by": "kind"}},
		"neither":             {"d", "give by or groups", map[string]any{}},
		"a way out":           {"d", "cannot be the name", map[string]any{"groups": []map[string]any{{"folder": "../x", "match": []string{"a"}}}}},
		"a group of nothing":  {"d", "says nothing", map[string]any{"groups": []map[string]any{{"folder": "x"}}}},
		"a system folder":     {"d", "left alone", map[string]any{"by": "kind", "folder": "/etc"}},
		"a file of elsewhere": {"d", "not loose", map[string]any{"by": "kind", "files": []string{b.path("code/a.jpg")}}},
	} {
		if _, err := b.tool("files_sort", c.folder, nil, c.args); err == nil || !strings.Contains(err.Error(), c.say) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A model that says both means the folders it named.
func TestSortGroupsWin(t *testing.T) {
	b := newJobBox(t)
	b.write("d/a.mp4", "d/b.jpg")
	answer, err := b.tool("files_sort", "d", nil, map[string]any{"by": "kind", "groups": []map[string]any{{"folder": "Films", "kinds": []string{"film"}}}})
	if err != nil || len(answer.Plan.Changes) != 2 || answer.Plan.Changes[1].To != b.path("d/Films/a.mp4") && answer.Plan.Changes[0].To != b.path("d/Films/a.mp4") {
		t.Fatalf("%v %+v", err, answer.Plan)
	}
}

// A group that names files takes those and no other. What keeps the same name and
// stays is told, so that the model can ask for it.
func TestSortNamedFilesOnly(t *testing.T) {
	names := []string{"d/a.jpg", "d/a.xmp", "d/a.jpg.pp3", "d/b.jpg", "d/b.xmp", "d/c.txt"}
	groups := func(more map[string]any, list ...map[string]any) map[string]any {
		args := map[string]any{"groups": list}
		for k, v := range more {
			args[k] = v
		}
		return args
	}
	a := map[string]any{"folder": "Best", "files": []string{"a.jpg"}}
	for _, c := range []struct {
		name   string
		args   map[string]any
		chosen []string
		want   []string
		stays  []string
	}{
		{"one named", groups(nil, a), nil, []string{"d/a.jpg>d/Best/a.jpg", "new d/Best"}, []string{"a.jpg.pp3", "a.xmp"}},
		{"two of three named", groups(nil, map[string]any{"folder": "Best", "files": []string{"a.jpg", "a.xmp"}}), nil,
			[]string{"d/a.jpg>d/Best/a.jpg", "d/a.xmp>d/Best/a.xmp", "new d/Best"}, []string{"a.jpg.pp3"}},
		{"the side file named", groups(nil, map[string]any{"folder": "Notes", "files": []string{"b.xmp"}}), nil,
			[]string{"d/b.xmp>d/Notes/b.xmp", "new d/Notes"}, []string{"b.jpg"}},
		{"the others go to rest", groups(map[string]any{"rest": "Other"}, a), nil,
			[]string{"d/a.jpg.pp3>d/Other/a.jpg.pp3", "d/a.jpg>d/Best/a.jpg", "d/a.xmp>d/Other/a.xmp", "d/b.jpg>d/Other/b.jpg", "d/b.xmp>d/Other/b.xmp",
				"d/c.txt>d/Other/c.txt", "new d/Best", "new d/Other"}, nil},
		{"a pattern beside it", groups(nil, a, map[string]any{"folder": "Notes", "match": []string{"*.xmp"}}), nil,
			[]string{"d/a.jpg.pp3>d/Notes/a.jpg.pp3", "d/a.jpg>d/Best/a.jpg", "d/a.xmp>d/Notes/a.xmp", "d/b.jpg>d/Notes/b.jpg", "d/b.xmp>d/Notes/b.xmp", "new d/Best", "new d/Notes"}, nil},
		{"named for the whole sort", map[string]any{"by": "kind", "files": []string{"a.jpg", "c.txt"}}, nil,
			[]string{"d/a.jpg>d/Pictures/a.jpg", "d/c.txt>d/Documents/c.txt", "new d/Documents", "new d/Pictures"}, []string{"a.jpg.pp3", "a.link", "a.xmp"}},
		{"chosen in the window", map[string]any{"by": "kind"}, []string{"d/b.jpg"}, []string{"d/b.jpg>d/Pictures/b.jpg", "new d/Pictures"}, []string{"b.xmp"}},
		{"what does not move leaves nothing behind", groups(nil, map[string]any{"folder": "Best", "files": []string{"c.txt"}}), nil,
			[]string{"d/c.txt>d/Best/c.txt", "new d/Best"}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newJobBox(t)
			b.write(names...)
			b.write("d/a/in.txt", "d/b/in.txt") // folders of these names are no files that belong to them
			if err := os.Symlink("c.txt", b.path("d/a.link")); err != nil {
				t.Fatal(err)
			}
			answer, err := b.tool("files_sort", "d", c.chosen, c.args)
			if err != nil {
				t.Fatal(err)
			}
			if got := b.planned(answer.Plan); !slices.Equal(got, c.want) {
				t.Fatalf("got %q", got)
			}
			var stays []string
			for name, why := range b.left(answer.Plan) {
				if why == whyNamesake {
					stays = append(stays, name)
				}
			}
			slices.Sort(stays)
			if why := b.left(answer.Plan)["a.link"]; len(c.args) == 1 && c.chosen == nil && why != whyShortcut {
				t.Errorf("the shortcut stays because it %q", why)
			}
			if !slices.Equal(stays, c.stays) {
				t.Errorf("stays by name %q, want %q", stays, c.stays)
			}
			said := planText(answer.Plan, jobHere{Folder: b.path("d")})
			if strings.Contains(said, whyNamesake) != (len(c.stays) > 0) || len(c.stays) > 0 && !strings.Contains(said, c.stays[0]) {
				t.Errorf("the model reads:\n%s", said)
			}
			b.whole(answer.Plan)
		})
	}
}

// A sort by kind, month or pattern keeps side files with their photo or film, and
// says which ones come along only for that.
func TestSortSaysWhatGoesAlong(t *testing.T) {
	for _, c := range []struct {
		name  string
		files []string
		args  map[string]any
		note  string // "" is none
	}{
		{"kind", []string{"d/a.jpg", "d/a.xmp", "d/b.jpg"}, map[string]any{"by": "kind"}, "1 file goes along with another of the same name: a.xmp"},
		{"kind, both pictures", []string{"d/a.jpg", "d/a.dng"}, map[string]any{"by": "kind"}, ""},
		{"kind, many", []string{"d/a.jpg", "d/a.xmp", "d/b.mp4", "d/b.srt", "d/c.jpg", "d/c.xmp", "d/e.jpg", "d/e.xmp"}, map[string]any{"by": "kind"},
			"4 files go along with others of the same name: a.xmp, b.srt, c.xmp, ..."},
		{"pattern", []string{"d/sea.jpg", "d/sea.xmp", "d/hill.jpg"}, map[string]any{"groups": []map[string]any{{"folder": "Sea", "match": []string{"sea*.jpg"}}}},
			"1 file goes along with another of the same name: sea.xmp"},
		{"pattern takes both", []string{"d/sea.jpg", "d/sea.xmp"}, map[string]any{"groups": []map[string]any{{"folder": "Sea", "match": []string{"sea"}}}}, ""},
		{"same month", []string{"d/a.jpg", "d/a.xmp"}, map[string]any{"by": "month"}, ""},
		{"another month", []string{"d/IMG_20230505_101010.jpg", "d/IMG_20230505_101010.txt"}, map[string]any{"by": "month"},
			"1 file goes along with another of the same name: IMG_20230505_101010.txt"},
		{"named", []string{"d/a.jpg", "d/a.xmp"}, map[string]any{"groups": []map[string]any{{"folder": "Best", "files": []string{"a.jpg", "a.xmp"}}}}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newJobBox(t)
			b.write(c.files...)
			answer, err := b.tool("files_sort", "d", nil, c.args)
			if err != nil {
				t.Fatal(err)
			}
			note, _ := planView(answer.Plan)["note"].(string)
			if c.note == "" && strings.Contains(note, "along") || !strings.Contains(note, c.note) {
				t.Errorf("the person reads %q", note)
			}
			said := planText(answer.Plan, jobHere{Folder: b.path("d")})
			if strings.Contains(said, "\x00") || strings.Contains(said, "along") != (c.note != "") || c.note != "" && !strings.Contains(said, "~/d/") {
				t.Errorf("the model reads:\n%s", said)
			}
			b.whole(answer.Plan)
		})
	}
}
