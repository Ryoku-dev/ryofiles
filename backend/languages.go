// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"path/filepath"
	"strings"
)

// language says how one language writes its comments, strings and names. It is
// enough to colour code for reading; it does not check the code.
type language struct {
	name         string
	lineComments []string
	open, close  string // a comment over several lines
	quotes       string
	longStrings  []string // strings that may run over several lines
	words        map[string]byte
	keys         bool // "name:" is the name of a value
	keysOnly     bool // data: no functions
	equals       bool // "name =" is one as well
	capitals     bool // a capital letter starts a type
	dollar       bool // $name is a variable
	dashes       bool // names may-have-dashes
	hashMeta     bool // a line that starts with # is an instruction
	anyCase      bool
	markup       bool
}

func words(keywords, types string) map[string]byte {
	out := map[string]byte{}
	for _, word := range strings.Fields(keywords) {
		out[word] = inkKeyword
	}
	for _, word := range strings.Fields(types) {
		out[word] = inkType
	}
	return out
}

const (
	cWords = "auto break case const continue default do else enum extern for goto if inline register restrict return sizeof static struct switch typedef union volatile while"
	cTypes = "bool char double float int long short signed unsigned void size_t ssize_t int8_t int16_t int32_t int64_t uint8_t uint16_t uint32_t uint64_t true false NULL nullptr"
	jsBase = "as async await break case catch class const continue debugger default delete do else export extends finally for from function if import in instanceof let new of return static super switch this throw try typeof var void while with yield"
	jsType = "true false null undefined NaN Infinity"
)

var (
	markdownLanguage = &language{name: "Markdown"}
	diffLanguage     = &language{name: "Diff"}
	jsonLanguage     = &language{name: "JSON", lineComments: []string{"//"}, open: "/*", close: "*/", quotes: `"`, keys: true, keysOnly: true, words: words("", "true false null")}

	languageByExtension = map[string]*language{}
	languageByName      = map[string]*language{}
	languageByShebang   = map[string]*language{}
)

func init() {
	slash := []string{"//"}
	hash := []string{"#"}
	add := func(l *language, endings string) *language {
		for _, ending := range strings.Fields(endings) {
			languageByExtension["."+ending] = l
		}
		return l
	}
	add(markdownLanguage, "md markdown mdown mkd")
	add(diffLanguage, "diff patch")
	add(jsonLanguage, "json jsonc json5 jsonl ndjson webmanifest")
	add(&language{name: "Go", lineComments: slash, open: "/*", close: "*/", quotes: `"'`, longStrings: []string{"`"},
		words: words("break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var",
			"any bool byte comparable complex64 complex128 error float32 float64 int int8 int16 int32 int64 rune string uint uint8 uint16 uint32 uint64 uintptr true false nil iota")}, "go")
	js := add(&language{name: "JavaScript", lineComments: slash, open: "/*", close: "*/", quotes: `"'`, longStrings: []string{"`"}, capitals: true, words: words(jsBase, jsType)}, "js mjs cjs jsx")
	add(&language{name: "TypeScript", lineComments: slash, open: "/*", close: "*/", quotes: `"'`, longStrings: []string{"`"}, capitals: true,
		words: words(jsBase+" abstract declare enum implements interface keyof namespace private protected public readonly satisfies type", jsType+" any boolean never number object string unknown")}, "ts tsx mts cts")
	add(&language{name: "QML", lineComments: slash, open: "/*", close: "*/", quotes: `"'`, longStrings: []string{"`"}, capitals: true, keys: true,
		words: words(jsBase+" alias component enum on pragma property readonly required signal", jsType+" bool color date double int list real string url var")}, "qml")
	python := add(&language{name: "Python", lineComments: hash, quotes: `"'`, longStrings: []string{`"""`, "'''"}, capitals: true,
		words: words("and as assert async await break class continue def del elif else except finally for from global if import in is lambda match nonlocal not or pass raise return try while with yield case", "True False None self cls int str float bool list dict set tuple bytes object")}, "py pyi pyw")
	shell := add(&language{name: "Shell", lineComments: hash, quotes: `"'`, dollar: true, dashes: true,
		words: words("if then else elif fi for while until do done case esac in function return exit local export readonly declare set unset shift trap source eval exec break continue select time end and or not begin switch",
			"true false echo printf cd test read")}, "sh bash zsh fish ksh")
	add(&language{name: "Rust", lineComments: slash, open: "/*", close: "*/", quotes: `"`, capitals: true,
		words: words("as async await break const continue crate dyn else enum extern fn for if impl in let loop match mod move mut pub ref return self Self static struct super trait type unsafe use where while",
			"bool char f32 f64 i8 i16 i32 i64 i128 isize str u8 u16 u32 u64 u128 usize true false None Some Ok Err")}, "rs")
	add(&language{name: "C", lineComments: slash, open: "/*", close: "*/", quotes: `"'`, hashMeta: true, words: words(cWords, cTypes)}, "c h")
	add(&language{name: "C++", lineComments: slash, open: "/*", close: "*/", quotes: `"'`, hashMeta: true, capitals: true,
		words: words(cWords+" alignas alignof catch class concept consteval constexpr constinit co_await co_return co_yield decltype delete explicit export final friend import module mutable namespace new noexcept operator override private protected public requires static_assert template this throw try typename using virtual", cTypes+" string vector map")}, "cpp cc cxx hpp hh hxx ino glsl frag vert")
	add(&language{name: "Java", lineComments: slash, open: "/*", close: "*/", quotes: `"'`, longStrings: []string{`"""`}, capitals: true,
		words: words("abstract assert break case catch class const continue default do else enum extends final finally for goto if implements import instanceof interface native new package private protected public record return sealed static strictfp super switch synchronized this throw throws transient try var volatile while yield",
			"boolean byte char double float int long short void true false null")}, "java")
	add(&language{name: "Kotlin", lineComments: slash, open: "/*", close: "*/", quotes: `"'`, longStrings: []string{`"""`}, capitals: true, dollar: true,
		words: words("abstract actual annotation as break by catch class companion const constructor continue data do else enum expect external final finally for fun if import in infix init inline inner interface internal is lateinit object open operator out override package private protected public reified return sealed super suspend tailrec this throw try typealias val var vararg when where while", "true false null")}, "kt kts")
	add(&language{name: "C#", lineComments: slash, open: "/*", close: "*/", quotes: `"'`, capitals: true, hashMeta: true,
		words: words("abstract as async await base break case catch checked class const continue default delegate do else enum event explicit extern finally fixed for foreach get goto if implicit in init interface internal is lock namespace new operator out override params partial private protected public readonly record ref return sealed set sizeof stackalloc static struct switch this throw try typeof unchecked unsafe using value var virtual volatile when where while yield",
			"bool byte char decimal double dynamic float int long object sbyte short string uint ulong ushort void true false null")}, "cs")
	add(&language{name: "Swift", lineComments: slash, open: "/*", close: "*/", quotes: `"`, longStrings: []string{`"""`}, capitals: true,
		words: words("actor as associatedtype async await break case catch class continue default defer deinit do else enum extension fallthrough fileprivate for func guard if import in init inout internal is let mutating open operator override private protocol public repeat required rethrows return self some static struct subscript super switch throw throws try typealias unowned var weak where while", "true false nil")}, "swift")
	add(&language{name: "Ruby", lineComments: hash, quotes: "\"'`", capitals: true,
		words: words("alias and begin break case class def defined do else elsif end ensure for if in module next not or redo rescue retry return self super then undef unless until when while yield require require_relative attr_accessor attr_reader", "true false nil")}, "rb rake gemspec")
	add(&language{name: "PHP", lineComments: []string{"//", "#"}, open: "/*", close: "*/", quotes: `"'`, capitals: true, dollar: true,
		words: words("abstract and array as break case catch class clone const continue declare default do echo else elseif enum extends final finally fn for foreach function global if implements include instanceof interface match namespace new or print private protected public readonly require require_once return static switch throw trait try use var while yield", "true false null int string bool float void")}, "php")
	lua := add(&language{name: "Lua", lineComments: []string{"--"}, open: "--[[", close: "]]", quotes: `"'`,
		words: words("and break do else elseif end for function goto if in local not or repeat return then until while", "true false nil self")}, "lua")
	add(&language{name: "Nix", lineComments: hash, open: "/*", close: "*/", quotes: `"`, longStrings: []string{"''"}, keys: true, equals: true, dashes: true,
		words: words("assert else if in inherit let or rec then with import", "true false null builtins")}, "nix")
	add(&language{name: "Zig", lineComments: slash, quotes: `"'`, capitals: true,
		words: words("align allowzero and anyframe anytype asm async await break callconv catch comptime const continue defer else enum errdefer error export extern fn for if inline noalias nosuspend or orelse packed pub resume return struct suspend switch test threadlocal try union unreachable usingnamespace var volatile while", "bool void u8 u16 u32 u64 usize i8 i16 i32 i64 isize f32 f64 true false null undefined")}, "zig")
	add(&language{name: "SQL", lineComments: []string{"--"}, open: "/*", close: "*/", quotes: `"'`, anyCase: true,
		words: words("add all alter and as asc begin between by case check column commit constraint create cross default delete desc distinct drop else end except exists foreign from full group having if in index inner insert intersect into is join key left like limit not null offset on or order outer primary references returning right rollback select set table then transaction trigger union unique update using values view when where with",
			"bigint blob boolean char date datetime decimal double float int integer json jsonb numeric real serial smallint text time timestamp uuid varchar true false")}, "sql")
	add(&language{name: "CSS", open: "/*", close: "*/", quotes: `"'`, keys: true, dashes: true, words: words("important", "auto none inherit initial unset")}, "css")
	add(&language{name: "SCSS", lineComments: slash, open: "/*", close: "*/", quotes: `"'`, keys: true, dashes: true, dollar: true, words: words("important", "auto none inherit initial unset")}, "scss sass less")
	add(&language{name: "HTML", markup: true}, "html htm xhtml vue svelte")
	add(&language{name: "XML", markup: true}, "xml svg xsl xsd plist ui kdl rss atom")
	yaml := add(&language{name: "YAML", lineComments: hash, quotes: `"'`, keys: true, keysOnly: true, dashes: true, words: words("", "true false null yes no on off")}, "yaml yml")
	add(&language{name: "TOML", lineComments: hash, quotes: `"'`, longStrings: []string{`"""`, "'''"}, keys: true, keysOnly: true, dashes: true, words: words("", "true false")}, "toml")
	conf := add(&language{name: "Settings", lineComments: []string{"#", ";"}, quotes: `"`, keys: true, keysOnly: true, dashes: true, words: words("", "true false yes no on off")}, "ini conf cfg desktop service timer socket mount target rules properties env editorconfig")
	makeFile := add(&language{name: "Makefile", lineComments: hash, quotes: `"'`, dollar: true, dashes: true, keys: true, equals: true, words: words("include define endef ifeq ifneq ifdef ifndef else endif export override", "")}, "mk mak")
	docker := add(&language{name: "Dockerfile", lineComments: hash, quotes: `"'`, dollar: true, dashes: true,
		words: words("ADD ARG AS CMD COPY ENTRYPOINT ENV EXPOSE FROM HEALTHCHECK LABEL ONBUILD RUN SHELL STOPSIGNAL USER VOLUME WORKDIR", "")}, "dockerfile")
	cmake := add(&language{name: "CMake", lineComments: hash, quotes: `"`, dollar: true, words: words("if elseif else endif foreach endforeach while endwhile function endfunction macro endmacro include return", "ON OFF TRUE FALSE")}, "cmake")

	for name, l := range map[string]*language{
		"makefile": makeFile, "gnumakefile": makeFile, "dockerfile": docker, "containerfile": docker, "cmakelists.txt": cmake,
		"pkgbuild": shell, ".bashrc": shell, ".bash_profile": shell, ".profile": shell, ".zshrc": shell, ".zshenv": shell,
		".gitignore": conf, ".gitconfig": conf, ".env": conf, "gemfile": languageByExtension[".rb"], ".clang-format": yaml,
	} {
		languageByName[name] = l
	}
	// A file the reader can colour is a text file to the rest of the app too.
	// SVG stays a plain file; see kindByExtension.
	for ending := range languageByExtension {
		if _, known := kindByExtension[ending]; !known && ending != ".svg" {
			kindByExtension[ending] = KindText
		}
	}
	for name, l := range map[string]*language{
		"sh": shell, "bash": shell, "zsh": shell, "fish": shell, "dash": shell, "python": python, "python3": python,
		"node": js, "bun": js, "deno": js, "lua": lua, "ruby": languageByExtension[".rb"], "php": languageByExtension[".php"],
	} {
		languageByShebang[name] = l
	}
}

// languageFor picks a language by the file's name, or by its first line when
// the name says nothing. nil is plain text.
func languageFor(path, text string) *language {
	name := strings.ToLower(filepath.Base(path))
	if l := languageByName[name]; l != nil {
		return l
	}
	if l := languageByExtension[filepath.Ext(name)]; l != nil {
		return l
	}
	first := text[:min(lineEnd(text), 200)]
	if after, ok := strings.CutPrefix(first, "#!"); ok {
		fields := strings.Fields(after)
		for i := len(fields) - 1; i >= 0; i-- {
			if l := languageByShebang[filepath.Base(fields[i])]; l != nil {
				return l
			}
		}
	}
	return nil
}

// languageNamed is for a fence in Markdown: ```go, ```python, ```sh.
func languageNamed(name string) *language {
	name = strings.ToLower(name)
	if l := languageByExtension["."+name]; l != nil {
		return l
	}
	if l := languageByShebang[name]; l != nil {
		return l
	}
	for _, l := range languageByExtension {
		if strings.EqualFold(l.name, name) {
			return l
		}
	}
	return nil
}
