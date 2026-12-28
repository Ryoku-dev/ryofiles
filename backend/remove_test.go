// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// the answers os.Root.RemoveAll gave before the remover took over
func TestDeleteTrashItemWithClosedFolders(t *testing.T) {
	forWorkers(t, testDeleteTrashItemWithClosedFolders)
}

func testDeleteTrashItemWithClosedFolders(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	for _, mode := range []os.FileMode{0o000, 0o300, 0o500, 0o600, 0o700} {
		t.Run(fmt.Sprintf("%04o", mode), func(t *testing.T) {
			_, trash := trashTestHome(t)
			item := filepath.Join(trash, "item")
			closed := filepath.Join(item, "closed")
			if err := os.MkdirAll(filepath.Join(closed, "open"), 0o755); err != nil {
				t.Fatal(err)
			}
			writeTestFile(t, filepath.Join(item, "beside"), "x")
			writeTestFile(t, filepath.Join(closed, "f"), "x")
			writeTestFile(t, filepath.Join(closed, "open", "f"), "x")
			writeTrashInfo(t, trash, "item", "[Trash Info]\nPath=/home/clem/item\n")
			if err := os.Chmod(closed, mode); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.Chmod(closed, 0o755) })

			if apiErr := deleteTrashItem(testCtx, item); apiErr != nil {
				t.Fatalf("delete = %+v", apiErr)
			}
			if got := treeOf(t, trash); len(got) != 0 {
				t.Fatalf("left %q", got)
			}
			if _, err := os.Lstat(filepath.Join(trashInfoDir(trash), "item.trashinfo")); !os.IsNotExist(err) {
				t.Fatal("the record stayed behind the thing it describes")
			}
		})
	}
}

func hookRemover(t *testing.T, hook func(dirFd int, rel string, quiet func() bool)) {
	t.Helper()
	testRemoveHook.Store(&hook)
	t.Cleanup(func() { testRemoveHook.Store(nil) })
}

// a folder closed under a worker frees its number for somebody else's folder
func TestRemoveKeepsAFolderOpenWhileAWorkerIsInIt(t *testing.T) {
	forWorkers(t, testRemoveKeepsAFolderOpenWhileAWorkerIsInIt)
}

func testRemoveKeepsAFolderOpenWhileAWorkerIsInIt(t *testing.T) {
	dir := t.TempDir()
	forceExdev(t)
	source, target, outside := filepath.Join(dir, "folder"), filepath.Join(dir, "target"), filepath.Join(dir, "outside")
	held := filepath.Join(source, "held")
	for _, path := range []string{target, outside, held} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeTestFile(t, filepath.Join(outside, "whole.txt"), "whole")
	if err := os.Symlink("../../outside", filepath.Join(held, "out")); err != nil {
		t.Fatal(err)
	}
	for i := range 6 {
		writeTestFile(t, filepath.Join(held, fmt.Sprintf("f%d", i)), "body")
		for _, sub := range []string{filepath.Join(held, fmt.Sprintf("s%d", i)), filepath.Join(source, fmt.Sprintf("s%d", i))} {
			if err := os.Mkdir(sub, 0o755); err != nil {
				t.Fatal(err)
			}
			writeTestFile(t, filepath.Join(sub, "f"), "body")
		}
	}
	var want unix.Stat_t
	if err := unix.Stat(held, &want); err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	hookRemover(t, func(dirFd int, rel string, quiet func() bool) {
		if rel != "folder/held/f3" {
			return
		}
		once.Do(func() {
			for end := time.Now().Add(20 * time.Second); !quiet(); runtime.Gosched() {
				if time.Now().After(end) {
					t.Error("the other workers never ran out of work")
					return
				}
			}
			var now unix.Stat_t
			if err := unix.Fstat(dirFd, &now); err != nil || now.Ino != want.Ino || now.Dev != want.Dev {
				t.Errorf("the folder of a running worker was closed under it: %v", err)
			}
		})
	})

	if _, apiErr := moveEntry(testCtx, source, target); apiErr != nil {
		t.Error(apiErr)
	}
	if _, err := os.Lstat(source); !os.IsNotExist(err) {
		t.Error("the source stayed")
	}
	if body, err := os.ReadFile(filepath.Join(outside, "whole.txt")); err != nil || string(body) != "whole" {
		t.Errorf("the folder outside = %q, %v", body, err)
	}
}

// a trailing slash makes a folder, a file holds its own name
func makeTree(t *testing.T, base string, names ...string) {
	t.Helper()
	for _, name := range names {
		full := filepath.Join(base, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(name, "/") {
			if err := os.MkdirAll(full, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		writeTestFile(t, full, name)
	}
}

func treeOf(t *testing.T, base string) []string {
	t.Helper()
	var all []string
	err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if rel, _ := filepath.Rel(base, path); rel != "." {
			all = append(all, rel)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// Fatal is not allowed in the hook, it runs on a worker
func must(t *testing.T, err error) {
	if err != nil {
		t.Error(err)
	}
}

func TestMoveKeepsWhatChangesWhileItRemoves(t *testing.T) {
	forWorkers(t, testMoveKeepsWhatChangesWhileItRemoves)
}

func testMoveKeepsWhatChangesWhileItRemoves(t *testing.T) {
	dir := t.TempDir()
	forceExdev(t)
	source, outside := filepath.Join(dir, "folder"), filepath.Join(dir, "outside")
	makeTree(t, dir, "outside/whole", "target/", "folder/gone", "folder/sub/edited", "folder/sub/first",
		"folder/sub/swapped", "folder/linked/inside")
	must(t, os.Symlink("../outside", filepath.Join(source, "tooutside")))
	once := map[string]func(){
		"folder/sub/edited": func() { writeTestFile(t, filepath.Join(source, "sub", "edited"), "changed since") },
		"folder/sub/first":  func() { writeTestFile(t, filepath.Join(source, "sub", "arrived"), "new") },
		"folder/sub/swapped": func() {
			must(t, os.Remove(filepath.Join(source, "sub", "swapped")))
			must(t, os.Symlink(outside, filepath.Join(source, "sub", "swapped")))
		},
		"folder/linked": func() {
			must(t, os.Rename(filepath.Join(source, "linked"), filepath.Join(dir, "aside")))
			must(t, os.Symlink(outside, filepath.Join(source, "linked")))
		},
	}
	var mu sync.Mutex
	hookRemover(t, func(_ int, rel string, _ func() bool) {
		mu.Lock()
		defer mu.Unlock()
		if change := once[rel]; change != nil {
			change()
		}
	})

	if _, apiErr := moveEntry(testCtx, source, filepath.Join(dir, "target")); apiErr == nil || apiErr.Message != msgMoveCopyLeftOriginal {
		t.Fatalf("error = %+v", apiErr)
	}
	want := []string{"linked", "sub", "sub/arrived", "sub/edited", "sub/swapped"}
	if got := treeOf(t, source); !slices.Equal(got, want) {
		t.Fatalf("source = %q, want %q", got, want)
	}
	for _, path := range []string{filepath.Join(outside, "whole"), filepath.Join(dir, "aside", "inside")} {
		if _, err := os.Lstat(path); err != nil {
			t.Fatal(err)
		}
	}
}

// the hard link keeps the file stamps equal, so only the folder tells them apart
func TestMoveLeavesAFolderThatTookAnothersName(t *testing.T) {
	forceExdev(t)
	testRemoveWorkers.Store(1)
	t.Cleanup(func() { testRemoveWorkers.Store(0) })
	dir := t.TempDir()
	source := filepath.Join(dir, "folder")
	makeTree(t, dir, "target/", "folder/a/f", "folder/b/f")
	var queued, swapped string
	hookRemover(t, func(_ int, rel string, _ func() bool) {
		if rel != "folder/a" && rel != "folder/b" {
			return
		}
		if queued == "" {
			queued = filepath.Base(rel)
			return
		}
		swapped = filepath.Join(source, queued)
		must(t, os.Rename(swapped, filepath.Join(dir, "aside")))
		must(t, os.Mkdir(swapped, 0o755))
		must(t, os.Link(filepath.Join(dir, "aside", "f"), filepath.Join(swapped, "f")))
	})

	if _, apiErr := moveEntry(testCtx, source, filepath.Join(dir, "target")); apiErr == nil {
		t.Fatal("the move did not say it left something")
	}
	if _, err := os.Lstat(filepath.Join(swapped, "f")); err != nil {
		t.Fatalf("the walk went into the other folder: %v", err)
	}
}

func TestMoveKeepsAnOriginalWhoseCopyGoesBadLate(t *testing.T) {
	forWorkers(t, testMoveKeepsAnOriginalWhoseCopyGoesBadLate)
}

func testMoveKeepsAnOriginalWhoseCopyGoesBadLate(t *testing.T) {
	for name, spoil := range map[string]func(string) error{
		"short": func(at string) error { return os.Truncate(at, 1) },
		"gone":  os.Remove,
		"a link": func(at string) error {
			return errors.Join(os.Remove(at), os.Symlink("good", at))
		},
		"link is a file": func(at string) error {
			return errors.Join(os.Remove(at), os.WriteFile(at, nil, 0o600))
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			forceExdev(t)
			makeTree(t, dir, "target/", "folder/sub/good", "folder/sub/bad")
			bad := "folder/sub/bad"
			if name == "link is a file" {
				bad = "folder/sub/link"
				must(t, os.Symlink("good", filepath.Join(dir, bad)))
			}
			hookRemover(t, func(_ int, rel string, _ func() bool) {
				if rel == bad {
					must(t, spoil(filepath.Join(dir, "target", bad)))
				}
			})
			if _, apiErr := moveEntry(testCtx, filepath.Join(dir, "folder"), filepath.Join(dir, "target")); apiErr == nil {
				t.Fatal("no error for a spoiled copy")
			}
			if _, err := os.Lstat(filepath.Join(dir, bad)); err != nil {
				t.Fatalf("the original went: %v", err)
			}
		})
	}
}

// a share can take long to answer for the copy, and what is saved meanwhile must stay
func TestMoveLooksAtTheOriginalLast(t *testing.T) { forWorkers(t, testMoveLooksAtTheOriginalLast) }

func testMoveLooksAtTheOriginalLast(t *testing.T) {
	dir := t.TempDir()
	forceExdev(t)
	makeTree(t, dir, "target/", "folder/sub/saved", "folder/sub/other")
	saved := filepath.Join(dir, "folder", "sub", "saved")
	was := lookAtCopy
	t.Cleanup(func() { lookAtCopy = was })
	lookAtCopy = func(fd int, name string, st *unix.Stat_t, flags int) error {
		if name == "saved" {
			writeTestFile(t, saved+".new", "saved since")
			must(t, os.Rename(saved+".new", saved))
		}
		return was(fd, name, st, flags)
	}
	if _, apiErr := moveEntry(testCtx, filepath.Join(dir, "folder"), filepath.Join(dir, "target")); apiErr == nil {
		t.Error("the move did not say it left something")
	}
	if body, err := os.ReadFile(saved); err != nil || string(body) != "saved since" {
		t.Fatalf("what was saved meanwhile is gone: %q, %v", body, err)
	}
}

func TestOneShortCopyKeepsEveryOriginal(t *testing.T) {
	forWorkers(t, testOneShortCopyKeepsEveryOriginal)
}

func testOneShortCopyKeepsEveryOriginal(t *testing.T) {
	dir := t.TempDir()
	forceExdev(t)
	var names []string
	for i := range 40 {
		names = append(names, fmt.Sprintf("folder/d%02d/e/f", i))
	}
	makeTree(t, dir, append(names, "target/")...)
	before := treeOf(t, filepath.Join(dir, "folder"))
	original := syncDestination
	syncDestination = func(root *os.Root) error {
		must(t, os.Truncate(filepath.Join(dir, "target", names[23]), 1))
		return original(root)
	}
	t.Cleanup(func() { syncDestination = original })
	if _, apiErr := moveEntry(testCtx, filepath.Join(dir, "folder"), filepath.Join(dir, "target")); apiErr == nil {
		t.Fatal("no error for a short copy")
	}
	if got := treeOf(t, filepath.Join(dir, "folder")); !slices.Equal(got, before) {
		t.Fatalf("originals went: %d of %d left", len(got), len(before))
	}
}

func TestMoveKeepingBothRemovesItsOriginal(t *testing.T) {
	forWorkers(t, testMoveKeepingBothRemovesItsOriginal)
}

func testMoveKeepingBothRemovesItsOriginal(t *testing.T) {
	dir := t.TempDir()
	forceExdev(t)
	makeTree(t, dir, "folder/sub/new", "target/folder/old")
	full, _, _, apiErr := moveEntryChecked(testCtx, filepath.Join(dir, "folder"), filepath.Join(dir, "target"), false, conflictKeepBoth, "")
	if apiErr != nil || full == filepath.Join(dir, "target", "folder") {
		t.Fatal(full, apiErr)
	}
	if _, err := os.Lstat(filepath.Join(dir, "folder")); !os.IsNotExist(err) {
		t.Fatal("the source stayed")
	}
	for _, path := range []string{filepath.Join(full, "sub", "new"), filepath.Join(dir, "target", "folder", "old")} {
		if _, err := os.Lstat(path); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMoveOfPathsLongerThanTheKernelTakes(t *testing.T) {
	forWorkers(t, testMoveOfPathsLongerThanTheKernelTakes)
}

func testMoveOfPathsLongerThanTheKernelTakes(t *testing.T) {
	dir := t.TempDir()
	forceExdev(t)
	makeTree(t, dir, "folder/", "target/")
	at, err := unix.Open(filepath.Join(dir, "folder"), unix.O_DIRECTORY, 0)
	must(t, err)
	name := strings.Repeat("x", 240)
	for range 20 {
		must(t, unix.Mkdirat(at, name, 0o755))
		next, err := openFolder(at, name)
		must(t, err)
		unix.Close(at)
		at = next
	}
	fd, err := unix.Openat(at, "leaf", unix.O_CREAT|unix.O_WRONLY, 0o600)
	must(t, err)
	unix.Close(fd)
	unix.Close(at)
	if _, apiErr := moveEntry(testCtx, filepath.Join(dir, "folder"), filepath.Join(dir, "target")); apiErr != nil {
		t.Fatal(apiErr)
	}
	if _, err := os.Lstat(filepath.Join(dir, "folder")); !os.IsNotExist(err) {
		t.Fatal("the source stayed")
	}
}

func TestDeleteTrashItemWhileThingsChange(t *testing.T) {
	forWorkers(t, testDeleteTrashItemWhileThingsChange)
}

func testDeleteTrashItemWhileThingsChange(t *testing.T) {
	home, trash := trashTestHome(t)
	item, outside := filepath.Join(trash, "item"), filepath.Join(home, "outside")
	makeTree(t, home, "outside/whole")
	makeTree(t, item, "gone", "swapped/inside", "sub/deep/f")
	must(t, os.Symlink(outside, filepath.Join(item, "tooutside")))
	hookRemover(t, func(_ int, rel string, _ func() bool) {
		switch rel {
		case "item/gone":
			must(t, os.Remove(filepath.Join(item, "gone")))
		case "item/swapped":
			must(t, os.Rename(filepath.Join(item, "swapped"), filepath.Join(home, "aside")))
			must(t, os.Symlink(outside, filepath.Join(item, "swapped")))
		}
	})
	before := openDescriptors(t)
	if apiErr := deleteTrashItem(testCtx, item); apiErr != nil {
		t.Fatal(apiErr)
	}
	if after := openDescriptors(t); after > before {
		t.Fatalf("%d descriptors left open", after-before)
	}
	if _, err := os.Lstat(item); !os.IsNotExist(err) {
		t.Fatal("the item stayed")
	}
	for _, path := range []string{filepath.Join(outside, "whole"), filepath.Join(home, "aside", "inside")} {
		if _, err := os.Lstat(path); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDeleteTrashItemDeepInside(t *testing.T) {
	_, trash := trashTestHome(t)
	makeTree(t, trash, "item/sub/f", "item/sub/keep")
	if apiErr := deleteTrashItem(testCtx, filepath.Join(trash, "item", "sub", "f")); apiErr != nil {
		t.Fatal(apiErr)
	}
	if apiErr := deleteTrashItem(testCtx, filepath.Join(trash, "item", "none", "f")); apiErr != nil {
		t.Fatal(apiErr)
	}
	if apiErr := deleteTrashItem(testCtx, filepath.Join(trash, "item", "sub", "keep", "f")); apiErr == nil {
		t.Fatal("a path through a file was taken for gone")
	}
	if got := treeOf(t, trash); !slices.Equal(got, []string{"item", "item/sub", "item/sub/keep"}) {
		t.Fatalf("left %q", got)
	}
}

// A folder of the item may not be written, the way Go's module cache makes them.
// Deleting for good opens it, so the thing inside is not held there forever.
func TestDeleteTrashItemOpensAFolderThatMayNotBeWritten(t *testing.T) {
	forWorkers(t, testDeleteTrashItemOpensAFolderThatMayNotBeWritten)
}

func testDeleteTrashItemOpensAFolderThatMayNotBeWritten(t *testing.T) {
	_, trash := trashTestHome(t)
	makeTree(t, trash, "item/cache/a/b/c.txt", "item/cache/a/keep.txt", "item/loose.txt")
	for _, folder := range []string{"item/cache", "item/cache/a/b"} {
		must(t, os.Chmod(filepath.Join(trash, folder), 0o555))
	}
	if apiErr := deleteTrashItem(testCtx, filepath.Join(trash, "item")); apiErr != nil {
		t.Fatal(apiErr)
	}
	if got := treeOf(t, trash); len(got) != 0 {
		t.Fatalf("left %q", got)
	}
}

// One that may not even be read is opened by its descriptor, because there is no
// other way to what is inside it.
func TestDeleteTrashItemOpensAFolderThatMayNotBeRead(t *testing.T) {
	forWorkers(t, testDeleteTrashItemOpensAFolderThatMayNotBeRead)
}

func testDeleteTrashItemOpensAFolderThatMayNotBeRead(t *testing.T) {
	_, trash := trashTestHome(t)
	makeTree(t, trash, "item/shut/deep/f.txt", "item/shut/other.txt")
	must(t, os.Chmod(filepath.Join(trash, "item", "shut", "deep"), 0))
	if apiErr := deleteTrashItem(testCtx, filepath.Join(trash, "item")); apiErr != nil {
		t.Fatal(apiErr)
	}
	if got := treeOf(t, trash); len(got) != 0 {
		t.Fatalf("left %q", got)
	}
}

// The folder above the item is not the item. Nothing outside it is opened up.
func TestDeleteTrashItemKeepsTheRootItCannotWrite(t *testing.T) {
	_, trash := trashTestHome(t)
	makeTree(t, trash, "item/sub/f.txt")
	writeTrashInfo(t, trash, "item", "[Trash Info]\nPath=/home/clem/item\n")
	must(t, os.Chmod(trash, 0o555))
	t.Cleanup(func() { must(t, os.Chmod(trash, 0o700)) })
	if apiErr := deleteTrashItem(testCtx, filepath.Join(trash, "item")); apiErr == nil {
		t.Fatal("a read-only trash root deleted its item")
	}
	if fi, err := os.Stat(trash); err != nil {
		t.Fatal(err)
	} else if fi.Mode().Perm() != 0o555 {
		t.Fatalf("root was opened to %v", fi.Mode().Perm())
	}
	if _, err := os.Lstat(filepath.Join(trashInfoDir(trash), "item.trashinfo")); err != nil {
		t.Fatal("the record went while the thing stayed")
	}
}

// It lists its folders but does not let anyone into them, so none can be opened.
func TestDeleteTrashItemOpensAFolderThatHoldsOnlyFolders(t *testing.T) {
	forWorkers(t, func(t *testing.T) {
		for _, mode := range []os.FileMode{0o400, 0o600} {
			_, trash := trashTestHome(t)
			makeTree(t, trash, "item/closed/open/f", "item/closed/other/deep/f")
			must(t, os.Chmod(filepath.Join(trash, "item/closed"), mode))
			if err := deleteTrashItem(testCtx, filepath.Join(trash, "item")); err != nil {
				t.Errorf("%o: %+v", mode, err)
				must(t, os.Chmod(filepath.Join(trash, "item/closed"), 0o700))
			}
		}
	})
}

// A move takes the originals away only when the copy holds: widening a folder
// that was never asked to change would edit what the person still has.
func TestMoveKeepsAFolderThatMayNotBeWrittenAsItWas(t *testing.T) {
	dir := t.TempDir()
	forceExdev(t)
	source := filepath.Join(dir, "folder")
	makeTree(t, dir, "folder/sub/f.txt", "target/")
	must(t, os.Chmod(filepath.Join(source, "sub"), 0o555))
	t.Cleanup(func() { must(t, os.Chmod(filepath.Join(source, "sub"), 0o755)) })
	if _, apiErr := moveEntry(testCtx, source, filepath.Join(dir, "target", "folder")); apiErr == nil {
		t.Fatal("a folder that may not be written moved without a word")
	}
	if fi, err := os.Stat(filepath.Join(source, "sub")); err != nil {
		t.Fatal(err)
	} else if fi.Mode().Perm() != 0o555 {
		t.Fatalf("the original was opened to %v", fi.Mode().Perm())
	}
	if _, err := os.Stat(filepath.Join(source, "sub", "f.txt")); err != nil {
		t.Fatal("the original was lost")
	}
}

// limits and kills must not reach the other tests
func inChild(t *testing.T, env ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$")
	cmd.Env = append(os.Environ(), env...)
	return cmd
}

func TestMoveManyFoldersUnderLowFdCap(t *testing.T) {
	if os.Getenv("REMOVE_CHILD") == "" {
		if out, err := inChild(t, "REMOVE_CHILD=1").CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	limitFDs(t, 256)
	forWorkers(t, func(t *testing.T) {
		dir := t.TempDir()
		forceExdev(t)
		var names []string
		for i := range 2000 {
			for j := range 10 {
				names = append(names, fmt.Sprintf("folder/d%02d/e%02d/f%d", i/50, i%50, j))
			}
		}
		makeTree(t, dir, append(names, "target/")...)
		before := openDescriptors(t)
		if _, apiErr := moveEntry(testCtx, filepath.Join(dir, "folder"), filepath.Join(dir, "target")); apiErr != nil {
			t.Fatal(apiErr)
		}
		if after := openDescriptors(t); after > before {
			t.Fatalf("%d descriptors left open", after-before)
		}
		if _, err := os.Lstat(filepath.Join(dir, "folder")); !os.IsNotExist(err) {
			t.Fatal("the source stayed")
		}
		if got := len(treeOf(t, filepath.Join(dir, "target"))); got != 1+40+2000+20000 {
			t.Fatalf("%d entries arrived", got)
		}
	})
}

// every level stays open until the ones below are gone, so 300 do not fit in 256
func TestRemoveDeepTree(t *testing.T) {
	if os.Getenv("REMOVE_CHILD") == "" {
		if out, err := inChild(t, "REMOVE_CHILD=1").CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	deep := "folder" + strings.Repeat("/d", 300) + "/leaf"
	forWorkers(t, func(t *testing.T) {
		dir := t.TempDir()
		forceExdev(t)
		limitFDs(t, 1024)
		makeTree(t, dir, deep, "target/")
		if _, apiErr := moveEntry(testCtx, filepath.Join(dir, "folder"), filepath.Join(dir, "target")); apiErr != nil {
			t.Fatal(apiErr)
		}
		if _, err := os.Lstat(filepath.Join(dir, "folder")); !os.IsNotExist(err) {
			t.Fatal("the source stayed")
		}
		_, trash := trashTestHome(t)
		makeTree(t, trash, deep)
		limitFDs(t, 256)
		before := openDescriptors(t)
		if apiErr := deleteTrashItem(testCtx, filepath.Join(trash, "folder")); apiErr == nil {
			t.Fatal("300 levels went with 256 descriptors")
		}
		if after := openDescriptors(t); after > before {
			t.Fatalf("%d descriptors left open", after-before)
		}
		if _, err := os.Lstat(filepath.Join(trash, deep)); err != nil {
			t.Fatal(err)
		}
		limitFDs(t, 1024)
		if apiErr := deleteTrashItem(testCtx, filepath.Join(trash, "folder")); apiErr != nil {
			t.Fatal(apiErr)
		}
	})
}

func TestKilledMoveLosesNothing(t *testing.T) {
	if dir := os.Getenv("REMOVE_CHILD"); dir != "" {
		forceExdev(t)
		syncDestination = func(*os.Root) error { return nil } // a kill loses no cached bytes
		workers, _ := strconv.Atoi(os.Getenv("REMOVE_WORKERS"))
		testRemoveWorkers.Store(int32(workers))
		at, _ := strconv.Atoi(os.Getenv("REMOVE_KILL_AT"))
		var seen sync.Mutex
		hookRemover(t, func(int, string, func() bool) {
			seen.Lock() // held for good by the one that dies, so none get ahead
			defer seen.Unlock()
			if at--; at == 0 {
				syscall.Kill(os.Getpid(), syscall.SIGKILL)
				runtime.Goexit()
			}
		})
		if _, apiErr := moveEntry(testCtx, filepath.Join(dir, "folder"), filepath.Join(dir, "target")); apiErr != nil {
			t.Fatal(apiErr)
		}
		return
	}
	var files []string
	for i := range 6 {
		for j := range 20 {
			files = append(files, fmt.Sprintf("folder/d%d/f%02d", i, j))
		}
	}
	body := func(name string) string { return strings.Repeat(name+"\n", 2000) }
	var whole time.Duration
	midway, inCopy := 0, 0
	for run := -1; run < 60; run++ {
		dir := t.TempDir()
		makeTree(t, dir, "target/")
		for _, name := range files {
			makeTree(t, dir, name)
			writeTestFile(t, filepath.Join(dir, name), body(name))
		}
		workers, at := 1+(manyRemovers-1)*(run&1), 0
		if run >= 0 && run%4 < 2 {
			at = 1 + rand.IntN(len(files)+7) // the walk kills itself at one of its entries
		}
		cmd := inChild(t, "REMOVE_CHILD="+dir, "REMOVE_WORKERS="+strconv.Itoa(workers), "REMOVE_KILL_AT="+strconv.Itoa(at))
		start := time.Now()
		must(t, cmd.Start())
		if run >= 0 && at == 0 {
			timer := time.AfterFunc(rand.N(whole), func() { cmd.Process.Kill() })
			defer timer.Stop()
		}
		err := cmd.Wait()
		if run < 0 {
			whole = time.Since(start)
			must(t, err)
			continue
		}
		if at > 0 && err == nil {
			t.Fatalf("run %d was not killed at entry %d", run, at)
		}
		there := 0
		for _, name := range files {
			from, fromErr := os.ReadFile(filepath.Join(dir, name))
			to, _ := os.ReadFile(filepath.Join(dir, "target", name))
			if fromErr == nil {
				there++
			}
			if string(from) != body(name) && string(to) != body(name) {
				t.Fatalf("run %d (entry %d, %d workers): %s is whole on neither side", run, at, workers, name)
			}
		}
		if there > 0 && there < len(files) {
			midway++
		}
		if there == len(files) && err != nil {
			inCopy++
		}
	}
	t.Logf("of 60 runs %d died with the originals half gone, %d with all of them still there", midway, inCopy)
	if midway == 0 {
		t.Fatal("no kill landed inside the removal")
	}
}

func TestMoveLeavesANewFolderUnderAnOldName(t *testing.T) {
	forceExdev(t)
	dir := t.TempDir()
	source := filepath.Join(dir, "folder")
	makeTree(t, dir, "target/", "folder/a/f")
	hookRemover(t, func(_ int, rel string, _ func() bool) {
		if rel != "folder/a/f" {
			return
		}
		must(t, os.Rename(filepath.Join(source, "a"), filepath.Join(dir, "aside")))
		must(t, os.Mkdir(filepath.Join(source, "a"), 0o755))
	})
	if _, apiErr := moveEntry(testCtx, source, filepath.Join(dir, "target")); apiErr == nil {
		t.Fatal("the move did not say it left something")
	}
	if _, err := os.Lstat(filepath.Join(source, "a")); err != nil {
		t.Fatal("the new folder was removed")
	}
}
