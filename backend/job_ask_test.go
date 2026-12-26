// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

func (b *jobBox) ask(input string, args ...string) (int, string) {
	var out, errs bytes.Buffer
	code := ask(args, strings.NewReader(input), &out, &errs)
	return code, out.String() + errs.String()
}

func TestAskFromPlanToUndo(t *testing.T) {
	b := newJobBox(t)
	b.write("d/a.txt", "d/b.txt")
	t.Setenv("RYOKU_ASK_CONTEXT", `{"where":"d","data":{"draws":true,"folder":"`+b.path("d")+`","selected":["a.txt"]}}`)
	code, out := b.ask(strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"files_rename","arguments":{"pattern":"z"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"files_apply","arguments":{}}}`,
	}, "\n"), "mcp")
	if code != 0 {
		t.Fatal(code, out)
	}
	replies := map[float64]map[string]any{}
	for line := range strings.Lines(out) {
		var reply map[string]any
		if err := json.Unmarshal([]byte(line), &reply); err != nil {
			t.Fatal(err, line)
		}
		replies[reply["id"].(float64)] = reply["result"].(map[string]any)
	}
	if len(replies) != 4 || replies[1]["protocolVersion"] != "2025-06-18" ||
		!strings.Contains(replies[1]["instructions"].(string), `Chosen: "~/d/a.txt"`) ||
		!strings.Contains(replies[1]["instructions"].(string), "2 files") {
		t.Fatalf("%v", replies[1])
	}
	if !strings.Contains(out, `"experimental":{"ryoku/places":{}}`) {
		t.Error("Ryoni is not told who reads a cleaned place")
	}
	for _, tool := range replies[2]["tools"].([]any) {
		if tool.(map[string]any)["annotations"].(map[string]any)["readOnlyHint"] != true {
			t.Errorf("not read-only: %v", tool)
		}
	}
	if replies[4]["isError"] != true {
		t.Fatal("there is no tool that applies")
	}
	plan := replies[3]["structuredContent"].(map[string]any)["plan"].(map[string]any)
	id := plan["id"].(string)
	if !jobIDPattern.MatchString(id) || plan["drawn"] != true || plan["total"] != 1.0 || b.read("d/a.txt") == "" {
		t.Fatalf("%v", plan)
	}

	if code, out := b.ask("", "show", id); code != 0 || !strings.Contains(out, `"state":"planned"`) {
		t.Fatal(out)
	}
	last := func(out string) string {
		lines := strings.Split(strings.TrimSpace(out), "\n")
		return lines[len(lines)-1]
	}
	code, out = b.ask("", "apply", id)
	if code != 0 || last(out) != `{"ok":true,"said":"1 file renamed","undo":"`+id+`"}` || !strings.Contains(out, `"progress"`) {
		t.Fatal(code, out)
	}
	if code, out = b.ask("", "apply", id); code != 1 || !strings.Contains(out, `"code":"gone"`) {
		t.Fatal(code, out)
	}
	if code, _ = b.ask("", "drop", id); code != 0 {
		t.Fatal(code)
	}
	code, out = b.ask("", "undo", id)
	if code != 0 || last(out) != `{"ok":true,"said":"1 file is back","undo":""}` || b.read("d/a.txt") != "content of d/a.txt" {
		t.Fatal(code, out)
	}
	if code, out = b.ask("", "undo", id); code != 1 || !strings.Contains(out, `"code":"gone","said":"Nothing changed, it was put back before"`) {
		t.Fatal(code, out)
	}

	// call, then a change behind the plan's back, and one kept back on undo
	code, out = b.ask("", "call", "files_rename", `{"pattern":"y"}`, "--folder", b.path("d"))
	if code != 0 {
		t.Fatal(out)
	}
	ids := regexp.MustCompile(`Plan ([A-Z2-7]{12})`)
	id = ids.FindStringSubmatch(out)[1]
	os.WriteFile(b.path("d/a.txt"), []byte("other"), 0o640)
	if code, out = b.ask("", "apply", id); code != 1 || last(out) != `{"ok":false,"code":"stale","said":"a.txt was changed in the meantime. Nothing was done. Ask again","undo":""}` {
		t.Fatal(out)
	}
	_, out = b.ask("", "call", "files_rename", `{"pattern":"y {n}"}`, "--folder", b.path("d"))
	id = ids.FindStringSubmatch(out)[1]
	b.ask("", "apply", id)
	b.write("d/a.txt")
	code, out = b.ask("", "undo", id)
	if code != 1 || !strings.Contains(out, `1 of 2 files are back. 1 stays. y 1.txt: its old name is taken`) || !strings.Contains(out, `"undo":"`+id+`"`) {
		t.Fatal(out)
	}
}

func TestAskReadsTheListOnlyFromItsRuntimeFolder(t *testing.T) {
	b := newJobBox(t)
	b.write("d/a", ".run/ryofiles/here.json", "elsewhere.json")
	good := `{"folder":"` + b.path("d") + `","chosen":["` + b.path("d/a") + `"]}`
	os.WriteFile(b.path(".run/ryofiles/here.json"), []byte(good), 0o600)
	os.WriteFile(b.path("elsewhere.json"), []byte(good), 0o600)
	os.Symlink(b.path("elsewhere.json"), b.path(".run/ryofiles/link.json"))
	for path, ok := range map[string]bool{".run/ryofiles/here.json": true, "elsewhere.json": false, ".run/ryofiles/link.json": false, ".run/ryofiles/none": false} {
		t.Setenv("RYOKU_ASK_CONTEXT", `{"data":{"here":"`+b.path(path)+`"}}`)
		here, err := askHere()
		if (err == nil) != ok || ok && (len(here.Chosen) != 1 || here.Folder != b.path("d")) {
			t.Errorf("%s: %+v %v", path, here, err)
		}
	}
}
