// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

// A file the editor takes fits in one request with every character escaped.
// A larger one can still be read.
const (
	editMaxBytes = 480 << 10
	editMaxLine  = 20000
)

// modeForce saves over a file that changed since it was opened.
const modeForce = "force"

// EditTextResult is a file as it is written, for the editor.
type EditTextResult struct {
	Path     string `json:"path"`
	Form     string `json:"form"` // text, code, markdown or secret
	Language string `json:"language"`
	Text     string `json:"text"`
	// Stamp names this version of the file. saveText refuses another one.
	Stamp string `json:"stamp"`
	// Tidy says it is one long line that readText lays out to be read.
	Tidy     bool `json:"tidy"`
	Writable bool `json:"writable"`
}

// SaveTextResult is the reply to saveText.
type SaveTextResult struct {
	Path  string `json:"path"`
	Stamp string `json:"stamp"`
}

// InkTextResult has the colours of some lines of a text that is being written.
type InkTextResult struct {
	From  int       `json:"from"`
	Lines [][]piece `json:"lines"`
}

func textStamp(info os.FileInfo) string {
	inode := uint64(0)
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		inode = stat.Ino
	}
	return fmt.Sprintf("%d-%d-%d", inode, info.Size(), info.ModTime().UnixNano())
}

// editText reads a whole file for the editor. It refuses one that would not come
// back byte for byte after a save.
func editText(path string, reveal bool) (EditTextResult, *APIError) {
	clean, pathErr := expandPath(path)
	if pathErr != nil {
		return EditTextResult{}, pathErr
	}
	file, info, err := openSource(clean)
	if err != nil {
		return EditTextResult{}, apiError(errBadSource, msgBadSource)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, editMaxBytes+1))
	if err != nil {
		return EditTextResult{}, apiError(errBadSource, msgCouldNotRead)
	}
	text, _, _, ok := splitText(data)
	if !ok || len(data) > editMaxBytes {
		return EditTextResult{}, apiError(errUnsupported, msgReadHereOnly)
	}
	spec := languageFor(clean, text)
	if !reveal && keepsSecret(clean, text, spec) {
		return EditTextResult{Path: clean, Form: formSecret}, nil
	}
	result := EditTextResult{Path: clean, Form: "text", Text: text, Stamp: textStamp(info), Writable: unix.Access(clean, unix.W_OK) == nil}
	switch {
	case spec == markdownLanguage:
		result.Form, result.Language = "markdown", spec.name
	case spec != nil:
		result.Form, result.Language = "code", spec.name
	}
	if spec == jsonLanguage {
		_, result.Tidy = tidyJSON(text)
	}
	return result, nil
}

// splitText takes a file apart into its words, its line ends and its mark, or
// says that joinText could not put the same file together again. A sign that
// does not show, or that turns the order of the words round, is one of those:
// nobody should write in a line that reads other than it runs.
func splitText(data []byte) (text string, crlf, bom, ok bool) {
	rest, bom := bytes.CutPrefix(data, []byte("\ufeff"))
	if !utf8.Valid(rest) {
		return "", false, false, false
	}
	text = string(rest)
	if ends := strings.Count(text, "\r\n"); ends > 0 {
		if ends != strings.Count(text, "\n") {
			return "", false, false, false
		}
		text, crlf = strings.ReplaceAll(text, "\r\n", "\n"), true
	}
	line := 0
	for _, r := range text {
		line++
		switch {
		case r == '\n':
			line = 0
		case r == '\t':
		case r < ' ', r >= 0x7f && r < 0xa0, r == 0x2028, r == 0x2029, r >= 0x202a && r <= 0x202e,
			r >= 0x2066 && r <= 0x2069, r >= 0xfdd0 && r <= 0xfdef, r == '\ufeff', r == utf8.RuneError, line > editMaxLine:
			return "", false, false, false
		}
	}
	return text, crlf, bom, true
}

func joinText(text string, crlf, bom bool) []byte {
	if crlf {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	if bom {
		text = "\ufeff" + text
	}
	return []byte(text)
}

// saveText writes the editor's words back. The file must be the one that was
// opened, unless force says the reader knows it is not.
func saveText(path, text, stamp string, force bool) (SaveTextResult, *APIError) {
	clean, pathErr := expandPath(path)
	if pathErr != nil {
		return SaveTextResult{}, pathErr
	}
	if _, _, _, ok := splitText([]byte(text)); !ok || len(text) > editMaxBytes {
		return SaveTextResult{}, apiError(errUnsupported, msgTooLargeToSave)
	}
	// a link stays a link: what it leads to is written
	target, err := filepath.EvalSymlinks(clean)
	if errors.Is(err, os.ErrNotExist) && force {
		target, err = clean, nil
	}
	if err != nil {
		return SaveTextResult{}, classifyOpError(err)
	}

	crlf, bom := false, false
	file, info, err := openSource(target)
	switch {
	case err == nil:
		defer file.Close()
		if !force && textStamp(info) != stamp {
			return SaveTextResult{}, apiError(errChanged, msgChanged)
		}
		old, readErr := io.ReadAll(io.LimitReader(file, editMaxBytes+1))
		if readErr != nil {
			return SaveTextResult{}, apiError(errBadSource, msgCouldNotRead)
		}
		_, crlf, bom, _ = splitText(old)
	case errors.Is(err, os.ErrNotExist) && force:
		info = nil
	default:
		return SaveTextResult{}, classifyOpError(err)
	}
	if err := writeWhole(target, joinText(text, crlf, bom), info); err != nil {
		return SaveTextResult{}, classifyOpError(err)
	}
	after, err := os.Stat(target)
	if err != nil {
		return SaveTextResult{}, classifyOpError(err)
	}
	return SaveTextResult{Path: clean, Stamp: textStamp(after)}, nil
}

// writeWhole puts data in place of a file: all of it or nothing, also when the
// power goes. A file that carries more than a mode and an owner of its own (a
// second name, a list of rights, marks) would lose that in the exchange, so it
// is written where it lies.
func writeWhole(target string, data []byte, old os.FileInfo) error {
	dir, name := filepath.Split(target)
	folder, err := openDirNoSymlinks(filepath.Clean(dir))
	if err != nil {
		return err
	}
	defer unix.Close(folder)
	if old == nil {
		return writeNew(folder, name, name, data, nil)
	}
	stat, _ := old.Sys().(*syscall.Stat_t)
	marks, _ := unix.Listxattr(target, nil)
	if stat == nil || stat.Nlink > 1 || marks > 0 || int(stat.Uid) != os.Geteuid() || unix.Faccessat(folder, ".", unix.W_OK, 0) != nil {
		return writeInPlace(folder, name, data, stat)
	}
	for try := 0; ; try++ {
		part := fmt.Sprintf(".%.200s.%d-%d.part", name, os.Getpid(), try)
		if err := writeNew(folder, part, name, data, stat); !errors.Is(err, unix.EEXIST) || try > 8 {
			return err
		}
	}
}

func writeNew(folder int, part, name string, data []byte, like *syscall.Stat_t) error {
	fd, err := unix.Openat(folder, part, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if err != nil {
		return err
	}
	file := os.NewFile(uintptr(fd), part)
	_, err = file.Write(data)
	if err == nil && like != nil {
		if err = unix.Fchown(fd, -1, int(like.Gid)); err == nil {
			err = unix.Fchmod(fd, like.Mode&07777)
		}
	}
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil && part != name {
		err = unix.Renameat(folder, part, folder, name)
	}
	if err != nil {
		unix.Unlinkat(folder, part, 0)
		return err
	}
	unix.Fsync(folder)
	return nil
}

func writeInPlace(folder int, name string, data []byte, old *syscall.Stat_t) error {
	fd, err := unix.Openat(folder, name, unix.O_WRONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
	var now unix.Stat_t
	if err := unix.Fstat(fd, &now); err != nil || old == nil || now.Ino != old.Ino || now.Dev != old.Dev {
		return errNotRegular
	}
	// room for all of it first, so a full disk is found before a word is lost
	if grow := int64(len(data)) - now.Size; grow > 0 {
		if err := unix.Fallocate(fd, unix.FALLOC_FL_KEEP_SIZE, now.Size, grow); errors.Is(err, unix.ENOSPC) || errors.Is(err, unix.EDQUOT) {
			return err
		}
	}
	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Truncate(int64(len(data))); err != nil {
		return err
	}
	return file.Sync()
}

// inkText colours count lines of a text from line from on. It reads the text
// from its start, since a comment can begin far above.
func inkText(path, text string, from, count int) (InkTextResult, *APIError) {
	if from < 0 || count < 0 || len(text) > 2*editMaxBytes {
		return InkTextResult{}, apiError(errBadRequest, msgInvalidRequest)
	}
	end := 0
	for line := 0; line < from+count && end < len(text); line++ {
		next := strings.IndexByte(text[end:], '\n')
		if next < 0 {
			end = len(text)
			break
		}
		end += next + 1
	}
	lines := highlight(strings.TrimSuffix(text[:end], "\n"), languageFor(path, text))
	return InkTextResult{From: from, Lines: lines[min(from, len(lines)):]}, nil
}
