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
	"strings"
	"testing"
	"time"
)

func cancelStoppedReply(t *testing.T, targetCmd string, cancelID int) bool {
	t.Helper()
	reader, writer := io.Pipe()
	started := make(chan struct{})
	handle := func(ctx context.Context, req Request) (any, *APIError) {
		if targetCmd != "" && req.Cmd == targetCmd {
			close(started)
			<-ctx.Done()
			return nil, apiError(errCancelled, msgCancelled)
		}
		return struct{}{}, nil
	}
	var out bytes.Buffer
	done := make(chan struct{})
	go func() {
		serve(reader, &out, handle)
		close(done)
	}()

	if targetCmd != "" {
		fmt.Fprintf(writer, "{\"id\":%d,\"cmd\":\"%s\"}\n", cancelID, targetCmd)
		select {
		case <-started:
		case <-time.After(3 * time.Second):
			t.Fatal("target request never started")
		}
	}
	fmt.Fprintf(writer, "{\"id\":99,\"cmd\":\"cancel\",\"cancelId\":%d}\n", cancelID)
	writer.Close()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("serve did not stop after cancel")
	}

	scanner := bufio.NewScanner(strings.NewReader(out.String()))
	for scanner.Scan() {
		var reply Response
		if err := json.Unmarshal(scanner.Bytes(), &reply); err != nil {
			continue
		}
		if reply.ID != 99 {
			continue
		}
		var result CancelResult
		if err := json.Unmarshal(reply.Result, &result); err != nil {
			t.Fatalf("cancel result = %s: %v", reply.Result, err)
		}
		return result.Stopped
	}
	t.Fatalf("no cancel reply in output: %s", out.String())
	return false
}

func TestCancelReportsStoppedForCancelableCommand(t *testing.T) {
	if !cancelStoppedReply(t, "trash", 1) {
		t.Fatal("cancel did not report stopped for a cancelable command")
	}
}

func TestCancelReportsNotStoppableForOtherCommands(t *testing.T) {
	if cancelStoppedReply(t, "stat", 1) {
		t.Fatal("cancel falsely claimed to stop a non-cancelable command")
	}
}

func TestCancelReportsUnknownIDAsNotStopped(t *testing.T) {
	if cancelStoppedReply(t, "", 777) {
		t.Fatal("cancel falsely claimed to stop an unknown request")
	}
}

func TestCopyWithContextStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := copyWithContext(ctx, &bytes.Buffer{}, strings.NewReader("some data"))
	if err != context.Canceled {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}

func TestCancelableCommandList(t *testing.T) {
	for _, cmd := range []string{"thumbnail", "search", "trash", "emptyTrash", "deleteTrashItem", "restoreTrashItem", "copy", "move", "open"} {
		if !cancelableCommand(cmd) {
			t.Fatalf("%q should be cancelable", cmd)
		}
	}
	for _, cmd := range []string{"ping", "listDir", "stat", "folderSize", "rename"} {
		if cancelableCommand(cmd) {
			t.Fatalf("%q should not claim cancel", cmd)
		}
	}
}
