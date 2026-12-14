// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

type notifyWriter struct {
	mu  sync.Mutex
	buf bytes.Buffer
	ch  chan struct{}
}

func (w *notifyWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err := w.buf.Write(p)
	select {
	case w.ch <- struct{}{}:
	default:
	}
	return n, err
}

func (w *notifyWriter) snapshot() []byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]byte(nil), w.buf.Bytes()...)
}

func waitForReply(t *testing.T, w *notifyWriter, match func(Response) bool) Response {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		for _, line := range strings.Split(strings.TrimSpace(string(w.snapshot())), "\n") {
			if line == "" {
				continue
			}
			var response Response
			if err := json.Unmarshal([]byte(line), &response); err == nil && match(response) {
				return response
			}
		}
		select {
		case <-w.ch:
		case <-deadline:
			t.Fatal("timed out waiting for a reply")
		}
	}
}

func TestServeRefusesDuplicateActiveID(t *testing.T) {
	reader, writer := io.Pipe()
	out := &notifyWriter{ch: make(chan struct{}, 16)}
	started := make(chan struct{})
	release := make(chan struct{})
	cancelled := make(chan struct{})

	handle := func(ctx context.Context, req Request) (any, *APIError) {
		if req.Cmd == "thumbnail" {
			close(started)
			select {
			case <-ctx.Done():
				close(cancelled)
			case <-release:
			}
		}
		return struct{}{}, nil
	}

	done := make(chan struct{})
	go func() {
		serve(reader, out, handle)
		close(done)
	}()

	fmt.Fprintln(writer, `{"id":5,"cmd":"thumbnail"}`)
	<-started
	fmt.Fprintln(writer, `{"id":5,"cmd":"ping"}`)

	duplicate := waitForReply(t, out, func(r Response) bool {
		return r.ID == 5 && !r.OK
	})
	if duplicate.Code != errBadRequest {
		t.Fatalf("duplicate reply code = %q, want %s", duplicate.Code, errBadRequest)
	}

	fmt.Fprintln(writer, `{"id":9,"cmd":"cancel","cancelId":5}`)
	cancelReply := waitForReply(t, out, func(r Response) bool { return r.ID == 9 })
	var result CancelResult
	if err := json.Unmarshal(cancelReply.Result, &result); err != nil {
		t.Fatal(err)
	}
	if !result.Stopped {
		t.Fatal("cancel did not report stopped for the original request")
	}
	select {
	case <-cancelled:
	case <-time.After(3 * time.Second):
		t.Fatal("cancel did not reach the original request")
	}

	close(release)
	writer.Close()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("serve did not stop")
	}
}
