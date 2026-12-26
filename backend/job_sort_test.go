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
