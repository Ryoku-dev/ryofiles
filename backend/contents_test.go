// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// oldAnswer is what the search asked of a file before: the whole of it lowered,
// the needle lowered, and one Contains.
func oldAnswer(data, content []byte) bool {
	return bytes.Contains(bytes.ToLower(data), []byte(strings.ToLower(string(content))))
}

func TestTextSearchMatchesTheOldLowering(t *testing.T) {
	cases := []struct {
		data, content string
	}{
		{"Hello Needle here", "needle"},
		{"Hello Needle here", "NEEDLE"},
		{"needle at the start", "needle"},
		{"it ends with a needle", "needle"},
		{"mixed CaSe NeEdLe", "needle"},
		{"short", "longer than the text is"},
		{"aaaaaaab", "aaaa"},
		{strings.Repeat("a ", 40) + "b", "aa"},
		{strings.Repeat("the ", 30) + "other", "the"},
		{"\xff\xfe invalid utf-8 with needle", "needle"},
		{"plain text", string([]byte{0xff, 0xfe})},
		{"x" + string(kelvinSign) + "y", "k"},
		{"x" + string(kelvinSign) + "y", string(kelvinSign)},
		{"K is not Kelvin", "k"},
		{"x" + string(dottedCapitalI) + "y", "i"},
		{"x" + string(dottedCapitalI) + "y", string(dottedCapitalI)},
		{"i\u0307 alone", string(dottedCapitalI)},
		{"look \u2194 here", "k"},
		{"LOOK \u2194 HERE", "look"},
		{"", "a"},
		{"nothing", ""},
		{"needle", "needle"},
	}
	for _, c := range cases {
		seek := newTextSearch(c.content)
		got := seek.holds([]byte(c.data))
		if want := oldAnswer([]byte(c.data), []byte(c.content)); got != want {
			t.Errorf("data %q looking for %q: got %v, want %v", c.data, c.content, got, want)
		}
	}
}

func FuzzTextSearch(f *testing.F) {
	seeds := [][2]string{
		{"Hello Needle here", "needle"},
		{"x" + string(kelvinSign) + "y", "k"},
		{"x" + string(dottedCapitalI) + "y", "i"},
		{"\xff\xfe", "\xff"},
		{"aaaaaaab", "aaaa"},
		{"a needle at the very end of the text", "end"},
		{"", "a"},
	}
	for _, s := range seeds {
		f.Add([]byte(s[0]), []byte(s[1]))
	}
	f.Fuzz(func(t *testing.T, data, content []byte) {
		got := newTextSearch(string(content)).holds(data)
		if want := oldAnswer(data, content); got != want {
			t.Errorf("data %q looking for %q: got %v, want %v", data, content, got, want)
		}
	})
}

// A needle standing across the end of the worker's first buffer is still found,
// a file past the cap says it was skipped, and a zero byte ends a read before
// the rest is read. The buffer stays with the worker while it is small and is
// let go when it grew big.
func TestTextReaderCrossesItsBuffers(t *testing.T) {
	dir := t.TempDir()
	fd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// the first byte sits one before the old end of the buffer, the last past it
	write("cross", append(bytes.Repeat([]byte("a"), readStart-1), []byte("klm")...))
	write("binary", []byte("head\x00tail with a needle"))
	big := filepath.Join(dir, "big.txt")
	file, err := os.Create(big)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(bytes.Repeat([]byte("a"), 4*searchBinaryProbe)); err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(searchContentMaxBytes + 100); err != nil {
		t.Fatal(err)
	}
	file.Close()

	read := &textReader{big: make(chan struct{}, searchContentReaders)}
	ctx := context.Background()
	matched, skipped, wrong := read.hold(ctx, fd, "cross", newTextSearch("klm"))
	if wrong || skipped || !matched {
		t.Errorf("the needle across the buffer: %v %v %v, want a match", matched, skipped, wrong)
	}
	if len(read.buf) == 0 || len(read.buf) > readHold {
		t.Errorf("the worker gave its buffer up too early: %d bytes", len(read.buf))
	}
	if matched, skipped, wrong := read.hold(ctx, fd, "binary", newTextSearch("needle")); matched || skipped || wrong {
		t.Errorf("a zero byte did not end the read: %v %v %v", matched, skipped, wrong)
	}
	if matched, skipped, wrong := read.hold(ctx, fd, "big.txt", newTextSearch("needle")); matched || !skipped || wrong {
		t.Errorf("a file past the cap: %v %v %v, want skipped", matched, skipped, wrong)
	}
	if read.buf != nil {
		t.Error("the big buffer was kept between files")
	}
	if matched, _, wrong := read.hold(ctx, fd, "cross", newTextSearch("zzz")); matched || wrong {
		t.Errorf("no needle after a big read: %v %v", matched, wrong)
	}
}

// Two thousand texts must not cost more than the texts themselves: the buffer
// is the worker's own and stays from file to file, so the search pays no fresh
// read for every file.
func TestSearchContentKeepsItsAllocations(t *testing.T) {
	dir := t.TempDir()
	body := bytes.Repeat([]byte("some words in a plain file. "), 300) // about 8 KB
	for n := range 2000 {
		name := filepath.Join(dir, "t"+strconv.Itoa(n)+".txt")
		data := body
		if n%250 == 0 {
			data = append(append([]byte{}, body...), []byte(" a needle here")...)
		}
		if err := os.WriteFile(name, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	var start, end runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&start)
	got, apiErr := searchFiles(context.Background(), Request{Path: dir, Content: "needle"})
	if apiErr != nil {
		t.Fatal(apiErr.Message)
	}
	runtime.ReadMemStats(&end)
	if len(got.Entries) != 8 {
		t.Fatalf("%d entries, want the eight texts holding the needle", len(got.Entries))
	}
	used := end.TotalAlloc - start.TotalAlloc
	if used > 20<<20 {
		t.Errorf("the search allocated %d MB for 2000 texts, want under 20 MB", used>>20)
	}
}

// A text that never uses one case of the letter looked for must not be read to
// its end again after every find: eight megabytes took minutes that way.
func TestTextSearchIsNotSlowedByAMissingCase(t *testing.T) {
	for _, line := range []string{
		"Z" + strings.Repeat("-", 49), "z" + strings.Repeat("-", 49),
	} {
		data := bytes.Repeat([]byte(line), searchContentMaxBytes/len(line))
		start := time.Now()
		if newTextSearch("zoo").holds(data) {
			t.Fatal("found words that are not there")
		}
		if took := time.Since(start); took > 3*time.Second {
			t.Fatalf("%q: %v for one text", line[:1], took)
		}
	}
}

// All workers together stay under the memory cap, so a big buffer keeps its
// place while its words are looked at and gives it back after the file.
func TestTextReaderGivesItsBigBufferBack(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "big.txt"), bytes.Repeat([]byte("word "), 800_000), 0o600); err != nil {
		t.Fatal(err)
	}
	fd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	r := &textReader{big: make(chan struct{}, 1)}
	folder, err := unix.Openat(fd, "big.txt", unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, grown, bad := r.slurp(context.Background(), folder); grown || bad || len(r.big) != 1 {
		t.Fatalf("a big text read without its place: grown %v bad %v places %d", grown, bad, len(r.big))
	}
	unix.Close(folder)
	r.letGo()
	for range 2 {
		if found, skipped, wrong := r.hold(context.Background(), fd, "big.txt", newTextSearch("absent")); found || skipped || wrong {
			t.Fatal(found, skipped, wrong)
		}
		if len(r.big) != 0 || r.buf != nil {
			t.Fatal("a big buffer was kept after its file")
		}
	}
}

// A needle of one letter over a text full of nearly it tried every place at
// every find, which held a worker for half a minute.
func TestTextSearchIsNotHeldByANearlyFullNeedle(t *testing.T) {
	line := strings.Repeat("-", 40_000) + strings.Repeat("z", 999)
	data := bytes.Repeat([]byte(line), searchContentMaxBytes/len(line))
	seek := newTextSearch(strings.Repeat("z", 1000))
	start := time.Now()
	if seek.holds(data) {
		t.Fatal("999 letters were taken for 1000")
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("the look took %v", took)
	}
	if !seek.holds(append(data, 'z')) {
		t.Fatal("the needle at the very end was missed")
	}
}
