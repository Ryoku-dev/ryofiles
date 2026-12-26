// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// jobBox is a home folder of its own, with a gio that moves into its Trash.
type jobBox struct {
	t    *testing.T
	home string
	// trashFails makes the fake gio leave this name and report a failure
	trashFails string
	trashed    func()
}

func newJobBox(t *testing.T) *jobBox {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(home, ".run"))
	mounts, smaller := mountinfoPath, makeSmaller
	mountinfoPath = filepath.Join(home, "no-mounts")
	t.Cleanup(func() { mountinfoPath, makeSmaller = mounts, smaller })
	b := &jobBox{t: t, home: home}
	useFakeGio(t, b.gio)
	return b
}

func (b *jobBox) gio(_ context.Context, args ...string) error {
	if len(args) < 3 || args[0] != "trash" || args[1] != "--" {
		return fmt.Errorf("unexpected gio %q", args)
	}
	files := filepath.Join(b.home, ".local", "share", "Trash", "files")
	info := filepath.Join(b.home, ".local", "share", "Trash", "info")
	if err := errors.Join(os.MkdirAll(files, 0o700), os.MkdirAll(info, 0o700)); err != nil {
		return err
	}
	var failed error
	for _, path := range args[2:] {
		if filepath.Base(path) == b.trashFails {
			failed = errors.New("gio could not")
			continue
		}
		name := filepath.Base(path)
		for n := 2; ; n++ {
			if _, err := os.Lstat(filepath.Join(files, name)); errors.Is(err, fs.ErrNotExist) {
				break
			}
			name = fmt.Sprintf("%s.%d", filepath.Base(path), n)
		}
		record := "[Trash Info]\nPath=" + escapeTrashPath(path) + "\nDeletionDate=2026-12-15T10:00:00\n"
		if err := errors.Join(os.WriteFile(filepath.Join(info, name+".trashinfo"), []byte(record), 0o600),
			os.Rename(path, filepath.Join(files, name))); err != nil {
			return err
		}
	}
	if b.trashed != nil {
		b.trashed()
	}
	return failed
}

func (b *jobBox) path(name string) string { return filepath.Join(b.home, name) }

// write makes a file with its name as content and a date of its own.
func (b *jobBox) write(names ...string) {
	b.t.Helper()
	for i, name := range names {
		path := b.path(name)
		when := time.Date(2024, 3, 1+i, 12, 30, 0, 0, time.Local)
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte("content of "+name), 0o640), os.Chtimes(path, when, when)); err != nil {
			b.t.Fatal(err)
		}
	}
}

func (b *jobBox) read(name string) string {
	data, err := os.ReadFile(b.path(name))
	if err != nil {
		return ""
	}
	return string(data)
}

// tree is every file and folder a person would see, with what must come back.
func (b *jobBox) tree() string {
	b.t.Helper()
	var out strings.Builder
	err := filepath.WalkDir(b.home, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || path == b.home {
			return err
		}
		if strings.HasPrefix(entry.Name(), ".") && entry.IsDir() {
			return fs.SkipDir
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(b.home, path)
		fmt.Fprintf(&out, "%q %v", rel, info.Mode())
		if info.Mode().IsRegular() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			fmt.Fprintf(&out, " %d %q", info.ModTime().UnixNano(), data)
		}
		out.WriteString("\n")
		return nil
	})
	if err != nil {
		b.t.Fatal(err)
	}
	return out.String()
}

// plan keeps a plan of these changes, as a tool would; paths are below home.
func (b *jobBox) plan(changes ...JobChange) string {
	b.t.Helper()
	for i := range changes {
		c := &changes[i]
		for _, path := range []*string{&c.Path, &c.To, &c.Like} {
			if *path != "" {
				*path = b.path(*path)
			}
		}
	}
	plan := &JobPlan{Tool: "test", Folder: b.home, Says: "test", Changes: changes}
	if err := newPlan(plan); err != nil {
		b.t.Fatal(err)
	}
	return plan.ID
}

func rename(from, to string) JobChange { return JobChange{Do: jobRename, Path: from, To: to} }
func move(from, to string) JobChange   { return JobChange{Do: jobMove, Path: from, To: to} }
func trash(path string) JobChange      { return JobChange{Do: jobTrash, Path: path} }
func folder(to string) JobChange       { return JobChange{Do: jobFolder, To: to} }
func shrink(from, to string) JobChange {
	return JobChange{Do: jobMake, Path: from, To: to, Most: 1000}
}

// mixed is one job with a change of every kind, over a tree that has them.
func (b *jobBox) mixed() string {
	b.write("d/a.txt", "d/b.txt", "d/c.txt", "d/m.txt", "d/old.txt", "d/sub/inner.txt", "d/photo.jpg")
	makeSmaller = func(_ context.Context, c JobChange) (string, *APIError) {
		if err := os.WriteFile(c.To, []byte("small"), 0o600); err != nil {
			return "", apiError(errOperation, msgCannotMake)
		}
		return c.To, nil
	}
	return b.plan(
		shrink("d/photo.jpg", "d/photo small.jpg"),
		rename("d/a.txt", "d/b.txt"), rename("d/b.txt", "d/c.txt"), rename("d/c.txt", "d/a.txt"),
		folder("d/new"), folder("d/new/deep"),
		move("d/m.txt", "d/new/deep/m.txt"),
		trash("d/old.txt"), trash("d/sub"),
	)
}

func TestJobApplyAndPutBack(t *testing.T) {
	b := newJobBox(t)
	id := b.mixed()
	before := b.tree()

	plan, err := applyJob(context.Background(), id)
	if err != nil || plan.State != jobDone {
		t.Fatalf("apply: %v, state %s, %+v", err, plan.State, plan.Changes)
	}
	for name, want := range map[string]string{
		"d/a.txt": "content of d/c.txt", "d/b.txt": "content of d/a.txt", "d/c.txt": "content of d/b.txt",
		"d/new/deep/m.txt": "content of d/m.txt", "d/m.txt": "", "d/old.txt": "", "d/sub/inner.txt": "",
		"d/photo small.jpg": "small", "d/photo.jpg": "content of d/photo.jpg",
	} {
		if got := b.read(name); got != want {
			t.Errorf("%s holds %q, want %q", name, got, want)
		}
	}
	for _, c := range plan.Changes {
		if !c.Done || c.Do == jobTrash && c.Now == "" {
			t.Errorf("not noted: %+v", c)
		}
	}
	if _, err := applyJob(context.Background(), id); err == nil || err.Code != errJobGone {
		t.Fatalf("a second apply: %v", err)
	}

	plan, err = backJob(context.Background(), id)
	if err != nil || plan.State != jobBack {
		t.Fatalf("back: %v, state %s, %+v", err, plan.State, plan.Changes)
	}
	// the made copy is in the Trash now, the rest is as it was
	if after := b.tree(); after != before {
		t.Fatalf("not as before:\n%s\nwas:\n%s", after, before)
	}
	if _, err := backJob(context.Background(), id); err == nil || err.Code != errJobGone {
		t.Fatalf("a second put back: %v", err)
	}
}

func TestJobStopsBeforeAChangeWhenAFileChanged(t *testing.T) {
	for name, spoil := range map[string]func(*jobBox){
		"content":  func(b *jobBox) { os.WriteFile(b.path("d/m.txt"), []byte("longer than it was before"), 0o640) },
		"replaced": func(b *jobBox) { os.Remove(b.path("d/old.txt")); b.write("d/old.txt") },
		"gone":     func(b *jobBox) { os.Remove(b.path("d/c.txt")) },
		"taken":    func(b *jobBox) { b.write("d/photo small.jpg") },
		"folder":   func(b *jobBox) { b.write("d/new") },
		"link": func(b *jobBox) {
			os.Rename(b.path("d"), b.path("e"))
			os.Symlink(b.path("e"), b.path("d"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			b := newJobBox(t)
			id := b.mixed()
			spoil(b)
			before := b.tree()
			plan, err := applyJob(context.Background(), id)
			if err == nil || err.Code != errChanged || plan.State != jobPlanned {
				t.Fatalf("apply: %v, state %s", err, plan.State)
			}
			if after := b.tree(); after != before {
				t.Fatalf("something changed:\n%s\nwas:\n%s", after, before)
			}
			named := false
			for _, c := range plan.Changes {
				named = named || c.Failed != ""
			}
			if !named {
				t.Fatal("the record does not say which")
			}
		})
	}
}

// failRename makes the nth rename fail, or cancels there instead.
func failRename(t *testing.T, nth int, cancel context.CancelFunc) {
	original := renameNoReplaceAt
	n := 0
	renameNoReplaceAt = func(a int, from string, c int, to string) error {
		n++
		if n == nth {
			if cancel == nil {
				return unix.EIO
			}
			cancel()
		}
		return original(a, from, c, to)
	}
	t.Cleanup(func() { renameNoReplaceAt = original })
}

func TestJobPutsBackAfterAFailureOrACancel(t *testing.T) {
	// the ring takes four renames, the move is the fifth
	for name, spoil := range map[string]func(*testing.T, *jobBox, context.CancelFunc){
		"in the renames":  func(t *testing.T, b *jobBox, _ context.CancelFunc) { failRename(t, 3, nil) },
		"in the move":     func(t *testing.T, b *jobBox, _ context.CancelFunc) { failRename(t, 5, nil) },
		"in the Trash":    func(t *testing.T, b *jobBox, _ context.CancelFunc) { b.trashFails = "sub" },
		"cancel, renames": func(t *testing.T, b *jobBox, stop context.CancelFunc) { failRename(t, 2, stop) },
		"cancel, move":    func(t *testing.T, b *jobBox, stop context.CancelFunc) { failRename(t, 5, stop) },
		"cancel, Trash":   func(t *testing.T, b *jobBox, stop context.CancelFunc) { b.trashed = stop },
	} {
		t.Run(name, func(t *testing.T) {
			b := newJobBox(t)
			id := b.mixed()
			before := b.tree()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			spoil(t, b, cancel)
			plan, err := applyJob(ctx, id)
			if err == nil || plan.State != jobPlanned {
				t.Fatalf("apply: %v, state %s", err, plan.State)
			}
			if after := b.tree(); after != before {
				t.Fatalf("not put back:\n%s\nwas:\n%s", after, before)
			}
		})
	}
}

func TestJobPutsBackWhenAFolderCannotBeMade(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root may write anywhere")
	}
	b := newJobBox(t)
	b.write("d/a.txt", "d/shut/keep")
	id := b.plan(folder("d/new"), folder("d/shut/new"), move("d/a.txt", "d/new/a.txt"))
	os.Chmod(b.path("d/shut"), 0o500)
	t.Cleanup(func() { os.Chmod(b.path("d/shut"), 0o700) })
	before := b.tree()
	if _, err := applyJob(context.Background(), id); err == nil {
		t.Fatal("applied")
	}
	if after := b.tree(); after != before {
		t.Fatalf("not put back:\n%s", after)
	}
}

func TestJobStaysRunningWhenPuttingBackFails(t *testing.T) {
	b := newJobBox(t)
	b.write("a", "b")
	id := b.plan(folder("n"), move("a", "n/a"), move("b", "n/b"))
	original := renameNoReplaceAt
	n := 0
	renameNoReplaceAt = func(x int, from string, y int, to string) error {
		if n++; n >= 2 {
			return unix.EIO
		}
		return original(x, from, y, to)
	}
	t.Cleanup(func() { renameNoReplaceAt = original })
	plan, err := applyJob(context.Background(), id)
	if err == nil || err.Message != msgJobPartly || plan.State != jobRunning {
		t.Fatalf("apply: %v, %s", err, plan.State)
	}
	renameNoReplaceAt = original
	if _, err := backJob(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if b.read("a") != "content of a" || b.read("b") != "content of b" {
		t.Fatalf("lost:\n%s", b.tree())
	}
}

func TestJobMadeFilesStandAlone(t *testing.T) {
	b := newJobBox(t)
	b.write("a", "b", "c", "d")
	id := b.plan(shrink("a", "a.s"), shrink("b", "b.s"), shrink("c", "c.s"), shrink("d", "d.s"))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	makeSmaller = func(_ context.Context, c JobChange) (string, *APIError) {
		switch filepath.Base(c.Path) {
		case "a":
			return "", apiError(errOperation, msgCannotMake)
		case "b":
			os.WriteFile(c.To, []byte("small"), 0o600)
			return c.To, nil
		}
		cancel()
		return "", apiError(errCancelled, msgCancelled)
	}
	plan, err := applyJob(ctx, id)
	if err == nil || err.Code != errCancelled || plan.State != jobDone {
		t.Fatalf("apply: %v, %s", err, plan.State)
	}
	if plan.Changes[0].Failed == "" || !plan.Changes[1].Done || plan.Changes[2].Done || b.read("b.s") != "small" {
		t.Fatalf("%+v", plan.Changes)
	}

	// none made at all is an error, and a source handed back is never taken
	for name, maker := range map[string]func(context.Context, JobChange) (string, *APIError){
		"the source": func(_ context.Context, c JobChange) (string, *APIError) { return c.Path, nil },
		"too large": func(_ context.Context, c JobChange) (string, *APIError) {
			os.WriteFile(c.To, make([]byte, 2000), 0o600)
			return c.To, nil
		},
	} {
		makeSmaller = maker
		id := b.plan(shrink("a", "a.s"))
		plan, err := applyJob(context.Background(), id)
		if err == nil || plan.State != jobPlanned || b.read("a") != "content of a" || b.read("a.s") != "" {
			t.Fatalf("%s: %v, %s\n%s", name, err, plan.State, b.tree())
		}
	}
}

func TestJobRunsOnceAtATime(t *testing.T) {
	b := newJobBox(t)
	b.write("a", "b")
	id := b.plan(shrink("a", "a.s"))
	inside, leave, first := make(chan struct{}), make(chan struct{}), make(chan *APIError)
	makeSmaller = func(_ context.Context, c JobChange) (string, *APIError) {
		close(inside)
		<-leave
		os.WriteFile(c.To, []byte("small"), 0o600)
		return c.To, nil
	}
	go func() {
		_, err := applyJob(context.Background(), id)
		first <- err
	}()
	<-inside
	if _, err := applyJob(context.Background(), id); err == nil || err.Code != errBusy {
		t.Errorf("second apply: %v", err)
	}
	if _, err := backJob(context.Background(), id); err == nil || err.Code != errBusy {
		t.Errorf("put back meanwhile: %v", err)
	}
	dropJob(id)
	close(leave)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	dropJob(id) // done, so it stays
	if _, err := loadPlan(id); err != nil {
		t.Fatal("a record of something done was dropped")
	}
}

func TestJobPutBackLeavesWhatThePersonChanged(t *testing.T) {
	b := newJobBox(t)
	b.write("edited", "moved", "taken", "gone", "x/keep", "shuffled", "other")
	id := b.plan(
		rename("edited", "edited2"), rename("moved", "moved2"), rename("taken", "taken2"),
		rename("shuffled", "shuffled2"),
		folder("n"), move("x/keep", "n/keep"), trash("gone"),
	)
	if _, err := applyJob(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(b.path("edited2"), []byte("new words"), 0o640)
	os.Rename(b.path("moved2"), b.path("elsewhere"))
	b.write("taken", "gone", "n/mine")
	os.Rename(b.path("shuffled2"), b.path("y"))
	os.Rename(b.path("other"), b.path("shuffled2"))

	plan, err := backJob(context.Background(), id)
	if err == nil || err.Message != msgJobStayed || plan.State != jobDone {
		t.Fatalf("back: %v, %s, %+v", err, plan.State, plan.Changes)
	}
	for name, want := range map[string]string{
		"edited": "new words", "elsewhere": "content of moved", "taken": "content of taken",
		"taken2": "content of taken", "gone": "content of gone", "x/keep": "content of x/keep",
		"n/mine": "content of n/mine", "shuffled2": "content of other", "y": "content of shuffled",
	} {
		if got := b.read(name); got != want {
			t.Errorf("%s holds %q, want %q", name, got, want)
		}
	}
	for _, i := range []int{1, 2, 3, 4, 6} {
		if c := plan.Changes[i]; !c.Done || c.Failed == "" {
			t.Errorf("change %d should stay and say why: %+v", i, c)
		}
	}
	// and it can be tried again once the way is free
	os.Remove(b.path("taken"))
	os.Remove(b.path("gone"))
	plan, _ = backJob(context.Background(), id)
	if plan.Changes[2].Done || plan.Changes[6].Done || b.read("gone") != "content of gone" {
		t.Fatalf("second try: %+v\n%s", plan.Changes, b.tree())
	}
}

// A backend killed halfway leaves a running record with only part of a log.
func TestJobPutBackAfterAKill(t *testing.T) {
	b := newJobBox(t)
	b.write("a", "b", "c", "m", "t", "u")
	id := b.plan(
		rename("a", "b"), rename("b", "c"), rename("c", "a"),
		folder("n"), move("m", "n/m"), trash("t"), trash("u"),
	)
	before := b.tree()
	plan, _ := loadPlan(id)
	plan.State, plan.Applied = jobRunning, time.Now().Unix()
	if err := savePlan(plan); err != nil {
		t.Fatal(err)
	}
	// the ring stopped with one file aside, one trash and the move have no line
	os.Rename(b.path("a"), b.path(".ryofiles-name-X"))
	os.Rename(b.path("c"), b.path("a"))
	os.Mkdir(b.path("n"), 0o755)
	os.Rename(b.path("m"), b.path("n/m"))
	b.gio(context.Background(), "trash", "--", b.path("t"), b.path("u"))
	dir, _ := jobsDir()
	os.WriteFile(filepath.Join(dir, id+".log"), []byte("\n{\"i\":5}\n\n{\"i\":6"), 0o600)

	if plan, err := backJob(context.Background(), id); err != nil || plan.State != jobBack {
		t.Fatalf("back: %v %+v", err, plan.Changes)
	}
	if after := b.tree(); after != before {
		t.Fatalf("not as before:\n%s\nwas:\n%s", after, before)
	}
}

func TestJobPlansExpireAndDrop(t *testing.T) {
	b := newJobBox(t)
	b.write("a")
	id := b.plan(rename("a", "b"))
	dir, _ := jobsDir()
	for path, mode := range map[string]os.FileMode{dir: 0o700, filepath.Join(dir, id+".json"): 0o600} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != mode {
			t.Errorf("%s: %v %v", path, info.Mode(), err)
		}
	}
	old := jobFresh
	jobFresh = -time.Second
	_, err := applyJob(context.Background(), id)
	jobFresh = old
	if err == nil || err.Code != errJobGone || b.read("a") == "" {
		t.Fatalf("old plan: %v", err)
	}
	dropJob(id)
	if _, err := loadPlan(id); err == nil {
		t.Fatal("still there")
	}
	for _, bad := range []string{"", "../../etc", "abcdefghijkl", "AAAAAAAAAAAA/..", "AAAAAAAAAAAA"} {
		dropJob(bad)
		if _, err := applyJob(context.Background(), bad); err == nil || err.Code != errJobGone {
			t.Errorf("apply %q: %v", bad, err)
		}
		if _, err := backJob(context.Background(), bad); err == nil {
			t.Errorf("back %q", bad)
		}
	}
}

func TestJobPlanRefusesChangesInEachOthersWay(t *testing.T) {
	b := newJobBox(t)
	b.write("a", "b", "c", "d/x", "Documents/y")
	for name, changes := range map[string][]JobChange{
		"twice":          {rename("a", "e"), trash("a")},
		"same target":    {rename("a", "e"), rename("b", "e")},
		"move onto":      {move("a", "d/a"), rename("b", "a")},
		"rename onto":    {trash("a"), rename("b", "a")},
		"inside":         {trash("d"), rename("d/x", "d/z")},
		"into trashed":   {trash("d"), move("a", "d/a")},
		"keeper trashed": {{Do: jobTrash, Path: "a", Like: "b"}, {Do: jobTrash, Path: "b", Like: "a"}},
		"standard":       {rename("Documents", "Docs")},
		"hidden name":    {rename("a", ".a")},
		"hidden folder":  {folder(".new")},
		"two folders":    {rename("a", "d/a")},
		"nothing":        {},
	} {
		for i := range changes {
			for _, path := range []*string{&changes[i].Path, &changes[i].To, &changes[i].Like} {
				if *path != "" {
					*path = b.path(*path)
				}
			}
		}
		if err := newPlan(&JobPlan{Folder: b.home, Changes: changes}); err == nil {
			t.Errorf("%s: taken", name)
		}
	}
}

func TestJobMayTouch(t *testing.T) {
	b := newJobBox(t)
	b.write("Downloads/a", ".config/app/rc", ".secret", "Dokumente/z", ".local/share/Trash/files/t", "p/.git/HEAD", "p/src/main.go")
	b.write(".config/user-dirs.dirs")
	os.WriteFile(b.path(".config/user-dirs.dirs"), []byte("XDG_DOCUMENTS_DIR=\"$HOME/Dokumente\"\n"), 0o600)
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "o"), nil, 0o600)
	os.Symlink(outside, b.path("Downloads/out"))
	open := jobHere{Folder: b.path("Downloads")}
	for _, c := range []struct {
		here     jobHere
		path     string
		may      bool
		sayingIs string
	}{
		{open, b.path("Downloads/a"), true, ""},
		{open, b.path("Dokumente/z"), true, ""},
		{open, b.path("Downloads/out"), true, ""}, // the link itself
		{open, b.path("Downloads/out/o"), false, "outside"},
		{open, filepath.Join(outside, "o"), false, "outside"},
		{open, "/etc/passwd", false, "outside"},
		{open, b.home, false, ""},
		{open, b.path("Downloads"), false, "standard"},
		{open, b.path("Dokumente"), false, "standard"},
		{open, b.path(".secret"), false, "hidden"},
		{open, b.path(".config/app/rc"), false, "hidden"},
		{jobHere{Folder: b.path(".config")}, b.path(".config/app/rc"), true, ""},
		{jobHere{Folder: b.path(".config")}, b.path(".secret"), false, "hidden"},
		{jobHere{Folder: b.path(".local/share/Trash/files")}, b.path(".local/share/Trash/files/t"), false, "Trash"},
		{open, b.path("Downloads/bad\xff"), false, "read"},
	} {
		_, why := jobMayTouch(c.here, c.path)
		if (why == "") != c.may || !strings.Contains(why, c.sayingIs) {
			t.Errorf("%s: %q", c.path, why)
		}
	}
	b.write("Downloads/holds/usb/f")
	os.WriteFile(mountinfoPath, []byte("1 1 8:1 / "+b.path("Downloads/holds/usb")+" rw - ext4 /dev/sda1 rw\n"), 0o600)
	for _, name := range []string{"Downloads/holds", "Downloads/holds/usb"} {
		if _, why := jobMayTouch(open, b.path(name)); !strings.Contains(why, "drive") {
			t.Errorf("%s: %q", name, why)
		}
	}
	for path, want := range map[string]bool{"p": true, "p/src": true, "Downloads": false, "": false} {
		if got := jobProject(b.path(path)); got != want {
			t.Errorf("project %q = %v", path, got)
		}
	}
}

func TestJobHereScope(t *testing.T) {
	b := newJobBox(t)
	b.write("Downloads/a", "Downloads/b", "Downloads/.h", "Downloads/sub/c", "Pictures/p")
	here := jobHere{Folder: b.path("Downloads"), Chosen: []string{b.path("Downloads/b")}}
	for arg, want := range map[string]string{"": "Downloads", "sub": "Downloads/sub", "~/Pictures": "Pictures"} {
		dir, away, err := here.folder(arg)
		if err != nil || dir != b.path(want) || away != (arg != "") {
			t.Errorf("folder %q: %s %v %v", arg, dir, away, err)
		}
	}
	for _, arg := range []string{"nothing", "/etc", "a", "~/.local"} {
		if _, _, err := here.folder(arg); err == nil {
			t.Errorf("folder %q taken", arg)
		}
	}
	names := func(folderArg string, asked ...string) string {
		dir, _, _ := here.folder(folderArg)
		paths, err := here.files(dir, folderArg, asked)
		if err != nil {
			return err.Error()
		}
		for i := range paths {
			paths[i], _ = filepath.Rel(b.home, paths[i])
		}
		return strings.Join(paths, " ")
	}
	for got, want := range map[string]string{
		names(""):                       "Downloads/b",
		names(b.path("Downloads")):      "Downloads/b",
		names("sub"):                    "Downloads/sub/c",
		names("", "a", "sub/c", "a"):    "Downloads/a Downloads/sub/c",
		names("", b.path("Pictures/p")): "Pictures/p",
		names("", "zz"):                 `there is no file called "zz" in "Downloads"`,
		names("", "../Pictures/p"):      `there is no file called "../Pictures/p" in "Downloads"`,
		names("", "sub/../../Pictures"): `there is no file called "sub/../../Pictures" in "Downloads"`,
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	here.Chosen = nil
	if got := names(""); got != "Downloads/a Downloads/b Downloads/sub" {
		t.Errorf("all: %q", got)
	}
}

func TestJobFilesByPattern(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.JPG", "b.jpg", "c.txt", ".hidden.jpg", "[x].jpg"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	base := func(names ...string) (got []string, err error) {
		paths, err := jobHere{Folder: dir}.files(dir, "", names)
		for _, path := range paths {
			got = append(got, filepath.Base(path))
		}
		return got, err
	}
	// a file that is really called [x].jpg is meant before the pattern
	for asked, want := range map[string][]string{"*.jpg": {"[x].jpg", "a.JPG", "b.jpg"}, "[x].jpg": {"[x].jpg"}} {
		if got, err := base(asked, asked); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: %v, %v", asked, got, err)
		}
	}
	for _, asked := range []string{"*.png", "../*", "*/*"} {
		if got, err := base(asked); err == nil {
			t.Errorf("%s gave %v", asked, got)
		}
	}
}

func TestTrashElsewhere(t *testing.T) {
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	if !slices.Contains(trashRoots(), filepath.Join(data, "Trash", "files")) {
		t.Fatal("what gio puts into another data folder cannot be found again")
	}
}

// gio outlives a killed job for a moment. Until it ends the job stays locked.
func TestGioHoldsTheLockOfItsJob(t *testing.T) {
	b := newJobBox(t)
	b.write("a")
	id := b.plan(JobChange{Do: jobTrash, Path: "a"})
	old := gioBin
	t.Cleanup(func() { gioBin = old })
	gioBin = b.path("gio")
	if err := os.WriteFile(gioBin, []byte("#!/bin/sh\ntouch \"$0.runs\"; sleep 0.5\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	log, lockErr := lockJob(id)
	if lockErr != nil {
		t.Fatal(lockErr)
	}
	ended := make(chan error)
	go func() { ended <- runGio(context.WithValue(context.Background(), gioLock{}, log), "trash") }()
	for {
		if _, err := os.Stat(gioBin + ".runs"); err == nil {
			break
		}
		time.Sleep(time.Millisecond)
	}
	log.Close() // as a kill does
	if _, err := lockJob(id); err == nil || err.Code != errBusy {
		t.Fatal("free while gio runs")
	}
	if err := <-ended; err != nil {
		t.Fatal(err)
	}
	if again, err := lockJob(id); err != nil {
		t.Fatal(err)
	} else {
		again.Close()
	}
}
