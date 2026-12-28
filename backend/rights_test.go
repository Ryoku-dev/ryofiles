// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"encoding/binary"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

var (
	rightsUID = uint32(os.Getuid())
	rightsGID = uint32(os.Getgid())
)

func TestParseACLRejectsGarbage(t *testing.T) {
	good := rightsACL(rightsFixed(1, 6), rightsFixed(4, 0), rightsFixed(0x20, 4))
	for _, bad := range []struct {
		why string
		b   []byte
	}{
		{"short", good[:10]},
		{"version", func() []byte { v := append([]byte{}, good...); binary.LittleEndian.PutUint32(v, 3); return v }()},
		{"ragged", append(append([]byte{}, good...), 1)},
		{"missing owner", rightsACL(rightsFixed(4, 0), rightsFixed(0x20, 4))},
		{"missing other", rightsACL(rightsFixed(1, 6), rightsFixed(4, 0))},
		{"twice", rightsACL(rightsFixed(1, 6), rightsFixed(1, 4), rightsFixed(4, 0), rightsFixed(0x20, 0))},
		{"out of order", rightsACL(rightsFixed(1, 6), rightsFixed(4, 0), rightsFixed(0x20, 0), rightsFixed(0x10, 7))},
		{"named without mask", rightsACL(rightsFixed(1, 6), rightsEnt(2, 4, rightsUID), rightsFixed(4, 0), rightsFixed(0x20, 0))},
		{"wild perm", rightsACL(rightsFixed(1, 6), rightsFixed(4, 9), rightsFixed(0x20, 0))},
		{"unknown tag", rightsACL(rightsFixed(1, 6), rightsEnt(3, 4, 1), rightsFixed(4, 0), rightsFixed(0x20, 0), rightsFixed(0x10, 7))},
	} {
		if _, ok := parseACL(bad.b); ok {
			t.Errorf("%s: parsed as a list: %v", bad.why, bad.b)
		}
	}
	if _, ok := parseACL(good); !ok {
		t.Error("plain list rejected")
	}
	named := rightsACL(rightsFixed(1, 6), rightsEnt(2, 4, rightsUID), rightsFixed(4, 0), rightsEnt(8, 4, rightsGID), rightsFixed(0x10, 4), rightsFixed(0x20, 0))
	if _, ok := parseACL(named); !ok {
		t.Error("named list rejected")
	}
	// the kernel takes the names in any order
	mixed := rightsACL(rightsFixed(1, 6), rightsEnt(2, 4, 7), rightsEnt(2, 4, 3), rightsFixed(4, 0), rightsFixed(0x10, 4), rightsFixed(0x20, 0))
	if _, ok := parseACL(mixed); !ok {
		t.Error("list with unsorted names rejected")
	}
}

func TestNarrowedTable(t *testing.T) {
	// 4 r, 2 w, 1 x
	cases := []struct {
		name         string
		acl          []byte
		group, other uint32
	}{
		{"plain", rightsACL(rightsFixed(1, 6), rightsFixed(4, 5), rightsFixed(0x20, 4)), 5, 4},
		{"one reader named", rightsACL(rightsFixed(1, 6), rightsEnt(2, 4, rightsUID), rightsFixed(4, 6), rightsFixed(0x10, 6), rightsFixed(0x20, 6)), 4, 4},
		{"named cut by mask", rightsACL(rightsFixed(1, 7), rightsEnt(2, 7, rightsUID), rightsFixed(4, 7), rightsFixed(0x10, 4), rightsFixed(0x20, 7)), 4, 4},
		{"named group denies", rightsACL(rightsFixed(1, 7), rightsFixed(4, 7), rightsEnt(8, 0, rightsGID), rightsFixed(0x10, 7), rightsFixed(0x20, 7)), 0, 0},
		{"two named disagree", rightsACL(rightsFixed(1, 7), rightsEnt(2, 4, 101), rightsEnt(2, 7, rightsUID), rightsFixed(4, 7), rightsFixed(0x10, 7), rightsFixed(0x20, 7)), 4, 4},
		{"group denied itself", rightsACL(rightsFixed(1, 6), rightsEnt(2, 6, rightsUID), rightsFixed(4, 0), rightsFixed(0x10, 6), rightsFixed(0x20, 6)), 0, 6},
		{"other above named", rightsACL(rightsFixed(1, 7), rightsEnt(2, 2, rightsUID), rightsFixed(4, 7), rightsFixed(0x10, 7), rightsFixed(0x20, 7)), 2, 2},
		{"mask only with owner", rightsACL(rightsFixed(1, 6), rightsFixed(4, 6), rightsFixed(0x10, 2), rightsFixed(0x20, 6)), 2, 6},
		{"named user and group", rightsACL(rightsFixed(1, 7), rightsEnt(2, 6, rightsUID), rightsFixed(4, 7), rightsEnt(8, 5, rightsGID), rightsFixed(0x10, 7), rightsFixed(0x20, 7)), 4, 4},
		{"execute leaks stopped", rightsACL(rightsFixed(1, 7), rightsEnt(2, 1, rightsUID), rightsFixed(4, 1), rightsFixed(0x10, 7), rightsFixed(0x20, 7)), 1, 1},
		{"read kept write cut", rightsACL(rightsFixed(1, 6), rightsEnt(2, 6, rightsUID), rightsFixed(4, 6), rightsFixed(0x10, 7), rightsFixed(0x20, 7)), 6, 6},
		{"all denied", rightsACL(rightsFixed(1, 7), rightsEnt(2, 0, rightsUID), rightsFixed(4, 0), rightsFixed(0x10, 0), rightsFixed(0x20, 0)), 0, 0},
		{"named below zero mask", rightsACL(rightsFixed(1, 7), rightsEnt(2, 7, rightsUID), rightsFixed(4, 7), rightsFixed(0x10, 0), rightsFixed(0x20, 7)), 0, 0},
	}
	for _, c := range cases {
		g, o := narrowed(c.acl)
		if g != c.group || o != c.other {
			t.Errorf("%s: got group %o other %o, want %o %o", c.name, g, o, c.group, c.other)
		}
	}
}

func listAllows(es []aclEntry, uid, owner, fileGroup uint32, groups []uint32) uint16 {
	mask := uint16(7)
	for _, e := range es {
		if e.tag == aclTagMask {
			mask = e.perm
		}
	}
	if uid == owner {
		for _, e := range es {
			if e.tag == aclTagUserObj {
				return e.perm
			}
		}
	}
	for _, e := range es {
		if e.tag == aclTagUser && e.id == uid {
			return e.perm & mask
		}
	}
	var gperm uint16
	matched := false
	belongs := func(id uint32) bool {
		for _, g := range groups {
			if g == id {
				return true
			}
		}
		return false
	}
	for _, e := range es {
		if e.tag == aclTagGroupObj && belongs(fileGroup) {
			gperm |= e.perm & mask
			matched = true
		}
		if e.tag == aclTagGroup && belongs(e.id) {
			gperm |= e.perm & mask
			matched = true
		}
	}
	if matched {
		return gperm
	}
	for _, e := range es {
		if e.tag == aclTagOther {
			return e.perm
		}
	}
	return 0
}

func bitsAllows(bits uint32, uid, owner, fileGroup uint32, groups []uint32) uint16 {
	if uid == owner {
		return uint16(bits >> 6)
	}
	for _, g := range groups {
		if g == fileGroup {
			return uint16(bits >> 3 & 7)
		}
	}
	return uint16(bits & 7)
}

func rndPerm(r *rand.Rand) uint16 {
	return uint16(r.Intn(8))
}

func TestNarrowedNeverOpensMore(t *testing.T) {
	r := rand.New(rand.NewSource(20261228))
	const owner, fileGroup = uint32(1000), uint32(500)
	uids := []uint32{owner, 100, 101, 102, 999}
	gidsets := [][]uint32{{fileGroup}, {200}, {fileGroup, 201}, {202, 203}, {}, {fileGroup, 200, 201, 202, 203}}
	ids := []uint32{100, 101, 102, 200, 201, 202, 203}
	for i := 0; i < 1000; i++ {
		es := []aclEntry{{aclTagUserObj, rndPerm(r), 0xFFFFFFFF}}
		named := make([]aclEntry, 0, 4)
		for _, id := range ids[:r.Intn(len(ids))+1] {
			tag := uint16(aclTagUser)
			if id >= 200 {
				tag = aclTagGroup
			}
			named = append(named, aclEntry{tag, rndPerm(r), id})
		}
		for _, e := range named {
			if e.tag == aclTagUser {
				es = append(es, e)
			}
		}
		es = append(es, aclEntry{aclTagGroupObj, rndPerm(r), 0xFFFFFFFF})
		for _, e := range named {
			if e.tag == aclTagGroup {
				es = append(es, e)
			}
		}
		es = append(es, aclEntry{aclTagMask, rndPerm(r), 0xFFFFFFFF}, aclEntry{aclTagOther, rndPerm(r), 0xFFFFFFFF})
		b := rightsACL(entryWords(es)...)
		g, o := narrowed(b)
		ownerBits := uint32(es[0].perm)
		narrowedBits := ownerBits<<6 | g<<3 | o
		for _, uid := range uids {
			for _, groups := range gidsets {
				before := listAllows(es, uid, owner, fileGroup, groups)
				after := bitsAllows(narrowedBits, uid, owner, fileGroup, groups)
				if after&^before != 0 {
					t.Fatalf("case %d: uid %d groups %v may %o after, %o before, list %v",
						i, uid, groups, after, before, es)
				}
			}
		}
	}
}

func entryWords(es []aclEntry) [][3]uint32 {
	out := make([][3]uint32, 0, len(es))
	for _, e := range es {
		out = append(out, [3]uint32{uint32(e.tag), uint32(e.perm), e.id})
	}
	return out
}

func TestRightsNoListKeepsUmaskBits(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "plain")
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := unix.Chmod(p, 0o666); err != nil {
		t.Fatal(err)
	}
	fd, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer fd.Close()
	var st unix.Stat_t
	if err := unix.Fstat(int(fd.Fd()), &st); err != nil {
		t.Fatal(err)
	}
	r := rightsOf(int(fd.Fd()), &st, processUmask)
	if r.lost || r.access != nil {
		t.Fatalf("r = %+v", r)
	}
	if want := st.Mode & 0o777 &^ processUmask; r.bits != uint32(want) {
		t.Errorf("bits = %o, want %o", r.bits, want)
	}
}

func rightsDenied() []byte {
	return rightsACL(rightsFixed(0x01, 6), rightsEnt(0x02, 4, rightsNamed),
		rightsFixed(0x04, 0), rightsFixed(0x10, 6), rightsFixed(0x20, 6))
}

func TestRightsRefusedListNarrows(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "note.txt")
	rightsWriteFile(t, src, "s", 0o666, rightsDenied())
	before := rightsMode(t, src)
	if before&0o070 == 0 {
		t.Fatalf("setup: mode %04o does not show the mask", before)
	}
	original := setRightsXattr
	setRightsXattr = func(fd int, attr string, data []byte, flags int) error {
		if attr == aclXattrAccess {
			return unix.EOPNOTSUPP
		}
		return original(fd, attr, data, flags)
	}
	defer func() { setRightsXattr = original }()

	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	got, apiErr := copyEntryWithConflict(testCtx, src, target, "", "")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if b := rightsGet(t, got, "system.posix_acl_access"); b != nil {
		t.Errorf("a refused list left bytes behind: %v", b)
	}
	if want := rightsWantFile(0o600) | 0o004; rightsMode(t, got) != want {
		t.Errorf("narrowed mode = %04o, want %04o", rightsMode(t, got), want)
	}
}

// btrfs opens the bits before the list lies there, so a shut list has to come first
func TestRightsShutListComesFirst(t *testing.T) {
	original := setRightsXattr
	defer func() { setRightsXattr = original }()
	for _, refuse := range []bool{false, true} {
		dir := t.TempDir()
		src, target := filepath.Join(dir, "note.txt"), filepath.Join(dir, "target")
		rightsWriteFile(t, src, "s", 0o600, rightsDenied())
		if err := os.Mkdir(target, 0o755); err != nil {
			t.Fatal(err)
		}
		shut := false
		setRightsXattr = func(fd int, attr string, data []byte, flags int) error {
			es, ok := parseACL(data)
			open := !ok
			for _, e := range es {
				open = open || e.tag != aclTagUserObj && e.perm != 0
			}
			if open && !shut {
				t.Error("the open list was set before the shut one")
			}
			if !open && refuse {
				return unix.ENOSPC
			}
			shut = shut || !open
			return original(fd, attr, data, flags)
		}
		got, apiErr := copyEntryWithConflict(testCtx, src, target, "", "")
		setRightsXattr = original
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		if refuse {
			if rightsGet(t, got, aclXattrAccess) != nil || rightsMode(t, got)&0o070 != 0 {
				t.Errorf("no room for the shut list, the copy has %04o", rightsMode(t, got))
			}
			continue
		}
		rightsSameList(t, src, got, false)
	}
}

func TestRightsUnreadableListStaysWithOwner(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "note.txt")
	rightsWriteFile(t, src, "s", 0o660, rightsFile())
	original := getRightsXattr
	getRightsXattr = func(fd int, attr string, dest []byte) (int, error) {
		if attr == aclXattrAccess {
			return 0, unix.EIO
		}
		return original(fd, attr, dest)
	}
	defer func() { getRightsXattr = original }()

	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	got, apiErr := copyEntryWithConflict(testCtx, src, target, "", "")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if body, err := os.ReadFile(got); err != nil || string(body) != "s" {
		t.Fatalf("body = %q err = %v", body, err)
	}
	if want := rightsWantFile(0o600); rightsMode(t, got) != want {
		t.Errorf("mode = %04o, want %04o", rightsMode(t, got), want)
	}
}
