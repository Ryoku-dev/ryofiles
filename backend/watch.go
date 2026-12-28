// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"encoding/binary"
	"errors"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

const watchMask = unix.IN_CREATE | unix.IN_DELETE |
	unix.IN_MOVED_FROM | unix.IN_MOVED_TO |
	unix.IN_CLOSE_WRITE | unix.IN_MODIFY | unix.IN_ATTRIB |
	unix.IN_DELETE_SELF | unix.IN_MOVE_SELF | unix.IN_UNMOUNT |
	unix.IN_Q_OVERFLOW

const maxWatchNames = 128

// dirEvent is an unsolicited line with id 0. It tells the frontend that the
// watched folder changed and which entries were touched.
type dirEvent struct {
	ID      int      `json:"id"`
	Event   string   `json:"event"`
	Path    string   `json:"path"`
	Names   []string `json:"names,omitempty"`
	Listing bool     `json:"listing"`
	Content bool     `json:"content"`
}

// WatchResult is the reply to watchDir and unwatchDir.
type WatchResult struct {
	Path     string `json:"path"`
	Watching bool   `json:"watching"`
}

// dirWatcher keeps one inotify watch on the active folder. A new watch
// replaces the previous one, so the frontend only has to ask for the folder
// it is showing.
type dirWatcher struct {
	mu   sync.Mutex
	stop chan struct{}
	done chan struct{}
	path string
	emit func(dirEvent)
}

func newDirWatcher(emit func(dirEvent)) *dirWatcher {
	return &dirWatcher{emit: emit}
}

func (w *dirWatcher) watch(rawPath string) (WatchResult, *APIError) {
	if rawPath == trashLocation {
		return WatchResult{}, apiError(errBadPath, msgBadPath)
	}
	clean, pathErr := expandPath(rawPath)
	if pathErr != nil {
		return WatchResult{}, pathErr
	}
	info, err := os.Stat(clean)
	if err != nil || !info.IsDir() {
		return WatchResult{}, apiError(errWatch, msgWatchFailed)
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	w.stopLocked()

	fd, err := unix.InotifyInit1(unix.IN_NONBLOCK | unix.IN_CLOEXEC)
	if err != nil {
		return WatchResult{}, apiError(errWatch, msgWatchFailed)
	}
	if _, err := unix.InotifyAddWatch(fd, clean, watchMask); err != nil {
		unix.Close(fd)
		return WatchResult{}, apiError(errWatch, msgWatchFailed)
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	w.stop = stop
	w.done = done
	w.path = clean
	go w.run(fd, clean, stop, done)
	return WatchResult{Path: clean, Watching: true}, nil
}

// watchSince watches a folder that was read when it had stamp, and tells at once
// what changed in it until the watch was there.
func (w *dirWatcher) watchSince(path, stamp string) (WatchResult, *APIError) {
	result, apiErr := w.watch(path)
	if apiErr == nil && w.emit != nil && (stamp == "" || stamp != folderStamp(result.Path)) {
		w.emit(dirEvent{Event: "dirChanged", Path: result.Path, Listing: true})
	}
	return result, apiErr
}

// folderStamp tells one state of a folder from the next. "" when it changed so
// lately that the next change can carry the same time: a stick keeps times in
// steps of two seconds, other disks in ticks of the clock. "" also for the top
// folder of a FAT stick, which has no time and stays at 1970.
func folderStamp(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	at, step := info.ModTime(), 10*time.Millisecond
	if at.Nanosecond() == 0 {
		step = 2 * time.Second
	}
	if time.Since(at) < step || at.Unix() == 0 {
		return ""
	}
	return strconv.FormatInt(at.UnixNano(), 10)
}

// follow watches a folder the backend chose, or none, and does nothing if it does.
func (w *dirWatcher) follow(path string) {
	w.mu.Lock()
	same := w.path == path
	w.mu.Unlock()
	if same {
		return
	}
	if path == "" {
		w.unwatch()
		return
	}
	_, _ = w.watch(path)
}

func (w *dirWatcher) unwatch() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.stopLocked()
}

func (w *dirWatcher) close() {
	w.unwatch()
}

// stopLocked stops the running watch and waits for its goroutine to close the
// inotify descriptor. Callers hold w.mu.
func (w *dirWatcher) stopLocked() {
	if w.stop != nil {
		close(w.stop)
		<-w.done
	}
	w.stop = nil
	w.done = nil
	w.path = ""
}

func (w *dirWatcher) run(fd int, path string, stop <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	defer unix.Close(fd)
	buf := make([]byte, 4096)
	for {
		select {
		case <-stop:
			return
		default:
		}
		fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		n, err := unix.Poll(fds, 100)
		if err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}
			return
		}
		if n == 0 || fds[0].Revents&(unix.POLLIN|unix.POLLHUP|unix.POLLERR) == 0 {
			continue
		}

		names := make([]string, 0, 4)
		seen := make(map[string]bool)
		listing := false
		for {
			nr, rerr := unix.Read(fd, buf)
			if errors.Is(rerr, unix.EAGAIN) {
				break
			}
			if errors.Is(rerr, unix.EINTR) {
				continue
			}
			if rerr != nil || nr <= 0 {
				break
			}
			parseInotify(buf[:nr], func(mask uint32, name string) {
				if mask&(unix.IN_Q_OVERFLOW|unix.IN_DELETE_SELF|unix.IN_MOVE_SELF|
					unix.IN_UNMOUNT|unix.IN_IGNORED) != 0 {
					listing = true
					return
				}
				if mask&(unix.IN_CREATE|unix.IN_DELETE|unix.IN_MOVED_FROM|
					unix.IN_MOVED_TO|unix.IN_CLOSE_WRITE|unix.IN_MODIFY|unix.IN_ATTRIB) == 0 {
					return
				}
				listing = true
				if name != "" && !seen[name] && len(names) < maxWatchNames {
					seen[name] = true
					names = append(names, name)
				}
			})
		}
		if listing && w.emit != nil {
			w.emit(dirEvent{
				ID:      0,
				Event:   "dirChanged",
				Path:    path,
				Names:   names,
				Listing: true,
				Content: len(names) > 0,
			})
		}
	}
}

// parseInotify reads the fixed 16-byte headers and padded names from one
// inotify read buffer without unsafe pointers.
func parseInotify(buf []byte, visit func(mask uint32, name string)) {
	offset := 0
	for offset+16 <= len(buf) {
		mask := binary.LittleEndian.Uint32(buf[offset+4:])
		length := int(binary.LittleEndian.Uint32(buf[offset+12:]))
		offset += 16
		if length < 0 || offset+length > len(buf) {
			return
		}
		name := strings.TrimRight(string(buf[offset:offset+length]), "\x00")
		offset += length
		visit(mask, name)
	}
}
