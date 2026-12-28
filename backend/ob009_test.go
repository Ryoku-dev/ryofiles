// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"testing"
)

func TestFailedReadsReturnSafeMessages(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	missing := filepath.Join(home, "SECRET_MISSING_FOLDER")

	_, apiErr := listDir(missing, false)
	if apiErr == nil || apiErr.Code != errNoFolder {
		t.Fatalf("listDir error = %+v", apiErr)
	}
	if apiErr.Message != msgNoSuchFolder {
		t.Fatalf("listDir message = %q", apiErr.Message)
	}
	if bytes.Contains([]byte(apiErr.Message), []byte(missing)) {
		t.Fatal("listDir message leaked the path")
	}

	result, statErr := statPaths(context.Background(), []string{missing})
	if statErr != nil {
		t.Fatal(statErr)
	}
	if len(result.Stats) != 1 || result.Stats[0].Error != msgCouldNotRead {
		t.Fatalf("stat error = %+v", result.Stats)
	}
	if bytes.Contains([]byte(result.Stats[0].Error), []byte(missing)) {
		t.Fatal("stat message leaked the path")
	}
}

func TestErrorResponseDoesNotCarryRawPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	missing := filepath.Join(home, "SECRET_MISSING_FOLDER")
	line := fmt.Sprintf(`{"id":1,"cmd":"listDir","path":%q}`, missing)

	reply, err := HandleLine(line)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(reply, []byte(missing)) {
		t.Fatalf("reply leaked the path: %s", reply)
	}
	if !bytes.Contains(reply, []byte(msgNoSuchFolder)) {
		t.Fatalf("reply missing safe message: %s", reply)
	}
}
