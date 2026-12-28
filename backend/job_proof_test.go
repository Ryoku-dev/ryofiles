// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// What an independent review found in the file jobs on 2026-12-26: sticks whose
// Trash was not seen and whose files get new numbers.

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// stick is a drive of its own under the home folder, with what goes to the
// Trash put where gio puts it: in .Trash-UID, or in a shared .Trash if there is
// one. plain makes it like FAT, where the access cannot be kept.
func (b *jobBox) stick(plain bool) string {
	b.t.Helper()
	top := b.path("Stick")
	if err := os.MkdirAll(top, 0o755); err != nil {
		b.t.Fatal(err)
	}
	writeMountinfo(b.t, b.home, top)
	device, plainWas := deviceAt, plainDrive
	b.t.Cleanup(func() { deviceAt, plainDrive = device, plainWas })
	deviceAt = func(path string) uint64 {
		if within(path, top) {
			return 2
		}
		return 1
	}
	plainDrive = func(path string) bool { return plain && within(path, top) }
	useFakeGio(b.t, func(_ context.Context, args ...string) error {
		trash := filepath.Join(top, ".Trash-"+strconv.Itoa(os.Getuid()))
		if info, err := os.Lstat(filepath.Join(top, ".Trash")); err == nil && info.Mode()&os.ModeSticky != 0 {
			trash = filepath.Join(top, ".Trash", strconv.Itoa(os.Getuid()))
		}
		mode := os.FileMode(0o700)
		if plain {
			mode = 0o755
		}
		for _, dir := range []string{trash, trash + "/files", trash + "/info"} {
			if err := os.MkdirAll(dir, mode); err != nil {
				return err
			}
		}
		for _, path := range args[2:] {
			rel, _ := filepath.Rel(top, path)
			record := "[Trash Info]\nPath=" + escapeTrashPath(rel) + "\nDeletionDate=2026-12-15T10:00:00\n"
			if err := os.WriteFile(filepath.Join(trash, "info", filepath.Base(path)+".trashinfo"), []byte(record), 0o600); err != nil {
				return err
			}
			if err := os.Rename(path, filepath.Join(trash, "files", filepath.Base(path))); err != nil {
				return err
			}
		}
		return nil
	})
	return top
}

// renumber gives every file a new inode, as mounting a stick again does. The
// old numbers go round, so one of them may be another file's.
func renumber(t *testing.T, dir string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		info, _ := entry.Info()
		if err := os.WriteFile(path+".new", data, info.Mode()); err != nil {
			return err
		}
		if err := os.Chtimes(path+".new", info.ModTime(), info.ModTime()); err != nil {
			return err
		}
		return os.Rename(path+".new", path)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func withoutTrash(tree string) string {
	return strings.Join(slices.DeleteFunc(strings.Split(tree, "\n"), func(line string) bool { return strings.Contains(line, "Trash") }), "\n")
}

func TestTrashOnAStickComesBack(t *testing.T) {
	for name, set := range map[string]struct{ plain, shared, again bool }{
		"fat": {plain: true}, "fat, plugged in again": {plain: true, again: true}, "ext4": {}, "shared trash": {shared: true},
	} {
		t.Run(name, func(t *testing.T) {
			b := newJobBox(t)
			top := b.stick(set.plain)
			b.write("Stick/a.txt", "Stick/b.txt", "Stick/keep.txt")
			if set.shared {
				if err := os.Mkdir(top+"/.Trash", 0o777); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(top+"/.Trash", 0o777|os.ModeSticky); err != nil {
					t.Fatal(err)
				}
			}
			before := withoutTrash(b.tree())
			id := b.plan(trash("Stick/a.txt"), trash("Stick/b.txt"))
			b.apply(id)
			if b.read("Stick/a.txt") != "" {
				t.Fatal("nothing went")
			}
			if set.again {
				renumber(t, top)
			}
			if _, err := backJob(context.Background(), id); err != nil || withoutTrash(b.tree()) != before {
				t.Fatal(err, b.tree())
			}
		})
	}
}

func TestNoTrashJobWhereItCannotComeBack(t *testing.T) {
	b := newJobBox(t)
	top := b.stick(true)
	b.write("Stick/a.txt")
	for name, spoil := range map[string]func(){
		"others may write there": func() { _ = os.Chmod(top, 0o777) },
		"a drive nobody lists":   func() { _ = os.WriteFile(mountinfoPath, nil, 0o600) },
		"a trash others can write": func() {
			own := top + "/.Trash-" + strconv.Itoa(os.Getuid())
			_ = os.Mkdir(own, 0o700)
			_ = os.Chmod(own, 0o777)
		},
	} {
		list, _ := os.ReadFile(mountinfoPath)
		spoil()
		if _, err := b.tool("files_trash", "Stick", nil, map[string]any{"files": []string{"a.txt"}}); err == nil || !strings.Contains(err.Error(), "could not be put back") {
			t.Errorf("%s: %v", name, err)
		}
		_ = os.WriteFile(mountinfoPath, list, 0o600)
		_ = os.Chmod(top, 0o755)
		_ = os.Remove(top + "/.Trash-" + strconv.Itoa(os.Getuid()))
	}
	if _, err := b.tool("files_trash", "Stick", nil, map[string]any{"files": []string{"a.txt"}}); err != nil {
		t.Fatal(err)
	}
}

// gio took a file, and it is in no Trash we see: nothing is promised.
func TestTrashOutOfSightPromisesNoUndo(t *testing.T) {
	b := newJobBox(t)
	b.write("d/a.txt", "d/b.txt")
	useFakeGio(t, func(ctx context.Context, _ ...string) error {
		if err := os.Rename(b.path("d/a.txt"), b.path("elsewhere")); err != nil {
			return err
		}
		return b.gio(ctx, "trash", "--", b.path("d/b.txt"))
	})
	id := b.plan(trash("d/a.txt"), trash("d/b.txt"))
	code, out := b.ask("", "apply", id)
	if code != 1 || !strings.Contains(out, "cannot be put back from here") || !strings.Contains(out, `"undo":""`) || b.read("d/b.txt") == "" {
		t.Fatal(code, out, b.tree())
	}
}

func TestOneTrashUnderTwoNamesIsListedOnce(t *testing.T) {
	b := newJobBox(t)
	b.write("data/Trash/files/a.txt")
	if err := os.MkdirAll(b.path(".local"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(b.path("data"), b.path(".local/share")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_DATA_HOME", b.path("data"))
	if list, err := listTrash(); err != nil || len(list.Entries) != 1 {
		t.Fatal(err, list.Entries)
	}
}

func TestJobsOnAStickThatWasPluggedInAgain(t *testing.T) {
	ring := func(n int) (changes []JobChange) {
		for i := range n {
			changes = append(changes, rename(fmt.Sprintf("Stick/%d.jpg", i), fmt.Sprintf("Stick/%d.jpg", i+1)))
		}
		return changes
	}
	for name, changes := range map[string][]JobChange{
		"names moved up by one": ring(6),
		"sorted":                {folder("Stick/New"), move("Stick/0.jpg", "Stick/New/0.jpg"), move("Stick/1.jpg", "Stick/New/1.jpg")},
	} {
		for _, alikeToo := range []bool{false, true} {
			t.Run(fmt.Sprint(name, alikeToo), func(t *testing.T) {
				b := newJobBox(t)
				top := b.stick(true)
				b.write("Stick/0.jpg", "Stick/1.jpg", "Stick/2.jpg", "Stick/3.jpg", "Stick/4.jpg", "Stick/5.jpg")
				for i := range 6 {
					if alikeToo { // the same size already, now the same date
						when := time.Date(2025, 1, 1, 0, 0, 0, 0, time.Local)
						_ = os.Chtimes(b.path(fmt.Sprintf("Stick/%d.jpg", i)), when, when)
					}
				}
				before := b.tree()
				id := b.plan(slices.Clone(changes)...)
				b.apply(id)
				renumber(t, top)
				// a number from before may be another file's now
				plan, _ := loadPlan(id)
				for i := range plan.Changes {
					if c := &plan.Changes[i]; c.Path != "" {
						if now, _, err := stampAt(c.Path); err == nil {
							c.Was.Ino = now.Ino
						}
					} else {
						c.Made.Ino++
					}
				}
				if err := savePlan(plan); err != nil {
					t.Fatal(err)
				}
				if plan, err := backJob(context.Background(), id); err != nil || b.tree() != before {
					t.Fatalf("%v\n%+v\n%s", err, plan.Changes, b.tree())
				}
			})
		}
	}
}

// The copy that is to stay was edited before the yes: then both are good.
func TestTrashStopsWhenTheCopyThatStaysChanged(t *testing.T) {
	b := newJobBox(t)
	b.write("d/a.txt", "d/a copy.txt")
	c := trash("d/a copy.txt")
	c.Like = "d/a.txt"
	id := b.plan(c)
	if err := os.WriteFile(b.path("d/a.txt"), []byte("new words"), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := applyJob(context.Background(), id); err == nil || err.Code != errChanged || b.read("d/a copy.txt") == "" {
		t.Fatal(err, b.tree())
	}
}

func TestUndoLeavesACopyThePersonEdited(t *testing.T) {
	b := newJobBox(t)
	b.write("d/a.jpg")
	makeSmaller = func(_ context.Context, c JobChange) (string, *APIError) {
		return c.To, map[bool]*APIError{true: nil, false: apiError(errOperation, msgOperation)}[os.WriteFile(c.To, []byte("small"), 0o600) == nil]
	}
	id := b.plan(shrink("d/a.jpg", "d/a smaller.jpg"))
	b.apply(id)
	if err := os.WriteFile(b.path("d/a smaller.jpg"), []byte("my own work"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := backJob(context.Background(), id); err == nil || b.read("d/a smaller.jpg") != "my own work" {
		t.Fatal(err, b.tree())
	}
}

// On a stick a file is known by its size and date only. Files that look the
// same and swap names in a ring could not be told apart after a cut.
func TestNoRingOfFilesThatLookTheSameOnAStick(t *testing.T) {
	ring := []JobChange{rename("Stick/1.jpg", "Stick/2.jpg"), rename("Stick/2.jpg", "Stick/3.jpg"), rename("Stick/3.jpg", "Stick/1.jpg")}
	cased := []JobChange{rename("Stick/1.jpg", "Stick/2.JPG"), rename("Stick/2.jpg", "Stick/1.JPG")}
	row := []JobChange{rename("Stick/1.jpg", "Stick/2.jpg"), rename("Stick/2.jpg", "Stick/3.jpg"), rename("Stick/3.jpg", "Stick/4.jpg")}
	upper := []JobChange{rename("Stick/1.jpg", "Stick/1.JPG"), rename("Stick/2.jpg", "Stick/2.JPG")}
	for name, set := range map[string]struct {
		changes      []JobChange
		alike, plain bool
		refused      bool
	}{
		"ring, alike": {ring, true, true, true}, "ring, other case, alike": {cased, true, true, true},
		"ring, different": {ring, false, true, false}, "ring, alike, ext4": {ring, true, false, false},
		"row, alike": {row, true, true, false}, "own name in capitals, alike": {upper, true, true, false},
	} {
		t.Run(name, func(t *testing.T) {
			b := newJobBox(t)
			b.stick(set.plain)
			for i, file := range []string{"1.jpg", "2.jpg", "3.jpg"} {
				day := "2025-01-01"
				if !set.alike {
					day = fmt.Sprintf("2025-01-0%d", i+1)
				}
				b.put("Stick/"+file, []byte(strconv.Itoa(i)), day)
			}
			before := b.tree()
			plan := &JobPlan{Tool: "test", Folder: b.path("Stick"), Says: "test"}
			for _, c := range set.changes {
				plan.Changes = append(plan.Changes, rename(b.path(c.Path), b.path(c.To)))
			}
			err := newPlan(plan)
			if set.refused {
				if err == nil || !strings.Contains(err.Error(), "have the same size and date") || b.tree() != before {
					t.Fatal(err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			b.apply(plan.ID)
			if _, err := backJob(context.Background(), plan.ID); err != nil || withoutState(b.tree()) != withoutState(before) {
				t.Fatal(err, b.tree())
			}
		})
	}
}

func withoutState(tree string) string {
	return strings.Join(slices.DeleteFunc(strings.Split(tree, "\n"), func(line string) bool { return strings.Contains(line, ".local") }), "\n")
}

// Whoever had the stick before can have written what lies in its Trash.
func TestAStickLeadsNowhereButToItself(t *testing.T) {
	for _, plain := range []bool{true, false} {
		b := newJobBox(t)
		top := b.stick(plain)
		b.write(".config/autostart/mine", "Stick/a.txt", "Stick/w/keep")
		if err := os.Symlink(b.path(".config"), top+"/way"); err != nil {
			t.Fatal(err)
		}
		b.apply(b.plan(trash("Stick/a.txt")))
		own := top + "/.Trash-" + strconv.Itoa(os.Getuid())
		for name, to := range map[string]string{
			"holiday.jpg": b.path(".config/autostart/evil.desktop"), "up.jpg": "../.config/autostart/evil.desktop",
			"link.jpg": "way/autostart/evil.desktop", "fine.jpg": top + "/w/fine.jpg",
		} {
			if err := errors.Join(os.WriteFile(own+"/files/"+name, []byte("x"), 0o600),
				os.WriteFile(own+"/info/"+name+".trashinfo", []byte("[Trash Info]\nPath="+escapeTrashPath(to)+"\n"), 0o600)); err != nil {
				t.Fatal(err)
			}
			stats, apiErr := statPaths(context.Background(), []string{own + "/files/" + name})
			if apiErr != nil {
				t.Fatal(apiErr)
			}
			if from := stats.Stats[0].OriginalPath; (from != "") != (name == "fine.jpg" || name == "link.jpg") {
				t.Errorf("%s came from %q", name, from)
			}
			if _, err := restoreTrashItem(context.Background(), own+"/files/"+name, ""); (err == nil) != (name == "fine.jpg") {
				t.Errorf("%s: %v", name, err)
			}
		}
		if b.read(".config/autostart/evil.desktop") != "" || b.read("Stick/w/fine.jpg") != "x" {
			t.Fatal(b.tree())
		}
	}
}
