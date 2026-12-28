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
