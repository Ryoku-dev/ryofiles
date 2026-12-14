// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func replyIDs(output string) map[int]bool {
	ids := make(map[int]bool)
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		var reply Response
		if err := json.Unmarshal(scanner.Bytes(), &reply); err == nil {
			ids[reply.ID] = true
		}
	}
	return ids
}

func TestServeSlowRequestDoesNotBlockFastOne(t *testing.T) {
	started := make(chan int, requestWorkers)
	release := make(chan struct{})
	handle := func(ctx context.Context, req Request) (any, *APIError) {
		started <- req.ID
		if req.Cmd == "slow" {
			<-release
		}
		return struct{}{}, nil
	}
	input := `{"id":1,"cmd":"slow"}` + "\n" + `{"id":2,"cmd":"fast"}` + "\n"
	var out bytes.Buffer
	done := make(chan struct{})
	go func() {
		serve(strings.NewReader(input), &out, handle)
		close(done)
	}()

	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-time.After(3 * time.Second):
			close(release)
			t.Fatal("requests were handled one at a time")
		}
	}
	close(release)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("serve did not finish")
	}

	ids := replyIDs(out.String())
	if !ids[1] || !ids[2] {
		t.Fatalf("missing replies: %v", ids)
	}
}

func TestServeRepliesToBadJSON(t *testing.T) {
	called := false
	handle := func(ctx context.Context, req Request) (any, *APIError) {
		called = true
		return struct{}{}, nil
	}
	var out bytes.Buffer
	serve(strings.NewReader("not json\n"), &out, handle)
	if called {
		t.Fatal("handler ran for invalid JSON")
	}
	ids := replyIDs(out.String())
	if !ids[0] {
		t.Fatalf("no reply for bad JSON: %q", out.String())
	}
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// startServe runs serve on a pipe so a test can stream requests and read
// replies while it runs. The caller closes the writer to end the loop.
func startServe(t *testing.T, handle func(context.Context, Request) (any, *APIError)) (*io.PipeWriter, *lockedBuffer, <-chan struct{}) {
	t.Helper()
	reader, writer := io.Pipe()
	out := &lockedBuffer{}
	done := make(chan struct{})
	go func() {
		serve(reader, out, handle)
		close(done)
	}()
	return writer, out, done
}

// waitFor polls cond until it holds or the deadline passes.
func waitFor(t *testing.T, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal(msg)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestCancelStopsRunningRequest(t *testing.T) {
	started := make(chan struct{})
	handle := func(ctx context.Context, req Request) (any, *APIError) {
		if req.Cmd == "slow" {
			close(started)
			<-ctx.Done()
			return nil, apiError("cancelled", "cancelled")
		}
		return struct{}{}, nil
	}
	writer, out, done := startServe(t, handle)

	fmt.Fprintln(writer, `{"id":1,"cmd":"slow"}`)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("slow request never started")
	}
	fmt.Fprintln(writer, `{"id":2,"cmd":"cancel","cancelId":1}`)
	writer.Close()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("serve did not stop after cancel")
	}

	ids := replyIDs(out.String())
	if !ids[1] || !ids[2] {
		t.Fatalf("missing replies after cancel: %v\n%s", ids, out.String())
	}
	if !strings.Contains(out.String(), "cancelled") {
		t.Fatalf("cancelled request did not report its error: %s", out.String())
	}
}

func TestCancelStopsQueuedRequest(t *testing.T) {
	started := make(chan int, 16)
	release := make(chan struct{})
	handle := func(ctx context.Context, req Request) (any, *APIError) {
		if req.Cmd == "slow" {
			started <- req.ID
			<-release
		}
		return struct{}{}, nil
	}
	writer, out, done := startServe(t, handle)

	for i := 1; i <= 20; i++ {
		fmt.Fprintln(writer, `{"id":`+strconv.Itoa(i)+`,"cmd":"slow"}`)
	}
	ran := make(map[int]bool)
	for len(ran) < requestWorkers {
		select {
		case id := <-started:
			ran[id] = true
		case <-time.After(3 * time.Second):
			t.Fatal("workers did not start")
		}
	}
	fmt.Fprintln(writer, `{"id":99,"cmd":"cancel","cancelId":20}`)
	waitFor(t, func() bool { return strings.Contains(out.String(), `"id":99`) }, "cancel reply was not written")
	close(release)
	writer.Close()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("serve did not finish")
	}

	for {
		select {
		case id := <-started:
			ran[id] = true
		default:
			goto checked
		}
	}
checked:
	if ran[20] {
		t.Fatal("a cancelled queued request was still handled")
	}
	if !strings.Contains(out.String(), `"id":20`) || !strings.Contains(out.String(), "cancelled") {
		t.Fatalf("queued request did not get a cancelled reply: %s", out.String())
	}
}

func TestServeNoDataRaceOnOutput(t *testing.T) {
	handle := func(ctx context.Context, req Request) (any, *APIError) { return struct{}{}, nil }
	var input strings.Builder
	for i := 1; i <= 20; i++ {
		input.WriteString(`{"id":` + strconv.Itoa(i) + `,"cmd":"ping"}` + "\n")
	}
	var out bytes.Buffer
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		serve(strings.NewReader(input.String()), &out, handle)
	}()
	wg.Wait()
	if len(replyIDs(out.String())) != 20 {
		t.Fatalf("lost replies: %d", len(replyIDs(out.String())))
	}
}

func replyByID(output string, id int) (Response, bool) {
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		var reply Response
		if err := json.Unmarshal(scanner.Bytes(), &reply); err == nil && reply.ID == id {
			return reply, true
		}
	}
	return Response{}, false
}

func TestThumbnailsDoNotStarveListDir(t *testing.T) {
	started := make(chan struct{}, 32)
	release := make(chan struct{})
	handle := func(ctx context.Context, req Request) (any, *APIError) {
		if req.Cmd == "thumbnail" {
			started <- struct{}{}
			<-release
		}
		return struct{}{}, nil
	}
	writer, out, done := startServe(t, handle)

	for i := 1; i <= 20; i++ {
		fmt.Fprintf(writer, `{"id":%d,"cmd":"thumbnail"}`+"\n", i)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("no thumbnail started")
	}
	fmt.Fprintln(writer, `{"id":99,"cmd":"listDir"}`)
	waitFor(t, func() bool { return replyIDs(out.String())[99] }, "listDir waited behind thumbnails")
	close(release)
	writer.Close()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("serve did not finish")
	}
}

func TestBulkCancelDrainsThumbnails(t *testing.T) {
	started := make(chan struct{}, 32)
	handle := func(ctx context.Context, req Request) (any, *APIError) {
		if req.Cmd == "thumbnail" {
			started <- struct{}{}
			<-ctx.Done()
			return nil, apiError(errCancelled, msgCancelled)
		}
		return struct{}{}, nil
	}
	writer, out, done := startServe(t, handle)

	for i := 1; i <= 20; i++ {
		fmt.Fprintf(writer, `{"id":%d,"cmd":"thumbnail"}`+"\n", i)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("no thumbnail started")
	}
	fmt.Fprintln(writer, `{"id":99,"cmd":"cancel","cancelKind":"thumbnail"}`)
	waitFor(t, func() bool { return len(replyIDs(out.String())) >= 21 }, "bulk cancel did not answer every request")
	reply, ok := replyByID(out.String(), 99)
	if !ok {
		t.Fatal("no bulk cancel reply")
	}
	var result CancelResult
	if err := json.Unmarshal(reply.Result, &result); err != nil || !result.Stopped {
		t.Fatalf("bulk cancel result = %s (%v), want stopped", reply.Result, err)
	}
	writer.Close()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("serve did not finish")
	}
}

func TestServeDrainsThumbnailsOnEOF(t *testing.T) {
	var input strings.Builder
	for i := 1; i <= 10; i++ {
		fmt.Fprintf(&input, `{"id":%d,"cmd":"thumbnail"}`+"\n", i)
	}
	var out bytes.Buffer
	serve(strings.NewReader(input.String()), &out, func(ctx context.Context, req Request) (any, *APIError) {
		return struct{}{}, nil
	})
	if ids := replyIDs(out.String()); len(ids) != 10 {
		t.Fatalf("got %d replies, want 10: %v", len(ids), ids)
	}
}
