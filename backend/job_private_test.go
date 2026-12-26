// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// What a model can learn from the tools, as an independent review tried it on
// 2026-12-26.

package main

import (
	"context"
	"strings"
	"testing"
)

func TestFindDoesNotReadPasswordsOut(t *testing.T) {
	b := newJobBox(t)
	for name, words := range map[string]string{
		"passwords.txt": "Hotmail anna@example.org Blauwal77!x zebra", "Zugänge/Kennwörter.md": "zebra", "mis contraseñas.txt": "zebra",
		"2024/wifi-key/note.txt": "zebra", "PIN.txt": "zebra", "bitwarden_export.json": "zebra",
		"a.txt": "zebra\nPasswort: Blauwal77xyz", "b.txt": "zebra\npassword: hunter2", "c.txt": "zebra password: Gr$n12345678",
		"d.txt": "zebra\nWLAN-Kennwort: sonnenblume99", "e.txt": "zebra\nMy password is hunter2", "f.txt": "zebra\nKennwort\nsonnenblume99",
		"g.csv": "site,user,password\nzebra,anna,x", "h.txt": "zebra PIN: 4711",
	} {
		b.put("Documents/"+name, []byte(words), "2025-01-01")
	}
	b.put("Documents/fine.txt", []byte("The zebra crossed. Our passport office is closed"), "2025-01-01")
	answer := b.looked("files_find", `{"words":["zebra"]}`)
	if found(answer) != "fine.txt" || !strings.Contains(answer.Text, "14 documents were not looked into.") {
		t.Fatal(answer.Text)
	}
}

func TestFindCannotSpellOutAText(t *testing.T) {
	b := newJobBox(t)
	b.put("Documents/note.txt", []byte("the door says blauwal77!x-9 and 48151623, tax for Anna, well-known"), "2025-01-01")
	for word, want := range map[string]bool{
		"b": false, "bla": false, "blauwal": false, "blauwal77": false, "blauwal77!": false, "x-9": false, "9": false, "!": false,
		"4": false, "4815": false, "ta": false, "ann": false,
		"blauwal77!x-9": true, "48151623": true, "tax": true, "anna": true, "known": true, "tax for anna": true,
	} {
		answer, _ := b.tool("files_find", "Documents", nil, map[string]any{"words": []string{word}}) // one letter is refused
		if got := answer.Show != nil; got != want {
			t.Errorf("%q: %v", word, got)
		}
	}
}

func TestNoToolNamesTheAccount(t *testing.T) {
	b := newJobBox(t)
	const account = "annasaccount"
	b.write(account+"/Documents/Work/a.txt", account+"/Documents/Work/a copy.txt", account+"/Pictures/x.jpg", account+"/loose.pdf")
	b.home = b.path(account)
	t.Setenv("HOME", b.home)
	for _, open := range []string{"Documents/Work", ""} {
		here := jobHere{Folder: b.path(open)}
		s := &mcpServer{here: func() (jobHere, error) { return here, nil }}
		if said := s.instructions(); strings.Contains(said, account) || !strings.Contains(said, `"~`) {
			t.Error(said)
		}
		answers := 0
		for _, call := range [][2]string{
			{"files_look", `{}`}, {"files_look", `{"folder":"~"}`}, {"files_look", `{"folder":"~/none"}`}, {"files_look", `{"folder":"/etc"}`},
			{"files_find", `{"folder":"~","words":["jpg"]}`}, {"files_find", `{"folder":"~","words":["nothing"]}`}, {"files_space", `{"folder":"~"}`},
			{"files_rename", `{"files":["~/Pictures/x.jpg"],"pattern":"y"}`}, {"files_rename", `{"files":["~"],"pattern":"y"}`}, {"files_rename", `{"files":["none"],"pattern":"y"}`},
			{"files_sort", `{"by":"kind"}`}, {"files_sort", `{"by":"kind","folder":"~"}`}, {"files_smaller", `{"files":["~"]}`}, {"files_smaller", `{"files":["~/loose.pdf"]}`},
			{"files_trash", `{"files":["a.txt"]}`}, {"files_trash", `{"files":["~","~/loose.pdf"]}`}, {"files_trash", `{"files":["~/Documents"]}`}, {"files_trash", `{"what":["copies"],"folder":"~"}`},
		} {
			answer, err := runTool(context.Background(), here, call[0], []byte(call[1]))
			said := answer.Text
			if err != nil {
				said = err.Error()
			} else {
				answers++
			}
			if strings.Contains(said, account) {
				t.Errorf("%s %s: %s", call[0], call[1], said)
			}
		}
		if answers < 8 {
			t.Error("only", answers, "calls worked")
		}
	}
	if got := placeName("/media/STICK/Photos"); got != "STICK/Photos" {
		t.Error(got)
	}
}
