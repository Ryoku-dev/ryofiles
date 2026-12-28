// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"golang.org/x/sys/unix"
)

// nothing here may use rights.go, so this file also runs on older code
const rightsNamed = 1000

func rightsFile() []byte {
	return rightsACL(rightsFixed(0x01, 6), rightsEnt(0x02, 4, rightsNamed),
		rightsFixed(0x04, 6), rightsFixed(0x10, 6), rightsFixed(0x20, 0))
}

func rightsDir() []byte {
	return rightsACL(rightsFixed(0x01, 7), rightsFixed(0x04, 5),
		rightsFixed(0x10, 5), rightsFixed(0x20, 0))
}

func rightsDefault() []byte {
	return rightsACL(rightsFixed(0x01, 7), rightsEnt(0x02, 6, rightsNamed),
		rightsFixed(0x04, 5), rightsFixed(0x10, 7), rightsFixed(0x20, 5))
}

func rightsEnt(tag, perm, id uint32) [3]uint32 { return [3]uint32{tag, perm, id} }

func rightsFixed(tag, perm uint32) [3]uint32 { return [3]uint32{tag, perm, 0xFFFFFFFF} }

func rightsACL(es ...[3]uint32) []byte {
	b := make([]byte, 4+8*len(es))
	binary.LittleEndian.PutUint32(b, 2)
	for i, e := range es {
		binary.LittleEndian.PutUint16(b[4+i*8:], uint16(e[0]))
		binary.LittleEndian.PutUint16(b[6+i*8:], uint16(e[1]))
		binary.LittleEndian.PutUint32(b[8+i*8:], e[2])
	}
	return b
}

func rightsSet(t *testing.T, path, attr string, b []byte) {
	t.Helper()
	if err := unix.Setxattr(path, attr, b, 0); err != nil {
		t.Fatalf("setxattr %s on %s: %v", attr, path, err)
	}
}

func rightsGet(t *testing.T, path, attr string) []byte {
	t.Helper()
	b := make([]byte, 8192)
	n, err := unix.Getxattr(path, attr, b)
	if err != nil {
		if err == unix.ENODATA {
			return nil
		}
		t.Fatalf("getxattr %s on %s: %v", attr, path, err)
	}
	return b[:n]
}

var rightsUmaskOnce sync.Once
var rightsUmaskVal uint32

func rightsUmask() uint32 {
	rightsUmaskOnce.Do(func() {
		u := unix.Umask(0)
		rightsUmaskVal = uint32(u)
		unix.Umask(u)
	})
	return rightsUmaskVal
}

func rightsWantFile(perm uint32) uint32 { return perm & 0o777 &^ rightsUmask() }

func rightsMode(t *testing.T, path string) uint32 {
	t.Helper()
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return uint32(st.Mode().Perm())
}

func rightsWriteFile(t *testing.T, path, body string, perm uint32, acl []byte) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, os.FileMode(perm)); err != nil {
		t.Fatal(err)
	}
	if acl != nil {
		rightsSet(t, path, "system.posix_acl_access", acl)
	}
}

func rightsMkdir(t *testing.T, path string, perm uint32, access, dflt []byte) {
	t.Helper()
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, os.FileMode(perm)); err != nil {
		t.Fatal(err)
	}
	if access != nil {
		rightsSet(t, path, "system.posix_acl_access", access)
	}
	if dflt != nil {
		rightsSet(t, path, "system.posix_acl_default", dflt)
	}
}

func rightsSameList(t *testing.T, src, dst string, folder bool) {
	t.Helper()
	if b := rightsGet(t, src, "system.posix_acl_access"); b == nil {
		t.Fatalf("no test reaches here: %s has no list", src)
	} else if got := rightsGet(t, dst, "system.posix_acl_access"); !bytes.Equal(got, b) {
		t.Errorf("copy %s access list = %v, want %v", dst, got, b)
	}
	if folder {
		b := rightsGet(t, src, "system.posix_acl_default")
		got := rightsGet(t, dst, "system.posix_acl_default")
		if !bytes.Equal(got, b) {
			t.Errorf("copy %s default list = %v, want %v", dst, got, b)
		}
	}
	if want := rightsMode(t, src); rightsMode(t, dst) != want {
		t.Errorf("copy %s mode = %04o, want %04o", dst, rightsMode(t, dst), want)
	}
}

func TestRightsCopyFileKeepsList(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src", "note.txt")
	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatal(err)
	}
	rightsWriteFile(t, src, "secret", 0o660, rightsFile())
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}

	got, apiErr := copyEntryWithConflict(testCtx, src, target, "", "")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if body, err := os.ReadFile(got); err != nil || string(body) != "secret" {
		t.Fatalf("body = %q err = %v", body, err)
	}
	rightsSameList(t, src, got, false)
}

func TestRightsCopyFolderKeepsLists(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "shared")
	rightsMkdir(t, src, 0o750, rightsDir(), rightsDefault())
	rightsMkdir(t, filepath.Join(src, "open"), 0o755, rightsDir(), nil)
	rightsMkdir(t, filepath.Join(src, "tight"), 0o700, nil, nil)
	rightsWriteFile(t, filepath.Join(src, "a.txt"), "a", 0o660, rightsFile())
	rightsWriteFile(t, filepath.Join(src, "tight", "b.txt"), "b", 0o604, nil)
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}

	got, apiErr := copyEntryWithConflict(testCtx, src, target, "", "")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	rightsSameList(t, src, got, true)
	rightsSameList(t, filepath.Join(src, "open"), filepath.Join(got, "open"), false)
	if want, gotm := rightsMode(t, filepath.Join(src, "tight")), rightsMode(t, filepath.Join(got, "tight")); gotm != want {
		t.Errorf("tight folder mode = %04o, want %04o", gotm, want)
	}
	rightsSameList(t, filepath.Join(src, "a.txt"), filepath.Join(got, "a.txt"), false)
	if want, gotm := rightsWantFile(0o604), rightsMode(t, filepath.Join(got, "tight", "b.txt")); gotm != want {
		t.Errorf("plain copy mode = %04o, want %04o", gotm, want)
	}
	if b := rightsGet(t, filepath.Join(src, "tight"), "system.posix_acl_access"); b != nil {
		if got := rightsGet(t, filepath.Join(got, "tight"), "system.posix_acl_access"); !bytes.Equal(got, b) {
			t.Errorf("tight list = %v, want the source's %v", got, b)
		}
	}
}

func TestRightsCopyStaysPrivateWhileWritten(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	rightsMkdir(t, src, 0o750, rightsDir(), nil)
	var buf bytes.Buffer
	for buf.Len() < 300*1024 {
		buf.WriteString("filler bytes for a copy that cannot finish at once\n")
	}
	rightsWriteFile(t, filepath.Join(src, "big.bin"), buf.String(), 0o660, rightsFile())
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}

	var sawFileMode, sawDirMode uint32 = 0xffff, 0xffff
	var sawFileList bool
	var hits atomic.Int32
	hold := func() {
		if hits.Add(1) != 1 {
			return
		}
		sawFileMode = rightsMode(t, filepath.Join(target, "src", "big.bin"))
		sawFileList = rightsGet(t, filepath.Join(target, "src", "big.bin"), "system.posix_acl_access") != nil
		sawDirMode = rightsMode(t, filepath.Join(target, "src"))
	}
	testCopyHold.Store(&hold)
	testCopyCount.Store(true)
	defer func() { testCopyCount.Store(false); testCopyHold.Store(nil) }()

	got, apiErr := copyEntryWithConflict(testCtx, src, target, "", "")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if hits.Load() == 0 {
		t.Fatal("the copy never entered the held file")
	}
	if sawFileMode != 0o600 {
		t.Errorf("file mid-copy mode = %04o, want 0600", sawFileMode)
	}
	if sawDirMode != 0o700 {
		t.Errorf("folder mid-copy mode = %04o, want 0700", sawDirMode)
	}
	if sawFileList {
		t.Error("file mid-copy already carries its list")
	}
	rightsSameList(t, src, got, true)
	rightsSameList(t, filepath.Join(src, "big.bin"), filepath.Join(got, "big.bin"), false)
}

func TestRightsKeepBothAndReplace(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src", "note.txt")
	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatal(err)
	}
	rightsWriteFile(t, src, "new", 0o660, rightsFile())
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	standing := filepath.Join(target, "note.txt")
	rightsWriteFile(t, standing, "old", 0o666, nil)

	t.Run("keep-both", func(t *testing.T) {
		got, apiErr := copyEntryWithConflict(testCtx, src, target, conflictKeepBoth, "")
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		if got == standing {
			t.Fatal("keep-both wrote over the standing file")
		}
		rightsSameList(t, src, got, false)
	})
	t.Run("replace", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		trashDir := filepath.Join(dir, "trash")
		if err := os.Mkdir(trashDir, 0o755); err != nil {
			t.Fatal(err)
		}
		var trashed string
		fakeTrash(t, trashDir, &trashed)
		got, apiErr := copyEntryWithConflict(testCtx, src, target, conflictReplace, "")
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		if got != standing || trashed != standing {
			t.Fatalf("got = %q trashed = %q", got, trashed)
		}
		rightsSameList(t, src, standing, false)
	})
}

func TestRightsDuplicateInSameFolder(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "note.txt")
	rightsWriteFile(t, src, "mine", 0o660, rightsFile())

	got, apiErr := copyEntryWithConflict(testCtx, src, dir, conflictKeepBoth, "")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got == src {
		t.Fatal("the duplicate landed on the original")
	}
	rightsSameList(t, src, got, false)
}

func TestRightsMoveAcrossDrivesKeepsLists(t *testing.T) {
	for _, kind := range []string{"file", "folder"} {
		t.Run(kind, func(t *testing.T) {
			forceExdev(t)
			dir := t.TempDir()
			var src string
			if kind == "file" {
				src = filepath.Join(dir, "src", "note.txt")
				if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
					t.Fatal(err)
				}
				rightsWriteFile(t, src, "secret", 0o660, rightsFile())
			} else {
				src = filepath.Join(dir, "src")
				rightsMkdir(t, src, 0o750, rightsDir(), rightsDefault())
				rightsWriteFile(t, filepath.Join(src, "a.txt"), "a", 0o660, rightsFile())
			}
			childPath := filepath.Join(src, "a.txt")
			if kind == "file" {
				childPath = src
			}
			wantFileList := rightsGet(t, childPath, "system.posix_acl_access")
			wantFileMode := rightsMode(t, childPath)
			wantDirList := rightsGet(t, src, "system.posix_acl_access")
			wantDefault := rightsGet(t, src, "system.posix_acl_default")
			wantDirMode := rightsMode(t, src)
			target := filepath.Join(dir, "target")
			if err := os.Mkdir(target, 0o755); err != nil {
				t.Fatal(err)
			}

			got, apiErr := moveEntry(testCtx, src, target)
			if apiErr != nil {
				t.Fatal(apiErr)
			}
			if _, err := os.Stat(src); !os.IsNotExist(err) {
				t.Error("the original stayed after the move")
			}
			if kind == "file" {
				rightsSameListWant(t, got, wantFileList, wantFileMode)
				return
			}
			rightsSameListWant(t, got, wantDirList, wantDirMode)
			if g := rightsGet(t, got, "system.posix_acl_default"); !bytes.Equal(g, wantDefault) {
				t.Errorf("moved folder default = %v, want %v", g, wantDefault)
			}
			rightsSameListWant(t, filepath.Join(got, "a.txt"), wantFileList, wantFileMode)
		})
	}
}

func TestRightsMoveAcrossDrivesUndoRefuses(t *testing.T) {
	forceExdev(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "src", "note.txt")
	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatal(err)
	}
	rightsWriteFile(t, src, "secret", 0o660, rightsFile())
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	got, apiErr := moveEntry(testCtx, src, target)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	back := filepath.Join(dir, "src")
	if _, _, _, apiErr := moveEntryChecked(testCtx, got, back, true, "", ""); apiErr == nil {
		t.Fatal("the undo of a cross-drive move was allowed")
	}
	rightsSameListWant(t, got, rightsFile(), rightsMode(t, got))
}

func rightsSameListWant(t *testing.T, dst string, list []byte, mode uint32) {
	t.Helper()
	if got := rightsGet(t, dst, "system.posix_acl_access"); !bytes.Equal(got, list) {
		t.Errorf("copy %s list = %v, want %v", dst, got, list)
	}
	if rightsMode(t, dst) != mode {
		t.Errorf("copy %s mode = %04o, want %04o", dst, rightsMode(t, dst), mode)
	}
}

func TestRightsTrashRestoreAcrossDrives(t *testing.T) {
	home, root := trashTestHome(t)
	forceExdev(t)
	original := filepath.Join(home, "Documents", "note.txt")
	if err := os.MkdirAll(filepath.Dir(original), 0o700); err != nil {
		t.Fatal(err)
	}
	item := makeTrashedItem(t, root, "note.txt", original)
	rightsWriteFile(t, item, "payload", 0o660, rightsFile())
	mode := rightsMode(t, item)

	restored, apiErr := restoreTrashItem(testCtx, item, "")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if restored != original {
		t.Fatalf("restored = %q", restored)
	}
	rightsSameListWant(t, original, rightsFile(), mode)
}

func TestRightsCloneRoad(t *testing.T) {
	dir := t.TempDir()
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		t.Fatal(err)
	}
	if uint32(st.Type) != unix.BTRFS_SUPER_MAGIC {
		t.Skip("no btrfs here to clone on")
	}
	src := filepath.Join(dir, "src", "image.raw")
	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	for buf.Len() < 3*1024*1024 {
		buf.Write(bytes.Repeat([]byte("z"), 64*1024))
	}
	rightsWriteFile(t, src, buf.String(), 0o660, rightsFile())
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}

	got, apiErr := copyEntryWithConflict(testCtx, src, target, "", "")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	var cs unix.Stat_t
	if err := unix.Stat(got, &cs); err != nil {
		t.Fatal(err)
	}
	if cs.Size != int64(buf.Len()) {
		t.Fatalf("clone size = %d, want %d", cs.Size, buf.Len())
	}
	body, err := os.ReadFile(got)
	if err != nil || !bytes.Equal(body, buf.Bytes()) {
		t.Fatalf("clone body differs (err = %v)", err)
	}
	rightsSameList(t, src, got, false)
}

func TestRightsTargetDefaultList(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	rightsMkdir(t, target, 0o770, nil, rightsDefault())

	t.Run("plain file keeps the inherited people", func(t *testing.T) {
		src := filepath.Join(dir, "plain.txt")
		rightsWriteFile(t, src, "p", 0o640, nil)
		got, apiErr := copyEntryWithConflict(testCtx, src, target, "", "")
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		list := rightsGet(t, got, "system.posix_acl_access")
		if list == nil {
			t.Fatal("the copy lost the list it inherited")
		}
		if !bytes.Contains(list, rightsACL(rightsEnt(0x02, 6, rightsNamed))[4:]) {
			t.Errorf("copy %s lost the named entry: %v", got, list)
		}
		if want := rightsWantFile(0o640); rightsMode(t, got) != want {
			t.Errorf("mode = %04o, want %04o", rightsMode(t, got), want)
		}
	})

	t.Run("the people it names can write as the group could", func(t *testing.T) {
		src := filepath.Join(dir, "team")
		rightsMkdir(t, src, 0o755, nil, nil)
		rightsWriteFile(t, filepath.Join(src, "plan.txt"), "p", 0o660, nil)
		got, apiErr := copyEntryWithConflict(testCtx, src, target, "", "")
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		one, apiErr := copyEntryWithConflict(testCtx, filepath.Join(src, "plan.txt"), target, "", "")
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		// where a default list speaks the umask takes nothing, as with cp
		for _, name := range []string{filepath.Join(got, "plan.txt"), one} {
			if mode := rightsMode(t, name); mode != 0o660 {
				t.Errorf("%s: mode = %04o, want 0660", name, mode)
			}
		}
	})

	t.Run("listed file comes out its own", func(t *testing.T) {
		src := filepath.Join(dir, "listed.txt")
		rightsWriteFile(t, src, "l", 0o660, rightsFile())
		got, apiErr := copyEntryWithConflict(testCtx, src, target, "", "")
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		rightsSameList(t, src, got, false)
	})

	t.Run("listed folder comes out its own", func(t *testing.T) {
		src := filepath.Join(dir, "folder")
		rightsMkdir(t, src, 0o750, rightsDir(), rightsDefault())
		got, apiErr := copyEntryWithConflict(testCtx, src, target, "", "")
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		rightsSameList(t, src, got, true)
	})

	t.Run("inherited list is shut while written", func(t *testing.T) {
		src := filepath.Join(dir, "big.txt")
		var buf bytes.Buffer
		for buf.Len() < 300*1024 {
			buf.WriteString("more bytes so the copy cannot end before the hold\n")
		}
		rightsWriteFile(t, src, buf.String(), 0o640, nil)
		var maskAtHold int = -1
		var hits atomic.Int32
		hold := func() {
			if hits.Add(1) != 1 {
				return
			}
			if l := rightsGet(t, filepath.Join(target, "big.txt"), "system.posix_acl_access"); l != nil {
				for i := 4; i+8 <= len(l); i += 8 {
					if binary.LittleEndian.Uint16(l[i:]) == 0x10 {
						maskAtHold = int(binary.LittleEndian.Uint16(l[i+2:]))
					}
				}
			}
		}
		testCopyHold.Store(&hold)
		testCopyCount.Store(true)
		defer func() { testCopyCount.Store(false); testCopyHold.Store(nil) }()
		got, apiErr := copyEntryWithConflict(testCtx, src, target, "", "")
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		if hits.Load() == 0 {
			t.Fatal("the copy never entered the held file")
		}
		if maskAtHold != 0 {
			t.Errorf("inherited mask mid-copy = %d, want 0", maskAtHold)
		}
		l := rightsGet(t, got, "system.posix_acl_access")
		want := rightsWantFile(0o640) & 0o070 >> 3
		for i := 4; i+8 <= len(l); i += 8 {
			if binary.LittleEndian.Uint16(l[i:]) == 0x10 {
				if uint32(binary.LittleEndian.Uint16(l[i+2:])) != want {
					t.Errorf("final mask = %d, want %d", binary.LittleEndian.Uint16(l[i+2:]), want)
				}
			}
		}
	})
}

func TestRightsSourceFolderDefaultList(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	rightsMkdir(t, src, 0o750, rightsDir(), rightsDefault())
	rightsWriteFile(t, filepath.Join(dir, "a.txt"), "a", 0o640, nil)
	if err := os.Rename(filepath.Join(dir, "a.txt"), filepath.Join(src, "a.txt")); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "target")
	rightsMkdir(t, target, 0o770, nil, rightsACL(rightsFixed(0x01, 7),
		rightsEnt(0x02, 4, rightsNamed), rightsFixed(0x04, 0), rightsFixed(0x10, 0),
		rightsFixed(0x20, 0)))

	got, apiErr := copyEntryWithConflict(testCtx, src, target, "", "")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	rightsSameList(t, src, got, true)
	child := rightsGet(t, filepath.Join(got, "a.txt"), "system.posix_acl_access")
	if child == nil {
		t.Fatal("the child inherited nothing")
	}
	if bytes.Contains(child, rightsACL(rightsEnt(0x02, 6, rightsNamed))[4:]) {
		t.Errorf("the child grew the source's default person during the copy: %v", child)
	}
	if !bytes.Contains(child, rightsACL(rightsEnt(0x02, 4, rightsNamed))[4:]) {
		t.Errorf("the child lost the target's person: %v", child)
	}
	mask := -1
	for i := 4; i+8 <= len(child); i += 8 {
		if binary.LittleEndian.Uint16(child[i:]) == 0x10 {
			mask = int(binary.LittleEndian.Uint16(child[i+2:]))
		}
	}
	if uint32(mask) != rightsMode(t, filepath.Join(got, "a.txt"))&0o070>>3 {
		t.Errorf("child mask = %d, want its group bits", mask)
	}
}

func TestRightsFatEndPool(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	rightsMkdir(t, src, 0o750, rightsDir(), nil)
	rightsWriteFile(t, filepath.Join(src, "a.txt"), "a", 0o660, rightsFile())
	rightsWriteFile(t, filepath.Join(src, "b.txt"), "b", 0o640, nil)
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}

	root, err := os.OpenRoot(target)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	srcFd, err := openDirNoSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(srcFd)
	log := &copyLog{copied: map[string]copiedStamp{}}
	created, err := copyPathAtWorkers(testCtx, srcFd, "src", root, "copied", log, 2, true)
	if err != nil {
		t.Fatalf("created = %v err = %v", created, err)
	}
	applyDirModes(root, log.dirs)
	got := filepath.Join(target, "copied")
	rightsSameList(t, src, got, false)
	rightsSameList(t, filepath.Join(src, "a.txt"), filepath.Join(got, "a.txt"), false)
	if want := rightsWantFile(0o640); rightsMode(t, filepath.Join(got, "b.txt")) != want {
		t.Errorf("plain file on the fat road = %04o, want %04o",
			rightsMode(t, filepath.Join(got, "b.txt")), want)
	}
}

func TestRightsHolesRoad(t *testing.T) {
	dir := t.TempDir()
	if uint32(statfsType(t, dir)) != unix.TMPFS_MAGIC && uint32(statfsType(t, dir)) != unix.BTRFS_SUPER_MAGIC {
		t.Skip("no sparse keeping filesystem under the test root")
	}
	src := filepath.Join(dir, "src", "hollow.raw")
	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt(bytes.Repeat([]byte("x"), 4096), 8*1024*1024); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(src, 0o660); err != nil {
		t.Fatal(err)
	}
	rightsSet(t, src, "system.posix_acl_access", rightsFile())
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	testCopyNoClone.Store(true)
	defer testCopyNoClone.Store(false)

	got, apiErr := copyEntryWithConflict(testCtx, src, target, "", "")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	var cs unix.Stat_t
	if err := unix.Stat(got, &cs); err != nil {
		t.Fatal(err)
	}
	if cs.Blocks*512 >= cs.Size {
		t.Error("the copy filled the hollow in")
	}
	rightsSameList(t, src, got, false)
}

func statfsType(t *testing.T, path string) uint64 {
	t.Helper()
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		t.Fatal(err)
	}
	return uint64(st.Type)
}
