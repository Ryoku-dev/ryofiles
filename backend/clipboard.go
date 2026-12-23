// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"net/url"
	"strings"
	"unicode/utf8"
)

const (
	clipboardModeCopy = "copy"
	clipboardModeCut  = "cut"

	clipboardMaxPayloadBytes = 4 << 20
	clipboardMaxPaths        = 16384
	clipboardMaxPathBytes    = 4096

	mimeURIList          = "text/uri-list"
	mimeGnomeCopiedFiles = "x-special/gnome-copied-files"
	mimeKDECutSelection  = "application/x-kde-cutselection"
	mimeTextPlainUTF8    = "text/plain;charset=utf-8"
	mimeTextPlain        = "text/plain"
)

// ClipboardStateResult reports whether desktop clipboard integration is active.
type ClipboardStateResult struct {
	Available bool `json:"available"`
}

// ClipboardResult describes the desktop clipboard's file selection, if any.
type ClipboardResult struct {
	Available bool     `json:"available"`
	Own       bool     `json:"own"`
	HasFiles  bool     `json:"hasFiles"`
	Mode      string   `json:"mode,omitempty"`
	Paths     []string `json:"paths,omitempty"`
	Error     string   `json:"error,omitempty"`
}

type desktopOffer struct {
	own      bool
	mimes    []string
	readMIME func(mime string, maxBytes int) ([]byte, error)
}

type clipboardBackend interface {
	available() bool
	set(payloads map[string][]byte) (bool, error)
	clear() (bool, error)
	readOffer() (desktopOffer, bool, error)
}

var desktopClipboard clipboardBackend = newWaylandClipboard()

func setClipboardCmd(mode string, paths []string) (ClipboardStateResult, *APIError) {
	payloads, apiErr := buildClipboardOffer(mode, paths)
	if apiErr != nil {
		return ClipboardStateResult{}, apiErr
	}
	ok, err := desktopClipboard.set(payloads)
	if err != nil || !ok {
		return ClipboardStateResult{Available: false}, nil
	}
	return ClipboardStateResult{Available: true}, nil
}

func clearClipboardCmd() (ClipboardStateResult, *APIError) {
	ok, err := desktopClipboard.clear()
	if err != nil || !ok {
		return ClipboardStateResult{Available: false}, nil
	}
	return ClipboardStateResult{Available: true}, nil
}

func getClipboardCmd() (ClipboardResult, *APIError) {
	offer, ok, err := desktopClipboard.readOffer()
	if err != nil || !ok {
		return ClipboardResult{Available: false}, nil
	}
	if offer.own {
		return ClipboardResult{Available: true, Own: true}, nil
	}
	return parseDesktopOffer(offer), nil
}

func buildClipboardOffer(mode string, paths []string) (map[string][]byte, *APIError) {
	if mode != clipboardModeCopy && mode != clipboardModeCut {
		return nil, apiError(errBadRequest, msgInvalidRequest)
	}
	if len(paths) == 0 {
		return nil, apiError(errBadRequest, msgNoPaths)
	}
	if len(paths) > clipboardMaxPaths {
		return nil, apiError(errBadRequest, msgTooManyPaths)
	}

	seen := make(map[string]struct{}, len(paths))
	cleanPaths := make([]string, 0, len(paths))
	uris := make([]string, 0, len(paths))
	for _, raw := range paths {
		if raw == trashLocation {
			return nil, apiError(errBadTarget, msgBadPath)
		}
		clean, apiErr := expandTargetPath(raw)
		if apiErr != nil {
			return nil, apiErr
		}
		if _, dup := seen[clean]; dup {
			continue
		}
		seen[clean] = struct{}{}
		cleanPaths = append(cleanPaths, clean)
		uris = append(uris, fileURI(clean))
	}

	kdeCut := []byte("0")
	if mode == clipboardModeCut {
		kdeCut = []byte("1")
	}
	uriList := []byte(strings.Join(uris, "\r\n") + "\r\n")
	gnomeList := []byte(mode + "\n" + strings.Join(uris, "\n"))
	plainList := []byte(strings.Join(cleanPaths, "\n"))

	return map[string][]byte{
		mimeURIList:          uriList,
		mimeGnomeCopiedFiles: gnomeList,
		mimeKDECutSelection:  kdeCut,
		mimeTextPlainUTF8:    plainList,
		mimeTextPlain:        plainList,
	}, nil
}

func parseDesktopOffer(offer desktopOffer) ClipboardResult {
	hasGnome := hasOfferedMIME(offer.mimes, mimeGnomeCopiedFiles)
	hasURIList := hasOfferedMIME(offer.mimes, mimeURIList)
	hasKDECut := hasOfferedMIME(offer.mimes, mimeKDECutSelection)

	if hasGnome && offer.readMIME != nil {
		data, err := offer.readMIME(mimeGnomeCopiedFiles, clipboardMaxPayloadBytes+1)
		if err != nil {
			return ClipboardResult{Available: true, Error: msgClipboardReadFail}
		}
		mode, paths, msg := parseGnomeCopiedFilesPayload(data)
		if msg != "" {
			return ClipboardResult{Available: true, Error: msg}
		}
		if len(paths) > 0 {
			return ClipboardResult{Available: true, HasFiles: true, Mode: mode, Paths: paths}
		}
	}

	if hasURIList && offer.readMIME != nil {
		data, err := offer.readMIME(mimeURIList, clipboardMaxPayloadBytes+1)
		if err != nil {
			return ClipboardResult{Available: true, Error: msgClipboardReadFail}
		}
		paths, msg := parseURIListPayload(data)
		if msg != "" {
			return ClipboardResult{Available: true, Error: msg}
		}
		if len(paths) == 0 {
			return ClipboardResult{Available: true}
		}
		mode := clipboardModeCopy
		if hasKDECut {
			cutData, cutErr := offer.readMIME(mimeKDECutSelection, 64)
			if cutErr == nil && parseKDECutSelection(cutData) {
				mode = clipboardModeCut
			}
		}
		return ClipboardResult{Available: true, HasFiles: true, Mode: mode, Paths: paths}
	}

	return ClipboardResult{Available: true}
}

func hasOfferedMIME(mimes []string, target string) bool {
	for _, m := range mimes {
		if m == target {
			return true
		}
	}
	return false
}

func parseKDECutSelection(data []byte) bool {
	return strings.Trim(string(data), " \t\r\n\x00") == "1"
}

func parseGnomeCopiedFilesPayload(data []byte) (string, []string, string) {
	if len(data) > clipboardMaxPayloadBytes {
		return "", nil, msgClipboardTooLarge
	}
	if !utf8.Valid(data) {
		return "", nil, msgClipboardInvalid
	}
	text := strings.TrimRight(string(data), "\x00")
	if text == "" {
		return "", nil, ""
	}
	lines := strings.Split(text, "\n")
	mode := strings.TrimSuffix(lines[0], "\r")
	if mode != clipboardModeCopy && mode != clipboardModeCut {
		return "", nil, msgClipboardInvalid
	}
	paths, msg := parseURILines(lines[1:], false)
	if msg != "" {
		return "", nil, msg
	}
	return mode, paths, ""
}

func parseURIListPayload(data []byte) ([]string, string) {
	if len(data) > clipboardMaxPayloadBytes {
		return nil, msgClipboardTooLarge
	}
	if !utf8.Valid(data) {
		return nil, msgClipboardInvalid
	}
	lines := strings.Split(string(data), "\n")
	return parseURILines(lines, true)
}

func parseURILines(lines []string, allowComments bool) ([]string, string) {
	seen := make(map[string]struct{})
	paths := make([]string, 0)
	for _, raw := range lines {
		line := strings.TrimSuffix(raw, "\r")
		if line == "" || (allowComments && strings.HasPrefix(line, "#")) {
			continue
		}
		clean, msg := parseLocalFileURI(line)
		if msg != "" {
			return nil, msg
		}
		if _, dup := seen[clean]; dup {
			continue
		}
		if len(paths) >= clipboardMaxPaths {
			return nil, msgClipboardTooLarge
		}
		seen[clean] = struct{}{}
		paths = append(paths, clean)
	}
	return paths, ""
}

// parseLocalFileURI matches drop.js's localPaths rules strictly: only local
// file: URIs (empty host or localhost), no query/fragment/whitespace, no
// encoded slash or NUL, no //, and no . or .. segments.
func parseLocalFileURI(raw string) (string, string) {
	if len(raw) < 6 || !strings.EqualFold(raw[:5], "file:") {
		return "", msgClipboardInvalid
	}
	rest := raw[5:]
	switch {
	case strings.HasPrefix(rest, "//"):
		afterSlashes := rest[2:]
		if strings.HasPrefix(afterSlashes, "/") {
			rest = afterSlashes
		} else if len(afterSlashes) >= 10 && strings.EqualFold(afterSlashes[:9], "localhost") && afterSlashes[9] == '/' {
			rest = afterSlashes[9:]
		} else {
			return "", msgClipboardInvalid
		}
	case strings.HasPrefix(rest, "/"):
		// file:/path form
	default:
		return "", msgClipboardInvalid
	}
	if strings.ContainsAny(rest, "?# \t\r\n\v\f") {
		return "", msgClipboardInvalid
	}
	if strings.Contains(rest, "%2f") || strings.Contains(rest, "%2F") {
		return "", msgClipboardInvalid
	}
	decoded, err := url.PathUnescape(rest)
	if err != nil || !utf8.ValidString(decoded) {
		return "", msgClipboardInvalid
	}
	decoded = strings.TrimSuffix(decoded, "/")
	if len(decoded) > clipboardMaxPathBytes {
		return "", msgClipboardPathLong
	}
	if len(decoded) < 2 || decoded[0] != '/' || strings.ContainsRune(decoded, '\x00') || strings.Contains(decoded, "//") {
		return "", msgClipboardInvalid
	}
	for _, seg := range strings.Split(decoded[1:], "/") {
		if seg == "." || seg == ".." {
			return "", msgClipboardInvalid
		}
	}
	return decoded, ""
}
