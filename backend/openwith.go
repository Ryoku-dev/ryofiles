// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

type openWithApp struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon"`
}

const (
	openWithMax       = 20
	openWithReadCap   = 64 << 10
	openWithIDMax     = 255
	openWithMimeMax   = 128
	openWithAskMax    = 64
	openWithIconMax   = 512
	openWithEntryMark = ".desktop"
)

var gioMime = realGioMime

func mimeCommand(ctx context.Context, mime string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, gioBin, "mime", mime)
	// the wording read here must not change with the language
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	return cmd
}

func realGioMime(ctx context.Context, mime string) (string, error) {
	out, err := mimeCommand(ctx, mime).Output()
	return string(out), err
}

type desktopSet struct {
	list []openWithApp
	byID map[string]string
}

type openWithAnswer struct {
	Apps []openWithApp `json:"apps"`
}

func openWithApps(ctx context.Context, path string) ([]openWithApp, *APIError) {
	_, set, apiErr := openWithLook(ctx, path)
	if apiErr != nil {
		return nil, apiErr
	}
	return set.list, nil
}

func openWithFile(ctx context.Context, path, id string) *APIError {
	target, set, apiErr := openWithLook(ctx, path)
	if apiErr != nil {
		return apiErr
	}
	// only an app from the list, never a path that was handed in
	desktop, known := set.byID[id]
	if !known {
		return apiError(errOperation, msgOpenWithFailed)
	}
	timed, cancel := gioContext(ctx)
	defer cancel()
	if err := gioRunner(timed, "launch", desktop, target); err != nil {
		if ctx.Err() != nil {
			return apiError(errCancelled, msgCancelled)
		}
		return apiError(errOperation, msgOpenWithFailed)
	}
	return nil
}

// openWithLook gives back the checked path, the one gio may open
func openWithLook(ctx context.Context, path string) (string, *desktopSet, *APIError) {
	clean, apiErr := expandTargetPath(path)
	if apiErr != nil {
		return "", nil, apiErr
	}
	target, apiErr := unsafeToOpen(ctx, clean)
	if apiErr != nil {
		return "", nil, apiErr
	}
	timed, cancel := gioContext(ctx)
	defer cancel()
	mime, err := gioContentType(timed, target)
	if err != nil || !safeMimeType(mime) {
		if ctx.Err() != nil {
			return "", nil, apiError(errCancelled, msgCancelled)
		}
		return "", nil, apiError(errBadTarget, msgCannotCheck)
	}
	text, err := gioMime(timed, mime)
	if err != nil {
		if ctx.Err() != nil {
			return "", nil, apiError(errCancelled, msgCancelled)
		}
		return "", nil, apiError(errOperation, msgOpenWithFailed)
	}
	return target, desktopSetFor(text), nil
}

func safeMimeType(mime string) bool {
	if mime == "" || len(mime) > openWithMimeMax || strings.HasPrefix(mime, "-") {
		return false
	}
	return !strings.ContainsAny(mime, " \t\r\n\x00")
}

func safeDesktopID(id string) bool {
	stem, ok := strings.CutSuffix(id, openWithEntryMark)
	if !ok || stem == "" || len(id) > openWithIDMax || strings.HasPrefix(stem, ".") {
		return false
	}
	return !strings.ContainsFunc(stem, func(r rune) bool {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return false
		case r == '.', r == '-', r == '_':
			return false
		}
		return true
	})
}

func desktopSetFor(text string) *desktopSet {
	set := &desktopSet{list: []openWithApp{}, byID: map[string]string{}}
	def, ids := desktopIDs(text)
	roots := applicationFolders()
	language := personLanguage()
	for _, id := range ids {
		if len(set.list) >= openWithMax {
			break
		}
		if _, taken := set.byID[id]; taken {
			continue
		}
		for _, root := range roots {
			file := desktopEntryFile(root, id)
			if file == "" {
				continue
			}
			// the first folder that has it decides, also when it says no
			fields := desktopFields(file)
			if fields == nil || yes(fields, "Hidden") ||
				(yes(fields, "NoDisplay") && id != def) || !canRun(fields["TryExec"]) {
				break
			}
			icon := fields["Icon"]
			if len(icon) > openWithIconMax {
				icon = ""
			}
			set.list = append(set.list, openWithApp{
				ID: id, Name: localisedName(fields, language, id), Icon: icon,
			})
			set.byID[id] = file
			break
		}
	}
	return set
}

// desktopIDs gives the usual app and all of them, the usual one first
func desktopIDs(text string) (string, []string) {
	var def string
	all := []string{}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if head, tail, cut := strings.Cut(line, ":"); cut && strings.HasPrefix(head, "Default application for") {
			if id := strings.TrimSpace(tail); strings.HasSuffix(id, openWithEntryMark) {
				def = id
				continue
			}
		}
		for _, word := range strings.Fields(line) {
			if strings.HasSuffix(word, openWithEntryMark) && !slices.Contains(all, word) && safeDesktopID(word) {
				all = append(all, word)
			}
		}
	}
	if len(all) > openWithAskMax {
		all = all[:openWithAskMax]
	}
	ids := make([]string, 0, len(all)+1)
	if def != "" && safeDesktopID(def) {
		ids = append(ids, def)
	}
	for _, id := range all {
		if id != def {
			ids = append(ids, id)
		}
	}
	return def, ids
}

func applicationFolders() []string {
	base := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(base) {
		home, err := os.UserHomeDir()
		if err != nil {
			home = ""
		}
		base = filepath.Join(home, ".local", "share")
	}
	dirs := []string{}
	if filepath.IsAbs(base) {
		dirs = append(dirs, filepath.Join(base, "applications"))
	}
	list := os.Getenv("XDG_DATA_DIRS")
	if list == "" {
		list = "/usr/local/share:/usr/share"
	}
	for _, dir := range filepath.SplitList(list) {
		if filepath.IsAbs(dir) {
			dirs = append(dirs, filepath.Join(dir, "applications"))
		}
	}
	return dirs
}

func personLanguage() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := os.Getenv(key); value != "" && value != "C" && value != "POSIX" {
			value, _, _ = strings.Cut(value, ".")
			value, _, _ = strings.Cut(value, "@")
			return value
		}
	}
	return ""
}

// kde-okular.desktop may lie as kde/okular.desktop: each dash can stand for a folder
func desktopEntryFile(root, id string) string {
	for n := 0; n <= strings.Count(id, "-"); n++ {
		if file := filepath.Join(root, strings.Replace(id, "-", "/", n)); regularFile(file) {
			return file
		}
	}
	return ""
}

func regularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func yes(fields map[string]string, key string) bool {
	return strings.EqualFold(fields[key], "true")
}

func canRun(try string) bool {
	if try == "" || strings.HasPrefix(try, "-") {
		return try == ""
	}
	if strings.ContainsRune(try, os.PathSeparator) {
		info, err := os.Stat(try)
		return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
	}
	_, err := exec.LookPath(try)
	return err == nil
}

func localisedName(fields map[string]string, language, id string) string {
	if language != "" {
		if name := fields["Name["+language+"]"]; name != "" {
			return name
		}
		if short, _, cut := strings.Cut(language, "_"); cut {
			if name := fields["Name["+short+"]"]; name != "" {
				return name
			}
		}
	}
	if name := fields["Name"]; name != "" {
		return name
	}
	return strings.TrimSuffix(id, openWithEntryMark)
}

func desktopFields(path string) map[string]string {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	fields := map[string]string{}
	group, entry := false, false
	scanner := bufio.NewScanner(io.LimitReader(file, openWithReadCap))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "[") {
			group = line == "[Desktop Entry]"
			entry = entry || group
			continue
		}
		if !group || line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if _, twice := fields[key]; !twice {
			fields[key] = strings.TrimSpace(value)
		}
	}
	if !entry {
		return nil
	}
	return fields
}
