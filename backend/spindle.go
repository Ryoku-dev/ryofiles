// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// A spinning disk answers one read at a time: the head moves for a fraction of a
// second and every other read waits while it does. Reads that only decorate a tile
// must not hold that head away from the folder the reader asked for, so they share
// one spindle per slow device and stand back while a press of the same device
// waits for it.
//
// A device whose queue cannot be read is served as before: a network mount, a fuse
// mount and most raids have no block device behind the path, and a fast disk gains
// nothing from waiting.

// spindleWaits is how long the mount table is believed before it is read again.
// Drives come and go, and the rail asks for them more often than this already.
const spindleWaits = 2 * time.Second

// spindleYields is how long decoration stands back for a press of its own device
// before it takes the head anyway, or a walk of a big folder would stop the
// previews of the one that is on screen.
const spindleYields = time.Second

// pressWaits is how long a press waits for a decoration that was asked to stop
// before it reads anyway. One movement of a slow disk is far under this.
const pressWaits = time.Second

// spindlePolls is how often decoration looks at the head while it stands back.
const spindlePolls = 25 * time.Millisecond

// spindle is the one head of a slow device.
type spindle struct {
	mu      sync.Mutex
	head    chan struct{} // one token: whoever holds it may read
	stop    func()        // asks the decoration that holds the head to finish
	waiting atomic.Int32  // pressed reads of this device that have not started
}

func newSpindle() *spindle {
	out := &spindle{head: make(chan struct{}, 1)}
	out.head <- struct{}{}
	return out
}

// press takes the head for a read the window waits for. Nothing that only
// decorates may stand in front of it: a decoration that holds the head is asked
// to stop at its next movement, and the press reads anyway if it does not let go
// in time, so a big folder cannot stop a folder from opening.
func (d *spindle) press(done <-chan struct{}) bool {
	d.waiting.Add(1)
	defer d.waiting.Add(-1)
	select {
	case <-d.head:
		return true
	default:
	}
	d.mu.Lock()
	stop := d.stop
	d.mu.Unlock()
	if stop != nil {
		stop()
	}
	timer := time.NewTimer(pressWaits)
	defer timer.Stop()
	select {
	case <-d.head:
		return true
	case <-timer.C:
		// The holder would not let go in time. Reading anyway costs the disk one
		// movement more, and stops a big folder from closing the window.
		return true
	case <-done:
		return false
	}
}

// decor takes the head for a read that only decorates a tile. It gives way to a
// press of this device, but only for a moment, so previews still arrive.
func (d *spindle) decor(done <-chan struct{}, stop func()) bool {
	late := time.Now().Add(spindleYields)
	for {
		if d.waiting.Load() == 0 || time.Now().After(late) {
			select {
			case <-d.head:
				d.mu.Lock()
				d.stop = stop
				d.mu.Unlock()
				return true
			default:
			}
		}
		select {
		case <-time.After(spindlePolls):
		case <-done:
			return false
		}
	}
}

// free gives the head back. A press that read without the token comes here too,
// so a token is never added twice, and only the one that returns the token may
// forget whose stop it asked for.
func (d *spindle) free() {
	select {
	case d.head <- struct{}{}:
		d.mu.Lock()
		d.stop = nil
		d.mu.Unlock()
	default:
	}
}

// spindles is the mount table with one spindle for each device that turns.
type spindles struct {
	mu     sync.Mutex
	at     time.Time
	read   bool
	mounts []mountEntry        // longest point first
	forced []string            // prefixes named as slow, longest first
	byKey  map[string]*spindle // device, or a named prefix, nil for a fast one
	slow   func(string) bool   // asks a device about its queue
}

// spindleFor answers the head of the device that holds path, or nil when nothing
// says the device turns.
func spindleFor(path string) *spindle { return disks.forPath(path) }

var disks = &spindles{slow: rotates}

func (d *spindles) forPath(path string) *spindle {
	if path == "" || !filepath.IsAbs(path) {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	if !d.read || now.Sub(d.at) > spindleWaits {
		d.look(now)
	}
	if key := longest(d.forced, path); key != "" {
		return d.head(key, true)
	}
	for _, mount := range d.mounts {
		if path == mount.point || strings.HasPrefix(path, mount.point+"/") {
			return d.head(mount.device, false)
		}
	}
	return nil
}

// look reads the mount table and the names given as slow. Both are asked at most
// once every spindleWaits.
func (d *spindles) look(now time.Time) {
	d.at, d.read = now, true
	d.forced = slowMounts()
	data, err := os.ReadFile(mountinfoPath)
	if err != nil {
		d.mounts = nil
		return
	}
	d.mounts = parseMounts(data)
	sort.SliceStable(d.mounts, func(a, b int) bool { return len(d.mounts[a].point) > len(d.mounts[b].point) })
}

// head answers the spindle of one key, asking the device the first time it is
// named. A key given as slow is believed without asking.
func (d *spindles) head(key string, given bool) *spindle {
	if d.byKey == nil {
		d.byKey = map[string]*spindle{}
	}
	if out, seen := d.byKey[key]; seen {
		return out
	}
	var out *spindle
	if given || d.slow(key) {
		out = newSpindle()
	}
	d.byKey[key] = out
	return out
}

// rotates answers whether a device turns. A partition has no queue of its own, so
// the disk above it is asked as well.
func rotates(device string) bool {
	folder, err := filepath.EvalSymlinks(filepath.Join(blockRoot, device))
	if err != nil {
		return false
	}
	for _, name := range []string{folder, filepath.Dir(folder)} {
		if value, err := os.ReadFile(filepath.Join(name, "queue", "rotational")); err == nil {
			return strings.TrimSpace(string(value)) == "1"
		}
	}
	return false
}

// blockRoot is where the kernel answers for a device. A var so a test can hold a
// disk of its own.
var blockRoot = "/sys/dev/block"

// slowMounts names path prefixes to treat as one head, for a device the kernel
// cannot describe: tests/slow-drive.sh uses it for the disk of its own making.
func slowMounts() []string {
	var out []string
	for _, one := range strings.Split(os.Getenv("RYOFILES_SLOW_MOUNT"), ",") {
		if one = filepath.Clean(one); one != "." && filepath.IsAbs(one) {
			out = append(out, one)
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return len(out[a]) > len(out[b]) })
	return out
}

// longest answers which of the points, longest first, holds path.
func longest(points []string, path string) string {
	for _, one := range points {
		if path == one || strings.HasPrefix(path, one+"/") {
			return one
		}
	}
	return ""
}
