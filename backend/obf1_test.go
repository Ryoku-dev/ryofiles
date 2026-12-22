// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDestructiveCommandsRejectMissingPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	original := gioRunner
	gioRunner = func(context.Context, ...string) error {
		t.Fatal("gio ran for a request with no path")
		return nil
	}
	t.Cleanup(func() { gioRunner = original })

	commands := []string{"trash", "open", "copy", "move", "rename", "deleteTrashItem", "restoreTrashItem", "createFile", "createFolder", "createDocument"}
	for _, cmd := range commands {
		for _, suffix := range []string{"", `,"path":""`} {
			line := `{"id":1,"cmd":"` + cmd + `"` + suffix + `}`
			reply, err := HandleLine(line)
			if err != nil {
				t.Fatalf("%s: %v", line, err)
			}
			var response Response
			if err := json.Unmarshal(reply, &response); err != nil {
				t.Fatalf("%s: %v", line, err)
			}
			if response.Code != errBadTarget {
				t.Fatalf("%s returned code %q, want %s", line, response.Code, errBadTarget)
			}
		}
	}
}

func TestTrashStillAcceptsHomeAlias(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	var target string
	original := gioRunner
	gioRunner = func(_ context.Context, args ...string) error {
		if len(args) == 3 {
			target = args[2]
		}
		return nil
	}
	t.Cleanup(func() { gioRunner = original })

	reply, err := HandleLine(`{"id":1,"cmd":"trash","path":"~"}`)
	if err != nil {
		t.Fatal(err)
	}
	if target != filepath.Clean(home) {
		t.Fatalf("trash target = %q, want %q", target, filepath.Clean(home))
	}
	if !strings.Contains(string(reply), `"ok":true`) {
		t.Fatalf("trash reply = %s", reply)
	}
}

func TestFallbackRowsCarrySentinelPath(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "quickshell", "MainWindow.qml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	start := strings.Index(text, "readonly property var staticFiles: [")
	if start < 0 {
		t.Fatal("staticFiles block not found")
	}
	end := strings.Index(text[start:], "]")
	if end < 0 {
		t.Fatal("staticFiles block is not closed")
	}
	block := text[start : start+end]
	if rows, paths := strings.Count(block, "{ name:"), strings.Count(block, "path:"); rows == 0 || rows != paths {
		t.Fatalf("fallback rows = %d, rows with path = %d", rows, paths)
	}
}
