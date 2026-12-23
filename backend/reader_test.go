// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf16"
)

func readFixture(t *testing.T, name, body string, limit int) ReadTextResult {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	got, apiErr := readTextFor(context.Background(), path, limit, false)
	if apiErr != nil {
		t.Fatalf("%s: %v", name, apiErr)
	}
	return got
}

func plainOf(lines [][]piece) string {
	out := make([]string, len(lines))
	for i, line := range lines {
		for _, p := range line {
			out[i] += p[1:]
		}
	}
	return strings.Join(out, "\n")
}

func TestReadTextForms(t *testing.T) {
	for _, c := range []struct{ name, body, form, language string }{
		{"note.txt", "hello\nthere\n", "text", ""},
		{"note.md", "# Hi\n", "markdown", "Markdown"},
		{"main.go", "package main\n", "code", "Go"},
		{"Makefile", "all:\n", "code", "Makefile"},
		{"tool", "#!/usr/bin/env python3\nprint(1)\n", "code", "Python"},
		{"LICENSE", "Some words\n", "text", ""},
	} {
		got := readFixture(t, c.name, c.body, 0)
		if got.Form != c.form || got.Language != c.language || got.Partial {
			t.Errorf("%s: %+v", c.name, got)
		}
		if plainOf(got.Lines) != strings.TrimRight(c.body, "\n") {
			t.Errorf("%s: changed the text: %q", c.name, plainOf(got.Lines))
		}
	}
}

func TestReadTextRefusesWhatIsNotText(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	for name, body := range map[string][]byte{"zero": {'a', 0, 'b'}, "noise": {1, 2, 3, 0xff, 0xfe, 5, 6, 7, 8, 0x80, 0x81, 0x82}} {
		os.WriteFile(path, body, 0600)
		if _, apiErr := readTextFor(context.Background(), path, 0, false); apiErr == nil || apiErr.Message != msgNotText {
			t.Errorf("%s: %v", name, apiErr)
		}
	}
	if _, apiErr := readTextFor(context.Background(), dir, 0, false); apiErr == nil {
		t.Error("read a folder")
	}
	fifo := filepath.Join(dir, "pipe.txt")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	done := make(chan *APIError, 1)
	go func() { _, apiErr := readTextFor(context.Background(), fifo, 0, false); done <- apiErr }()
	select {
	case apiErr := <-done:
		if apiErr == nil {
			t.Error("read a pipe")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("a pipe stalled the reader")
	}
}

func TestReadTextBounds(t *testing.T) {
	if got := readFixture(t, "big.log", strings.Repeat("one line of a log\n", 200000), 0); !got.Partial || len(got.Lines) > readMaxLines {
		t.Errorf("big file: partial %v, %d lines", got.Partial, len(got.Lines))
	}
	if got := readFixture(t, "a.txt", strings.Repeat("x\n", 500), 40); !got.Partial || len(got.Lines) != 40 {
		t.Errorf("preview: partial %v, %d lines", got.Partial, len(got.Lines))
	}
	if got := readFixture(t, "a.txt", "x\ny", 2); got.Partial || len(got.Lines) != 2 {
		t.Errorf("a file that just fits is whole: %+v", got)
	}
	if got := readFixture(t, "a.min.js", strings.Repeat("é", 5000), 0); !got.Partial || len(plainOf(got.Lines)) > readMaxLine+8 {
		t.Error("an endless line was not cut")
	}
}

func TestReadTextEncodings(t *testing.T) {
	units := utf16.Encode([]rune("grüße\nok"))
	wide := []byte{0xff, 0xfe}
	for _, u := range units {
		wide = append(wide, byte(u), byte(u>>8))
	}
	for name, body := range map[string]string{"utf16": string(wide), "bom": "\ufeffgrüße\r\nok"} {
		if got := plainOf(readFixture(t, "a.txt", body, 0).Lines); got != "grüße\nok" {
			t.Errorf("%s: %q", name, got)
		}
	}
	// The marks that show code in another order than it runs must be seen.
	if got := plainOf(readFixture(t, "a.go", "x \u202e y", 0).Lines); strings.ContainsRune(got, 0x202e) || !strings.ContainsRune(got, 0xfffd) {
		t.Errorf("hidden order mark kept: %q", got)
	}
}

func TestReadTextTidiesOneLineJSON(t *testing.T) {
	long := `{"name":"ryofiles","tags":["a","b","c"],"nested":{"deep":true,"n":12.50,"text":"a longer value here"}}`
	got := readFixture(t, "a.json", long, 0)
	if !got.Tidied || len(got.Lines) < 8 || got.Lines[1][1] != `p"name"` {
		t.Errorf("not laid out: %q", got.Lines)
	}
	if !strings.Contains(plainOf(got.Lines), "12.50") {
		t.Error("a number changed")
	}
	if got := readFixture(t, "a.json", "{\n \"a\": 1\n}", 0); got.Tidied {
		t.Error("laid out what already was")
	}
	if got := readFixture(t, "a.json", long[:90], 0); got.Tidied || plainOf(got.Lines) != long[:90] {
		t.Error("broken JSON must stay as it is")
	}
}

func inkOf(t *testing.T, name, code, word string) string {
	t.Helper()
	for _, line := range highlight(code, languageFor(name, code)) {
		for _, p := range line {
			if strings.TrimSpace(p[1:]) == word {
				return p[:1]
			}
		}
	}
	t.Errorf("%s: %q is no piece of its own in %q", name, word, highlight(code, languageFor(name, code)))
	return ""
}

func TestHighlightKinds(t *testing.T) {
	for _, c := range []struct{ file, code, word, want string }{
		{"a.go", "func main() {}", "func", "k"},
		{"a.go", "func main() {}", "main", "f"},
		{"a.go", "x := `a\nb` // hi", "// hi", "c"},
		{"a.go", "x := `a\nb`", "b`", "s"},
		{"a.py", "'''doc\nmore''' + 12", "more'''", "s"},
		{"a.py", "@cached\nx = 0x1F", "0x1F", "n"},
		{"a.sh", "echo ${HOME} # note", "${HOME}", "v"},
		{"a.sh", "echo a#b", "b", " "},
		{"a.c", "#include <a.h>\nint x;", "#include <a.h>", "m"},
		{"a.yaml", "name: true", "name", "p"},
		{"a.toml", "my-key = 3", "my-key", "p"},
		{"a.json", `{"a" : null}`, `"a"`, "p"},
		{"a.css", "a { max-width: 3px }", "max-width", "p"},
		{"a.qml", "width: big ? tall : 3", "width", "p"},
		{"a.html", `<a href="x">hi</a>`, "href", "p"},
		{"a.html", `<!-- no --><b>`, "<!-- no -->", "c"},
		{"a.diff", "+new\n-old", "-old", "-"},
		{"a.sql", "SELECT a FROM b", "FROM", "k"},
	} {
		code := c.code
		if c.word == "b" {
			// "#" inside a word starts no comment.
			if lines := highlight(code, languageFor(c.file, code)); strings.Contains(strings.Join(lines[0], "\x00"), "\x00c") {
				t.Errorf("a comment inside a word: %q", lines)
			}
			continue
		}
		if got := inkOf(t, c.file, code, c.word); got != c.want {
			t.Errorf("%s: %q is %q, want %q", c.file, c.word, got, c.want)
		}
	}
}

func TestMarkdownPage(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "in.png"), []byte("x"), 0600)
	page := markdownPage(strings.Join([]string{
		"# Title #", "", "Some **bold** and `code &amp;`,", "then [a link](https://ryoku.dev).", "",
		"- one", "  goes on", "  - [x] done", "3. third", "", "> quoted", "> more", "",
		"```go", "func a() {}", "```", "", "| a | b |", "|---|:-:|", "| 1 | `x\\|y` |", "",
		"![inside](in.png)", "![outside](https://example.org/x.png)", "", "Under", "=====", "---",
		`<p align="center"><b>hello</b></p>`, "snake_case_name 2 * 3 * 4 &#x202e;",
	}, "\n"), dir)
	raw, _ := json.Marshal(page)
	want := `[{"kind":"h","level":1,"pieces":[" Title"]},` +
		`{"kind":"p","pieces":[" Some ","bbold","  and ","ccode \u0026amp;"," , then ","lhttps://ryoku.dev\na link"," ."]},` +
		`{"kind":"li","mark":"•","pieces":[" one goes on"]},{"kind":"li","level":1,"mark":"done","pieces":[" done"]},{"kind":"li","mark":"3.","pieces":[" third"]},` +
		`{"kind":"quote","pieces":[" quoted more"]},{"kind":"code","name":"Go","lines":[["kfunc ","fa"," () {}"]]},` +
		`{"kind":"table","rows":[[[" a"],[" b"]],[[" 1"],["cx|y"]]]},` +
		`{"kind":"image","mark":"in.png","name":"inside","path":"` + dir + `/in.png"},{"kind":"image","mark":"https://example.org/x.png","name":"outside"},` +
		`{"kind":"h","level":1,"pieces":[" Under"]},{"kind":"rule"},{"kind":"p","pieces":[" hello snake_case_name 2 * 3 * 4  "]}]`
	if string(raw) != want {
		t.Errorf("got  %s\nwant %s", raw, want)
	}
}

// Text that is made to be slow must not hold a worker.
func TestReaderStaysQuick(t *testing.T) {
	for name, unit := range map[string]string{"brackets": "[", "stars": "*a ", "ticks": "`a``", "quotes": `"\"`, "tags": "<a ", "bars": "|-", "under": "_a", "comment": "/*'"} {
		text, _ := boundText(strings.Repeat(strings.Repeat(unit, 1900/len(unit))+"\n", readMaxBytes/1900), readMaxLines)
		start := time.Now()
		markdownPage(text, "/")
		for _, file := range []string{"a.go", "a.html", "a.sh", "a.json"} {
			highlight(text, languageFor(file, text))
		}
		if took := time.Since(start); took > 6*time.Second {
			t.Errorf("%s took %v", name, took)
		}
	}
}

// Colour may be wrong, the words may not: every language gives back exactly
// the text it was given.
func FuzzHighlightKeepsTheText(f *testing.F) {
	for _, seed := range []string{"a \"b\\\" 'c' /* d", "<a b='c\nd\">", "```\n# x\n---", "${x $# @é `", "\"\"\"\n'''", "<!--", "<x ='", "+a\n-b"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		text, ok := decodeText([]byte(raw))
		if !ok {
			return
		}
		seen := map[*language]bool{}
		for _, l := range languageByExtension {
			if !seen[l] {
				seen[l] = true
				if got := plainOf(highlight(text, l)); got != text {
					t.Fatalf("%s: %q became %q", l.name, text, got)
				}
			}
		}
		if got := plainOf(highlight(text, nil)); got != text {
			t.Fatalf("plain: %q became %q", text, got)
		}
		markdownPage(text, "/")
	})
}
