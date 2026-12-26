// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// What a model can learn from the tools, as an independent review tried it on
// 2026-12-26.

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestFindDoesNotReadPasswordsOut(t *testing.T) {
	b := newJobBox(t)
	b.readsDocuments()
	for name, words := range map[string]string{
		"passwords.txt": "Hotmail anna@example.org Blauwal77!x zebra", "Zugänge/Kennwörter.md": "zebra", "mis contraseñas.txt": "zebra",
		"2024/wifi-key/note.txt": "zebra", "PIN.txt": "zebra", "bitwarden_export.json": "zebra",
		"a.txt": "zebra\nPasswort: Blauwal77xyz", "b.txt": "zebra\npassword: hunter2", "c.txt": "zebra password: Gr$n12345678",
		"d.txt": "zebra\nWLAN-Kennwort: sonnenblume99", "e.txt": "zebra\nMy password is hunter2", "f.txt": "zebra\nKennwort\nsonnenblume99",
		"g.csv": "site,user,password\nzebra,anna,x", "h.txt": "zebra PIN: 4711",
		"pw.txt": "zebra", "PW-Liste.txt": "zebra", "pin2024.txt": "zebra", "codes.txt": "zebra", "Zugang.txt": "zebra", "accounts.txt": "zebra",
		"logindaten.txt": "zebra", "hasel.txt": "zebra", "паролей.txt": "zebra", "पासवर्ड.txt": "zebra", "Zugangscode.txt": "zebra",
		"i.txt": "zebra\npw: hunter2zz", "j.txt": "zebra\npwd = hunter2zz", "k.txt": "zebra\nMy PIN is 48213377", "l.txt": "zebra\nPIN 48213377",
		"m.txt": "user anna zebra\npass: hunter2zz", "n.md": "| Dienst | Passwort |\n|---|---|\n| zebra | hunter2zz |",
		"o.txt": "The password for the wifi in the holiday house near the zebra is hunter2zz", "p.txt": "zebra\nRecovery codes\nhunter2zz",
		"q.txt": "zebra\nBitLocker recovery key: hunter2zz",
	} {
		b.put("Documents/"+name, []byte(words), "2025-01-01")
	}
	run := func(words string) string { return "<w:p><w:r><w:t>" + words + "</w:t></w:r></w:p>" }
	b.put("Documents/r.docx", zipOf(t, "word/document.xml", []byte("<w:d>"+run("zebra")+run("Passwort")+run("hunterzz")+"</w:d>")), "2025-01-01")
	b.put("Documents/s.docx", zipOf(t, "word/document.xml", []byte("<w:d><w:tbl><w:tr><w:tc>"+run("zebra")+"</w:tc><w:tc>"+run("Passwort")+
		"</w:tc></w:tr><w:tr><w:tc>"+run("Bank")+"</w:tc><w:tc>"+run("hunterzz")+"</w:tc></w:tr></w:tbl></w:d>")), "2025-01-01")
	b.put("Documents/fine.txt", []byte("The zebra crossed. Our passport office is closed"), "2025-01-01")
	answer := b.looked("files_find", `{"words":["zebra"],"inside":true}`)
	if found(answer) != "fine.txt" || !strings.Contains(answer.Text, "36 documents were not looked into.") {
		t.Fatal(answer.Text)
	}
}

func TestFindCannotSpellOutAText(t *testing.T) {
	b := newJobBox(t)
	b.readsDocuments()
	b.put("Documents/note.txt", []byte("the door says blauwal77!x-9 and 48151623, tax for Anna, well-known"), "2025-01-01")
	for word, want := range map[string]bool{
		"b": false, "bla": false, "blauwal": false, "blauwal77": false, "blauwal77!": false, "x-9": false, "9": false, "!": false,
		"4": false, "4815": false, "ta": false, "ann": false,
		"blauwal77!x-9": true, "48151623": true, "tax": true, "anna": true, "known": true, "tax for anna": true,
	} {
		answer, _ := b.tool("files_find", "Documents", nil, map[string]any{"words": []string{word}, "inside": true}) // one letter is refused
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
			{"files_find", `{"folder":"~","words":["jpg"]}`}, {"files_find", `{"folder":"~","words":["nothing"]}`}, {"files_find", `{"folder":"~","words":["x"],"inside":true}`}, {"files_space", `{"folder":"~"}`},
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
			// everything that is sent, not only what is meant to be read
			whole, _ := json.Marshal(structured(answer))
			if said += string(whole); strings.Contains(said, account) {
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

// What is told of a file is enough to open it again, without the account's name.
func TestPlacesLeadBackToTheirFiles(t *testing.T) {
	b := newJobBox(t)
	b.write("Documents/a.txt", "Documents/..b/c.txt")
	for _, name := range []string{"Documents/a.txt", "Documents/..b/c.txt", "Documents"} {
		if place := placeName(b.path(name)); place != "~/"+name || fromPlace(place) != b.path(name) {
			t.Error(name, place, fromPlace(place))
		}
	}
	if fromPlace("~") != b.home || fromPlace(b.path("Documents/a.txt")) != b.path("Documents/a.txt") {
		t.Error("the home folder and a whole path stand as they are")
	}
	for _, place := range []string{"", "STICK/none.txt", "../etc/passwd", "a/../../b"} {
		if got := fromPlace(place); got != "" {
			t.Errorf("%q leads to %q", place, got)
		}
	}
	if code, out := b.ask("", "open", "~/none.txt"); code == 0 {
		t.Error(out)
	}
}

// An error is an answer too: none may hold the account's name or a whole path.
func TestErrorsKeepTheAccountOut(t *testing.T) {
	b := newJobBox(t)
	b.write("d/a.txt")
	home := realHome()
	for _, name := range []string{home + "/d/none.txt", home, b.path("d") + "/../../x"} {
		_, err := runTool(context.Background(), jobHere{Folder: b.path("d")}, "files_rename", json.RawMessage(fmt.Sprintf(`{"pattern":"x","files":[%q]}`, name)))
		if err != nil && strings.Contains(err.Error(), home) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, own := range ownDrives() {
		if shownName(own) != "your drives" || placeName(own) != "your drives" || jobRoot(own) != "" || jobRoot(own+"/STICK") != own {
			t.Errorf("%s is told as %q and %q", own, shownName(own), placeName(own))
		}
		if said := nameless(fmt.Errorf("open %s/STICK/a: no", own)).Error(); said != "open your drives/STICK/a: no" {
			t.Error(said)
		}
	}
}

// The question fits the bubble whole, and says for whom the yes counts.
func TestDocumentsQuestionIsWhole(t *testing.T) {
	newJobBox(t)
	answer, err := askDocuments(jobHere{})
	if err != nil {
		t.Fatal(err)
	}
	note := planView(answer.Plan)["note"].(string)
	for _, want := range answer.Plan.Notes {
		if !strings.Contains(note, want+".") {
			t.Errorf("%q is not in %q", want, note)
		}
	}
}
