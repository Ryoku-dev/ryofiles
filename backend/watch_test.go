// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func waitDirEvent(t *testing.T, events <-chan dirEvent, match func(dirEvent) bool) dirEvent {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		select {
		case ev := <-events:
			if match(ev) {
				return ev
			}
		case <-deadline:
			t.Fatal("timed out waiting for a directory event")
			return dirEvent{}
		}
	}
}

func expectNoDirEvent(t *testing.T, events <-chan dirEvent, wait time.Duration) {
	t.Helper()
	select {
	case ev := <-events:
		t.Fatalf("unexpected directory event: %+v", ev)
	case <-time.After(wait):
	}
}

func hasName(ev dirEvent, name string) bool {
	for _, item := range ev.Names {
		if item == name {
			return true
		}
	}
	return false
}

func TestDirWatcherReportsChanges(t *testing.T) {
	dir := t.TempDir()
	events := make(chan dirEvent, 32)
	watcher := newDirWatcher(func(ev dirEvent) { events <- ev })
	defer watcher.close()

	result, apiErr := watcher.watch(dir)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if result.Path != dir || !result.Watching {
		t.Fatalf("watch result = %+v", result)
	}

	path := filepath.Join(dir, "new.txt")
	if err := os.WriteFile(path, []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	created := waitDirEvent(t, events, func(ev dirEvent) bool {
		return ev.Path == dir && ev.Listing && ev.Content && hasName(ev, "new.txt")
	})
	if created.Event != "dirChanged" || created.ID != 0 {
		t.Fatalf("event = %+v", created)
	}

	if err := os.WriteFile(path, []byte("two changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitDirEvent(t, events, func(ev dirEvent) bool {
		return ev.Path == dir && ev.Content && hasName(ev, "new.txt")
	})

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	waitDirEvent(t, events, func(ev dirEvent) bool {
		return ev.Path == dir && ev.Listing && hasName(ev, "new.txt")
	})
}

func TestDirWatcherReplacesWatch(t *testing.T) {
	first := t.TempDir()
	second := t.TempDir()
	events := make(chan dirEvent, 32)
	watcher := newDirWatcher(func(ev dirEvent) { events <- ev })
	defer watcher.close()

	if _, apiErr := watcher.watch(first); apiErr != nil {
		t.Fatal(apiErr)
	}
	if _, apiErr := watcher.watch(second); apiErr != nil {
		t.Fatal(apiErr)
	}
	if err := os.WriteFile(filepath.Join(first, "old.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	expectNoDirEvent(t, events, 250*time.Millisecond)
	if err := os.WriteFile(filepath.Join(second, "new.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitDirEvent(t, events, func(ev dirEvent) bool {
		return ev.Path == second && hasName(ev, "new.txt")
	})
}

func TestDirWatcherUnwatchStops(t *testing.T) {
	dir := t.TempDir()
	events := make(chan dirEvent, 32)
	watcher := newDirWatcher(func(ev dirEvent) { events <- ev })
	defer watcher.close()

	if _, apiErr := watcher.watch(dir); apiErr != nil {
		t.Fatal(apiErr)
	}
	watcher.unwatch()
	if err := os.WriteFile(filepath.Join(dir, "after.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	expectNoDirEvent(t, events, 250*time.Millisecond)
}

// Two folders side by side are both watched, and ending one leaves the other.
func TestServeWatchesTwoFolders(t *testing.T) {
	left, right := t.TempDir(), t.TempDir()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	go func() {
		serve(inR, outW, HandleContext)
		outW.Close()
	}()
	lines := make(chan string, 64)
	go func() {
		scanner := bufio.NewScanner(outR)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
		close(lines)
	}()
	defer inW.Close()
	until := func(part string) {
		t.Helper()
		deadline := time.After(3 * time.Second)
		for {
			select {
			case line := <-lines:
				if strings.Contains(line, part) {
					return
				}
			case <-deadline:
				t.Fatalf("never said %s", part)
			}
		}
	}
	changed := func(dir string) string { return fmt.Sprintf(`"event":"dirChanged","path":%q`, dir) }
	write := func(dir, name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	fmt.Fprintf(inW, "{\"id\":1,\"cmd\":\"watchDir\",\"path\":%q}\n", left)
	until(`"id":1`)
	fmt.Fprintf(inW, "{\"id\":2,\"cmd\":\"watchBeside\",\"path\":%q}\n", right)
	until(`"id":2`)
	write(left, "a")
	until(changed(left))
	write(right, "b")
	until(changed(right))
	fmt.Fprintln(inW, `{"id":3,"cmd":"watchBeside","path":""}`)
	until(`"id":3`)
	write(right, "c")
	write(left, "d")
	select {
	case line := <-lines:
		if !strings.Contains(line, changed(left)) {
			t.Fatalf("still watched: %s", line)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the open folder is not watched any more")
	}
}

func TestDirWatcherRejectsBadPaths(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	watcher := newDirWatcher(nil)
	defer watcher.close()
	for _, tc := range []struct {
		path string
		code string
	}{
		{filepath.Join(dir, "missing"), errWatch},
		{file, errWatch},
		{trashLocation, errBadPath},
	} {
		if _, apiErr := watcher.watch(tc.path); apiErr == nil || apiErr.Code != tc.code {
			t.Fatalf("%q: got %+v", tc.path, apiErr)
		}
	}
}

func TestServeSendsDirChangedEvents(t *testing.T) {
	dir := t.TempDir()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan struct{})
	go func() {
		serve(inR, outW, HandleContext)
		outW.Close()
		close(done)
	}()
	lines := make(chan string, 16)
	go func() {
		scanner := bufio.NewScanner(outR)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
		close(lines)
	}()

	fmt.Fprintf(inW, "{\"id\":1,\"cmd\":\"watchDir\",\"path\":%q}\n", dir)
	var reply Response
	for reply.ID != 1 {
		select {
		case line, ok := <-lines:
			if !ok {
				t.Fatal("output closed before watchDir reply")
			}
			if err := json.Unmarshal([]byte(line), &reply); err != nil {
				t.Fatal(err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for watchDir reply")
		}
	}
	if !reply.OK {
		t.Fatalf("watchDir reply = %+v", reply)
	}
	var watch WatchResult
	if err := json.Unmarshal(reply.Result, &watch); err != nil || !watch.Watching || watch.Path != dir {
		t.Fatalf("watch result = %s: %v", reply.Result, err)
	}

	if err := os.WriteFile(filepath.Join(dir, "live.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(3 * time.Second)
	found := false
	for !found {
		select {
		case line, ok := <-lines:
			if !ok {
				t.Fatal("output closed before dirChanged event")
			}
			if !strings.Contains(line, `"event":"dirChanged"`) {
				continue
			}
			var ev dirEvent
			if err := json.Unmarshal([]byte(line), &ev); err != nil {
				t.Fatal(err)
			}
			if ev.ID == 0 && ev.Path == dir && hasName(ev, "live.txt") {
				found = true
			}
		case <-deadline:
			t.Fatal("timed out waiting for dirChanged event")
		}
	}
	inW.Close()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("serve did not stop after input closed")
	}
}

// What changes in a folder after it was read and before its watch is there is told
// once the watch is.
func TestWatchTellsWhatCameBeforeIt(t *testing.T) {
	dir := t.TempDir()
	events := make(chan dirEvent, 8)
	w := newDirWatcher(func(ev dirEvent) { events <- ev })
	defer w.close()
	at := func(when time.Time) {
		t.Helper()
		w.unwatch() // it would tell of this too
		for len(events) > 0 {
			<-events
		}
		if err := os.Chtimes(dir, when, when); err != nil {
			t.Fatal(err)
		}
	}
	read := func() string {
		t.Helper()
		result, apiErr := listDir(dir, false)
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		return result.Stamp
	}
	watch := func(stamp string) {
		t.Helper()
		if result, apiErr := w.watchSince(dir, stamp); apiErr != nil || !result.Watching {
			t.Fatal(result, apiErr)
		}
	}

	at(time.Now().Add(-time.Hour))
	watch(read())
	expectNoDirEvent(t, events, 200*time.Millisecond)

	stamp := read()
	w.unwatch()
	if err := os.WriteFile(filepath.Join(dir, "between.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	watch(stamp)
	waitDirEvent(t, events, func(ev dirEvent) bool { return ev.Path == dir && ev.Listing })

	// A stick has times in whole steps of two seconds: the next change in this
	// step would carry the same one, so the folder is read once more.
	if left := 2*time.Second - time.Duration(time.Now().UnixNano())%(2*time.Second); left < 300*time.Millisecond {
		time.Sleep(left)
	}
	at(time.Now().Truncate(2 * time.Second))
	watch(read())
	waitDirEvent(t, events, func(ev dirEvent) bool { return ev.Path == dir && ev.Listing })
	// The top folder of a FAT stick has no time: it is 1970 whatever changes in it.
	at(time.Unix(0, 0))
	watch(read())
	waitDirEvent(t, events, func(ev dirEvent) bool { return ev.Path == dir && ev.Listing })
	// and once is enough
	at(time.Now().Truncate(time.Second).Add(-time.Minute))
	watch(read())
	expectNoDirEvent(t, events, 200*time.Millisecond)
}
