// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// every field one at a time and all together, so one added later cannot be left out
func TestHandMadeEnvelopeIsTheEncoders(t *testing.T) {
	var all Response
	fields := reflect.TypeOf(all).NumField()
	for i := range fields {
		var one Response
		for _, r := range []reflect.Value{reflect.ValueOf(&one).Elem(), reflect.ValueOf(&all).Elem()} {
			switch f := r.Field(i); f.Interface().(type) {
			case int:
				f.SetInt(-7)
			case bool:
				f.SetBool(true)
			case string:
				f.SetString("a \"<&>\\ \x01\u2028 é \xff")
			case json.RawMessage:
				f.Set(reflect.ValueOf(json.RawMessage(`{"a":["\u003c",null]}`)))
			default:
				t.Fatalf("teach appendResponse and this test about %s", r.Type().Field(i).Name)
			}
		}
		sameAsEncoder(t, one)
	}
	sameAsEncoder(t, all)
	sameAsEncoder(t, Response{})
}

func sameAsEncoder(t *testing.T, r Response) {
	t.Helper()
	want, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if got := appendResponse(nil, r); !bytes.Equal(got, want) {
		t.Errorf("by hand  %s\nencoder  %s", got, want)
	}
}

func TestReplyLinesAreTheEncoders(t *testing.T) {
	old := func(id int, result any, source string, crossDevice, notesLost bool) string {
		raw, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		line, err := json.Marshal(Response{ID: id, OK: true, Source: source, CrossDevice: crossDevice, NotesLost: notesLost, Result: raw})
		if err != nil {
			t.Fatal(err)
		}
		return string(line)
	}
	odd := "/a <b>&\"c\\\u2029\xfe"
	for name, one := range map[string]struct {
		result any
		want   string
	}{
		"move":   {moveResult{path: odd, source: odd, crossDevice: true, notesLost: true}, old(3, odd, odd, true, true)},
		"rename": {moveResult{path: "/a", source: "/b"}, old(3, "/a", "/b", false, false)},
		"skip":   {moveResult{}, old(3, "", "", false, false)},
		"nil":    {nil, old(3, nil, "", false, false)},
		"text":   {odd, old(3, odd, "", false, false)},
		"struct": {struct{}{}, old(3, struct{}{}, "", false, false)},
	} {
		line, err := replyLine(3, one.result, nil)
		if err != nil || string(line) != one.want {
			t.Errorf("%s: %s, %v\nwant %s", name, line, err, one.want)
		}
	}
	line, _ := replyLine(4, nil, apiError(errBadPath, odd))
	want, _ := json.Marshal(Response{ID: 4, Code: errBadPath, Error: odd})
	if string(line) != string(want) {
		t.Errorf("error: %s, want %s", line, want)
	}
}

// the same fields without the method, so the encoder does the work itself
type encodersList ListResult

// the listing as it was made before, straight from os.ReadDir
func readDirList(t *testing.T, dir string, dates bool) encodersList {
	t.Helper()
	stamp := folderStamp(dir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	list := encodersList{Path: dir, Dated: dates, Stamp: stamp, Entries: []Entry{}}
	for _, entry := range entries {
		row := Entry{Name: entry.Name(), Path: filepath.Join(dir, entry.Name()), Kind: kindOf(entry)}
		if row.Kind == KindLink {
			row.LinkKind = targetKindOf(row.Path)
		}
		if info, err := entry.Info(); dates && err == nil {
			row.Modified = info.ModTime().Unix()
		}
		list.Entries = append(list.Entries, row)
	}
	return list
}

func wantSameLine(t *testing.T, dir string, dates bool) {
	t.Helper()
	raw, err := json.Marshal(readDirList(t, dir, dates))
	if err != nil {
		t.Fatal(err)
	}
	want, _ := json.Marshal(Response{ID: 9, OK: true, Result: raw})
	result, apiErr := listDir(dir, dates)
	got, err := replyLine(9, result, apiErr)
	if err != nil || !bytes.Equal(got, want) {
		at := 0
		for at < len(got) && at < len(want) && got[at] == want[at] {
			at++
		}
		t.Errorf("dates %v: differs at byte %d: %.200q, want %.200q (%v)", dates, at, got[at:], want[at:], err)
	}
	// and for whoever hands the result to the encoder
	if marshalled, err := json.Marshal(result); err != nil || !bytes.Equal(marshalled, raw) {
		t.Errorf("dates %v: Marshal of the result differs, %v", dates, err)
	}
}

func TestListingLinesAreByteForByte(t *testing.T) {
	odd := []string{
		"plain.jpg", "B.PNG", "a b", ".hidden", "quo\"te", "back\\slash", "<tag>&amp", "r&b", "a<b", "a>b", "del\x7f", "new\nline\ttab",
		"\x01\x1f\x7f", "é ü 漢字 🙂", "line\u2028sep\u2029", "bad\xff\xfeutf8", "\ufffd", "cut\xc3",
	}
	for name, names := range map[string][]string{"empty": nil, "one": {"a"}, "many": nil, "odd": odd} {
		for _, folder := range []string{"f", "f <\"&\u2028é>"} {
			t.Run(name+" in "+folder, func(t *testing.T) {
				dir := filepath.Join(t.TempDir(), folder)
				if err := os.Mkdir(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				if name == "many" {
					for i := range 3000 {
						makeTree(t, dir, fmt.Sprintf("%c%04d.txt", "zaZ_9"[i%5], i))
					}
				}
				for _, file := range names {
					makeTree(t, dir, file)
				}
				if name == "odd" {
					makeTree(t, dir, "sub/")
					for link, to := range map[string]string{"to file": "a b", "to folder": "sub", "broken": "gone", "to \"é": "/"} {
						if err := os.Symlink(to, filepath.Join(dir, link)); err != nil {
							t.Fatal(err)
						}
					}
					if err := unix.Mkfifo(filepath.Join(dir, "pipe.txt"), 0o600); err != nil {
						t.Fatal(err)
					}
					// a date before 1970 with a part of a second
					before := unix.NsecToTimespec(-1500000000)
					if err := unix.UtimesNanoAt(unix.AT_FDCWD, filepath.Join(dir, "a b"), []unix.Timespec{before, before}, 0); err != nil {
						t.Fatal(err)
					}
				}
				// or the stamp differs between the two readings of a folder just made
				if err := os.Chtimes(dir, time.Unix(1e9, 5), time.Unix(1e9, 5)); err != nil {
					t.Fatal(err)
				}
				wantSameLine(t, dir, false)
				wantSameLine(t, dir, true)
			})
		}
	}
	wantSameLine(t, "/", false)
}

// one field at a time, so that one added later cannot be left out of the listing
func TestListResultFieldsAreAllWritten(t *testing.T) {
	text := "a<\"\xff"
	fill := func(v reflect.Value, i int) {
		switch f := v.Field(i); f.Kind() {
		case reflect.String:
			f.SetString(text)
		case reflect.Bool:
			f.SetBool(true)
		case reflect.Int64:
			f.SetInt(-3)
		case reflect.Slice:
			f.Set(reflect.ValueOf([]Entry{{}}))
		default:
			t.Fatalf("teach appendJSON and this test about %s", v.Type().Field(i).Name)
		}
	}
	lists := []ListResult{{}, {Entries: []Entry{}}, {Path: "/", Entries: []Entry{{Name: "a", Path: "/a"}, {Name: "a", Path: "/b/a"}}}}
	for i := range reflect.TypeFor[ListResult]().NumField() {
		var one ListResult
		fill(reflect.ValueOf(&one).Elem(), i)
		lists = append(lists, one)
	}
	for i := range reflect.TypeFor[Entry]().NumField() {
		var one Entry
		fill(reflect.ValueOf(&one).Elem(), i)
		lists = append(lists, ListResult{Path: "/a", Entries: []Entry{one, one}})
	}
	for _, list := range lists {
		want, err := json.Marshal(encodersList(list))
		if got := list.appendJSON(nil); err != nil || !bytes.Equal(got, want) {
			t.Errorf("by hand  %s\nencoder  %s %v", got, want, err)
		}
	}
}

// every entry gets its own date, whoever reads it
func TestEveryEntryGetsItsOwnDate(t *testing.T) {
	dir := t.TempDir()
	for i := range 2000 {
		path := filepath.Join(dir, fmt.Sprintf("%04d", i))
		makeTree(t, dir, fmt.Sprintf("%04d", i))
		if err := os.Chtimes(path, time.Unix(int64(i+1), 0), time.Unix(int64(i+1), 0)); err != nil {
			t.Fatal(err)
		}
	}
	result, apiErr := listDir(dir, true)
	if apiErr != nil || len(result.Entries) != 2000 {
		t.Fatal(len(result.Entries), apiErr)
	}
	for i, entry := range result.Entries {
		if entry.Modified != int64(i+1) {
			t.Fatalf("%s is dated %d", entry.Name, entry.Modified)
		}
	}
}

func TestDatesAreReadByOneOnASlowDiskAndInASmallFolder(t *testing.T) {
	dir := t.TempDir()
	old := disks
	t.Cleanup(func() { disks = old })
	disks = &spindles{read: true, at: time.Now()}
	if one, many := dateWorkers(dir, 512), dateWorkers(dir, 513); one != 1 || many != 8 {
		t.Fatalf("512 entries: %d workers, 513: %d", one, many)
	}
	oneHead(t, dir)
	if n := dateWorkers(dir, 5000); n != 1 {
		t.Fatalf("a slow disk got %d workers", n)
	}
}

type writes [][]byte

func (w *writes) Write(p []byte) (int, error) {
	*w = append(*w, bytes.Clone(p))
	return len(p), nil
}

// a reader must never get a line without its end
func TestAReplyGoesOutInOneWrite(t *testing.T) {
	var out writes
	serve(strings.NewReader(`{"id":5,"cmd":"x"}`+"\n"), &out, func(context.Context, Request) (any, *APIError) { return "done", nil })
	if len(out) != 1 || string(out[0]) != `{"id":5,"ok":true,"result":"done"}`+"\n" {
		t.Fatalf("writes: %q", out)
	}
}

func BenchmarkList20000(b *testing.B) {
	dir := b.TempDir()
	for i := range 20000 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("holiday picture %05d.jpg", i)), nil, 0o644); err != nil {
			b.Fatal(err)
		}
	}
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		b.Fatal(err)
	}
	defer null.Close()
	for name, dates := range map[string]bool{"plain": false, "dated": true} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				result, apiErr := listDir(dir, dates)
				line, err := replyLine(1, result, apiErr)
				if err != nil {
					b.Fatal(err)
				}
				null.Write(append(line, '\n'))
			}
		})
	}
}

// a pipe there cannot be asked, and that is no reason to show nothing
func TestAFolderThatMayOnlyBeReadIsListed(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	dir := filepath.Join(t.TempDir(), "shut")
	makeTree(t, dir, "file")
	if err := unix.Mkfifo(filepath.Join(dir, "pipe"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o400); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o700) })
	wantSameLine(t, dir, true)
}

// os.Lstat asked again when a FUSE drive answered EINTR, so nothing may be lost to one here
func TestAnInterruptedDriveIsAskedAgain(t *testing.T) {
	dir := t.TempDir()
	makeTree(t, dir, "folder/", "file")
	if err := unix.Mkfifo(filepath.Join(dir, "pipe"), 0o600); err != nil {
		t.Fatal(err)
	}
	fd, err := unix.Open(dir, unix.O_DIRECTORY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	asked := map[string]int{}
	was := askEntry
	t.Cleanup(func() { askEntry = was })
	askEntry = func(fd int, name string, st *unix.Stat_t, flags int) error {
		if asked[name]++; asked[name]%3 != 0 {
			return unix.EINTR
		}
		return was(fd, name, st, flags)
	}
	wantSameLine(t, dir, true)
	if kind := direntKind(unix.DT_UNKNOWN, fd, []byte("folder")); !kind.IsDir() {
		t.Errorf("a folder on a drive without types is taken for %v", kind)
	}
	if asked["file"] == 0 || asked["pipe"] == 0 {
		t.Errorf("not asked through lookAt: %v", asked)
	}
}
