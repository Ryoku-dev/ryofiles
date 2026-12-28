// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// foundTestTree makes a folder with enough folders in it that a search takes a
// number of pauses to read, and one name that every file carries.
func foundTestTree(t *testing.T, folders, files int) string {
	t.Helper()
	dir := t.TempDir()
	for i := 0; i < folders; i++ {
		sub := filepath.Join(dir, "d"+strconv.Itoa(i))
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		for j := 0; j < files; j++ {
			path := filepath.Join(sub, "f"+strconv.Itoa(j)+".txt")
			if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return dir
}

// pauseWalk makes every folder of a walk wait for d, so a test can watch a search
// while it runs. It answers the wait back.
func pauseWalk(t *testing.T, d time.Duration) {
	t.Helper()
	old := walkPause
	walkPause = func(string) { time.Sleep(d) }
	t.Cleanup(func() { walkPause = old })
}

func paceForTest(t *testing.T, first, every time.Duration) {
	t.Helper()
	oldFirst, oldEvery := foundFirst, foundEvery
	foundFirst, foundEvery = first, every
	t.Cleanup(func() { foundFirst, foundEvery = oldFirst, oldEvery })
}

type foundLog struct {
	mu       sync.Mutex
	parts    []SearchResult
	late     int
	answered bool
}

func (l *foundLog) tell(part SearchResult) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.answered {
		l.late++
	}
	l.parts = append(l.parts, part)
}

func (l *foundLog) done() {
	l.mu.Lock()
	l.answered = true
	l.mu.Unlock()
}

func (l *foundLog) snapshot() ([]SearchResult, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]SearchResult(nil), l.parts...), l.late
}

// A long search shows what it has while it runs, and stops showing it the moment
// its own answer is written.
func TestFoundTellsWhileASearchRuns(t *testing.T) {
	dir := foundTestTree(t, 60, 6)
	paceForTest(t, 2*time.Millisecond, 5*time.Millisecond)
	pauseWalk(t, 10*time.Millisecond)

	log := &foundLog{}
	ctx := withFound(context.Background(), log.tell)
	got, apiErr := searchFiles(ctx, Request{Path: dir, Query: "f"})
	log.done()
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	// nothing may arrive after the answer, and the walk waits for the teller
	time.Sleep(30 * time.Millisecond)
	parts, late := log.snapshot()
	if late != 0 {
		t.Errorf("%d notices came after the answer", late)
	}
	if len(parts) < 2 {
		t.Fatalf("notices = %d, want several while 60 folders are read", len(parts))
	}

	wanted := make(map[string]int, len(got.Entries))
	for i, entry := range got.Entries {
		wanted[entry.Relative] = i
	}
	if len(got.Entries) != 360 {
		t.Fatalf("answer = %d entries", len(got.Entries))
	}
	if want, wantErr := oldSearch(context.Background(), Request{Path: dir, Query: "f"}); wantErr != nil ||
		!reflect.DeepEqual(want, got) {
		t.Fatalf("a slow search answers differently: %+v vs %+v (%+v)", got, want, wantErr)
	}

	last := -1
	for n, part := range parts {
		if part.Path != dir || part.Truncated {
			t.Fatalf("notice %d = %+v", n, part)
		}
		if len(part.Entries) == 0 {
			t.Fatalf("notice %d is empty", n)
		}
		placed := -1
		for i, entry := range part.Entries {
			at, kept := wanted[entry.Relative]
			if !kept {
				t.Fatalf("notice %d tells %q, which the answer does not have", n, entry.Relative)
			}
			if !strings.Contains(filepath.Base(entry.Relative), "f") {
				t.Errorf("notice %d tells %q, which does not match the name", n, entry.Relative)
			}
			if i > 0 && at <= placed {
				t.Fatalf("notice %d is not in the answer's order at %d", n, i)
			}
			placed = at
		}
		// a name that comes in between the count and the list is in both notices
		if len(part.Entries) < last {
			t.Errorf("notice %d holds %d names, fewer than the one before", n, len(part.Entries))
		}
		last = len(part.Entries)
	}
	if len(parts[len(parts)-1].Entries) < 200 {
		t.Errorf("the last notice holds %d of 360 names", len(parts[len(parts)-1].Entries))
	}
}

// A notice that is being written when the search ends is waited for.
func TestFoundStopWaitsForTheNoticeUnderWay(t *testing.T) {
	paceForTest(t, 0, time.Millisecond)
	begun := make(chan struct{})
	var over atomic.Bool
	p := newFound(withFound(context.Background(), func(SearchResult) {
		close(begun)
		time.Sleep(50 * time.Millisecond)
		over.Store(true)
	}), func() SearchResult { return SearchResult{} })
	p.grew()
	<-begun
	p.stop()
	if !over.Load() {
		t.Fatal("stop came back while a notice was still being written")
	}
}

// A search that ends at once has nothing to say beside its own answer.
func TestFoundStaysQuietForAQuickSearch(t *testing.T) {
	dir := foundTestTree(t, 3, 3)
	paceForTest(t, 50*time.Millisecond, 250*time.Millisecond)
	log := &foundLog{}
	if _, apiErr := searchFiles(withFound(context.Background(), log.tell),
		Request{Path: dir, Query: "f0.txt"}); apiErr != nil {
		t.Fatal(apiErr)
	}
	if parts, _ := log.snapshot(); len(parts) != 0 {
		t.Fatalf("notices = %d, want none for a search that ends at once", len(parts))
	}
}

// A cancel stops the telling as well as the walk, and leaves no one behind.
func TestFoundEndsWithTheSearch(t *testing.T) {
	dir := foundTestTree(t, 200, 6)
	paceForTest(t, 5*time.Millisecond, 10*time.Millisecond)
	pauseWalk(t, 10*time.Millisecond)
	base := runtime.NumGoroutine()

	// cut the walk in the middle of the folder list
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	log := &foundLog{}
	_, apiErr := searchFiles(withFound(ctx, log.tell), Request{Path: dir, Query: "f"})
	if apiErr == nil || apiErr.Code != errCancelled {
		t.Fatalf("a cancelled search = %+v", apiErr)
	}
	// the answer is written at the cancel, so no notice may follow it
	log.done()
	deadline := time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() > base && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if left := runtime.NumGoroutine() - base; left > 0 {
		t.Errorf("%d goroutines were left behind", left)
	}
	if _, late := log.snapshot(); late != 0 {
		t.Errorf("notices came after the search ended")
	}
	if parts, _ := log.snapshot(); len(parts) == 0 {
		t.Log("the search was cut before its first notice, which is allowed")
	}
}

// Nobody watching means no telling, and no one to wait for.
func TestFoundWithoutAListener(t *testing.T) {
	if tell := foundOf(context.Background()); tell != nil {
		t.Fatal("a plain request should not be watched")
	}
	p := newFound(context.Background(), func() SearchResult { return SearchResult{} })
	if p != nil {
		t.Fatal("newFound should not start a teller nobody listens to")
	}
	p.grew()
	p.stop()
}

// The line the window reads, and its place beside the answer.
func TestServeSearchWritesFoundLines(t *testing.T) {
	dir := foundTestTree(t, 40, 4)
	paceForTest(t, time.Millisecond, 5*time.Millisecond)
	pauseWalk(t, 10*time.Millisecond)
	input := `{"id":7,"cmd":"search","path":"` + dir + `","query":"f"}` + "\n"
	var out bytes.Buffer
	done := make(chan struct{})
	go func() {
		serve(strings.NewReader(input), &out, HandleContext)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("serve did not finish")
	}

	// the last line that belongs to this request must be the answer, not a notice
	var parts, replies, foundAt, answerAt, seen = 0, 0, -1, -1, 0
	scanner := bufio.NewScanner(bytes.NewReader(out.Bytes()))
	for scanner.Scan() {
		line := scanner.Text()
		var head foundEvent
		if err := json.Unmarshal([]byte(line), &head); err == nil && head.Event == "found" {
			parts++
			foundAt = seen
			seen++
			if head.ID != 0 || head.Request != 7 || len(head.Result.Entries) == 0 {
				t.Fatalf("found line = %s", line)
			}
			continue
		}
		var reply Response
		if err := json.Unmarshal([]byte(line), &reply); err == nil && reply.ID == 7 {
			replies++
			answerAt = seen
		}
		seen++
	}
	if parts == 0 {
		t.Fatalf("no notice while a slow search ran: %s", out.String())
	}
	if replies != 1 {
		t.Errorf("answers = %d, want 1", replies)
	}
	if foundAt > answerAt {
		t.Errorf("a notice stands after the answer")
	}
}
