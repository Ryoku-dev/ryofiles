// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// plainDisk leaves every path on a disk that answers at once, so these tests see
// the lanes and not the head of a slow device.
func plainDisk(t *testing.T) {
	t.Helper()
	saved := disks
	t.Cleanup(func() { disks = saved })
	disks = &spindles{slow: func(string) bool { return false }}
}

// replyLog collects the lines the serve loop writes, so a test can wait for one
// answer while other work is still stuck.
type replyLog struct {
	mu    sync.Mutex
	lines []string
}

func (l *replyLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, line := range strings.Split(strings.TrimRight(string(p), "\n"), "\n") {
		if line != "" {
			l.lines = append(l.lines, line)
		}
	}
	return len(p), nil
}

func (l *replyLog) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.lines...)
}

// until waits for a line that holds want and says how long it took.
func (l *replyLog) until(t *testing.T, want string, limit time.Duration) time.Duration {
	t.Helper()
	at := time.Now()
	for time.Since(at) < limit {
		for _, line := range l.all() {
			if strings.Contains(line, want) {
				return time.Since(at)
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no answer holding %q within %v; %d answers came", want, limit, len(l.all()))
	return 0
}

// codes maps the id of every answer to its error code, empty for a good one.
func codes(t *testing.T, lines []string) map[int]string {
	t.Helper()
	out := map[int]string{}
	for _, line := range lines {
		var reply Response
		if err := json.Unmarshal([]byte(line), &reply); err != nil {
			t.Fatalf("answer is not a reply: %q", line)
		}
		out[reply.ID] = reply.Code
	}
	return out
}

func peekLine(id int) string {
	return `{"id":` + strconv.Itoa(id) + `,"cmd":"peekFolder","path":"/home/a/f` + strconv.Itoa(id) + `"}`
}

// A folder full of tiles asks for looks, shapes and first lines. None of it may
// keep the folder the reader pressed from opening, even when the whole lane is
// full and nothing in it ever finishes.
func TestFullDecorationQueueLeavesListingFree(t *testing.T) {
	plainDisk(t)
	release := make(chan struct{})
	handle := func(ctx context.Context, req Request) (any, *APIError) {
		switch req.Cmd {
		case commandPeek:
			<-release
			return nil, apiError(errCancelled, msgCancelled)
		case "listDir":
			return ListResult{Path: req.Path, Entries: []Entry{}}, nil
		}
		t.Errorf("the fake handler was asked for %q", req.Cmd)
		return struct{}{}, nil
	}
	// the lane plus its workers plus more than fits
	const asks = decorQueueLimit + decorWorkers + 4
	var lines []string
	for id := 1; id <= asks; id++ {
		lines = append(lines, peekLine(id))
	}
	input := strings.Join(lines, "\n") + "\n" + `{"id":900,"cmd":"listDir","path":"/home/a"}` + "\n"
	var out replyLog
	done := make(chan struct{})
	go func() {
		serve(strings.NewReader(input), &out, handle)
		close(done)
	}()

	// The folder that was pressed opens while the lane is stuck.
	listed := out.until(t, `"id":900`, 3*time.Second)
	if listed > time.Second {
		t.Errorf("the folder waited %v for the reads that only decorate tiles", listed)
	}
	if code := codes(t, out.all())[900]; code != "" {
		t.Errorf("the folder answered %q", code)
	}
	close(release)
	<-done
	seen := codes(t, out.all())
	if len(seen) != asks+1 {
		t.Fatalf("%d answers for %d requests", len(seen), asks+1)
	}
	for id := 1; id <= asks; id++ {
		if seen[id] == "" {
			t.Errorf("request %d was left without an answer", id)
		}
	}
	if seen[asks] != "busy" {
		t.Errorf("a full decoration lane answered %q", seen[asks])
	}
}

// Leaving a folder drops what its tiles asked for: what waits is answered
// cancelled, what runs stops at its next step, and the next folder is not held.
func TestDecorationCancelDropsTheLane(t *testing.T) {
	plainDisk(t)
	ran := make(chan int, 20)
	handle := func(ctx context.Context, req Request) (any, *APIError) {
		switch req.Cmd {
		case commandPeek:
			ran <- req.ID
			select {
			case <-ctx.Done():
				return nil, apiError(errCancelled, msgCancelled)
			case <-time.After(10 * time.Second):
				return PeekResult{Path: req.Path}, nil
			}
		case commandShapes:
			return nil, apiError(errCancelled, msgCancelled)
		case "listDir":
			return ListResult{Path: req.Path, Entries: []Entry{}}, nil
		}
		t.Errorf("the fake handler was asked for %q", req.Cmd)
		return struct{}{}, nil
	}
	in, writer := io.Pipe()
	var out replyLog
	done := make(chan struct{})
	go func() {
		serve(in, &out, handle)
		close(done)
	}()
	send := func(line string) {
		if _, err := fmt.Fprintln(writer, line); err != nil {
			t.Errorf("the request line did not reach the backend: %v", err)
		}
	}
	// four fill the workers, twelve wait, one batch of shapes waits too
	for id := 1; id <= 16; id++ {
		send(peekLine(id))
	}
	send(`{"id":20,"cmd":"shapes","paths":["/home/a/one.png"]}`)
	for i := 0; i < decorWorkers; i++ {
		select {
		case <-ran:
		case <-time.After(3 * time.Second):
			t.Fatal("the decoration workers took nothing from their lane")
		}
	}
	send(`{"id":30,"cmd":"cancel","cancelKind":"decor"}`)
	send(`{"id":31,"cmd":"listDir","path":"/home/a"}`)
	listed := out.until(t, `"id":31`, 3*time.Second)
	if listed > time.Second {
		t.Errorf("the folder waited %v behind the lane it dropped", listed)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("closing the requests failed: %v", err)
	}
	<-done

	seen := codes(t, out.all())
	asked := []int{20}
	for id := 1; id <= 16; id++ {
		asked = append(asked, id)
	}
	for _, id := range asked {
		if seen[id] == "" {
			t.Errorf("request %d was left without an answer", id)
			continue
		}
		if seen[id] != "cancelled" {
			t.Errorf("request %d answered %q, not cancelled", id, seen[id])
		}
	}
	if seen[30] != "" {
		t.Errorf("the drop answered %q", seen[30])
	}
}

// The window drops two lanes with two lines, so a drop of the previews must not
// be taken as a drop of the tile reading as well.
func TestThumbnailCancelLeavesDecorationAlone(t *testing.T) {
	plainDisk(t)
	release := make(chan struct{})
	handle := func(ctx context.Context, req Request) (any, *APIError) {
		switch req.Cmd {
		case commandPeek:
			<-release
			return PeekResult{Path: req.Path}, nil
		case "listDir":
			return ListResult{Path: req.Path}, nil
		case commandThumbnail:
			<-release
			return nil, apiError(errCancelled, msgCancelled)
		}
		t.Errorf("the fake handler was asked for %q", req.Cmd)
		return struct{}{}, nil
	}
	input := `{"id":1,"cmd":"thumbnail","path":"/home/a/one.png","size":128}` + "\n" +
		`{"id":2,"cmd":"peekFolder","path":"/home/a/f1"}` + "\n" +
		`{"id":3,"cmd":"cancel","cancelKind":"thumbnail"}` + "\n" +
		`{"id":4,"cmd":"listDir","path":"/home/a"}` + "\n"
	var out replyLog
	done := make(chan struct{})
	go func() {
		serve(strings.NewReader(input), &out, handle)
		close(done)
	}()
	if got := out.until(t, `"id":4`, 3*time.Second); got > time.Second {
		t.Fatalf("the folder waited %v", got)
	}
	close(release)
	<-done
	seen := codes(t, out.all())
	if seen[1] != "cancelled" {
		t.Errorf("the preview answered %q", seen[1])
	}
	if seen[2] != "" {
		t.Errorf("the look was dropped by a preview cancel: %q", seen[2])
	}
}

// oneHead puts every path under dir on a disk with one head, without waiting for
// a mount table that a test directory is not in.
func oneHead(t *testing.T, dir string) {
	t.Helper()
	saved := disks
	t.Cleanup(func() { disks = saved })
	disks = &spindles{
		read:   true,
		at:     time.Now(),
		forced: []string{filepath.Clean(dir)},
		byKey:  map[string]*spindle{},
		slow:   func(string) bool { return true },
	}
}

func headLine(id int, dir, name string) string {
	return `{"id":` + strconv.Itoa(id) + `,"cmd":"peekFolder","path":"` +
		filepath.Join(dir, name) + `"}`
}

// A disk with one head serves one read at a time. A decoration that is dropped
// while it waits for that head must leave it to the next one: a token lost there
// stops every later look and every preview on that disk for the rest of the run.
func TestDroppedDecorLeavesTheHeadFree(t *testing.T) {
	dir := t.TempDir()
	oneHead(t, dir)
	running := make(chan int, 8)
	handle := func(ctx context.Context, req Request) (any, *APIError) {
		switch req.Cmd {
		case commandPeek:
			if req.Path == filepath.Join(dir, "free") {
				return PeekResult{Path: req.Path}, nil
			}
			running <- req.ID
			select {
			case <-ctx.Done():
				return nil, apiError(errCancelled, msgCancelled)
			case <-time.After(10 * time.Second):
				return PeekResult{Path: req.Path}, nil
			}
		case "listDir":
			return ListResult{Path: req.Path, Entries: []Entry{}}, nil
		}
		t.Errorf("the fake handler was asked for %q", req.Cmd)
		return struct{}{}, nil
	}
	in, writer := io.Pipe()
	var out replyLog
	done := make(chan struct{})
	go func() {
		serve(in, &out, handle)
		close(done)
	}()
	send := func(line string) {
		if _, err := fmt.Fprintln(writer, line); err != nil {
			t.Errorf("the request line did not reach the backend: %v", err)
		}
	}

	// One look takes the head and does not finish; a second waits for it.
	send(headLine(1, dir, "held"))
	select {
	case <-running:
	case <-time.After(3 * time.Second):
		t.Fatal("a decoration of a slow disk never reached the disk")
	}
	send(headLine(2, dir, "waiting"))
	time.Sleep(200 * time.Millisecond)
	// The reader leaves the folder: both are dropped, and the next folder is read.
	send(`{"id":30,"cmd":"cancel","cancelKind":"decor"}`)
	send(headLine(31, dir, "free"))
	got := out.until(t, `"id":31`, 5*time.Second)
	if got > time.Second {
		t.Errorf("the next look waited %v, the head was not given back", got)
	}
	if code := codes(t, out.all())[31]; code != "" {
		t.Errorf("the next look answered %q", code)
	}
	// And a folder the reader pressed still opens on that disk.
	send(`{"id":32,"cmd":"listDir","path":"` + filepath.Join(dir, "x") + `"}`)
	if got := out.until(t, `"id":32`, 5*time.Second); got > time.Second {
		t.Errorf("the folder waited %v for a head that should be free", got)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("closing the requests failed: %v", err)
	}
	<-done
	seen := codes(t, out.all())
	for _, id := range []int{1, 2, 31, 32} {
		if _, ok := seen[id]; !ok {
			t.Errorf("request %d was left without an answer", id)
		}
	}
	if seen[1] != "cancelled" || seen[2] != "cancelled" {
		t.Errorf("the dropped looks answered %q and %q", seen[1], seen[2])
	}
}
