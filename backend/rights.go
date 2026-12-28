// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math/bits"
	"os"

	"golang.org/x/sys/unix"
)

const (
	aclXattrAccess  = "system.posix_acl_access"
	aclXattrDefault = "system.posix_acl_default"
	aclVersion2     = 2
	aclHeadSize     = 4
	aclEntrySize    = 8

	aclTagUserObj  = 0x01
	aclTagUser     = 0x02
	aclTagGroupObj = 0x04
	aclTagGroup    = 0x08
	aclTagMask     = 0x10
	aclTagOther    = 0x20
)

// read before any goroutine runs, there is no way to ask without setting it
var processUmask uint32

func init() {
	old := unix.Umask(0)
	unix.Umask(old)
	processUmask = uint32(old)
}

// umaskIn is what a new file in the folder loses of its bits, the kernel leaves the
// umask out where the folder has a default list
func umaskIn(folder int) uint32 {
	if _, err := getRightsXattr(folder, aclXattrDefault, nil); err == nil {
		return 0
	}
	return processUmask
}

// vars so a test can play a drive that refuses lists
var (
	getRightsXattr = unix.Fgetxattr
	setRightsXattr = unix.Fsetxattr
)

type rights struct {
	bits   uint32 // what it ends with when there is no list
	access []byte // its access list as the kernel gave it, nil without one
	dflt   []byte // a folder's default list
	lost   bool   // there is a list that cannot be read: nobody but the owner then
}

// st has to be the fstat of the same descriptor
func rightsOf(fd int, st *unix.Stat_t, umask uint32) rights {
	r := rights{bits: st.Mode & 0o777 &^ umask}
	var err, dfltErr error
	r.access, err = readList(fd, aclXattrAccess)
	if st.Mode&unix.S_IFMT == unix.S_IFDIR {
		r.dflt, dfltErr = readList(fd, aclXattrDefault)
	}
	r.lost = err != nil || dfltErr != nil
	return r
}

func rightsBeside(root *os.Root, src *os.File) (rights, error) {
	folder, err := root.Open(".")
	if err != nil {
		return rights{}, err
	}
	defer folder.Close()
	var st unix.Stat_t
	if err := unix.Fstat(int(src.Fd()), &st); err != nil {
		return rights{}, err
	}
	return rightsOf(int(src.Fd()), &st, umaskIn(int(folder.Fd()))), nil
}

// readList is nil when there is no list, one that cannot be read is an error and
// never "no list"
func readList(fd int, attr string) ([]byte, error) {
	// most files have none so only the length is asked first, and it can grow meanwhile
	for range 3 {
		n, err := getRightsXattr(fd, attr, nil)
		if errors.Is(err, unix.ENODATA) || errors.Is(err, unix.EOPNOTSUPP) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		buf := make([]byte, n)
		n, err = getRightsXattr(fd, attr, buf)
		if errors.Is(err, unix.ERANGE) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if _, ok := parseACL(buf[:n]); !ok {
			return nil, unix.EINVAL
		}
		return buf[:n], nil
	}
	return nil, unix.ERANGE
}

// give sets the rights once the bytes lie there. A list the target got from its
// folder stays like with cp -a, the bits become its mask. FAT takes no rights at all
// and keeps the copy anyway.
func (r rights) give(fd int) {
	// btrfs opens the bits before the list lies there, so a shut list comes first
	if r.lost || r.access == nil || setRightsXattr(fd, aclXattrAccess, shutList(r.access), 0) != nil ||
		setRightsXattr(fd, aclXattrAccess, r.access, 0) != nil {
		mode := r.bits
		if r.lost {
			mode &= 0o700
		} else if r.access != nil {
			group, other := narrowed(r.access)
			mode &= 0o700 | group<<3 | other
		}
		_ = unix.Fchmod(fd, mode)
	}
	if r.dflt != nil {
		_ = setRightsXattr(fd, aclXattrDefault, r.dflt, 0)
	}
}

// shutList is the same list open to nobody but the owner
func shutList(b []byte) []byte {
	b = bytes.Clone(b)
	for e := b[aclHeadSize:]; len(e) > 0; e = e[aclEntrySize:] {
		if binary.LittleEndian.Uint16(e) != aclTagUserObj {
			binary.LittleEndian.PutUint16(e[2:], 0)
		}
	}
	return b
}

// narrowed is the group and other bits for a drive that refuses the list. Whoever the
// list names falls into one of the two there, so both give at most the least that any
// name had.
func narrowed(b []byte) (group, other uint32) {
	es, _ := parseACL(b)
	mask, g, o := uint16(7), uint16(0), uint16(0)
	for _, e := range es {
		switch e.tag {
		case aclTagMask:
			mask = e.perm
		case aclTagGroupObj:
			g = e.perm
		case aclTagOther:
			o = e.perm
		}
	}
	named := uint16(7)
	for _, e := range es {
		if e.tag == aclTagUser || e.tag == aclTagGroup {
			named &= e.perm & mask
		}
	}
	return uint32(g & mask & named), uint32(o & named)
}

type aclEntry struct {
	tag  uint16
	perm uint16
	id   uint32
}

// parseACL takes only what the kernel takes
func parseACL(b []byte) ([]aclEntry, bool) {
	if len(b) < aclHeadSize || (len(b)-aclHeadSize)%aclEntrySize != 0 ||
		binary.LittleEndian.Uint32(b) != aclVersion2 {
		return nil, false
	}
	var es []aclEntry
	var seen, last uint16 // the tags are single bits that rise in the kernel's order
	for b = b[aclHeadSize:]; len(b) > 0; b = b[aclEntrySize:] {
		e := aclEntry{
			tag:  binary.LittleEndian.Uint16(b),
			perm: binary.LittleEndian.Uint16(b[2:]),
			id:   binary.LittleEndian.Uint32(b[4:]),
		}
		again := e.tag == last && e.tag&(aclTagUser|aclTagGroup) == 0
		if e.perm > 7 || e.tag > aclTagOther || bits.OnesCount16(e.tag) != 1 || e.tag < last || again {
			return nil, false
		}
		seen, last = seen|e.tag, e.tag
		es = append(es, e)
	}
	const always = aclTagUserObj | aclTagGroupObj | aclTagOther
	named := seen&(aclTagUser|aclTagGroup) != 0
	return es, seen&always == always && (!named || seen&aclTagMask != 0)
}
