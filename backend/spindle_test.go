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

// holdHead takes every place a slow disk has for decoration.
func holdHead(t *testing.T, head *spindle) (release func()) {
	t.Helper()
	var back []func()
	for range spindleReaders {
		got, give := head.decor(nil, func() {})
		if !got {
			t.Fatal("a decoration found an idle head busy")
		}
		back = append(back, give)
	}
	return func() {
		for _, give := range back {
			give()
		}
	}
}

// A slow disk has few readers, and a decoration that finds them busy waits and is
// given up when its folder is left.
func TestSpindleHasFewReaders(t *testing.T) {
	head := newSpindle()
	give := holdHead(t, head)
	refused := make(chan bool, 1)
	done := make(chan struct{})
	go func() {
		timer := time.AfterFunc(100*time.Millisecond, func() { close(done) })
		defer timer.Stop()
		ok, _ := head.decor(done, func() {})
		refused <- ok
	}()
	select {
	case ok := <-refused:
		if ok {
			t.Fatal("one reader more than the disk may have")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a decoration waited forever for a head others hold")
	}
	give()
	holdHead(t, head)()
}

// A press never waits: not for another press, and not for a decoration that will
// not let go. It asks that decoration to stop, and the head keeps its count.
func TestPressNeverWaits(t *testing.T) {
	head := newSpindle()
	stopped := 0
	got, give := head.decor(nil, func() { stopped++ })
	if !got {
		t.Fatal("the first decoration was turned away")
	}
	at := time.Now()
	one, two := head.press(), head.press()
	if took := time.Since(at); took > 100*time.Millisecond {
		t.Errorf("two presses waited %v behind a decoration and each other", took)
	}
	if stopped != 2 {
		t.Errorf("the reader of the head was asked to stop %d times, not once a press", stopped)
	}
	one()
	two()
	give()
	if n := len(head.head); n != spindleReaders {
		t.Errorf("the head has %d tokens, not %d", n, spindleReaders)
	}
}

// Decoration stands back while a press of its own disk is reading, takes the head
// when that press is through, and reads anyway if the press does not finish.
func TestDecorStandsBackForAPress(t *testing.T) {
	head := newSpindle()
	give := head.press()
	got := make(chan bool, 1)
	holds := make(chan func(), 1)
	go func() {
		ok, back := head.decor(nil, func() {})
		if ok {
			holds <- back
		}
		got <- ok
	}()
	time.Sleep(4 * spindlePolls)
	select {
	case <-got:
		t.Fatal("decoration took the head while a press was reading")
	default:
	}
	give()
	select {
	case ok := <-got:
		if !ok {
			t.Fatal("decoration was given up while a press only read")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("decoration never took the head after the press")
	}
	(<-holds)()

	// a reader that went away is not read for
	last := newSpindle()
	defer holdHead(t, last)()
	gone := make(chan struct{})
	close(gone)
	if ok, _ := last.decor(gone, func() {}); ok {
		t.Error("decoration took a head for a folder that was left")
	}
}

// A device number comes back with the next drive, and that one may not turn. The
// answer of the drive that was pulled must not be kept for it.
func TestMountChangeForgetsTheDeviceAnswer(t *testing.T) {
	block := slowTree(t)
	one := filepath.Join(t.TempDir(), "usb")
	two := filepath.Join(t.TempDir(), "other")
	for _, dir := range []string{one, two} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("making %s: %v", dir, err)
		}
	}
	mounts(t, [2]string{one, "8:16"})
	oldBlock, oldDisks := blockRoot, disks
	t.Cleanup(func() { blockRoot, disks = oldBlock, oldDisks })
	blockRoot = block
	disks = &spindles{slow: rotates}
	if spindleFor(filepath.Join(one, "photos")) == nil {
		t.Fatal("the disk that turns was not known")
	}
	// the drive is gone and another sits in its number's place, answering at once
	if err := os.WriteFile(filepath.Join(block, "8:16", "queue", "rotational"), []byte("0\n"), 0o644); err != nil {
		t.Fatalf("writing the queue: %v", err)
	}
	mounts(t, [2]string{one, "8:16"}, [2]string{two, "8:48"})
	disks.at = time.Time{}
	if spindleFor(filepath.Join(one, "photos")) != nil {
		t.Error("the head of a drive that was pulled is still believed")
	}
}

// A btrfs volume is mounted with a number of its own that no disk answers to. The
// mount table is turned back into the disk below it, and a disk that turns is held
// to one head.
func TestSpindleKnowsABtrfsVolume(t *testing.T) {
	point := filepath.Join(t.TempDir(), "mnt")
	if err := os.MkdirAll(point, 0o755); err != nil {
		t.Fatalf("making the mount: %v", err)
	}
	file := filepath.Join(t.TempDir(), "mountinfo")
	line := "36 1 0:45 / " + point + " rw,relatime shared:12 - btrfs /dev/null rw"
	if err := os.WriteFile(file, []byte(line+"\n"), 0o644); err != nil {
		t.Fatalf("writing the mount table: %v", err)
	}
	// the disk under the volume is 1:3, and it turns
	block := t.TempDir()
	dir := filepath.Join(block, "1:3", "queue")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("making the block folder: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rotational"), []byte("1\n"), 0o644); err != nil {
		t.Fatalf("writing the queue: %v", err)
	}
	oldMI, oldBlock, oldDisks := mountinfoPath, blockRoot, disks
	t.Cleanup(func() { mountinfoPath, blockRoot, disks = oldMI, oldBlock, oldDisks })
	mountinfoPath, blockRoot = file, block
	disks = &spindles{slow: rotates}

	if spindleFor(filepath.Join(point, "photos", "one.png")) == nil {
		t.Fatal("a btrfs volume on a disk that turns was not held to one head")
	}
}
