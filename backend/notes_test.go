// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/sys/unix"
)

var testNotes = map[string]string{"user.tags": strings.Repeat("a", 3000), "user.empty": ""}

func setNotes(t *testing.T, path string, notes map[string]string) {
	t.Helper()
	for name, value := range notes {
		err := unix.Lsetxattr(path, name, []byte(value), 0)
		if errors.Is(err, unix.EOPNOTSUPP) {
			t.Skip("this filesystem keeps no user attributes")
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

func wantNotes(t *testing.T, path string) {
	t.Helper()
	buf := make([]byte, 8192)
	for name, value := range testNotes {
		n, err := unix.Lgetxattr(path, name, buf)
		if err != nil || string(buf[:n]) != value {
			t.Errorf("%s of %s: %d bytes, %v", name, path, n, err)
		}
	}
}

// a tree with notes on a folder, a file, a read-only folder and its file
func notedTree(t *testing.T) (dir string, noted []string) {
	t.Helper()
	dir = t.TempDir()
	makeTree(t, dir, "target/", "folder/sub/file", "folder/shut/file")
	noted = []string{"folder", "folder/sub", "folder/sub/file", "folder/shut", "folder/shut/file"}
	for _, rel := range noted {
		setNotes(t, filepath.Join(dir, rel), testNotes)
	}
	shut := filepath.Join(dir, "folder", "shut")
	if err := os.Chmod(shut, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		os.Chmod(shut, 0o755)
		os.Chmod(filepath.Join(dir, "target", "folder", "shut"), 0o755)
	})
	return dir, noted
}

func TestCopyKeepsNotesInATree(t *testing.T) {
	dir, noted := notedTree(t)
	if _, apiErr := copyEntry(testCtx, filepath.Join(dir, "folder"), filepath.Join(dir, "target")); apiErr != nil {
		t.Fatal(apiErr)
	}
	for _, rel := range noted {
		wantNotes(t, filepath.Join(dir, "target", rel))
	}
}

func TestMoveKeepsNotes(t *testing.T) { forWorkers(t, testMoveKeepsNotes) }

func testMoveKeepsNotes(t *testing.T) {
	forceExdev(t)
	dir, noted := notedTree(t)
	os.Chmod(filepath.Join(dir, "folder", "shut"), 0o755) // or its file cannot be removed
	if _, apiErr := moveEntry(testCtx, filepath.Join(dir, "folder"), filepath.Join(dir, "target")); apiErr != nil {
		t.Fatal(apiErr)
	}
	for _, rel := range noted {
		wantNotes(t, filepath.Join(dir, "target", rel))
	}
	if _, err := os.Lstat(filepath.Join(dir, "folder")); !os.IsNotExist(err) {
		t.Fatal("the originals stayed")
	}
}

func oneNotedFile(t *testing.T, dir string, body []byte) string {
	t.Helper()
	path := filepath.Join(dir, "file")
	if err := os.WriteFile(path, body, 0o400); err != nil {
		t.Fatal(err)
	}
	os.Chmod(path, 0o600)
	setNotes(t, path, testNotes)
	os.Chmod(path, 0o400)
	if err := os.Mkdir(filepath.Join(dir, "target"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func copyNotedFile(t *testing.T, dir string, body []byte) {
	t.Helper()
	path := oneNotedFile(t, dir, body)
	if _, apiErr := copyEntry(testCtx, path, filepath.Join(dir, "target")); apiErr != nil {
		t.Fatal(apiErr)
	}
	wantNotes(t, filepath.Join(dir, "target", "file"))
}

func TestCopyKeepsNotesOfASingleFile(t *testing.T) {
	copyNotedFile(t, t.TempDir(), []byte("body"))
}

func TestCopyKeepsNotesOfAFileWithHoles(t *testing.T) {
	testCopyNoClone.Store(true)
	t.Cleanup(func() { testCopyNoClone.Store(false) })
	dir := t.TempDir()
	path := oneNotedFile(t, dir, nil)
	os.Chmod(path, 0o600)
	if err := os.Truncate(path, 1<<20); err != nil {
		t.Fatal(err)
	}
	if _, apiErr := copyEntry(testCtx, path, filepath.Join(dir, "target")); apiErr != nil {
		t.Fatal(apiErr)
	}
	wantNotes(t, filepath.Join(dir, "target", "file"))
}

// a reflink shares the bytes and nothing else
func TestCopyKeepsNotesOfAReflink(t *testing.T) {
	if !clonesWork(t) {
		t.Skip("no reflinks here")
	}
	copyNotedFile(t, t.TempDir(), make([]byte, 1<<20))
}

func TestCopyKeepsNotesWithFatEnds(t *testing.T) {
	dir, noted := notedTree(t)
	if _, err := copyTreeCtx(t, testCtx, filepath.Join(dir, "folder"), filepath.Join(dir, "target"), "folder", 4, true); err != nil {
		t.Fatal(err)
	}
	for _, rel := range noted {
		wantNotes(t, filepath.Join(dir, "target", rel))
	}
}

// countNotes counts the calls, and lets a test answer for the target
func countNotes(t *testing.T, refuse error) (list, get, set *atomic.Int32) {
	t.Helper()
	list, get, set = new(atomic.Int32), new(atomic.Int32), new(atomic.Int32)
	wasList, wasGet, wasSet := listNotes, getNote, setNote
	t.Cleanup(func() { listNotes, getNote, setNote = wasList, wasGet, wasSet })
	listNotes = func(fd int, b []byte) (int, error) { list.Add(1); return wasList(fd, b) }
	getNote = func(fd int, name string, b []byte) (int, error) { get.Add(1); return wasGet(fd, name, b) }
	setNote = func(fd int, name string, b []byte, flags int) error {
		set.Add(1)
		if refuse != nil {
			return refuse
		}
		return wasSet(fd, name, b, flags)
	}
	return list, get, set
}

func TestCopyAsksAFileWithoutNotesOnce(t *testing.T) {
	dir := t.TempDir()
	makeTree(t, dir, "target/", "file")
	list, get, set := countNotes(t, nil)
	if _, apiErr := copyEntry(testCtx, filepath.Join(dir, "file"), filepath.Join(dir, "target")); apiErr != nil {
		t.Fatal(apiErr)
	}
	if list.Load() != 1 || get.Load() != 0 || set.Load() != 0 {
		t.Fatalf("calls: %d list, %d get, %d set", list.Load(), get.Load(), set.Load())
	}
}

func TestCopyToADriveThatRefusesNotes(t *testing.T) {
	for name, one := range map[string]struct {
		err  error
		once bool
	}{
		"unsupported": {unix.EOPNOTSUPP, true}, "not permitted": {unix.EPERM, true},
		"full": {unix.ENOSPC, false}, "quota": {unix.EDQUOT, false}, "too big": {unix.E2BIG, false}, "range": {unix.ERANGE, false},
	} {
		t.Run(name, func(t *testing.T) {
			testCopyWorkers.Store(1)
			t.Cleanup(func() { testCopyWorkers.Store(0) })
			dir, noted := notedTree(t)
			_, _, set := countNotes(t, one.err)
			if _, apiErr := copyEntry(testCtx, filepath.Join(dir, "folder"), filepath.Join(dir, "target")); apiErr != nil {
				t.Fatal(apiErr)
			}
			want := int32(len(noted) * len(testNotes))
			if one.once {
				want = 1
			}
			if set.Load() != want {
				t.Fatalf("asked %d times, want %d", set.Load(), want)
			}
		})
	}
}

func TestCopyLeavesOtherAttributesAlone(t *testing.T) {
	dir := t.TempDir()
	makeTree(t, dir, "target/", "file")
	_, get, set := countNotes(t, nil)
	listNotes = func(_ int, b []byte) (int, error) {
		return copy(b, "security.selinux\x00trusted.a\x00system.b\x00userx\x00"), nil
	}
	if _, apiErr := copyEntry(testCtx, filepath.Join(dir, "file"), filepath.Join(dir, "target")); apiErr != nil {
		t.Fatal(apiErr)
	}
	if get.Load() != 0 || set.Load() != 0 {
		t.Fatalf("calls: %d get, %d set", get.Load(), set.Load())
	}
}

// a value that grew between the listing and the read is asked again, never cut
func TestCopyAsksAgainForANoteThatGrew(t *testing.T) {
	for name, tries := range map[string]int{"once": 1, "for ever": 1 << 20} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := oneNotedFile(t, dir, []byte("body"))
			countNotes(t, nil)
			was, left := getNote, tries
			getNote = func(fd int, name string, b []byte) (int, error) {
				if name == "user.tags" && left > 0 {
					left--
					return 0, unix.ERANGE
				}
				return was(fd, name, b)
			}
			if _, apiErr := copyEntry(testCtx, path, filepath.Join(dir, "target")); apiErr != nil {
				t.Fatal(apiErr)
			}
			if tries == 1 {
				wantNotes(t, filepath.Join(dir, "target", "file"))
			} else if tries-left != 3 {
				t.Fatalf("asked %d times", tries-left)
			}
		})
	}
}

// moveAnswer is what the window is told about a move across disks
func moveAnswer(t *testing.T, dir string) map[string]any {
	t.Helper()
	line, _ := json.Marshal(Request{ID: 1, Cmd: "move", Path: filepath.Join(dir, "folder"), Target: filepath.Join(dir, "target")})
	out, err := HandleLine(string(line))
	if err != nil {
		t.Fatal(err)
	}
	var answer map[string]any
	if err := json.Unmarshal(out, &answer); err != nil || answer["ok"] != true {
		t.Fatalf("%s %v", out, err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "folder")); !os.IsNotExist(err) {
		t.Fatal("the originals stayed")
	}
	return answer
}

func TestMoveSaysWhenNotesWereLost(t *testing.T) {
	download := map[string]string{"user.xdg.origin.url": "https://example.org/a", "user.xdg.referrer.url": "https://example.org"}
	for name, one := range map[string]struct {
		first, second map[string]string
		refuse        error
		lost          bool
	}{
		"kept":                    {testNotes, nil, nil, false},
		"refused":                 {testNotes, nil, unix.EOPNOTSUPP, true},
		"full":                    {testNotes, nil, unix.ENOSPC, true},
		"only where it came from": {download, download, unix.EOPNOTSUPP, false},
		"tags after a download":   {download, testNotes, unix.EOPNOTSUPP, true},
		"nothing to lose":         {nil, nil, unix.EOPNOTSUPP, false},
	} {
		t.Run(name, func(t *testing.T) {
			testCopyWorkers.Store(1)
			t.Cleanup(func() { testCopyWorkers.Store(0) })
			forceExdev(t)
			dir := t.TempDir()
			makeTree(t, dir, "target/", "folder/sub/deep")
			// the top folder ends last, its sub folder first
			setNotes(t, filepath.Join(dir, "folder", "sub", "deep"), one.first)
			setNotes(t, filepath.Join(dir, "folder"), one.second)
			countNotes(t, one.refuse)
			lost, said := moveAnswer(t, dir)["notesLost"]
			if said != one.lost || said && lost != true {
				t.Fatalf("notesLost = %v, %v; want %v", lost, said, one.lost)
			}
		})
	}
}

func TestCopyKeepsTheDateOfALink(t *testing.T) {
	then := unix.NsecToTimespec(981173106123456789)
	for _, move := range []bool{false, true} {
		for _, inTree := range []bool{false, true} {
			dir := t.TempDir()
			makeTree(t, dir, "target/", "file", "folder/file")
			rel := "link"
			if inTree {
				rel = "folder/link"
			}
			if err := os.Symlink("file", filepath.Join(dir, rel)); err != nil {
				t.Fatal(err)
			}
			if err := unix.UtimesNanoAt(unix.AT_FDCWD, filepath.Join(dir, rel), []unix.Timespec{then, then}, unix.AT_SYMLINK_NOFOLLOW); err != nil {
				t.Fatal(err)
			}
			from := filepath.Join(dir, strings.Split(rel, "/")[0])
			var apiErr *APIError
			if move {
				forceExdev(t)
				_, apiErr = moveEntry(testCtx, from, filepath.Join(dir, "target"))
			} else {
				_, apiErr = copyEntry(testCtx, from, filepath.Join(dir, "target"))
			}
			if apiErr != nil {
				t.Fatal(apiErr)
			}
			var st unix.Stat_t
			if err := unix.Lstat(filepath.Join(dir, "target", rel), &st); err != nil || st.Mtim != then {
				t.Errorf("move %v, in a tree %v: link dated %v, %v", move, inTree, st.Mtim, err)
			}
		}
	}
}
