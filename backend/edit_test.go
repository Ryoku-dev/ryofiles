// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func writeFixture(t *testing.T, name, body string, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	return path
}

// Opening and saving without a change must give back the same bytes, and a
// change must touch nothing else.
func TestEditKeepsTheRestOfTheFile(t *testing.T) {
	for name, body := range map[string]string{
		"plain":            "one\ntwo\n",
		"no line at end":   "one\ntwo",
		"empty":            "",
		"windows":          "one\r\ntwo\r\n",
		"mark at start":    "\ufeffone\ntwo\n",
		"mark and windows": "\ufeffone\r\ntwo\r\n\r\n",
		"wide signs":       "tab\tone\u00a0two 猫 👩‍👩‍👧 e\u0301\n\n\n",
	} {
		path := writeFixture(t, "a.txt", body, 0640)
		got, apiErr := editText(path, false)
		if apiErr != nil {
			t.Fatalf("%s: %v", name, apiErr)
		}
		saved, apiErr := saveText(path, got.Text, got.Stamp, false)
		if apiErr != nil {
			t.Fatalf("%s: %v", name, apiErr)
		}
		if now, _ := os.ReadFile(path); string(now) != body {
			t.Errorf("%s: %q became %q", name, body, now)
		}
		if _, apiErr := saveText(path, got.Text+"three\n", saved.Stamp, false); apiErr != nil {
			t.Fatalf("%s: %v", name, apiErr)
		}
		end := "three\n"
		if strings.Contains(body, "\r\n") {
			end = "three\r\n"
		}
		if now, _ := os.ReadFile(path); string(now) != body+end {
			t.Errorf("%s: %q became %q", name, body, now)
		}
		if info, _ := os.Stat(path); info.Mode().Perm() != 0640 {
			t.Errorf("%s: mode %v", name, info.Mode())
		}
		if left, _ := os.ReadDir(filepath.Dir(path)); len(left) != 1 {
			t.Errorf("%s: left something behind: %v", name, left)
		}
	}
}

func TestEditRefusesWhatWouldNotComeBack(t *testing.T) {
	for name, body := range map[string]string{
		"mixed ends":     "one\r\ntwo\n",
		"old mac":        "one\rtwo\r",
		"not utf-8":      "caf\xe9\n",
		"binary":         "a\x00b",
		"turned words":   "x = 1 \u202e // no\n",
		"own line sign":  "one\u2028two\n",
		"endless line":   strings.Repeat("x", editMaxLine+1),
		"too large":      strings.Repeat("word\n", editMaxBytes/5+1),
		"terminal signs": "\x1b[31mred\n",
	} {
		if _, apiErr := editText(writeFixture(t, "a.txt", body, 0600), false); apiErr == nil || apiErr.Code != errUnsupported {
			t.Errorf("%s: %v", name, apiErr)
		}
	}
}

func TestSaveAsksWhenTheFileChanged(t *testing.T) {
	path := writeFixture(t, "a.txt", "one\n", 0600)
	got, _ := editText(path, false)
	if err := os.WriteFile(path, []byte("somebody else\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, apiErr := saveText(path, "mine\n", got.Stamp, false); apiErr == nil || apiErr.Code != errChanged {
		t.Fatalf("got %v", apiErr)
	}
	if now, _ := os.ReadFile(path); string(now) != "somebody else\n" {
		t.Fatalf("lost their words: %q", now)
	}
	if _, apiErr := saveText(path, "mine\n", got.Stamp, true); apiErr != nil {
		t.Fatal(apiErr)
	}
	if now, _ := os.ReadFile(path); string(now) != "mine\n" {
		t.Fatalf("got %q", now)
	}
	// and one that is gone comes back only when the reader says so
	os.Remove(path)
	if _, apiErr := saveText(path, "mine\n", got.Stamp, false); apiErr == nil || apiErr.Message != msgSourceGone {
		t.Fatalf("got %v", apiErr)
	}
	if _, apiErr := saveText(path, "mine\n", got.Stamp, true); apiErr != nil {
		t.Fatal(apiErr)
	}
}

func TestSaveKeepsLinksAndSecondNames(t *testing.T) {
	path := writeFixture(t, "real.txt", "a long first line\n", 0600)
	dir := filepath.Dir(path)
	link, twin := filepath.Join(dir, "link.txt"), filepath.Join(dir, "twin.txt")
	if err := os.Symlink("real.txt", link); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, twin); err != nil {
		t.Fatal(err)
	}
	got, _ := editText(link, false)
	if _, apiErr := saveText(link, "short\n", got.Stamp, false); apiErr != nil {
		t.Fatal(apiErr)
	}
	for _, name := range []string{path, twin} {
		if now, _ := os.ReadFile(name); string(now) != "short\n" {
			t.Errorf("%s: %q", filepath.Base(name), now)
		}
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Error("the link became a file")
	}
}

func TestSaveKeepsMarks(t *testing.T) {
	path := writeFixture(t, "a.txt", "one\n", 0600)
	if err := unix.Setxattr(path, "user.ryofiles.test", []byte("kept"), 0); err != nil {
		t.Skip("this disk keeps no marks")
	}
	got, _ := editText(path, false)
	if _, apiErr := saveText(path, "one\ntwo\n", got.Stamp, false); apiErr != nil {
		t.Fatal(apiErr)
	}
	value := make([]byte, 16)
	if n, err := unix.Getxattr(path, "user.ryofiles.test", value); err != nil || !bytes.Equal(value[:n], []byte("kept")) {
		t.Errorf("the mark is gone: %v", err)
	}
}

func TestSaveSaysWhenItMayNot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may write everywhere")
	}
	path := writeFixture(t, "a.txt", "one\n", 0600)
	got, _ := editText(path, false)
	os.Chmod(filepath.Dir(path), 0500)
	t.Cleanup(func() { os.Chmod(filepath.Dir(path), 0700) })
	// the folder takes no new file, the file itself can be written
	if _, apiErr := saveText(path, "two\n", got.Stamp, false); apiErr != nil {
		t.Fatal(apiErr)
	}
	os.Chmod(path, 0400)
	got, _ = editText(path, false)
	if got.Writable {
		t.Error("said it can be written")
	}
	if _, apiErr := saveText(path, "three\n", got.Stamp, false); apiErr == nil || apiErr.Message != msgWriteDenied {
		t.Fatalf("got %v", apiErr)
	}
}

func TestEditCoversSecrets(t *testing.T) {
	path := writeFixture(t, ".env", "API_TOKEN=abcdefghijkl\n", 0600)
	if got, apiErr := editText(path, false); apiErr != nil || got.Form != formSecret || got.Text != "" || got.Stamp != "" {
		t.Errorf("%+v %v", got, apiErr)
	}
	if got, apiErr := editText(path, true); apiErr != nil || got.Text == "" {
		t.Errorf("%+v %v", got, apiErr)
	}
}

func TestInkTextGivesTheLinesAskedFor(t *testing.T) {
	text := "package main\n\n/* a\nlong\nnote */\nfunc main() {}\n"
	all, apiErr := inkText("main.go", text, 0, 100)
	if apiErr != nil || plainOf(all.Lines) != strings.TrimSuffix(text, "\n") {
		t.Fatalf("%v %q", apiErr, plainOf(all.Lines))
	}
	some, _ := inkText("main.go", text, 3, 2)
	if len(some.Lines) != 2 || some.Lines[0][0] != "clong" || some.Lines[1][0] != "cnote */" {
		t.Errorf("got %q", some.Lines)
	}
	if past, _ := inkText("main.go", text, 90, 5); len(past.Lines) != 0 {
		t.Errorf("got %q", past.Lines)
	}
}
