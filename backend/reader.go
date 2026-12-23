// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// A file is read up to these bounds and no further, whatever its size. The
// window draws one item for each line, so one endless line is cut as well.
const (
	readMaxBytes = 1 << 20
	readMaxLines = 20000
	readMaxLine  = 2000
	readProbe    = 8192
)

// A piece is one run of text in one colour: its first byte names the kind, the
// rest is the text. See highlight.go and markdown.go for the kinds. A link is
// 'l', the address, a newline, then the words.
type piece = string

// TextBlock is one item of a Markdown page.
type TextBlock struct {
	Kind   string      `json:"kind"` // h, p, li, quote, code, table, rule, image
	Level  int         `json:"level,omitempty"`
	Mark   string      `json:"mark,omitempty"`
	Name   string      `json:"name,omitempty"`
	Path   string      `json:"path,omitempty"`
	Pieces []piece     `json:"pieces,omitempty"`
	Lines  [][]piece   `json:"lines,omitempty"`
	Rows   [][][]piece `json:"rows,omitempty"`
}

// ReadTextResult is the reply to readText. Lines is the file as it is written;
// Blocks is the page a Markdown file describes.
type ReadTextResult struct {
	Path     string      `json:"path"`
	Form     string      `json:"form"` // text, code, markdown or secret
	Language string      `json:"language"`
	Lines    [][]piece   `json:"lines"`
	Blocks   []TextBlock `json:"blocks,omitempty"`
	// Tidied says the file is one long line that was laid out to be read.
	Tidied bool `json:"tidied"`
	// Partial says something was left out: the end of a long file or line.
	Partial bool `json:"partial"`
}

// readTextFor reads the start of a text file for the reader. limit is the most
// lines to answer with, so a small preview costs a small read. A file that keeps
// a secret answers without its words until reveal is asked for.
func readTextFor(ctx context.Context, path string, limit int, reveal bool) (ReadTextResult, *APIError) {
	clean, pathErr := expandPath(path)
	if pathErr != nil {
		return ReadTextResult{}, pathErr
	}
	file, _, err := openSource(clean)
	if err != nil {
		return ReadTextResult{}, apiError(errBadSource, msgBadSource)
	}
	defer file.Close()

	most := readMaxBytes
	if limit <= 0 || limit > readMaxLines {
		limit = readMaxLines
	} else {
		most = min(most, max(readProbe, limit*400))
	}
	data, err := io.ReadAll(io.LimitReader(file, int64(most)+1))
	if err != nil {
		return ReadTextResult{}, apiError(errBadSource, msgCouldNotRead)
	}
	partial := len(data) > most
	if partial {
		data = data[:most]
	}
	text, ok := decodeText(data)
	if !ok {
		return ReadTextResult{}, apiError(errUnsupported, msgNotText)
	}
	if partial {
		// The cut can fall inside a line; show whole lines only.
		if end := strings.LastIndexByte(text, '\n'); end > 0 {
			text = text[:end]
		}
	}
	if ctx.Err() != nil {
		return ReadTextResult{}, apiError(errCancelled, msgCancelled)
	}

	spec := languageFor(clean, text)
	if !reveal && keepsSecret(clean, text, spec) {
		return ReadTextResult{Path: clean, Form: formSecret, Lines: [][]piece{}}, nil
	}
	result := ReadTextResult{Path: clean, Form: "text", Partial: partial}
	if spec != nil {
		result.Form, result.Language = "code", spec.name
	}
	if spec == jsonLanguage && !partial {
		text, result.Tidied = tidyJSON(text)
	}
	text, cut := boundText(text, limit)
	result.Partial = result.Partial || cut
	if spec == markdownLanguage {
		result.Form = "markdown"
		result.Blocks = markdownPage(text, filepath.Dir(clean))
	}
	result.Lines = highlight(text, spec)
	return result, nil
}

// decodeText turns bytes into text, or reports that they are not text.
func decodeText(data []byte) (string, bool) {
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xfe}):
		data = fromUTF16(data[2:], 0, 1)
	case bytes.HasPrefix(data, []byte{0xfe, 0xff}):
		data = fromUTF16(data[2:], 1, 0)
	}
	data = bytes.TrimPrefix(data, []byte("\ufeff"))
	probe := data[:min(len(data), readProbe)]
	if bytes.IndexByte(probe, 0) >= 0 {
		return "", false
	}
	// A few stray bytes are an old encoding, many are not text at all.
	bad := 0
	for rest := probe; len(rest) > 0; {
		r, size := utf8.DecodeRune(rest)
		if r == utf8.RuneError && size == 1 && len(rest) >= utf8.UTFMax || r < ' ' && r != '\n' && r != '\r' && r != '\t' && r != 0x1b && r != '\f' {
			bad++
		}
		rest = rest[size:]
	}
	if bad*10 > len(probe) {
		return "", false
	}

	return strings.TrimRight(shownText(strings.ReplaceAll(string(data), "\r\n", "\n")), "\n"), true
}

// shownText makes text safe to look at. Tabs become spaces; other control
// characters, and the marks that make code read in another order than it runs,
// become a visible sign.
func shownText(text string) string {
	var out strings.Builder
	out.Grow(len(text))
	for _, r := range text {
		switch {
		case r == '\n':
			out.WriteByte('\n')
		case r == '\t':
			out.WriteString("    ")
		case r == '\r':
			out.WriteByte('\n')
		case r < ' ', r >= 0x7f && r < 0xa0, r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069:
			out.WriteRune(utf8.RuneError)
		default:
			out.WriteRune(r)
		}
	}
	return out.String()
}

func fromUTF16(data []byte, low, high int) []byte {
	units := make([]uint16, len(data)/2)
	for i := range units {
		units[i] = uint16(data[2*i+low]) | uint16(data[2*i+high])<<8
	}
	return []byte(string(utf16.Decode(units)))
}

// tidyJSON lays out JSON that was written as one line. A file somebody already
// laid out stays as it is.
func tidyJSON(text string) (string, bool) {
	if len(text) < 80 || strings.Count(text, "\n") > len(text)/400 {
		return text, false
	}
	var out bytes.Buffer
	if err := json.Indent(&out, []byte(text), "", "  "); err != nil || out.Len() > 4*readMaxBytes {
		return text, false
	}
	return out.String(), true
}

// boundText keeps the first lines and the start of each long line.
func boundText(text string, limit int) (string, bool) {
	cut, lines, start := false, 0, 0
	var out strings.Builder
	for start <= len(text) {
		if lines == limit {
			return out.String(), true
		}
		end := strings.IndexByte(text[start:], '\n')
		if end < 0 {
			end = len(text)
		} else {
			end += start
		}
		line := text[start:end]
		if len(line) > readMaxLine {
			at := readMaxLine
			for !utf8.RuneStart(line[at]) {
				at--
			}
			line, cut = line[:at]+"…", true
		}
		if lines > 0 {
			out.WriteByte('\n')
		}
		out.WriteString(line)
		lines++
		start = end + 1
	}
	return out.String(), cut
}

// localPicture is where a Markdown picture lies on this computer, or "" when it
// is on the web or not there. Nothing is ever fetched for it.
func localPicture(dir, link string) string {
	if link == "" || strings.Contains(link, ":") || strings.HasPrefix(link, "//") || strings.HasPrefix(link, "#") {
		return ""
	}
	link, _, _ = strings.Cut(link, "#")
	link, _, _ = strings.Cut(link, "?")
	path := filepath.Clean(link)
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return path
}
