// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// What a model can learn from the tools, as an independent review tried it on
// 2026-12-26.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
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
	if got := placeName("/media/STICK/Photos"); got != "/media/STICK/Photos" {
		t.Error(got)
	}
}

// What is told of a file is enough to open it again, without the account's name.
func TestPlacesLeadBackToTheirFiles(t *testing.T) {
	b := newJobBox(t)
	b.write("Documents/a.txt", "Documents/..b/c.txt")
	leads := func(place string) string {
		path, _ := (jobHere{}).jobFile("", place)
		return path
	}
	for _, name := range []string{"Documents/a.txt", "Documents/..b/c.txt", "Documents"} {
		if place := placeName(b.path(name)); place != "~/"+name || leads(place) != b.path(name) {
			t.Error(name, place, leads(place))
		}
	}
	if leads("~") != b.home || leads(b.path("Documents/a.txt")) != b.path("Documents/a.txt") {
		t.Error("the home folder and a whole path stand as they are")
	}
	for _, place := range []string{"", "STICK/none.txt", "../etc/passwd", "a/../../b", "~/../../etc/passwd"} {
		if got := leads(place); got != "" {
			t.Errorf("%q leads to %q", place, got)
		}
	}
	if code, out := b.ask("", "open", "~/none.txt"); code == 0 {
		t.Error(out)
	}
}

// sameNames is a computer where one name is everywhere: a stick, the folder on it,
// two more drives, the home folder, and a folder called like each of them.
func (b *jobBox) sameNames(drives string) (folders []string) {
	drivesAt = drives
	b.t.Cleanup(func() { drivesAt = "/" })
	own := filepath.Join(drives, "mnt/OTHER")
	if mine := ownDrives(); len(mine) > 0 {
		own = mine[0]
	}
	for _, top := range []string{b.home, b.path("Pictures"), own, own + "/STICK", drives + "/media", drives + "/mnt", drives + "/mnt/data", drives + "/mnt/" + filepath.Base(own)} {
		for _, below := range []string{"Photos", "Photos/Photos", "Photos/Sea"} {
			folders = append(folders, filepath.Join(top, below))
		}
	}
	folders = append(folders, b.home, own+"/STICK", b.path("STICK/Photos"), b.path("data/Photos"), b.path("Sea"),
		own+"/STICK/~", own+"/STICK/home/~", own+"/STICK/home/"+filepath.Base(own), b.path("~"))
	for i, folder := range folders {
		for _, name := range []string{"beach.jpg", "beach (1).jpg", "cliff.jpg"} {
			path := filepath.Join(folder, name)
			if err := errors.Join(os.MkdirAll(folder, 0o755), os.WriteFile(path, fmt.Appendf(nil, "%d", i), 0o644), os.Chtimes(path, time.Time{}, time.Now().Add(-time.Hour))); err != nil {
				b.t.Fatal(err)
			}
		}
	}
	return folders
}

// Every name a model is told means one place, and leads back to it: whichever
// folder is open, whichever the tool worked in, and however alike they are called.
func TestToldNamesAreTakenBack(t *testing.T) {
	drives, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	quoted := regexp.MustCompile(`"([^"]*)"`)
	b := newJobBox(t)
	folders := b.sameNames(drives)
	names := 0
	for i := 0; i < len(folders); i += 3 {
		open := folders[i]
		here := jobHere{Folder: open, Window: windowToken}
		call := func(tool, args, folder string) jobAnswer {
			t.Helper()
			answer, err := runTool(context.Background(), here, tool, json.RawMessage(fmt.Sprintf(args, folder)))
			if err != nil {
				t.Fatalf("%s in %q with %q open: %v", tool, folder, open, err)
			}
			return answer
		}
		told := map[[2]string]bool{}
		leads := func(from, name, want string) {
			t.Helper()
			names++
			if told[[2]string{name, want}] {
				return
			}
			told[[2]string{name, want}] = true
			name = strings.TrimSuffix(name, "/")
			// whatever folder the model adds: the same place, or none and both told
			for _, other := range folders {
				got, err := here.jobFile(other, name)
				switch {
				case err == nil && got == want:
				case err != nil && isFolder(want) && !strings.Contains(name, "/"):
				case err != nil && strings.HasPrefix(name, "~/") && strings.Contains(err.Error(), strconv.Quote("~/."+name[1:])):
					if got, err := here.jobFile(other, "~/."+name[1:]); got != want {
						t.Errorf("%q leads to %q, %v", "~/."+name[1:], got, err)
					}
				case strings.HasPrefix(name, "/") || strings.HasPrefix(name, "~") || err == nil || !strings.Contains(err.Error(), " can mean ") || !strings.Contains(err.Error(), strconv.Quote(here.place(other, want))):
					t.Errorf("%s with %q open and %q asked for: the name %q of %q leads to %q, %v", from, open, other, name, want, got, err)
				}
			}
			for _, own := range ownDrives() {
				if strings.Contains(name, "/"+filepath.Base(own)) {
					t.Errorf("%s with %q open tells the account's name: %q", from, open, name)
				}
			}
			if got, err := here.jobFile(open, name); got != want {
				t.Errorf("%s with %q open: the name %q of %q leads to %q, %v", from, open, name, want, got, err)
			}
			if isFolder(want) {
				if got, _, err := here.folder(name); err != nil || got != want {
					t.Errorf("%s with %q open: the folder %q of %q leads to %q, %v", from, open, name, want, got, err)
				}
			}
		}
		chosen := []string{open + "/beach.jpg", folders[1] + "/cliff.jpg", folders[7] + "/cliff.jpg"}
		said := (&mcpServer{here: func() (jobHere, error) { return jobHere{Folder: open, Chosen: chosen}, nil }}).instructions()
		for i, name := range quoted.FindAllStringSubmatch(said[strings.Index(said, "Open folder"):], -1) {
			leads("the instructions", name[1], append([]string{open}, chosen...)[i])
		}
		for _, dir := range folders {
			arg := here.place(dir, dir)
			for _, tool := range []string{"files_look", "files_space"} {
				lines := strings.Split(call(tool, `{"folder":%q}`, arg).Text, "\n")
				for _, line := range lines {
					if head := quoted.FindStringSubmatch(line); head != nil && !strings.Contains(line, "files_trash") {
						leads(tool, head[1], dir)
						continue
					}
					name, _, _ := strings.Cut(line, ", ")
					if tool == "files_space" {
						_, name, _ = strings.Cut(line, "  ")
					}
					if base := filepath.Base(name); name != "" && !strings.HasPrefix(line, "Hidden") && isThere(filepath.Join(dir, base)) {
						leads(tool, name, filepath.Join(dir, base))
					}
				}
			}
			answer := call("files_find", `{"words":["beach"],"folder":%q}`, arg)
			lines := strings.Split(answer.Text, "\n")
			leads("files_find", quoted.FindStringSubmatch(lines[0])[1], dir)
			for i, item := range answer.Show.Items {
				name, _, _ := strings.Cut(lines[i+1], ", ")
				path, _ := (jobHere{}).jobFile("", item.Target) // as "ask open" reads it
				leads("files_find", name, path)
				if (jobHere{}).place("", path) != item.Target || !within(path, dir) {
					t.Errorf("%q is shown as %q", path, item.Target)
				}
			}
			for tool, args := range map[string]string{"files_rename": `{"folder":%q,"pattern":"Trip {n}"}`, "files_sort": `{"folder":%q,"by":"year"}`, "files_trash": ""} {
				if tool == "files_trash" {
					at := strings.TrimSuffix(here.place(dir, dir+"/beach.jpg"), "/beach.jpg")
					args = strings.ReplaceAll(`{"folder":%q,"files":["DIR/beach.jpg"]}`, "DIR", at)
					if isFolder(dir + "/Photos") {
						args = strings.ReplaceAll(`{"folder":%q,"files":["DIR/beach.jpg","DIR/Photos"]}`, "DIR", at)
					}
				}
				answer := call(tool, args, arg)
				i := 0
				for _, line := range strings.Split(answer.Text, "\n") {
					if _, name, ok := strings.Cut(line, "Note: "+theseAreIn); ok {
						leads(tool, quoted.FindStringSubmatch(name)[1], dir)
					}
					name, to, ok := strings.Cut(line, " -> ")
					if !ok {
						continue
					}
					c := answer.Plan.Changes[i]
					i++
					if c.Path != "" {
						leads(tool, name, c.Path)
					}
					// where it goes is a name of its own as well, or means nothing yet
					if c.Do == jobRename || c.Do == jobMove {
						if got, _ := here.jobFile(open, to); got != "" || here.place(dir, c.To) != to {
							t.Errorf("%s: %q goes to %q, which now leads to %q", tool, c.Path, to, got)
						}
					}
				}
			}
		}
	}
	if names < 1500 {
		t.Error("only", names, "names were told")
	}
}

// Ryoni takes the account's name out of the person's words, and Ryofiles alone
// says what the "~" in its place means. Two that fit are refused, both named. A
// Ryoni up to 0.6.22 puts the name in again without a look: never another file.
func TestCleanedPlacesMeanOnePlace(t *testing.T) {
	if len(ownDrives()) == 0 {
		t.Skip("no account name here")
	}
	me := filepath.Base(ownDrives()[0])
	above := `(/(?:home|media|mnt|users|mail)/)`
	named, taken := regexp.MustCompile(`(?i)`+above+regexp.QuoteMeta(me)+`(?:@[\w-]+)?(/|"|$)`), regexp.MustCompile(`(?i)`+above+`~(/|"|$)`)
	clean := func(text string) string {
		for range 3 { // two in a row share a slash
			text = named.ReplaceAllString(text, "${1}~${2}")
		}
		return text
	}
	turned := func(name string) string { return taken.ReplaceAllString(name, "${1}"+me+"${2}") }
	bare := regexp.MustCompile(`(?i)["(](?:(?:home|media|mnt|users|mail)/)?` + regexp.QuoteMeta(me) + `["/),]`)
	for _, beside := range []bool{false, true} {
		drives, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		b := newJobBox(t)
		drivesAt = drives
		t.Cleanup(func() { drivesAt = "/" })
		folders := []string{"run/media/" + me + "/STICK", "run/media/" + me + "/STICK/home/" + me, "run/media/" + me + "/home/" + me, "run/media/" + me + "/" + me,
			"run/media/" + me + "/~", "mnt/" + me, "mnt/" + me + "/" + me, "mnt/disk/home/" + me, "mnt/disk/users/" + strings.ToUpper(me), "mnt/disk/Home/" + me + "@pc", "mnt/disk/home/" + me + "2", "media/OLD/mail/" + me,
			"media/OLD/home/" + me}
		if beside {
			for _, folder := range []string{"mnt/~", "mnt/disk/home/~", "mnt/disk/users/~", "mnt/disk/Home/~@pc", "run/media/" + me + "/home/~", "media/OLD/mail/" + me + "@pc", "media/OLD/mail/~"} {
				folders = append(folders, folder)
			}
		}
		for i, folder := range folders {
			folders[i] = filepath.Join(drives, folder)
		}
		folders = append(folders, b.path("Documents"), b.path("Documents/~"), b.path("Documents/"+me), b.path("Documents/home/"+me))
		refused := 0
		for _, folder := range folders {
			for _, name := range []string{"plan.txt", "Trip/plan.txt"} {
				path := filepath.Join(folder, name)
				if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(path), 0o644)); err != nil {
					t.Fatal(err)
				}
			}
		}
		check := func(what, name, want string, must bool) {
			t.Helper()
			got, err := (jobHere{}).jobFile("", name)
			switch {
			case err == nil && got == want:
			case must || err == nil || !strings.Contains(err.Error(), " can mean two places ") && (!strings.Contains(err.Error(), " can mean ") || !strings.Contains(err.Error(), strconv.Quote(placeName(want)))):
				t.Errorf("%s: %q of %q leads to %q, %v", what, name, want, got, err)
			default:
				refused++
			}
		}
		for _, folder := range folders {
			path := folder + "/Trip/plan.txt"
			name := placeName(path)
			check("told", name, path, true)
			real := strings.Contains(path, "/~")
			if clean(name) != name && !strings.HasPrefix(name, "~/") {
				t.Errorf("%q is told as %q", path, name)
			}
			check("told, through an older Ryoni", turned(name), path, false)
			check("typed", clean(path), path, !beside && !real)
			check("typed, through an older Ryoni", turned(clean(path)), path, !beside && !real && !strings.Contains(path, strings.ToUpper(me)) && !strings.Contains(path, "@"))
			// the end of such a place, in the open folder or on a drive
			stick := filepath.Join(drives, "run/media", me, "STICK")
			if below := strings.TrimPrefix(path, stick+"/"); below != path {
				for _, name := range []string{"STICK/" + below, "x/" + below} {
					want, open := filepath.Join(stick, strings.TrimPrefix(name, "STICK/")), ""
					if err := errors.Join(os.MkdirAll(filepath.Dir(want), 0o755), os.WriteFile(want, nil, 0o644)); err != nil {
						t.Fatal(err)
					}
					if name[0] == 'x' {
						open = stick
					}
					here := jobHere{Folder: open}
					if got, err := here.jobFile(here.open(), clean(name)); got != want {
						t.Errorf("%q of %q leads to %q, %v", clean(name), want, got, err)
					}
					if got, _, err := (jobHere{Folder: open}).folder(filepath.Dir(clean(name))); got != filepath.Dir(want) {
						t.Errorf("the folder of %q leads to %q, %v", clean(name), got, err)
					}
				}
			}
			// what is told with that folder open, and with the one above
			for _, open := range []string{folder, filepath.Dir(folder)} {
				if jobRoot(open) == "" {
					continue
				}
				here := jobHere{Folder: open, Window: windowToken}
				texts := []string{(&mcpServer{here: func() (jobHere, error) { return here, nil }}).instructions()}
				for tool, args := range map[string]string{"files_look": `{}`, "files_find": `{"words":["plan"]}`, "files_space": `{}`, "files_rename": `{"pattern":"x {n}"}`} {
					if answer, err := runTool(context.Background(), here, tool, json.RawMessage(args)); err == nil {
						texts = append(texts, answer.Text)
					}
				}
				for _, text := range texts {
					for _, line := range strings.Split(text, "\n") {
						if !strings.Contains(line, "~/Documents") && (clean(line) != line || bare.MatchString(line)) {
							t.Errorf("with %q open: %s", open, line)
						}
					}
				}
			}
		}
		// the account's name twice, in other capitals: no name for either
		other := filepath.Join(drives, "media/OLD/home", strings.ToUpper(me), "Trip/plan.txt")
		if err := errors.Join(os.MkdirAll(filepath.Dir(other), 0o755), os.WriteFile(other, nil, 0o644)); err != nil {
			t.Fatal(err)
		}
		check("told, beside the same in other capitals", placeName(other), other, false)
		check("told, beside the same in other capitals", placeName(filepath.Join(drives, "media/OLD/home", me, "Trip/plan.txt")), filepath.Join(drives, "media/OLD/home", me, "Trip/plan.txt"), false)
		if beside && refused == 0 {
			t.Error("no name fitted two places")
		}
	}
}

// Ryoni takes the account's name out of "Mail/NAME CV.pdf" as well, where a letter,
// a digit or an ending does not go on with it. The file is found by what is left.
func TestNamesThatBeginWithTheAccount(t *testing.T) {
	if len(ownDrives()) == 0 {
		t.Skip("no account name here")
	}
	drives, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b := newJobBox(t)
	drivesAt = drives
	t.Cleanup(func() { drivesAt = "/" })
	me := filepath.Base(ownDrives()[0])
	big := strings.ToUpper(me[:1]) + me[1:]
	gone := regexp.MustCompile(`(?i)(/(?:home|media|mnt|users|mail)/)` + regexp.QuoteMeta(me) + `(?:@[\w-]+(?:\.[\w-]+)*)?([^\w.-]|$)`)
	clean := func(text string) string { return gone.ReplaceAllString(text, "${1}~${2}") }
	write := func(path string) {
		t.Helper()
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, nil, 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	folders := []string{filepath.Join(drives, "mnt/data/Mail"), filepath.Join(drives, "run/media", me, "STICK/Home"), b.path("My Files/Mail")}
	names := []string{big + " CV.pdf", big + ", 2.txt", big + "'s list.txt", big + " old/a.txt", big + ".pdf", big + "2.pdf", "~2.pdf", big + "-x.txt", "~$x.docx", "CV " + big + ".pdf"}
	for _, folder := range folders {
		for _, name := range names {
			write(filepath.Join(folder, name))
		}
	}
	for _, folder := range folders {
		for _, name := range names {
			path := filepath.Join(folder, name)
			told := placeName(path)
			if clean(told) != told && !strings.HasPrefix(told, "~/") {
				t.Errorf("%q is told as %q", path, told)
			}
			for _, said := range []string{told, clean(told), clean(path)} {
				for _, dir := range []string{b.home, folder, folders[0]} {
					got, err := (jobHere{}).jobFile(dir, said)
					if got != path {
						t.Errorf("%q of %q leads to %q, %v", said, path, got, err)
					}
				}
			}
		}
	}
	// more that fit, one of them really called "~ CV.pdf": never another file
	for _, folder := range folders {
		more := []string{big + " CV.pdf", big + "@work CV.pdf", "~ CV.pdf"}
		for _, name := range more[1:] {
			write(filepath.Join(folder, name))
		}
		for _, name := range more {
			path := filepath.Join(folder, name)
			if got, err := (jobHere{}).jobFile("", clean(path)); got != "" || !strings.Contains(err.Error(), " can mean ") {
				t.Errorf("%q of %q leads to %q, %v", clean(path), path, got, err)
			}
			if got, err := (jobHere{}).jobFile("", placeName(path)); got != path && !strings.HasPrefix(path, b.home) || got != path && got != "" {
				t.Errorf("%q of %q leads to %q, %v", placeName(path), path, got, err)
			}
		}
		// the account's own is gone: what is left only looks like it, and is not taken
		if err := os.Remove(filepath.Join(folder, more[0])); err != nil {
			t.Fatal(err)
		}
		own, twin := clean(filepath.Join(folder, more[0])), filepath.Join(folder, more[2])
		for range 2 {
			got, err := (jobHere{}).jobFile("", own)
			if got != "" || err == nil || !strings.Contains(err.Error(), "there is no file called") || isThere(twin) != strings.Contains(err.Error(), "/./~ CV.pdf\" is another file") {
				t.Errorf("%q, which is gone, leads to %q, %v", own, got, err)
			}
			if got, err := (jobHere{}).jobFile("", placeName(twin)); isThere(twin) && got != twin {
				t.Errorf("%q leads to %q, %v", placeName(twin), got, err)
			}
			_ = os.Remove(twin)
		}
	}
}

// Models put "./" and spare slashes into a told name. Without a folder really
// called "~" that is the same file or none, never another.
func TestDotsAndSlashesInAToldName(t *testing.T) {
	if len(ownDrives()) == 0 {
		t.Skip("no account name here")
	}
	drives, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b := newJobBox(t)
	drivesAt = drives
	t.Cleanup(func() { drivesAt = "/" })
	me := filepath.Base(ownDrives()[0])
	stick := filepath.Join(drives, "run/media", me, "STICK")
	folders := []string{b.home, b.path(me), stick, stick + "/" + me, stick + "/home/" + me, filepath.Join(drives, "mnt", me), filepath.Join(drives, "mnt/data"), filepath.Join(drives, "mnt/data", me)}
	var files []string
	for _, folder := range folders {
		for _, name := range []string{"plan.txt", "Music/plan.txt"} {
			path := filepath.Join(folder, name)
			if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, nil, 0o644)); err != nil {
				t.Fatal(err)
			}
			files = append(files, path)
		}
	}
	same := 0
	for _, open := range append(folders, filepath.Join(drives, "mnt"), filepath.Dir(stick)) {
		here := jobHere{Folder: open}
		for _, path := range files {
			told := here.place(open, path)
			ways := []string{"./" + told, "././" + told, ".//" + told, "/" + told, "./" + strings.ReplaceAll(told, "/", "//"), strings.ReplaceAll(told, "/", "//"), strings.ReplaceAll(told, "/", "/./")}
			for i := range told {
				if told[i] == '/' {
					ways = append(ways, told[:i]+"/"+told[i:], told[:i]+"/."+told[i:])
				}
			}
			for _, way := range ways {
				for _, folder := range folders {
					if got, err := here.jobFile(folder, way); got != "" && got != path {
						t.Errorf("%q for %q in %q leads to %q", way, told, folder, got)
					} else if err == nil {
						same++
					}
				}
				if got := here.foldersCalled(filepath.Dir(way)); len(got) > 0 && !slices.Contains(got, filepath.Dir(path)) {
					t.Errorf("the folder of %q for %q leads to %q", way, told, got)
				}
			}
		}
	}
	if same == 0 {
		t.Error("no way leads anywhere")
	}
}

// "~/a.txt" is in the home folder. Beside a folder with one called "~", or with
// the account's own, it can be the end of a place there: then both are named.
func TestHomeOrTheEndOfAPlace(t *testing.T) {
	if len(ownDrives()) == 0 {
		t.Skip("no account name here")
	}
	drives, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b := newJobBox(t)
	drivesAt = drives
	t.Cleanup(func() { drivesAt = "/" })
	me := filepath.Base(ownDrives()[0])
	at := filepath.Join(drives, "run/media", me)
	for _, folder := range []string{b.home, b.path("~"), b.path("d"), at + "/STICK", at + "/STICK/~", at + "/home/" + me, at + "/PLAIN"} {
		for _, name := range []string{"a.txt", "Trip/b.txt"} {
			path := filepath.Join(folder, name)
			if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, nil, 0o644)); err != nil {
				t.Fatal(err)
			}
		}
	}
	b.write("only.txt")
	answer, err := runTool(context.Background(), jobHere{Folder: b.home}, "files_look", json.RawMessage(`{"folder":"~/./Trip"}`))
	if err != nil || !strings.HasPrefix(answer.Text, `"~/./Trip": `) {
		t.Error(answer.Text, err)
	}
	// a chosen file is a real path and no name: gone, it is not the account's one
	gone, mine := filepath.Join(drives, "mnt/~/a.txt"), filepath.Join(drives, "mnt", me, "a.txt")
	if err := errors.Join(os.MkdirAll(filepath.Dir(gone), 0o755), os.MkdirAll(filepath.Dir(mine), 0o755), os.WriteFile(mine, nil, 0o644)); err != nil {
		t.Fatal(err)
	}
	if paths, err := (jobHere{Folder: filepath.Dir(gone), Chosen: []string{gone}}).files(filepath.Dir(gone), "", nil); len(paths) != 1 || paths[0] != gone {
		t.Error(paths, err)
	}
	for _, c := range []struct{ open, dir, other string }{
		{at + "/STICK", at + "/STICK", at + "/STICK/~"}, {b.path("d"), at + "/STICK", at + "/STICK/~"}, {at + "/STICK", b.path("d"), at + "/STICK/~"},
		{b.path("d"), at + "/home", at + "/home/" + me}, {b.home, b.home, b.path("~")}, {b.path("d"), b.home, b.path("~")},
		{at + "/home/" + me, at + "/home/" + me, at + "/home/" + me}, {at + "/home/" + me + "/Trip", b.path("d"), at + "/home/" + me},
		{at + "/PLAIN", at + "/PLAIN", ""}, {b.path("d"), b.path("d"), ""},
	} {
		here := jobHere{Folder: c.open}
		for _, name := range []string{"a.txt", "Trip/b.txt"} {
			got, err := here.jobFile(c.dir, "~/"+name)
			if c.other == "" && got != b.path(name) || c.other != "" && (err == nil || !strings.Contains(err.Error(), strconv.Quote("~/./"+name)+" or "+strconv.Quote(placeName(filepath.Join(c.other, name))))) {
				t.Errorf("%+v: ~/%s leads to %q, %v", c, name, got, err)
			}
			for _, path := range []string{b.path(name), filepath.Join(c.other, name)} {
				if told := here.place(c.dir, path); c.other != "" {
					if got, err := here.jobFile(c.dir, told); got != path {
						t.Errorf("%+v: %q is told as %q, which leads to %q, %v", c, path, told, got, err)
					}
				}
			}
		}
		// Ryoni up to 0.6.22 writes the home folder out
		if got, err := here.jobFile(c.dir, b.path("a.txt")); (err != nil) != (c.other != "") {
			t.Errorf("%+v: %q, %v", c, got, err)
		}
		if got, err := here.jobFile(c.dir, realHome()+"/./a.txt"); got != b.path("a.txt") {
			t.Errorf("%+v: %q, %v", c, got, err)
		}
		// on a drive the one that was meant may be gone
		if got, err := here.jobFile(c.dir, "~/only.txt"); got != b.path("only.txt") && !(got == "" && strings.HasPrefix(c.other, drives) && strings.Contains(err.Error(), `"~/./only.txt"`)) || got != "" && strings.HasPrefix(c.other, drives) {
			t.Errorf("%+v: %q, %v", c, got, err)
		}
		if got, _, err := here.folder("~/Trip"); c.open != c.dir && c.dir != b.path("d") || c.other == "" || c.other != "" && err != nil && strings.Contains(err.Error(), `"~/./Trip"`) {
			continue
		} else {
			t.Errorf("%+v: the folder ~/Trip leads to %q, %v", c, got, err)
		}
	}
	// "NAME" beside "NAME@pc": each has a name of its own
	old := filepath.Join(drives, "mnt/disk/home", me)
	for _, folder := range []string{at + "@pc/STICK", old, old + "@pc"} {
		if err := errors.Join(os.MkdirAll(folder, 0o755), os.WriteFile(folder+"/a.txt", nil, 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	// but the drives of another account have none, and may still be the ones that were meant
	if got, err := (jobHere{}).jobFile("", drives+"/run/media/~/STICK/a.txt"); err == nil || !strings.HasSuffix(nameless(err).Error(), `/run/media/~/./STICK/a.txt" or a place outside the home folder and drives. Say which one, written like that`) {
		t.Error(got, err)
	}
	for path, name := range map[string]string{at + "/STICK/a.txt": "/run/media/~/./STICK/a.txt", old + "/a.txt": "/mnt/disk/home/~/./a.txt", old + "@pc/a.txt": "/mnt/disk/home/~@pc/a.txt"} {
		if got, err := (jobHere{}).jobFile("", placeName(path)); placeName(path) != drives+name || got != path {
			t.Errorf("%q is told as %q, which leads to %q, %v", path, placeName(path), got, err)
		}
	}
}

// A file named together with a folder is in that folder and nowhere else. If it is
// not there, one that is called the same anywhere else is never taken.
func TestAFileIsOnlyInItsFolder(t *testing.T) {
	drives, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b := newJobBox(t)
	drivesAt = drives
	t.Cleanup(func() { drivesAt = "/" })
	own := filepath.Join(drives, "mnt/OTHER")
	if mine := ownDrives(); len(mine) > 0 {
		own = mine[0]
	}
	folders := []string{b.home, b.path("Trip"), b.path("Pictures"), own + "/STICK", own + "/home/" + filepath.Base(own), drives + "/mnt/disk"}
	photo := bytes.Repeat([]byte("x"), 3<<20)
	names := []string{"notes.txt", "photo.jpg"}
	for _, folder := range folders {
		for _, name := range append([]string{"other.txt"}, names...) {
			if err := errors.Join(os.MkdirAll(folder, 0o755), os.WriteFile(filepath.Join(folder, name), photo, 0o644)); err != nil {
				t.Fatal(err)
			}
		}
	}
	asks := map[string]string{"files_trash": `"files":[%q]`, "files_smaller": `"files":[%q],"to_mb":1`, "files_sort": `"files":[%q],"by":"kind"`, "files_rename": `"files":[%q],"pattern":"x"`}
	for _, folder := range folders {
		for _, name := range names { // only here it is gone
			if err := os.Remove(filepath.Join(folder, name)); err != nil {
				t.Fatal(err)
			}
		}
		for _, open := range folders {
			here := jobHere{Folder: open, Chosen: []string{filepath.Join(open, "notes.txt")}}
			for _, name := range names {
				for tool, args := range asks {
					// "STICK/": nor on a drive that the name starts with
					calls := []string{fmt.Sprintf(args, name), fmt.Sprintf(args, "./"+name), fmt.Sprintf(args, here.place(folder, folder)+"/"+name), fmt.Sprintf(args, "STICK/"+name)}
					switch tool {
					case "files_rename":
						calls = append(calls, fmt.Sprintf(`"names":[{"file":%q,"name":"x"}]`, name), fmt.Sprintf(`"names":[{"file":%q,"name":"x"}]`, "STICK/"+name))
					case "files_sort":
						calls = append(calls, fmt.Sprintf(`"groups":[{"folder":"G","files":[%q]}]`, name))
					}
					for _, call := range calls {
						call = fmt.Sprintf(`{"folder":%q,%s}`, here.place(folder, folder), call)
						answer, err := runTool(context.Background(), here, tool, json.RawMessage(call))
						if err == nil {
							t.Errorf("%s %s with %q open: %s", tool, call, open, answer.Text)
						} else if other := filepath.Join(open, name); open != folder && !strings.Contains(call, "/"+name) && !strings.Contains(err.Error(), strconv.Quote(here.place(folder, other))+" is another file") {
							t.Errorf("%s %s with %q open does not say what is there: %v", tool, call, open, err)
						}
					}
				}
			}
		}
		for _, name := range names {
			if err := os.WriteFile(filepath.Join(folder, name), photo, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// "Photos/a.jpg" is on the drive Photos only while the open folder has no Photos,
// and "Photos/2024" is that folder on the drive no sooner.
func TestAWayBeginsInTheOpenFolder(t *testing.T) {
	drives, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b := newJobBox(t)
	drivesAt = drives
	t.Cleanup(func() { drivesAt = "/" })
	stick := drives + "/mnt/Photos"
	if err := errors.Join(os.MkdirAll(stick+"/2024", 0o755), os.WriteFile(stick+"/a.jpg", nil, 0o644), os.WriteFile(stick+"/2024/b.jpg", nil, 0o644)); err != nil {
		t.Fatal(err)
	}
	here := jobHere{Folder: b.home}
	for _, c := range []struct{ has, file, folder string }{
		{"", stick + "/a.jpg", stick + "/2024"},
		{"Photos/other.jpg", "", ""},
		{"photos.txt", stick + "/a.jpg", stick + "/2024"},
	} {
		if err := os.RemoveAll(b.path("Photos")); err != nil {
			t.Fatal(err)
		}
		if c.has != "" {
			b.write(c.has)
		}
		for _, dot := range []string{"", "./"} {
			if path, err := here.jobFile(b.home, dot+"Photos/a.jpg"); path != c.file {
				t.Errorf("with %q at home the file is %q, %v", c.has, path, err)
			}
			if path, _, err := here.folder(dot + "Photos/2024"); path != c.folder {
				t.Errorf("with %q at home the folder is %q, %v", c.has, path, err)
			}
		}
	}
}

// "." is the folder itself. As a file it would take everything the person has open,
// so it is one of no folder, in every tool that changes something.
func TestADotIsNoFile(t *testing.T) {
	b := newJobBox(t)
	b.write("Trip/a.jpg", "Trip/...", "Trip/Sub/b.jpg", "Other/c.jpg")
	asks := map[string]string{
		"files_trash":   `"files":[%q]`,
		"files_smaller": `"to_mb":1,"files":[%q]`,
		"files_sort":    `"groups":[{"folder":"G","files":[%q]}]`,
		"files_rename":  `"names":[{"file":%q,"name":"x"}]`,
	}
	here := jobHere{Folder: b.path("Trip")}
	for _, name := range []string{"", ".", "./", "./.", ".//", ".//./", "..", "../", "./..", "Sub/.."} {
		for tool, args := range asks {
			for _, folder := range []string{"", `"folder":"~/Trip",`, `"folder":"~/Other",`, `"folder":".",`} {
				call := "{" + folder + fmt.Sprintf(args, name) + "}"
				answer, err := runTool(t.Context(), here, tool, json.RawMessage(call))
				if err == nil || !strings.Contains(err.Error(), "there is no file called") || strings.Contains(err.Error(), "another file") {
					t.Errorf("%s %s: %v, %v", tool, call, answer, err)
				}
			}
		}
	}
	for name, want := range map[string]string{"...": "Trip/...", "./...": "Trip/...", "Sub": "Trip/Sub", "./Sub/": "Trip/Sub"} {
		if path, err := here.jobFile(here.Folder, name); path != b.path(want) {
			t.Errorf("%q is %q, %v", name, path, err)
		}
	}
}

// A name that nobody told and that fits two places is refused, and the answer
// has a name for each that is taken.
func TestNameForTwoPlacesIsRefused(t *testing.T) {
	drives, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b := newJobBox(t)
	b.sameNames(drives)
	if len(ownDrives()) == 0 {
		t.Skip("no account name here")
	}
	own := ownDrives()[0]
	for _, c := range []struct{ what, open, name, folder string }{
		{"the stick or the folder on it", own + "/Photos", "Photos", ""},
		{"the open folder or a stick", b.path("Pictures/Photos"), "Photos", ""},
		{"a folder at home or a stick", b.home, "STICK", "x"},
		{"a file at home or on a stick", b.home, "STICK/Photos/beach.jpg", ""},
		{"two drives, one open", own + "/Photos/Sea", "Photos/Sea", ""},
		{"two drives, one open, a file", own + "/Photos/Sea", "Photos/Sea/beach.jpg", ""},
		{"a drive or a folder at home", b.home, "data/Photos", "x"},
	} {
		here := jobHere{Folder: c.open}
		_, _, err := here.folder(c.name)
		args := fmt.Sprintf(`{"pattern":"x","folder":%q}`, c.name)
		if strings.HasSuffix(c.name, ".jpg") {
			_, err = here.jobFile(c.open, c.name)
			args = fmt.Sprintf(`{"pattern":"x","files":[%q]}`, c.name)
		}
		if err == nil || !strings.Contains(err.Error(), " can mean ") {
			t.Errorf("%s: %v", c.what, err)
			continue
		}
		if _, err := runTool(context.Background(), here, "files_rename", json.RawMessage(args)); err == nil {
			t.Error(c.what, "was planned")
		}
		var places []string
		for i, name := range regexp.MustCompile(`"([^"]*)"`).FindAllStringSubmatch(err.Error(), -1)[1:] {
			path, err := here.jobFile(c.open, name[1])
			if err != nil || slices.Contains(places, path) {
				t.Errorf("%s: %d. %q leads to %q, %v", c.what, i, name[1], path, err)
			}
			places = append(places, path)
		}
		if len(places) < 2 {
			t.Error(c.what, err)
		}
	}
}

// The words for many files keep their meaning in the folder that is asked for,
// also where the open one has a folder or a file called so.
func TestKindsAreOfTheFolderAskedFor(t *testing.T) {
	b := newJobBox(t)
	b.write("Music/x.txt", "*.mp3", "d/a.mp3", "d/b.txt")
	here := jobHere{Folder: b.home}
	for _, word := range []string{"Music", "*.mp3"} {
		if paths, err := here.files(b.path("d"), "d", []string{word}); err != nil || len(paths) != 1 || paths[0] != b.path("d/a.mp3") {
			t.Error(word, paths, err)
		}
		if name := here.place(b.home, b.path(word)); name != "~/"+word {
			t.Errorf("%q is told as %q", word, name)
		}
	}
	// "[1]" is no pattern
	b.write("Trip/a[1].jpg", "Trip/up.pdf", "Trip/plan.txt", "plan.txt", "a1.jpg")
	here = jobHere{Folder: b.path("Trip"), Chosen: []string{b.path("Trip/plan.txt")}}
	if paths, err := here.files(b.home, "~", []string{"~/Trip/a[1].jpg"}); err != nil || len(paths) != 1 || paths[0] != b.path("Trip/a[1].jpg") {
		t.Error(paths, err)
	}
	if paths, err := here.files(b.home, "~", []string{"a[1].jpg"}); err == nil || !strings.Contains(err.Error(), `"~/Trip/a[1].jpg" is another file`) {
		t.Error(paths, err)
	}
	// a chosen file is told at the start, and is not another one beside another folder
	for _, folder := range []string{"", "~", "~/d", "Trip"} {
		name := here.place(b.path("Trip"), here.Chosen[0])
		args, _ := json.Marshal(map[string]any{"folder": folder, "files": []string{name}, "pattern": "x"})
		answer, err := runTool(context.Background(), here, "files_rename", args)
		if err != nil || answer.Plan.Changes[0].Path != here.Chosen[0] {
			t.Errorf("%q with %q: %+v, %v", name, folder, answer.Plan, err)
		}
	}
}

// Only "*" makes a pattern. A name with brackets or a question mark whose file is
// gone is refused, whatever else would fit it.
func TestBracketsAreNoPattern(t *testing.T) {
	b := newJobBox(t)
	b.write("Report 1.pdf", "Song 2.mp3", "Song 2 live.mp3", "Who1.mp4", `a\b.txt`)
	here := jobHere{Folder: b.home}
	for _, name := range []string{"Report [1].pdf", "Song [2020].mp3", "Song [2020]*.mp3", "Who?.mp4"} {
		for tool, args := range map[string]string{
			"files_trash": `{"files":[%q]}`, "files_smaller": `{"files":[%q],"to_mb":0.001}`, "files_rename": `{"files":[%q],"pattern":"x"}`,
			"files_sort": `{"files":[%q],"by":"kind"}`,
		} {
			if answer, err := runTool(context.Background(), here, tool, json.RawMessage(fmt.Sprintf(args, name))); err == nil || !strings.Contains(err.Error(), "there is no file called") {
				t.Errorf("%s takes for %q: %s, %v", tool, name, answer.Text, err)
			}
		}
		for _, args := range []string{`{"groups":[{"folder":"G","files":[%q]}]}`, `{"groups":[{"folder":"G","match":[%q]}]}`} {
			if answer, err := runTool(context.Background(), here, "files_sort", json.RawMessage(fmt.Sprintf(args, name))); err == nil && answer.Plan != nil {
				t.Errorf("files_sort takes for %q: %s", name, answer.Text)
			}
		}
		if answer, err := runTool(context.Background(), here, "files_look", json.RawMessage(fmt.Sprintf(`{"match":%q}`, name))); err != nil || !strings.Contains(answer.Text, "0 files") {
			t.Errorf("files_look shows for %q: %s, %v", name, answer.Text, err)
		}
	}
	// they are names, and "*" goes beside them
	b.write("Report [1].pdf", "Song [2020] live.mp3", "Who?.mp4")
	for name, want := range map[string]string{"Report [1].pdf": "Report [1].pdf", "Song [2020]*.mp3": "Song [2020] live.mp3", "WHO?*": "Who?.mp4", `a\*.txt`: `a\b.txt`} {
		if paths, err := here.files(b.home, "", []string{name}); err != nil || !slices.Equal(paths, []string{b.path(want)}) {
			t.Error(name, paths, err)
		}
	}
}

// A drive called like a kind of file does not stand in the way of the kind.
func TestDriveCalledLikeAKind(t *testing.T) {
	drives, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b := newJobBox(t)
	b.write("d/a.mp3", "d/b.txt")
	drivesAt = drives
	t.Cleanup(func() { drivesAt = "/" })
	if err := os.MkdirAll(filepath.Join(drives, "mnt/Music"), 0o755); err != nil {
		t.Fatal(err)
	}
	paths, err := (jobHere{Folder: b.path("d")}).files(b.path("d"), "", []string{"Music"})
	if err != nil || len(paths) != 1 || paths[0] != b.path("d/a.mp3") {
		t.Error(paths, err)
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
		if said := nameless(fmt.Errorf("open %s/STICK/a: no", own)).Error(); said != "open "+filepath.Dir(own)+"/~/STICK/a: no" {
			t.Error(said)
		}
		me := filepath.Base(own)
		for text, want := range map[string]string{
			home + ": no": "~: no", "open " + home + "/a: no": "open ~/a: no", `"` + home + `"`: `"~"`, home + "2/a": home + "2/a",
			"/mnt/old" + home + "/Photos": "/mnt/old" + home + "/Photos", "/mnt/" + me + "/gone": "/mnt/~/gone",
			"/mnt/old/home/" + me + "/home/" + me + "/Photos": "/mnt/old/home/~/home/~/Photos", "/mnt/" + me + "2/a": "/mnt/" + me + "2/a",
		} {
			if said := nameless(errors.New(text)).Error(); said != want {
				t.Errorf("%q becomes %q", text, said)
			}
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

// Where a name is wanted a model may send the whole place, as it was told names.
// It counts when the way leads to the folder that is meant, and is refused with a
// word on what to send when it leads elsewhere.
func TestAWholePlaceWhereANameIsWanted(t *testing.T) {
	const files = "Trip/a.jpg Trip/a.jpg.bak Trip/b.txt Trip/Sub/c.jpg Other/d.jpg Trip/xa.jpg"
	b := newJobBox(t)
	b.write(strings.Fields(files)...)
	if err := os.Symlink("Trip", b.path("Way")); err != nil {
		t.Fatal(err)
	}
	rename := func(file, name string) map[string]any {
		return map[string]any{"names": []map[string]any{{"file": file, "name": name}}}
	}
	group := func(g map[string]any) map[string]any { return map[string]any{"groups": []map[string]any{g}} }
	jpg := []string{"*.jpg"}
	for _, c := range []struct {
		tool string
		args map[string]any
		want string // the plan, or what the refusal says after "!"
	}{
		{"files_rename", rename("~/Trip/a.jpg", "~/Trip/sea.jpg"), "Trip/a.jpg>Trip/sea.jpg"},
		{"files_rename", rename("a.jpg", b.path("Trip/sea.jpg")), "Trip/a.jpg>Trip/sea.jpg"},
		{"files_rename", rename("a.jpg", "./sea.jpg"), "Trip/a.jpg>Trip/sea.jpg"},
		{"files_rename", rename("a.jpg", "~/Way/sea.jpg"), "Trip/a.jpg>Trip/sea.jpg"},
		{"files_rename", rename("a.jpg", "~/Trip/sea"), "Trip/a.jpg>Trip/sea.jpg"},
		{"files_rename", rename("~/Trip/Sub/c.jpg", "~/Trip/Sub/sea.jpg"), "Trip/Sub/c.jpg>Trip/Sub/sea.jpg"},
		{"files_rename", rename("~/Trip/Sub/c.jpg", "~/Trip/sea.jpg"), `!send only the new name, "sea.jpg". To move the file, use files_sort`},
		{"files_rename", rename("a.jpg", "~/Trip/Old/sea.jpg"), `!send only the new name, "sea.jpg". To move the file, use files_sort`},
		{"files_rename", rename("a.jpg", "~/Trip/Sub/../sea.jpg"), "!send only the new name"},
		{"files_rename", rename("a.jpg", "/sea.jpg"), "!send only the new name"},
		{"files_rename", rename("a.jpg", "~/Trip/"), "!cannot be the name"},
		{"files_rename", rename("a.jpg", "~/Trip/.sea.jpg"), "!would hide it"},
		{"files_rename", rename("a.jpg", "Sub/sea.jpg"), "!a name cannot hold /"},
		{"files_rename", rename("a.jpg", "AC/DC.jpg"), "!a name cannot hold /"},
		{"files_rename", map[string]any{"files": []string{"a.jpg"}, "pattern": "~/Trip/sea {n}"}, "Trip/a.jpg>Trip/sea 1.jpg"},
		{"files_rename", map[string]any{"files": []string{"~/Trip/Sub/c.jpg"}, "pattern": "~/Trip/Sub/sea"}, "Trip/Sub/c.jpg>Trip/Sub/sea.jpg"},
		{"files_rename", map[string]any{"files": []string{"a.jpg", "~/Trip/Sub/c.jpg"}, "pattern": "~/Trip/sea {n}"}, `!send only the new name, "sea {n}"`},
		{"files_rename", map[string]any{"files": []string{"a.jpg"}, "pattern": "~/Other/sea"}, `!send only the new name, "sea"`},
		{"files_rename", map[string]any{"files": []string{"a.jpg"}, "pattern": "~/Trip/"}, "!send only the new name"},
		{"files_rename", map[string]any{"files": []string{"a.jpg"}, "pattern": "{year}/{n}"}, "!a name cannot hold /"},
		{"files_rename", map[string]any{"find": "~/Trip/a", "replace": "b"}, "!send only the part of the name to change"},
		{"files_rename", map[string]any{"find": "a", "replace": "~/Trip/b"}, "!send only the part of the name to change"},
		{"files_rename", map[string]any{"find": "~/Trip/a", "replace": "b", "regex": true}, "!send only the part of the name to change"},
		{"files_rename", map[string]any{"files": []string{"a.jpg"}, "find": "^a|/$", "replace": "b", "regex": true}, "Trip/a.jpg>Trip/b.jpg"},

		{"files_sort", group(map[string]any{"folder": "~/Trip/Photos", "files": []string{"a.jpg"}}), "Trip/a.jpg>Trip/Photos/a.jpg new Trip/Photos"},
		{"files_sort", group(map[string]any{"folder": "~/Trip/Photos/", "files": []string{"a.jpg"}}), "Trip/a.jpg>Trip/Photos/a.jpg new Trip/Photos"},
		{"files_sort", group(map[string]any{"folder": "~/Trip/Sub", "files": []string{"a.jpg"}}), "Trip/a.jpg>Trip/Sub/a.jpg"},
		{"files_sort", group(map[string]any{"folder": "~/Pictures/Photos", "files": []string{"a.jpg"}}), `!"~/Pictures/Photos" is not in "~/Trip", and sorting stays inside it. Send only the name of a folder there`},
		{"files_sort", group(map[string]any{"folder": "~/Trip", "files": []string{"a.jpg"}}), "!sorting stays inside it"},
		{"files_sort", group(map[string]any{"folder": "~/Trip/Sub/Deep", "files": []string{"a.jpg"}}), "!sorting stays inside it"},
		{"files_sort", group(map[string]any{"folder": "Sub/Deep", "files": []string{"a.jpg"}}), "!cannot be the name of a folder"},
		{"files_sort", group(map[string]any{"folder": "~/Trip/.x", "files": []string{"a.jpg"}}), "!cannot be the name of a folder"},
		{"files_sort", map[string]any{"by": "kind", "files": []string{"a.jpg.bak"}, "rest": "~/Trip/Rest"}, "Trip/a.jpg.bak>Trip/Rest/a.jpg.bak new Trip/Rest"},
		{"files_sort", map[string]any{"by": "kind", "files": []string{"a.jpg.bak"}, "rest": "~/Rest"}, "!sorting stays inside it"},

		{"files_sort", group(map[string]any{"folder": "P", "match": []string{"~/Trip/*.jpg"}}), "Trip/a.jpg>Trip/P/a.jpg Trip/xa.jpg>Trip/P/xa.jpg new Trip/P"},
		// a whole place without a pattern is that one file, not every name that holds it
		{"files_sort", group(map[string]any{"folder": "P", "match": []string{"~/Trip/a.jpg"}}), "Trip/a.jpg>Trip/P/a.jpg new Trip/P"},
		{"files_sort", group(map[string]any{"folder": "P", "match": []string{"~/Trip/a.jpg"}, "kinds": []string{"picture"}}), "Trip/a.jpg>Trip/P/a.jpg new Trip/P"},
		{"files_sort", group(map[string]any{"folder": "P", "match": []string{"~/Trip/gone.jpg"}}), "!there is no file called"},
		{"files_sort", group(map[string]any{"folder": "P", "match": []string{"~/Other/*.jpg"}}), `!"~/Other/*.jpg" is not in "~/Trip"`},
		{"files_sort", group(map[string]any{"folder": "P", "match": []string{"Sub/*.jpg"}}), "!send only a name or a pattern like *.jpg"},
		{"files_sort", group(map[string]any{"folder": "P", "match": jpg}), "Trip/a.jpg>Trip/P/a.jpg Trip/xa.jpg>Trip/P/xa.jpg new Trip/P"},
	} {
		said, _ := json.Marshal(c.args)
		answer, err := b.tool(c.tool, "Trip", nil, c.args)
		if say, refused := strings.CutPrefix(c.want, "!"); refused {
			if err == nil || !strings.Contains(err.Error(), say) {
				t.Errorf("%s: %v, want %q", said, err, say)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", said, err)
			continue
		}
		if got := strings.Join(b.planned(answer.Plan), " "); got != c.want {
			t.Errorf("%s: %s", said, got)
		}
	}
}

// Office leaves "~$Report.docx" beside an open document. The model names it as the
// person sees it; only beside a file that has the account's name there it is refused.
func TestOfficeLockFilesGoByTheirName(t *testing.T) {
	b := newJobBox(t)
	own := accountNames()[0]
	b.write("Trip/~$Report.docx", "Trip/Report.docx", "Trip/~$both.docx", "Trip/"+own+"$both.docx", "Other/~$gone.docx")
	here := jobHere{Folder: b.path("Trip")}
	for _, name := range []string{"~$Report.docx", "~/Trip/~$Report.docx", b.path("Trip/~$Report.docx"), "./~$Report.docx"} {
		if path, err := here.jobFile(b.path("Trip"), name); path != b.path("Trip/~$Report.docx") {
			t.Errorf("%q: %q, %v", name, path, err)
		}
	}
	for _, name := range []string{"~$both.docx", "~$gone.docx", "~/Trip/~$gone.docx", "~ Report.docx"} {
		if path, err := here.jobFile(b.path("Trip"), name); path != "" || err == nil {
			t.Errorf("%q: %q", name, path)
		}
	}
	if path, err := here.jobFile(b.path("Trip"), "./~$both.docx"); path != b.path("Trip/~$both.docx") {
		t.Errorf("both, by its whole name: %q, %v", path, err)
	}
	answer, err := b.tool("files_trash", "Trip", nil, map[string]any{"files": []string{"~$Report.docx"}})
	if err != nil || len(b.planned(answer.Plan)) != 1 || !strings.Contains(strings.Join(b.planned(answer.Plan), " "), "Trip/~$Report.docx") {
		t.Error(answer, err)
	}
}

// "./~/a.txt" is a folder really called "~". Where there is none the answer has the
// name of the file that was perhaps meant, and takes nothing.
func TestARefusalHasTheRightName(t *testing.T) {
	b := newJobBox(t)
	b.write("Trip/a.txt", "Trip/~ CV.pdf", "Other/b.txt", "~ old/c.txt")
	for name, want := range map[string]string{"./~/Trip/a.txt": "~/Trip/a.txt", "././~/Trip/a.txt": "~/Trip/a.txt", "~/Trip/~ CV.pdf": "~/Trip/./~ CV.pdf", "~ CV.pdf": "~/Trip/./~ CV.pdf", "~/~ old/c.txt": "~/./~ old/c.txt"} {
		path, err := (jobHere{Folder: b.path("Trip")}).jobFile(b.path("Trip"), name)
		if path != "" || err == nil || !strings.HasSuffix(err.Error(), fmt.Sprintf("%q is another file: name it like that only if the person means that one", want)) {
			t.Errorf("%q: %q, %v", name, path, err)
		}
		if path, err := (jobHere{Folder: b.path("Trip")}).jobFile(b.path("Trip"), want); path == "" {
			t.Errorf("%q, as the refusal says it: %v", want, err)
		}
	}
	for _, name := range []string{"./~/Trip/gone.txt", "~/Trip/gone.txt", "gone.txt"} {
		if _, err := (jobHere{Folder: b.path("Trip")}).jobFile(b.path("Trip"), name); err == nil || strings.Contains(err.Error(), "another file") {
			t.Errorf("%q: %v", name, err)
		}
	}
	if _, _, err := (jobHere{Folder: b.path("Trip")}).folder("./~/Other"); err == nil || !strings.Contains(err.Error(), `"~/Other" is another folder: name it like that only if the person means that one`) {
		t.Errorf("folder: %v", err)
	}
}
