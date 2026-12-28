// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// The same commands serve a tile and the thing the reader opened. Only an ask that
// says it decorates a tile may wait in that lane or be dropped with it: the file
// the reader opened in a pane must not be stopped by leaving tiles behind.
func TestOnlyAnAskForATileIsDecor(t *testing.T) {
	plainDisk(t)
	running := make(chan struct{})
	var once sync.Once
	handle := func(ctx context.Context, req Request) (any, *APIError) {
		switch req.Cmd {
		case commandPeek:
			once.Do(func() { close(running) })
			<-ctx.Done()
			return nil, apiError(errCancelled, msgCancelled)
		case commandReadText:
			if req.Tile {
				<-ctx.Done()
				return nil, apiError(errCancelled, msgCancelled)
			}
			return struct {
				Path string `json:"path"`
			}{req.Path}, nil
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
			t.Fatalf("the request did not reach the backend: %v", err)
		}
	}
	for id := 1; id <= decorWorkers; id++ {
		send(peekLine(id))
	}
	<-running
	// one tile asks for its first lines, and a pane asks for the file it opened
	send(`{"id":40,"cmd":"readText","path":"/home/a/tile.txt","lines":4,"tile":true}`)
	send(`{"id":41,"cmd":"readText","path":"/home/a/open.txt","lines":400}`)
	send(`{"id":42,"cmd":"cancel","cancelKind":"decor"}`)
	listed := out.until(t, `"id":41`, 3*time.Second)
	if listed > time.Second {
		t.Errorf("the text the reader opened waited %v behind the tiles", listed)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("closing the requests failed: %v", err)
	}
	<-done
	seen := codes(t, out.all())
	if seen[41] != "" {
		t.Errorf("the text the reader opened answered %q", seen[41])
	}
	if seen[40] != "cancelled" {
		t.Errorf("the first lines of a tile answered %q, not cancelled", seen[40])
	}
	var dropped struct {
		Result struct {
			Stopped bool `json:"stopped"`
		} `json:"result"`
	}
	for _, line := range out.all() {
		if strings.Contains(line, `"id":42`) {
			if err := json.Unmarshal([]byte(line), &dropped); err != nil {
				t.Fatalf("the drop answered in words I cannot read: %q", line)
			}
		}
	}
	if !dropped.Result.Stopped {
		t.Error("the drop of the lane said it stopped nothing")
	}
}

// A peek of a folder tile is work that can be stopped, so a cancel naming it must
// say it stopped instead of claiming nothing was running.
func TestPeekCancelSaysItStopped(t *testing.T) {
	plainDisk(t)
	running := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	handle := func(ctx context.Context, req Request) (any, *APIError) {
		switch req.Cmd {
		case commandPeek:
			once.Do(func() { close(running) })
			select {
			case <-ctx.Done():
				return nil, apiError(errCancelled, msgCancelled)
			case <-release:
				return PeekResult{Path: req.Path}, nil
			}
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
	if _, err := fmt.Fprintln(writer, peekLine(1)); err != nil {
		t.Fatalf("the request did not reach the backend: %v", err)
	}
	<-running
	if _, err := fmt.Fprintln(writer, `{"id":2,"cmd":"cancel","cancelId":1}`); err != nil {
		t.Fatalf("the cancel did not reach the backend: %v", err)
	}
	out.until(t, `"id":2`, 3*time.Second)
	if !strings.Contains(strings.Join(out.all(), "\n"), `"stopped":true`) {
		t.Error("a cancel of a peek said nothing was stopped")
	}
	close(release)
	if err := writer.Close(); err != nil {
		t.Fatalf("closing the requests failed: %v", err)
	}
	<-done
}

// A press stands in front of decoration on a slow disk: a movement that will not
// end does not hold it back, two of them do not wait for each other, and the disk
// gets no more decorating readers for it.
func TestPressedReadsShareNoHead(t *testing.T) {
	dir := t.TempDir()
	oneHead(t, dir)
	started := make(chan int, spindleReaders+1)
	release := make(chan struct{})
	handle := func(ctx context.Context, req Request) (any, *APIError) {
		switch req.Cmd {
		case commandPeek:
			started <- req.ID
			// a decoder that does not notice its cancel for a while
			<-release
			return nil, apiError(errCancelled, msgCancelled)
		case "listDir":
			time.Sleep(50 * time.Millisecond)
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
			t.Fatalf("the request did not reach the backend: %v", err)
		}
	}
	for id := 1; id <= spindleReaders; id++ {
		send(headLine(id, dir, strconv.Itoa(id)))
	}
	for range spindleReaders {
		<-started
	}
	for _, id := range []int{10, 11} {
		send(`{"id":` + strconv.Itoa(id) + `,"cmd":"listDir","path":"` +
			filepath.Join(dir, strconv.Itoa(id)) + `"}`)
	}
	send(headLine(20, dir, "late"))
	for _, id := range []int{10, 11} {
		if took := out.until(t, `"id":`+strconv.Itoa(id), 4*time.Second); took > 600*time.Millisecond {
			t.Errorf("folder %d waited %v for a read that only decorates a tile", id, took)
		}
	}
	select {
	case id := <-started:
		t.Errorf("peek %d took a place that another decoration still holds", id)
	case <-time.After(300 * time.Millisecond):
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("closing the requests failed: %v", err)
	}
	close(release)
	<-done
}

// A preview that is already made is a read of our own cache, not of the disk, so it
// must not stand in line behind the one head of a slow drive.
func TestCachedPreviewNeedsNoHead(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	source := filepath.Join(dir, "usb")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatalf("making the folder: %v", err)
	}
	pic := filepath.Join(source, "one.png")
	var data bytes.Buffer
	if err := png.Encode(&data, testImage(64, 32)); err != nil {
		t.Fatalf("writing the picture: %v", err)
	}
	if err := os.WriteFile(pic, data.Bytes(), 0o644); err != nil {
		t.Fatalf("writing the picture: %v", err)
	}
	t.Setenv("RYOFILES_SLOW_MOUNT", source)
	oldDisks := disks
	t.Cleanup(func() { disks = oldDisks })
	disks = &spindles{slow: func(string) bool { return false }}

	ask := func(id int) string {
		return `{"id":` + strconv.Itoa(id) + `,"cmd":"thumbnail","path":"` + pic +
			`","size":128}` + "\n"
	}
	var first replyLog
	serve(strings.NewReader(ask(1)), &first, HandleContext)
	if code := codes(t, first.all())[1]; code != "" {
		t.Fatalf("the first preview answered %q", code)
	}
	head := spindleFor(pic)
	if head == nil {
		t.Fatal("the disk named for the rig got no head")
	}
	t.Cleanup(holdHead(t, head))

	var again replyLog
	served := make(chan struct{})
	go func() {
		serve(strings.NewReader(ask(2)), &again, HandleContext)
		close(served)
	}()
	select {
	case <-served:
	case <-time.After(3 * time.Second):
		t.Error("a preview that was already made waited for the head of its disk")
	}
	if code, seen := codes(t, again.all())[2]; !seen {
		t.Error("the cached preview was never answered")
	} else if code != "" {
		t.Errorf("the cached preview answered %q", code)
	}
}

// Nothing of a file on a disk with one head is read before the head is free: the
// first bytes a preview looks at are a movement of that disk as much as the render
// is, and eight of those at once hold up the folder the reader pressed.
func TestPreviewReadsNothingWithoutTheHead(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	t.Setenv("RYOFILES_SLOW_MOUNT", dir)
	oldDisks := disks
	t.Cleanup(func() { disks = oldDisks })
	disks = &spindles{slow: func(string) bool { return false }}
	// not a picture inside, which only a read of the file can tell
	source := filepath.Join(dir, "one.png")
	if err := os.WriteFile(source, []byte("words, not pixels"), 0o644); err != nil {
		t.Fatal(err)
	}
	give := holdHead(t, spindleFor(source))
	told := make(chan *APIError, 1)
	go func() {
		_, apiErr := thumbnailForContext(context.Background(), source, thumbnailSize)
		told <- apiErr
	}()
	select {
	case apiErr := <-told:
		t.Fatalf("the file was read while another read held the head: %+v", apiErr)
	case <-time.After(300 * time.Millisecond):
	}
	give()
	select {
	case apiErr := <-told:
		if apiErr == nil || apiErr.Code != errBadSource {
			t.Errorf("the preview answered %+v", apiErr)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the preview never took the free head")
	}
}

// The sizes and dates a folder's order needs are tile reading when the window says
// so: they stop with the tiles, and the same command asked for something the
// reader pressed does not.
func TestStatForTilesStopsWithThem(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, apiErr := statPaths(ctx, []string{dir}); apiErr == nil || apiErr.Code != errCancelled {
		t.Errorf("a stopped batch answered %+v", apiErr)
	}
	if _, apiErr := statPaths(context.Background(), []string{dir}); apiErr != nil {
		t.Errorf("a batch nobody stopped answered %+v", apiErr)
	}
}
