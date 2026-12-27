// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// slowTree lays out a /sys/dev/block of its own: 8:16 is a disk that turns, 8:32
// a partition of it with no queue of its own, 8:48 a stick that answers at once.
func slowTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write := func(device, value string) {
		dir := filepath.Join(root, device, "queue")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("making %s: %v", device, err)
		}
		if err := os.WriteFile(filepath.Join(dir, "rotational"), []byte(value), 0o644); err != nil {
			t.Fatalf("writing %s: %v", device, err)
		}
	}
	write("8:16", "1\n")
	write("8:48", "0\n")
	// the kernel links a partition to its folder inside the disk, and only the
	// disk has a queue
	disk := filepath.Join(root, "devices", "sda")
	if err := os.MkdirAll(filepath.Join(disk, "sda3"), 0o755); err != nil {
		t.Fatalf("making the disk folder: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(disk, "queue"), 0o755); err != nil {
		t.Fatalf("making the queue folder: %v", err)
	}
	if err := os.WriteFile(filepath.Join(disk, "queue", "rotational"), []byte("1\n"), 0o644); err != nil {
		t.Fatalf("writing the disk queue: %v", err)
	}
	if err := os.Symlink(filepath.Join(disk, "sda3"), filepath.Join(root, "8:32")); err != nil {
		t.Fatalf("linking the partition: %v", err)
	}
	return root
}

// mounts writes a mount table of this test with one line per folder and device.
func mounts(t *testing.T, table ...[2]string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "mountinfo")
	var lines []string
	for n, row := range table {
		lines = append(lines, "36 "+strconv.Itoa(n)+" "+row[1]+" / "+row[0]+
			" rw,relatime shared:12 - ext4 /dev/sda1 rw,stripe=16")
	}
	if err := os.WriteFile(file, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("writing the mount table: %v", err)
	}
	old := mountinfoPath
	t.Cleanup(func() { mountinfoPath = old })
	mountinfoPath = file
	return file
}

// A spinning USB disk says so and its partitions say so through the disk above
// them; a fast stick and a folder on no mount of the table change nothing.
func TestSpindleKnowsItsDevice(t *testing.T) {
	block := slowTree(t)
	slow := filepath.Join(t.TempDir(), "spin")
	fast := filepath.Join(t.TempDir(), "stick")
	part := filepath.Join(t.TempDir(), "part")
	for _, dir := range []string{slow, fast, part} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("making %s: %v", dir, err)
		}
	}
	mounts(t, [2]string{slow, "8:16"}, [2]string{fast, "8:48"}, [2]string{part, "8:32"})
	oldBlock, oldDisks := blockRoot, disks
	t.Cleanup(func() { blockRoot, disks = oldBlock, oldDisks })
	blockRoot = block
	disks = &spindles{slow: rotates}

	if spindleFor(filepath.Join(slow, "a", "b.txt")) == nil {
		t.Error("a folder on a disk that turns was taken for a fast one")
	}
	if spindleFor(filepath.Join(fast, "a.txt")) != nil {
		t.Error("a fast stick was held back as if it turned")
	}
	if spindleFor(filepath.Join(part, "one.png")) == nil {
		t.Error("a partition was not asked of the disk above it")
	}
	if spindleFor(filepath.Join(t.TempDir(), "loose.txt")) != nil {
		t.Error("a folder on no mount of the table was held back")
	}
	// one answer for the whole disk, so a press and its tiles share one head
	if spindleFor(filepath.Join(slow, "other")) != spindleFor(filepath.Join(slow, "a")) {
		t.Error("two folders of one disk got two heads")
	}
}

// A folder the kernel cannot describe is named by the rig instead.
func TestSpindleTakesAGivenMount(t *testing.T) {
	slow := filepath.Join(t.TempDir(), "mnt")
	if err := os.MkdirAll(slow, 0o755); err != nil {
		t.Fatalf("making the folder: %v", err)
	}
	t.Setenv("RYOFILES_SLOW_MOUNT", slow)
	mounts(t)
	oldDisks := disks
	t.Cleanup(func() { disks = oldDisks })
	disks = &spindles{slow: func(string) bool { return false }}

	if spindleFor(filepath.Join(slow, "photos", "one.png")) == nil {
		t.Error("the mount named for the rig was not held to one head")
	}
	if spindleFor(filepath.Join(t.TempDir(), "else")) != nil {
		t.Error("a folder outside that mount was held back")
	}
}

// One head answers one read at a time, and a decoration that finds it busy is
// given up rather than queued behind a folder that is already open.
func TestSpindleAnswersOneReaderAtATime(t *testing.T) {
	head := newSpindle()
	if !head.press(nil) {
		t.Fatal("a press found an idle head busy")
	}
	got := make(chan bool, 1)
	giveUp := make(chan struct{})
	go func() {
		timer := time.AfterFunc(100*time.Millisecond, func() { close(giveUp) })
		defer timer.Stop()
		got <- head.decor(giveUp, func() {})
	}()
	select {
	case ok := <-got:
		if ok {
			t.Fatal("two readers held one head at once")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a decoration waited forever for a head a press was reading")
	}
	head.free()
	if !head.decor(nil, func() {}) {
		t.Fatal("a decoration found an idle head busy")
	}
}

// A press speaks to the decoration that holds the head and takes it once that
// work is through; a holder that ignores the word costs a wait, not the folder.
func TestPressStandsDecorationAside(t *testing.T) {
	head := newSpindle()
	stopped := make(chan struct{})
	if !head.decor(nil, func() { close(stopped) }) {
		t.Fatal("the first decoration was turned away")
	}
	got := make(chan bool, 1)
	go func() { got <- head.press(nil) }()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("a press never asked the reader of the head to stop")
	}
	head.free()
	select {
	case ok := <-got:
		if !ok {
			t.Error("the press gave up its read")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the press never got the head")
	}
	head.free()

	other := newSpindle()
	if !other.decor(nil, func() {}) {
		t.Fatal("the first decoration was turned away")
	}
	at := time.Now()
	if !other.press(nil) {
		t.Fatal("a press gave up behind a decoration that would not stop")
	}
	if took := time.Since(at); took < pressWaits {
		t.Errorf("the press read after %v, before its wait was through", took)
	}
	other.free()
}

// Decoration stands back while a press of its own disk waits, and takes the head
// again when that press is through.
func TestDecorStandsBackForAPress(t *testing.T) {
	head := newSpindle()
	if !head.press(nil) {
		t.Fatal("a press found an idle head busy")
	}
	got := make(chan bool, 1)
	go func() { got <- head.decor(nil, func() {}) }()
	time.Sleep(4 * spindlePolls)
	select {
	case <-got:
		t.Fatal("decoration took the head while a press waited for it")
	default:
	}
	head.free()
	select {
	case ok := <-got:
		if !ok {
			t.Fatal("decoration was given up while a press only waited")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("decoration never took the head after the press")
	}
	head.free()

	// a reader that went away is not read for
	last := newSpindle()
	if !last.decor(nil, func() {}) {
		t.Fatal("the first decoration was turned away")
	}
	done := make(chan struct{})
	close(done)
	if last.press(done) {
		t.Error("a press took the head of a folder that was left")
	}
	last.free()
}
