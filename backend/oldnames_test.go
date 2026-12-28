// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// Every name has one form in the window, and that form means no other name.
func TestOldNamesComeBackWhole(t *testing.T) {
	names := []string{"plain", "é ü 漢字 🙂", "caf\xe9.txt", "\x80\x81\x8d\x8f\x90\x9d\x9f\xff", "\ufffd", "cut\xc3", "\xc3\xa9" + string(oldMark), "é" + string(oldMark), string(oldMark), "€\xa4"}
	for b := range 256 {
		names = append(names, "a"+string([]byte{byte(b)})+"b")
	}
	rnd := rand.New(rand.NewSource(1))
	parts := []string{"a", "é", "\xe9", "\xc3", "\xa9", "€", "\x80", string(oldMark), "\xf3\xa0", "\xb8\x80", "\ufffd"}
	for range 20000 {
		name := ""
		for range 1 + rnd.Intn(6) {
			name += parts[rnd.Intn(len(parts))]
		}
		names = append(names, name)
	}
	seen := map[string]string{}
	for _, name := range names {
		shown := forWindow(name)
		if !utf8.ValidString(shown) || fromWindow(shown) != name {
			t.Fatalf("%q is %q there and %q again", name, shown, fromWindow(shown))
		}
		if other, taken := seen[shown]; taken && other != name {
			t.Fatalf("%q and %q look the same", name, other)
		}
		seen[shown] = name
		if name == strings.ToValidUTF8(name, "") && !strings.ContainsRune(name, oldMark) && shown != name {
			t.Fatalf("%q is changed to %q", name, shown)
		}
		// through the encoder and back, in a request and in an answer
		raw, err := toWindow(map[string]any{"cmd": "x", "path": name, "paths": []string{name}, "name": &name})
		if err != nil {
			t.Fatal(err)
		}
		req, apiErr := parseRequest(string(raw))
		if apiErr != nil || req.Path != name || req.Paths[0] != name || req.Name != name {
			t.Fatalf("%q through JSON: %+v %v", name, req, apiErr)
		}
	}
	// the letter was taken away in a rename, and the mark nobody sees stayed
	for _, typed := range []string{strings.Replace(forWindow("caf\xe9.txt"), "é", "", 1), strings.Replace(forWindow("caf\xe9.txt"), "é", "e", 1)} {
		if name := fromWindow(typed); name != "caf.txt" && name != "cafe.txt" {
			t.Fatalf("%q names %q", typed, name)
		}
	}
	if shown := strings.ReplaceAll(forWindow("caf\xe9 \x80"), string(oldMark), ""); shown != "café €" {
		t.Fatal(shown)
	}
}

// What a person does to a file: with a name that is not UTF-8 it goes as with
// any other, and the file beside it that looks the same is left alone.
func TestOldNamesAreWorkedWith(t *testing.T) {
	dir := t.TempDir()
	odd := filepath.Join(dir, "caf\xe9.txt")
	if err := os.WriteFile(odd, []byte("old"), 0o600); err != nil {
		t.Skip("names here must be UTF-8")
	}
	writeTestFile(t, filepath.Join(dir, "café.txt"), "new")
	if err := os.Mkdir(filepath.Join(dir, "\xfcber"), 0o755); err != nil {
		t.Fatal(err)
	}
	ask := func(cmd string, fields map[string]any) (result any) {
		t.Helper()
		fields["cmd"], fields["id"] = cmd, 7
		line, _ := json.Marshal(fields)
		req, apiErr := parseRequest(string(line))
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		answer, apiErr := HandleContext(context.Background(), req)
		if apiErr != nil {
			t.Fatal(cmd, apiErr)
		}
		raw, err := okResponse(7, answer)
		if err != nil {
			t.Fatal(err)
		}
		var said struct{ Result any }
		if err := json.Unmarshal(raw, &said); err != nil {
			t.Fatal(err)
		}
		return said.Result
	}
	seen := map[string]string{}
	for _, one := range ask("listDir", map[string]any{"path": dir}).(map[string]any)["entries"].([]any) {
		entry := one.(map[string]any)
		seen[fromWindow(entry["name"].(string))] = entry["path"].(string)
	}
	file, folder := seen["caf\xe9.txt"], seen["\xfcber"]
	if len(seen) != 3 || file == "" || folder == "" || file == seen["café.txt"] {
		t.Fatalf("%q", seen)
	}
	if found := ask("search", map[string]any{"path": dir, "query": "caf"}).(map[string]any)["entries"].([]any); len(found) != 2 || found[0].(map[string]any)["path"] != file && found[1].(map[string]any)["path"] != file {
		t.Fatalf("%q", found)
	}
	copied := ask("copy", map[string]any{"path": file, "target": folder}).(string)
	if tree(t, dir) != "café.txt=new\ncaf\xe9.txt=old\n\xfcber/\n\xfcber/caf\xe9.txt=old" {
		t.Fatalf("%q", tree(t, dir))
	}
	renamed := ask("rename", map[string]any{"path": copied, "name": strings.TrimPrefix(file, forWindow(dir)+"/") + ".bak"}).(string)
	moved := ask("move", map[string]any{"path": renamed, "target": dir}).(string)
	if fromWindow(moved) != odd+".bak" {
		t.Fatalf("%q", moved)
	}
	ask("rename", map[string]any{"path": moved, "name": "ü.txt"})
	if got := tree(t, dir); got != "café.txt=new\ncaf\xe9.txt=old\nü.txt=old\n\xfcber/" {
		t.Fatalf("%q", got)
	}
}
