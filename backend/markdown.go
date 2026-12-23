// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"html"
	"regexp"
	"strings"
)

// The kinds a piece of a Markdown page can have, beside ' ' for plain words.
const (
	markBold   = 'b'
	markItalic = 'i'
	markBoth   = 'B'
	markCode   = 'c'
	markLink   = 'l'
	markStrike = 's'
)

// markPairMost is how far a mark looks for its partner. It keeps a page of
// lone marks from being searched again and again.
const (
	markPairMost = 4000
	markLinkMost = 600
)

var (
	mdHeading = regexp.MustCompile(`^(#{1,6})(?:\s+(.*?))?(?:\s+#+)?\s*$`)
	mdItem    = regexp.MustCompile(`^(\s*)([-*+]|\d{1,9}[.)])\s+(.*)$`)
	mdTask    = regexp.MustCompile(`^\[([ xX])\]\s+(.*)$`)
	mdRule    = regexp.MustCompile(`^\s{0,3}(?:(?:-\s*){3,}|(?:\*\s*){3,}|(?:_\s*){3,})$`)
	mdSplit   = regexp.MustCompile(`^\s*\|?\s*:?-+:?\s*(?:\|\s*:?-+:?\s*)*\|?\s*$`)
	mdPicture = regexp.MustCompile(`^!\[([^\]]*)\]\(\s*<?([^\s)>]*)>?[^)]*\)$`)
	mdTag     = regexp.MustCompile(`</?[a-zA-Z][a-zA-Z0-9-]*(?:\s[^<>]*)?/?>|<!--.*?-->`)
	mdTagPic  = regexp.MustCompile(`(?i)<img\s[^<>]*>`)
	mdTagAttr = regexp.MustCompile(`(?i)\b(src|alt)\s*=\s*["']([^"']*)["']`)
)

// markdownPage turns Markdown into the items of a page. It knows what notes and
// READMEs use, and shows everything else as the words that are there. dir is
// the file's folder, for the pictures it names.
func markdownPage(text, dir string) []TextBlock {
	lines := strings.Split(text, "\n")
	blocks := []TextBlock{}
	var words []string
	quote := false
	flush := func() {
		if len(words) == 0 {
			return
		}
		kind := "p"
		if quote {
			kind = "quote"
		}
		if pieces := markInk(strings.Join(words, " ")); len(pieces) > 0 {
			blocks = append(blocks, TextBlock{Kind: kind, Pieces: pieces})
		}
		words, quote = nil, false
	}
	i := 0
	if len(lines) > 2 && lines[0] == "---" {
		// Settings at the head of a note.
		for end := 1; end < len(lines) && end < 60; end++ {
			if lines[end] == "---" {
				blocks = append(blocks, TextBlock{Kind: "code", Name: "YAML", Lines: highlight(strings.Join(lines[1:end], "\n"), languageNamed("yaml"))})
				i = end + 1
				break
			}
		}
	}
	comment := false
	for ; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if comment || strings.HasPrefix(trimmed, "<!--") {
			comment = !strings.Contains(trimmed, "-->")
			continue
		}
		if fence := fenceOf(trimmed); fence != "" {
			flush()
			name, _, _ := strings.Cut(strings.TrimSpace(strings.TrimLeft(trimmed, fence[:1])), " ")
			lead := len(line) - len(strings.TrimLeft(line, " "))
			var code []string
			for i++; i < len(lines) && !(strings.HasPrefix(strings.TrimSpace(lines[i]), fence) && strings.Trim(strings.TrimSpace(lines[i]), fence[:1]) == ""); i++ {
				code = append(code, lines[i][min(lead, len(lines[i])-len(strings.TrimLeft(lines[i], " "))):])
			}
			spec := languageNamed(name)
			if spec != nil {
				name = spec.name
			}
			blocks = append(blocks, TextBlock{Kind: "code", Name: name, Lines: highlight(strings.Join(code, "\n"), spec)})
			continue
		}
		if trimmed == "" {
			flush()
			continue
		}
		if len(words) > 0 && !quote && (strings.Trim(trimmed, "=") == "" || strings.Trim(trimmed, "-") == "" && len(trimmed) > 1) {
			level := 1
			if trimmed[0] == '-' {
				level = 2
			}
			blocks = append(blocks, TextBlock{Kind: "h", Level: level, Pieces: markInk(strings.Join(words, " "))})
			words = nil
			continue
		}
		if m := mdHeading.FindStringSubmatch(line); m != nil {
			flush()
			if pieces := markInk(m[2]); len(pieces) > 0 {
				blocks = append(blocks, TextBlock{Kind: "h", Level: len(m[1]), Pieces: pieces})
			}
			continue
		}
		if mdRule.MatchString(line) {
			flush()
			blocks = append(blocks, TextBlock{Kind: "rule"})
			continue
		}
		if m := mdItem.FindStringSubmatch(line); m != nil {
			flush()
			block := TextBlock{Kind: "li", Level: min(len(m[1])/2, 6), Mark: "•"}
			if m[2][0] >= '0' && m[2][0] <= '9' {
				block.Mark = strings.TrimRight(m[2], ".)") + "."
			}
			body := m[3]
			if task := mdTask.FindStringSubmatch(body); task != nil {
				block.Mark, body = "todo", task[2]
				if task[1] != " " {
					block.Mark = "done"
				}
			}
			// Lines that belong to the item are written under its words.
			for i+1 < len(lines) && continuesItem(lines[i+1]) {
				i++
				body += " " + strings.TrimSpace(lines[i])
			}
			block.Pieces = markInk(body)
			blocks = append(blocks, block)
			continue
		}
		if strings.HasPrefix(trimmed, ">") {
			if !quote {
				flush()
			}
			quote = true
			body := strings.TrimSpace(strings.TrimLeft(trimmed, "> "))
			if body == "" {
				flush()
			} else {
				words = append(words, body)
			}
			continue
		}
		if len(words) == 0 && strings.Contains(line, "|") && i+1 < len(lines) && strings.Contains(lines[i+1], "-") && mdSplit.MatchString(lines[i+1]) {
			rows := [][][]piece{tableRow(line)}
			for i += 2; i < len(lines) && strings.Contains(lines[i], "|"); i++ {
				rows = append(rows, tableRow(lines[i]))
			}
			i--
			blocks = append(blocks, TextBlock{Kind: "table", Rows: rows})
			continue
		}
		if m := mdPicture.FindStringSubmatch(trimmed); m != nil {
			flush()
			blocks = append(blocks, TextBlock{Kind: "image", Name: spelled(m[1]), Path: localPicture(dir, m[2]), Mark: m[2]})
			continue
		}
		for _, tag := range mdTagPic.FindAllString(trimmed, 4) {
			flush()
			block := TextBlock{Kind: "image"}
			for _, attr := range mdTagAttr.FindAllStringSubmatch(tag, 8) {
				if strings.EqualFold(attr[1], "src") {
					block.Mark, block.Path = attr[2], localPicture(dir, attr[2])
				} else {
					block.Name = spelled(attr[2])
				}
			}
			blocks = append(blocks, block)
		}
		if plain := strings.TrimSpace(mdTag.ReplaceAllString(trimmed, "")); plain != "" {
			words = append(words, trimmed)
		}
	}
	flush()
	return blocks
}

func fenceOf(line string) string {
	for _, mark := range []string{"`", "~"} {
		if n := len(line) - len(strings.TrimLeft(line, mark)); n >= 3 && (mark == "~" || !strings.Contains(line[n:], "`")) {
			return line[:n]
		}
	}
	return ""
}

func continuesItem(line string) bool {
	trimmed := strings.TrimSpace(line)
	return trimmed != "" && strings.HasPrefix(line, "  ") && !mdItem.MatchString(line) && fenceOf(trimmed) == "" && !strings.HasPrefix(trimmed, ">") && !strings.HasPrefix(trimmed, "|")
}

func tableRow(line string) [][]piece {
	line = strings.TrimSpace(line)
	line = strings.TrimSuffix(strings.TrimPrefix(line, "|"), "|")
	cells := strings.Split(strings.ReplaceAll(line, `\|`, "\x00"), "|")
	row := make([][]piece, 0, len(cells))
	for _, cell := range cells[:min(len(cells), 12)] {
		row = append(row, markInk(strings.ReplaceAll(strings.TrimSpace(cell), "\x00", "|")))
	}
	return row
}

// markInk reads the marks inside a line of words.
func markInk(text string) []piece {
	pieces := []piece{}
	var run strings.Builder
	flush := func() {
		if run.Len() > 0 {
			pieces = append(pieces, string(inkPlain)+spelled(run.String()))
			run.Reset()
		}
	}
	put := func(kind byte, words string) {
		flush()
		if words != "" {
			pieces = append(pieces, string(kind)+words)
		}
	}
	for i := 0; i < len(text); {
		rest := text[i:min(len(text), i+markPairMost)]
		switch c := rest[0]; c {
		case '\\':
			if len(rest) > 1 && strings.IndexByte("\\`*_{}[]()#+-.!|<>~", rest[1]) >= 0 {
				run.WriteByte(rest[1])
				i += 2
				continue
			}
		case '`':
			n := len(rest) - len(strings.TrimLeft(rest, "`"))
			if end := strings.Index(rest[n:], rest[:n]); end > 0 {
				put(markCode, strings.TrimSpace(rest[n:n+end]))
				i += 2*n + end
				continue
			}
		case '*', '_', '~':
			n := len(rest) - len(strings.TrimLeft(rest, string(c)))
			before := i == 0 || !isWordStart(rune(text[i-1])) && text[i-1] < 0x80
			if n <= 3 && len(rest) > n && rest[n] != ' ' && (c == '*' || before) && (c != '~' || n == 2) {
				if end := strings.Index(rest[n:], rest[:n]); end > 0 && rest[n+end-1] != ' ' {
					after := rest[2*n+end:]
					if c == '*' || after == "" || !isWordStart(firstRune(after)) {
						kind := []byte{markItalic, markBold, markBoth}[n-1]
						if c == '~' {
							kind = markStrike
						}
						put(kind, unmarked(rest[n:n+end]))
						i += 2*n + end
						continue
					}
				}
			}
		case '!', '[':
			at := 0
			if c == '!' {
				at = 1
			}
			if words, link, n := linkAt(rest[at:min(len(rest), markLinkMost)]); n > 0 {
				if c == '!' {
					put(markItalic, unmarked(words))
				} else {
					put(markLink, link+"\n"+unmarked(words))
				}
				i += at + n
				continue
			}
		case '<':
			if end := strings.IndexByte(rest, '>'); end > 0 {
				if inside := rest[1:end]; isWebLink(inside) && !strings.Contains(inside, " ") {
					put(markLink, inside+"\n"+inside)
					i += end + 1
					continue
				}
				if mdTag.MatchString(rest[:end+1]) {
					i += end + 1
					continue
				}
			}
		case 'h':
			if isWebLink(rest) && (i == 0 || !isWordStart(rune(text[i-1]))) {
				end := strings.IndexAny(rest, " <>\"|")
				if end < 0 {
					end = len(rest)
				}
				link := strings.TrimRight(rest[:end], ".,;:!?)'*_")
				put(markLink, link+"\n"+link)
				i += len(link)
				continue
			}
		}
		// A run of the same mark that opened nothing is only itself.
		n := 1
		for strings.IndexByte("*_`~", rest[0]) >= 0 && n < len(rest) && rest[n] == rest[0] {
			n++
		}
		run.WriteString(rest[:n])
		i += n
	}
	flush()
	return pieces
}

func isWebLink(s string) bool {
	return strings.HasPrefix(s, "https://") && len(s) > 8 || strings.HasPrefix(s, "http://") && len(s) > 7
}

// linkAt reads "[words](address)" and "[words][name]" at the start of s.
func linkAt(s string) (words, link string, n int) {
	depth, end := 0, -1
	for i := 0; i < len(s) && end < 0; i++ {
		switch s[i] {
		case '\\':
			i++
		case '[':
			depth++
		case ']':
			if depth--; depth == 0 {
				end = i
			}
		}
	}
	if end < 1 || end+1 >= len(s) || s[end+1] != '(' {
		return "", "", 0
	}
	stop := strings.IndexByte(s[end:], ')')
	if stop < 0 {
		return "", "", 0
	}
	link, _, _ = strings.Cut(strings.TrimSpace(s[end+2:end+stop]), " ")
	return s[1:end], strings.Trim(link, "<>"), end + stop + 1
}

// unmarked is the words of a piece that already has its kind: marks inside it
// go, their words stay.
func unmarked(words string) string {
	if words2, _, n := linkAt(strings.TrimPrefix(words, "!")); n > 0 && n >= len(words)-1 {
		words = words2
	}
	words = mdTag.ReplaceAllString(words, "")
	words = strings.NewReplacer("**", "", "__", "", "`", "", "~~", "").Replace(words)
	return spelled(words)
}

// spelled writes out names such as &amp;. One can spell a control character
// too, which the file itself is not allowed to bring in.
func spelled(words string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' || r >= 0x7f && r < 0xa0 || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			return ' '
		}
		return r
	}, html.UnescapeString(words))
}
