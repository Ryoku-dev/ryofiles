// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// The kinds a piece of code can have. The window gives each its colour.
const (
	inkPlain    = ' '
	inkKeyword  = 'k'
	inkType     = 't'
	inkString   = 's'
	inkComment  = 'c'
	inkNumber   = 'n'
	inkFunction = 'f'
	inkKey      = 'p' // the name in "name: value"
	inkVariable = 'v'
	inkMeta     = 'm' // #include, @decorator, a diff's headers
	inkAdded    = '+'
	inkRemoved  = '-'
)

// inkWriter collects pieces line by line. Everything it is given comes out
// again in the same order, so a mistake can only colour text wrongly, never
// change it.
type inkWriter struct {
	lines [][]piece
	line  []piece
	run   strings.Builder
	kind  byte
}

func (w *inkWriter) add(kind byte, text string) {
	for {
		head, rest, more := strings.Cut(text, "\n")
		if head != "" {
			// Blanks join whatever is beside them.
			if kind != w.kind && w.run.Len() > 0 && strings.TrimSpace(head) != "" {
				w.flush()
			}
			if w.run.Len() == 0 || strings.TrimSpace(head) != "" {
				w.kind = kind
			}
			w.run.WriteString(head)
		}
		if !more {
			return
		}
		w.flush()
		w.lines = append(w.lines, w.line)
		w.line, text = []piece{}, rest
	}
}

func (w *inkWriter) flush() {
	if w.run.Len() > 0 {
		w.line = append(w.line, string(w.kind)+w.run.String())
		w.run.Reset()
	}
}

func (w *inkWriter) finish() [][]piece {
	w.flush()
	return append(w.lines, w.line)
}

// highlight splits text into lines of coloured pieces. It reads the text once
// from start to end, so its time grows with the length alone.
func highlight(text string, spec *language) [][]piece {
	w := &inkWriter{line: []piece{}}
	switch {
	case spec == nil:
		w.add(inkPlain, text)
	case spec == diffLanguage:
		diffInk(w, text)
	case spec == markdownLanguage:
		markdownInk(w, text)
	case spec.markup:
		markupInk(w, text)
	default:
		codeInk(w, text, spec)
	}
	return w.finish()
}

func codeInk(w *inkWriter, text string, spec *language) {
	for i := 0; i < len(text); {
		rest := text[i:]
		c := rest[0]
		lineStart := i == 0 || text[i-1] == '\n'
		if spec.hashMeta && c == '#' && strings.TrimSpace(text[strings.LastIndexByte(text[:i], '\n')+1:i]) == "" {
			i += w.until(inkMeta, rest, lineEnd(rest))
			continue
		}
		if n := spec.commentAt(rest, lineStart || text[i-1] <= ' ' || strings.IndexByte(";(){}", text[i-1]) >= 0); n > 0 {
			i += w.until(inkComment, rest, n)
			continue
		}
		if n := spec.stringAt(rest); n > 0 {
			kind := byte(inkString)
			if spec.names(rest[n:]) {
				kind = inkKey
			}
			i += w.until(kind, rest, n)
			continue
		}
		switch {
		case c == '$' && spec.dollar:
			i += w.until(inkVariable, rest, dollarName(rest))
		case c == '@' && len(rest) > 1 && isWordStart(rune(rest[1])):
			i += w.until(inkMeta, rest, 1+wordLength(rest[1:]))
		case c >= '0' && c <= '9':
			i += w.until(inkNumber, rest, numberLength(rest))
		case isWordStart(firstRune(rest)):
			n := wordLength(rest)
			for spec.dashes && n < len(rest)-1 && rest[n] == '-' && isWordStart(firstRune(rest[n+1:])) {
				n += 1 + wordLength(rest[n+1:])
			}
			i += w.until(spec.wordKind(rest[:n], rest[n:]), rest, n)
		default:
			_, size := utf8.DecodeRuneInString(rest)
			i += w.until(inkPlain, rest, size)
		}
	}
}

func (w *inkWriter) until(kind byte, rest string, n int) int {
	w.add(kind, rest[:n])
	return n
}

func (l *language) commentAt(rest string, spaced bool) int {
	for _, mark := range l.lineComments {
		// "#" in a path or an address is no comment.
		if strings.HasPrefix(rest, mark) && (mark != "#" && mark != ";" || spaced) {
			return lineEnd(rest)
		}
	}
	if l.open != "" && strings.HasPrefix(rest, l.open) {
		if end := strings.Index(rest[len(l.open):], l.close); end >= 0 {
			return len(l.open) + end + len(l.close)
		}
		return len(rest)
	}
	return 0
}

func (l *language) stringAt(rest string) int {
	for _, mark := range l.longStrings {
		if strings.HasPrefix(rest, mark) {
			if end := strings.Index(rest[len(mark):], mark); end >= 0 {
				return end + 2*len(mark)
			}
			return len(rest)
		}
	}
	if strings.IndexByte(l.quotes, rest[0]) < 0 {
		return 0
	}
	for i := 1; i < len(rest); i++ {
		switch rest[i] {
		case '\\':
			i++
		case rest[0]:
			return i + 1
		case '\n':
			// A quote that never closes is an apostrophe or a mistake: colour
			// only the mark, so the rest of the file stays right.
			return 0
		}
	}
	return 0
}

func (l *language) wordKind(word, after string) byte {
	probe := word
	if l.anyCase {
		probe = strings.ToLower(word)
	}
	if l.names(after) {
		return inkKey
	}
	if kind, ok := l.words[probe]; ok {
		return kind
	}
	if strings.HasPrefix(after, "(") && !l.keysOnly {
		return inkFunction
	}
	if l.capitals && word[0] >= 'A' && word[0] <= 'Z' {
		return inkType
	}
	return inkPlain
}

// diffInk colours whole lines by what happened to them.
func diffInk(w *inkWriter, text string) {
	for i, line := range strings.Split(text, "\n") {
		if i > 0 {
			w.add(inkPlain, "\n")
		}
		kind := byte(inkPlain)
		switch {
		case strings.HasPrefix(line, "+++"), strings.HasPrefix(line, "---"), strings.HasPrefix(line, "@@"),
			strings.HasPrefix(line, "diff "), strings.HasPrefix(line, "index "):
			kind = inkMeta
		case strings.HasPrefix(line, "+"):
			kind = inkAdded
		case strings.HasPrefix(line, "-"):
			kind = inkRemoved
		}
		w.add(kind, line)
	}
}

// markdownInk colours Markdown as it is written, for the view of the source.
func markdownInk(w *inkWriter, text string) {
	fenced := false
	for i, line := range strings.Split(text, "\n") {
		if i > 0 {
			w.add(inkPlain, "\n")
		}
		trimmed := strings.TrimSpace(line)
		fence := strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")
		switch {
		case fence:
			fenced = !fenced
			w.add(inkMeta, line)
		case fenced:
			w.add(inkString, line)
		case strings.HasPrefix(trimmed, "#"):
			w.add(inkKeyword, line)
		case strings.HasPrefix(trimmed, ">"):
			w.add(inkComment, line)
		default:
			w.add(inkPlain, line)
		}
	}
}

// markupInk colours HTML, XML and SVG: tags, the names in them and their values.
func markupInk(w *inkWriter, text string) {
	for i := 0; i < len(text); {
		rest := text[i:]
		if strings.HasPrefix(rest, "<!--") {
			n := strings.Index(rest, "-->")
			if n < 0 {
				n = len(rest) - 3
			}
			i += w.until(inkComment, rest, n+3)
			continue
		}
		if rest[0] != '<' || len(rest) < 2 || rest[1] <= ' ' {
			n := strings.IndexByte(rest[1:], '<')
			if n < 0 {
				n = len(rest) - 1
			}
			i += w.until(inkPlain, rest, n+1)
			continue
		}
		n := 1
		for n < len(rest) && (strings.IndexByte("/!?", rest[n]) >= 0 || isMarkupName(rest[n])) {
			n++
		}
		i += w.until(inkKeyword, rest, n)
		for i < len(text) && text[i] != '>' && text[i] != '<' {
			rest = text[i:]
			switch {
			case rest[0] == '"' || rest[0] == '\'':
				end := strings.IndexByte(rest[1:], rest[0])
				if end < 0 {
					end = len(rest) - 2
				}
				i += w.until(inkString, rest, end+2)
			case isMarkupName(rest[0]):
				n := 1
				for n < len(rest) && isMarkupName(rest[n]) {
					n++
				}
				i += w.until(inkKey, rest, n)
			default:
				_, size := utf8.DecodeRuneInString(rest)
				i += w.until(inkPlain, rest, size)
			}
		}
		if i < len(text) && text[i] == '>' {
			i += w.until(inkKeyword, text[i:], 1)
		}
	}
}

func isMarkupName(c byte) bool {
	return c == '-' || c == ':' || c == '_' || c == '.' || c >= '0' && c <= '9' || c|0x20 >= 'a' && c|0x20 <= 'z'
}

func lineEnd(s string) int {
	if n := strings.IndexByte(s, '\n'); n >= 0 {
		return n
	}
	return len(s)
}

func firstRune(s string) rune {
	r, _ := utf8.DecodeRuneInString(s)
	return r
}

func isWordStart(r rune) bool { return r == '_' || unicode.IsLetter(r) }

func wordLength(s string) int {
	for i, r := range s {
		if r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return i
		}
	}
	return len(s)
}

func numberLength(s string) int {
	n := 1
	for n < len(s) && (s[n] == '.' && n+1 < len(s) && s[n+1] >= '0' && s[n+1] <= '9' || s[n] == '_' || s[n] >= '0' && s[n] <= '9' || s[n]|0x20 >= 'a' && s[n]|0x20 <= 'z') {
		n++
	}
	return n
}

func dollarName(s string) int {
	if strings.HasPrefix(s, "${") {
		if end := strings.IndexByte(s[:lineEnd(s)], '}'); end > 0 {
			return end + 1
		}
	}
	if n := wordLength(s[1:]); n > 0 {
		return n + 1
	}
	if len(s) > 1 && strings.IndexByte("@*#?!-$", s[1]) >= 0 {
		return 2
	}
	return 1
}

// names reports whether what follows a word makes it the name of a value. Code
// writes "name:" tight; data may leave a gap, and may use "=".
func (l *language) names(after string) bool {
	if !l.keys {
		return false
	}
	gap := strings.TrimLeft(after[:min(len(after), 40)], " ")
	if l.keysOnly {
		after = gap
	}
	return strings.HasPrefix(after, ":") && !strings.HasPrefix(after, "::") ||
		(l.keysOnly || l.equals) && strings.HasPrefix(gap, "=") && !strings.HasPrefix(gap, "==")
}
