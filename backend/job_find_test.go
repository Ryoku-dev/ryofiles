// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// smallPDF is a one page PDF that shows the words.
func smallPDF(words string) []byte {
	content := "BT /F1 12 Tf 20 100 Td (" + words + ") Tj ET"
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 600 200] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
	}
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	var at []int
	for i, object := range objects {
		at = append(at, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	table := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range at {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, table)
	return out.Bytes()
}

func zipOf(t *testing.T, name string, body []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	part, err := w.Create(name)
	if err == nil {
		_, err = part.Write(body)
	}
	if err = errors.Join(err, w.Close()); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// docx splits the first word over two runs, as writing programs do.
func docx(t *testing.T, first, second, more string) []byte {
	return zipOf(t, "word/document.xml", []byte("<w:document><w:body><w:p><w:r><w:t>"+first+
		"</w:t></w:r><w:r><w:t>"+second+"</w:t></w:r></w:p><w:p><w:r><w:t>"+more+"</w:t></w:r></w:p></w:body></w:document>"))
}

func (b *jobBox) put(name string, data []byte, day string) {
	b.t.Helper()
	b.write(name)
	when, err := time.ParseInLocation(time.DateOnly, day, time.Local)
	if err := errors.Join(err, os.WriteFile(b.path(name), data, 0o640), os.Chtimes(b.path(name), when, when)); err != nil {
		b.t.Fatal(err)
	}
}

func (b *jobBox) looked(tool, args string) jobAnswer {
	b.t.Helper()
	answer, err := runTool(context.Background(), jobHere{Folder: b.path("Documents")}, tool, json.RawMessage(args))
	if err != nil {
		b.t.Fatal(err)
	}
	return answer
}

func found(answer jobAnswer) string {
	var names []string
	if answer.Show != nil {
		for _, item := range answer.Show.Items {
			names = append(names, item.Label)
		}
	}
	return strings.Join(names, " | ")
}

func needPDF(t *testing.T) {
	t.Helper()
	if err := sandboxReady("pdftotext"); err != nil {
		t.Skip("pdftotext or the sandbox is not here")
	}
}

func TestFindByNameFolderAndWords(t *testing.T) {
	needPDF(t)
	b := newJobBox(t)
	b.readsDocuments()
	b.put("Documents/tax.txt", []byte("nothing"), "2025-01-02")
	b.put("Documents/taxes-old.txt", []byte("nothing"), "2025-01-03")
	b.put("Documents/tax/scan.txt", []byte("nothing"), "2025-01-04")
	b.put("Documents/2025/letter.pdf", smallPDF("Your tax number for 2024"), "2025-03-03")
	b.put("Documents/syntax.txt.bin", []byte("x"), "2025-01-01")
	b.put("Documents/code.txt", []byte("the syntax of it"), "2025-01-01")

	answer := b.looked("files_find", `{"words":["tax","2024"],"inside":true}`)
	// whole word, then two words inside or part of a name (newer first), then a folder
	if got := found(answer); got != "tax | tax.txt | letter.pdf | taxes-old.txt | syntax.txt.bin | scan.txt" {
		t.Fatalf("order: %s\n%s", got, answer.Text)
	}
	if !strings.Contains(answer.Text, "2025/letter.pdf, 3 March 2025, ") || !strings.Contains(answer.Text, "holds: tax, 2024") {
		t.Fatal(answer.Text)
	}
	if strings.Contains(answer.Text, "number") || strings.Contains(answer.Text, "code.txt") {
		t.Fatal("quoted a file, or matched a short word inside another:\n" + answer.Text)
	}
	if item := answer.Show.Items[0]; item.Target != "~/Documents/tax" {
		t.Fatal(item)
	}
	if got := found(b.looked("files_find", `{"words":["number"],"inside":false}`)); got != "" {
		t.Fatal("read although told not to:", got)
	}
}

func TestFindFoldsGermanAndAccents(t *testing.T) {
	needPDF(t)
	b := newJobBox(t)
	b.readsDocuments()
	b.put("Documents/brief.docx", docx(t, "Steuer", "erklärung", "Straße"), "2025-02-01")
	b.put("Documents/sheet.xlsx", zipOf(t, "xl/sharedStrings.xml", []byte("<sst><si><t>Café crème</t></si></sst>")), "2025-02-02")
	b.put("Documents/a.odt", zipOf(t, "content.xml", []byte("<o><text:p>Zürich</text:p></o>")), "2025-02-03")
	b.put("Documents/b.pptx", zipOf(t, "ppt/slides/slide1.xml", []byte("<p:sld><a:p><a:t>Málaga</a:t></a:p></p:sld>")), "2025-02-04")
	b.put("Documents/Re\u0301sume\u0301.txt", []byte("cv"), "2025-02-05") // accents as marks of their own
	for words, name := range map[string]string{
		`"steuererklarung"`: "brief.docx", `"STRASSE"`: "brief.docx", `"cafe","creme"`: "sheet.xlsx",
		`"zurich"`: "a.odt", `"malaga"`: "b.pptx", `"résumé"`: "Re\u0301sume\u0301.txt",
	} {
		answer := b.looked("files_find", `{"inside":true,"words":[`+words+`]}`)
		if found(answer) != name {
			t.Errorf("%s: %s", words, answer.Text)
		}
	}
}

func TestFindFilters(t *testing.T) {
	b := newJobBox(t)
	b.put("Documents/old.mp4", make([]byte, 100), "2024-05-01")
	b.put("Documents/new.mp4", make([]byte, 2<<20), "2025-05-01")
	b.put("Documents/new.jpg", []byte("x"), "2025-05-01")
	b.put("Documents/beach/x.txt", []byte("x"), "2025-05-01")
	for args, want := range map[string]string{
		`{"kind":"film","words":[]}`:                    "new.mp4 | old.mp4",
		`{"kind":"film","after":"2025-01-01"}`:          "new.mp4",
		`{"kind":"film","before":"2025-05-01"}`:         "old.mp4",
		`{"kind":"film","larger":1}`:                    "new.mp4",
		`{"kind":"film","larger":2}`:                    "",
		`{"kind":"film","smaller":1}`:                   "old.mp4",
		`{"kind":"folder","words":["beach"]}`:           "beach",
		`{"kind":"picture"}`:                            "new.jpg",
		`{"words":["new"],"kind":"any","smaller":0.01}`: "new.jpg",
	} {
		if answer := b.looked("files_find", args); found(answer) != want {
			t.Errorf("%s: %s", args, answer.Text)
		}
	}
	nothing := b.looked("files_find", `{"words":["zebra"]}`)
	if nothing.Show != nil || !strings.HasPrefix(nothing.Text, `Nothing found in "~/Documents" by name. Nothing found in "~" by name. `) {
		t.Fatal(nothing.Text)
	}
	// what is not here is looked for everywhere at once, a kind or a day is not
	b.put("Pictures/zebra.jpg", []byte("x"), "2025-05-01")
	if wide := b.looked("files_find", `{"words":["zebra"]}`); found(wide) != "zebra.jpg" ||
		!strings.HasPrefix(wide.Text, `Nothing found in "~/Documents" by name. Found 1 in "~".`) {
		t.Fatal(wide.Text)
	}
	// the year is often remembered wrong, a kind on some day is what it is
	if other := b.looked("files_find", `{"words":["zebra"],"after":"2024-03-01","before":"2024-06-01"}`); found(other) != "zebra.jpg" ||
		!strings.HasPrefix(other.Text, `Nothing is from those days. From other days: `) {
		t.Fatal(other.Text)
	}
	if none := b.looked("files_find", `{"kind":"film","after":"2026-01-01"}`); none.Show != nil {
		t.Fatal(none.Text)
	}
	if here := b.looked("files_find", `{"kind":"sound"}`); !strings.Contains(here.Text, `"folder":"~" looks everywhere`) {
		t.Fatal(here.Text)
	}
	os.Remove(b.path("Pictures/zebra.jpg"))
	if all := b.looked("files_find", `{"words":["zebra"],"folder":"~"}`); !strings.Contains(all.Text, `"inside":true also`) {
		t.Fatal(all.Text)
	}
	for _, bad := range []string{`{}`, `{"after":"spring"}`, `{"kind":"movie"}`} {
		if _, err := runTool(context.Background(), jobHere{}, "files_find", json.RawMessage(bad)); err == nil {
			t.Error("taken:", bad)
		}
	}
}

func TestFindLeavesAloneWhatItShould(t *testing.T) {
	needPDF(t)
	b := newJobBox(t)
	b.readsDocuments()
	b.put("outside/real.txt", []byte("zebra"), "2025-01-01")
	b.put("Documents/.hidden/zebra.txt", []byte("zebra"), "2025-01-01")
	b.put("Documents/node_modules/zebra.txt", []byte("zebra"), "2025-01-01")
	b.put("Documents/secrets.yaml", []byte("zebra"), "2025-01-01")
	b.put("Documents/notes.txt", []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nzebra"), "2025-01-01")
	b.put("Documents/broken.pdf", []byte("%PDF-1.4\nzebra and nothing else"), "2025-01-01")
	b.put("Documents/not.pdf", []byte("zebra"), "2025-01-01")
	// 100 MB of spaces pack into a few kilobytes; the word lies behind them
	bomb := append(bytes.Repeat([]byte(" "), 100<<20), "zebra"...)
	b.put("Documents/bomb.docx", zipOf(t, "word/document.xml", bomb), "2025-01-01")
	b.put("Documents/good.pdf", smallPDF("zebra"), "2025-01-01")
	if err := errors.Join(os.Symlink(b.path("outside/real.txt"), b.path("Documents/link.txt")),
		os.Symlink(b.path("outside"), b.path("Documents/linked"))); err != nil {
		t.Fatal(err)
	}
	answer := b.looked("files_find", `{"words":["zebra"],"inside":true}`)
	if found(answer) != "good.pdf" || !strings.Contains(answer.Text, "5 documents were not looked into.") {
		t.Fatal(answer.Text)
	}
	if got := found(b.looked("files_find", `{"words":["secrets"]}`)); got != "secrets.yaml" {
		t.Fatal("the name of a secret file counts:", got)
	}
}

func TestFindStopsInTimeAndOnCancel(t *testing.T) {
	b := newJobBox(t)
	b.readsDocuments()
	b.put("Documents/zebra.txt", []byte("x"), "2025-01-01")
	b.put("Documents/other.txt", []byte("zebra"), "2025-01-01")
	old := findTime
	findTime = 0
	t.Cleanup(func() { findTime = old })
	answer := b.looked("files_find", `{"words":["zebra"],"inside":true}`)
	if found(answer) != "zebra.txt" || !strings.Contains(answer.Text, "1 document was not looked into") {
		t.Fatal(answer.Text)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, tool := range []string{"files_find", "files_look"} {
		args := map[string]string{"files_find": `{"words":["zebra"]}`, "files_look": `{}`}[tool]
		if _, err := runTool(ctx, jobHere{Folder: b.path("Documents")}, tool, json.RawMessage(args)); !errors.Is(err, context.Canceled) {
			t.Error(tool, err)
		}
	}
}

func TestLook(t *testing.T) {
	b := newJobBox(t)
	b.put("Documents/a.pdf", make([]byte, 2000), "2024-03-01")
	b.put("Documents/b.jpg", make([]byte, 10), "2025-06-03")
	b.put("Documents/Über/c.txt", []byte("zebra"), "2025-01-01")
	b.put("Documents/.secret", []byte("x"), "2025-01-01")
	text := b.looked("files_look", `{}`).Text
	for _, want := range []string{`"~/Documents": 2 files and 1 folder, 1 hidden`, "pictures 1 (10 B), documents 1 (2.0 KB)",
		"b.jpg, 10 B, 2025-06-03", "a.pdf, 2.0 KB, 2024-03-01", "Über/, "} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, ".secret") || strings.Contains(text, "zebra") {
		t.Fatal(text)
	}
	for args, want := range map[string]string{`{"match":"*.PDF"}`: "a.pdf", `{"match":"uber"}`: "Über/"} {
		if got := b.looked("files_look", args).Text; !strings.Contains(got, want) || strings.Contains(got, "b.jpg") {
			t.Errorf("%s: %s", args, got)
		}
	}
	if got := b.looked("files_look", `{"most":1}`).Text; !strings.Contains(got, "and 2 more") {
		t.Fatal(got)
	}
}

// What could not be read may hold the word: that is not "it is not there".
func TestFindSaysWhatItCouldNotRead(t *testing.T) {
	needPDF(t)
	b := newJobBox(t)
	b.readsDocuments()
	b.put("Documents/broken.pdf", []byte("%PDF-1.4 broken"), "2025-05-01")
	answer := b.looked("files_find", `{"words":["warranty"]}`)
	if answer.Show != nil || !strings.Contains(answer.Text, `In "~/Documents": 1 document was not looked into.`) ||
		!strings.Contains(answer.Text, notRead) || strings.Contains(answer.Text, notThere) {
		t.Fatal(answer.Text)
	}
}
