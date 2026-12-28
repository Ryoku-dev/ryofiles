// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"

	"golang.org/x/sys/unix"
)

// enough records for a few thousand names in one getdents call
const listBuffer = 256 << 10

// listDir reads one directory. The entry type comes from the directory read
// itself, so there is no stat per file. Size and owner come
// later through a batched stat request, only for entries the frontend needs.
// A folder shown in the order of its dates needs them all before it opens, so
// dates asks for them here: one lstat each, and no look into the folders.
// A link gets one extra metadata call for its display hint, so its icon can
// show the target type under the link badge; the entry itself stays a link.
func listDir(path string, dates bool) (ListResult, *APIError) {
	clean, pathErr := expandPath(path)
	if pathErr != nil {
		return ListResult{}, pathErr
	}

	stamp := folderStamp(clean)
	dir, err := os.OpenFile(clean, os.O_RDONLY|unix.O_DIRECTORY, 0)
	if err != nil {
		return ListResult{}, listError(err)
	}
	defer dir.Close()
	fd := int(dir.Fd())
	names, err := dirNamesWith(fd, make([]byte, listBuffer))
	if err != nil {
		return ListResult{}, listError(err)
	}
	slices.SortFunc(names, func(a, b inFolder) int { return strings.Compare(a.name, b.name) })

	folder := clean
	if !strings.HasSuffix(folder, "/") {
		folder += "/"
	}
	result := ListResult{Path: clean, Dated: dates, Stamp: stamp, Entries: make([]Entry, 0, len(names))}
	for _, one := range names {
		// on a drive that tells no type this is also how one looks that has just gone
		if one.kind == fs.ModeIrregular {
			var st unix.Stat_t
			if errors.Is(unix.Fstatat(fd, one.name, &st, unix.AT_SYMLINK_NOFOLLOW), unix.ENOENT) {
				continue
			}
		}
		row := Entry{Name: one.name, Path: folder + one.name, Kind: kindOfModeName(one.kind, one.name)}
		if row.Kind == KindLink {
			row.LinkKind = targetKindOf(row.Path)
		}
		result.Entries = append(result.Entries, row)
	}
	if dates {
		dateEntries(fd, result.Entries, dateWorkers(clean, len(result.Entries)))
	}
	return result, nil
}

// entries a date worker takes at a time, a folder of two runs or less is read by one
const dateRun = 256

func dateWorkers(path string, entries int) int {
	if entries <= 2*dateRun {
		return 1
	}
	for _, disk := range disks.oneReader(path) {
		if disk != "" {
			return 1
		}
	}
	return 8
}

// one that cannot be read keeps no date
func dateEntries(fd int, entries []Entry, workers int) {
	var taken atomic.Int64
	work := func() {
		for {
			end := int(taken.Add(dateRun))
			if end-dateRun >= len(entries) {
				return
			}
			for i := end - dateRun; i < min(end, len(entries)); i++ {
				var st unix.Stat_t
				if unix.Fstatat(fd, entries[i].Name, &st, unix.AT_SYMLINK_NOFOLLOW) == nil {
					entries[i].Modified = st.Mtim.Sec
				}
			}
		}
	}
	var others sync.WaitGroup
	for range workers - 1 {
		others.Go(work)
	}
	work()
	others.Wait()
}

func listError(err error) *APIError {
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return apiError(errNoFolder, msgNoSuchFolder)
	}
	return apiError(errReadFailed, msgCouldNotOpenFolder)
}

// MarshalJSON writes byte for byte what the encoder would for these fields
func (l ListResult) MarshalJSON() ([]byte, error) { return l.appendJSON(nil), nil }

func (l ListResult) appendJSON(b []byte) []byte {
	folder := l.Path
	if !strings.HasSuffix(folder, "/") {
		folder += "/"
	}
	dir := appendQuoted(nil, folder)
	dir = dir[:len(dir)-1] // the name goes on inside the quotes
	size := 128 + len(l.Path)
	for i := range l.Entries {
		size += 2*len(l.Entries[i].Name) + len(dir) + 80
	}
	b = slices.Grow(b, size)
	b = appendQuoted(append(b, `{"path":`...), l.Path)
	if l.Entries == nil {
		b = append(b, `,"entries":null`...)
	} else {
		b = append(b, `,"entries":[`...)
		for i := range l.Entries {
			e := &l.Entries[i]
			if i > 0 {
				b = append(b, ',')
			}
			b = append(b, `{"name":`...)
			at := len(b)
			b = appendQuoted(b, e.Name)
			end := len(b)
			b = append(b, `,"path":`...)
			if len(e.Path) == len(folder)+len(e.Name) && strings.HasPrefix(e.Path, folder) && strings.HasSuffix(e.Path, e.Name) {
				b = append(append(b, dir...), b[at+1:end]...)
			} else {
				b = appendQuoted(b, e.Path)
			}
			b = appendQuoted(append(b, `,"kind":`...), string(e.Kind))
			if e.LinkKind != "" {
				b = appendQuoted(append(b, `,"linkKind":`...), string(e.LinkKind))
			}
			if e.Relative != "" {
				b = appendQuoted(append(b, `,"relative":`...), e.Relative)
			}
			if e.Modified != 0 {
				b = strconv.AppendInt(append(b, `,"modified":`...), e.Modified, 10)
			}
			b = append(b, '}')
		}
		b = append(b, ']')
	}
	if l.Dated {
		b = append(b, `,"dated":true`...)
	}
	if l.Stamp != "" {
		b = appendQuoted(append(b, `,"stamp":`...), l.Stamp)
	}
	return append(b, '}')
}

// most names are plain and go as they are, the rest is left to the encoder's escapes
func appendQuoted(b []byte, s string) []byte {
	for i := range len(s) {
		if c := s[i]; c < ' ' || c >= 0x7f || c == '"' || c == '\\' || c == '<' || c == '>' || c == '&' {
			quoted, _ := json.Marshal(s)
			return append(b, quoted...)
		}
	}
	return append(append(append(b, '"'), s...), '"')
}
