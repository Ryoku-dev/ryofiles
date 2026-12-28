// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"encoding/json"
	"fmt"
	"strconv"
)

// One request must fit in one line. A larger one is rejected instead of being
// buffered without limit. Copying a big selection sends every path at once, so
// the line has room for thousands of them.
const maxRequestBytes = 4 << 20

// Command names used in more than one place. A typo in one of these would
// silently route a request to the wrong pool or cancel kind.
const (
	commandThumbnail = "thumbnail"
	commandCancel    = "cancel"
	commandPause     = "pause"
	commandResume    = "resume"
	// The reads that only decorate a tile, routed to their own lane by decor.go.
	commandPeek     = "peekFolder"
	commandShapes   = "shapes"
	commandOverview = "overview"
	commandReadText = "readText"
)

// Request is one line in. Every request carries an id so replies can be
// matched up when several are in flight.
type Request struct {
	ID            int      `json:"id"`
	Cmd           string   `json:"cmd"`
	Path          string   `json:"path,omitempty"`
	Dates         bool     `json:"dates,omitempty"`
	Paths         []string `json:"paths,omitempty"`
	Names         []string `json:"names,omitempty"`
	Mode          string   `json:"mode,omitempty"`
	Perm          *int     `json:"perm,omitempty"`
	Name          string   `json:"name,omitempty"`
	Target        string   `json:"target,omitempty"`
	Conflict      string   `json:"conflict,omitempty"`
	NoCrossDevice bool     `json:"noCrossDevice,omitempty"`
	Device        string   `json:"device,omitempty"`
	DeviceID      string   `json:"deviceId,omitempty"`
	Size          int      `json:"size,omitempty"`
	Priority      int      `json:"priority,omitempty"`
	// Tile says the ask only decorates a file tile, so it waits in its own lane and
	// is dropped when the tiles are left behind. The same command without it is what
	// the reader opened and must not be stopped.
	Tile           bool      `json:"tile,omitempty"`
	CancelID       int       `json:"cancelId,omitempty"`
	CancelKind     string    `json:"cancelKind,omitempty"`
	Query          string    `json:"query,omitempty"`
	FilterType     string    `json:"filterType,omitempty"`
	MinSize        int64     `json:"minSize,omitempty"`
	MaxSize        int64     `json:"maxSize,omitempty"`
	ModifiedAfter  int64     `json:"modifiedAfter,omitempty"`
	ModifiedBefore int64     `json:"modifiedBefore,omitempty"`
	Content        string    `json:"content,omitempty"`
	ShowHidden     bool      `json:"showHidden,omitempty"`
	Text           string    `json:"text,omitempty"`
	Entered        bool      `json:"entered,omitempty"`
	Stamp          string    `json:"stamp,omitempty"`
	From           int       `json:"from,omitempty"`
	Longest        int       `json:"longest,omitempty"`
	Quality        int       `json:"quality,omitempty"`
	Box            []float64 `json:"box,omitempty"`
}

// Response is one line out. Result stays raw so a new command never has to
// change this envelope.
type Response struct {
	ID          int             `json:"id"`
	OK          bool            `json:"ok"`
	Error       string          `json:"error,omitempty"`
	Code        string          `json:"code,omitempty"`
	Source      string          `json:"source,omitempty"`
	CrossDevice bool            `json:"crossDevice,omitempty"`
	NotesLost   bool            `json:"notesLost,omitempty"`
	Result      json.RawMessage `json:"result,omitempty"`
}

type moveResult struct {
	path        string
	source      string
	crossDevice bool
	notesLost   bool
}

// APIError is a stable, machine-readable failure with a human message.
type APIError struct {
	Code    string
	Message string
}

func (e *APIError) Error() string { return e.Message }

func apiError(code, message string) *APIError {
	return &APIError{Code: code, Message: message}
}

func parseRequest(line string) (Request, *APIError) {
	var req Request
	if len(line) > maxRequestBytes {
		return req, apiError(errBadRequest, msgTooLarge)
	}
	if err := json.Unmarshal([]byte(line), &req); err != nil {
		return req, apiError(errBadJSON, msgInvalidRequest)
	}
	req.fromWindow()
	if req.Cmd == tooLongCommand {
		return req, apiError(errRequestLarge, msgTooLarge)
	}
	if req.Cmd == "" {
		return req, apiError(errBadRequest, msgMissingCmd)
	}
	return req, nil
}

func encodeResponse(resp Response) ([]byte, error) {
	return toWindow(resp)
}

func okResponse(id int, result any) ([]byte, error) {
	payload := result
	var source string
	var crossDevice, notesLost bool
	if moved, ok := result.(moveResult); ok {
		payload = moved.path
		source = moved.source
		crossDevice = moved.crossDevice
		notesLost = moved.notesLost
	}
	var raw []byte
	var err error
	// Marshal would read a listing a second time to check it
	if list, ok := payload.(ListResult); ok {
		raw = list.appendJSON(nil)
	} else if raw, err = toWindow(payload); err != nil {
		return nil, fmt.Errorf("marshal result: %w", err)
	}
	return appendResponse(make([]byte, 0, len(raw)+128), Response{
		ID:          id,
		OK:          true,
		Source:      source,
		CrossDevice: crossDevice,
		NotesLost:   notesLost,
		Result:      raw,
	}), nil
}

// by hand so a big result, already the encoder's own output, is not read a second time
func appendResponse(line []byte, r Response) []byte {
	text := func(name, value string) {
		if value != "" {
			quoted, _ := toWindow(value)
			line = append(append(line, name...), quoted...)
		}
	}
	line = strconv.AppendInt(append(line, `{"id":`...), int64(r.ID), 10)
	line = strconv.AppendBool(append(line, `,"ok":`...), r.OK)
	text(`,"error":`, r.Error)
	text(`,"code":`, r.Code)
	text(`,"source":`, r.Source)
	if r.CrossDevice {
		line = append(line, `,"crossDevice":true`...)
	}
	if r.NotesLost {
		line = append(line, `,"notesLost":true`...)
	}
	if len(r.Result) > 0 {
		line = append(append(line, `,"result":`...), r.Result...)
	}
	return append(line, '}')
}

func errorResponse(id int, err *APIError) ([]byte, error) {
	return encodeResponse(Response{ID: id, OK: false, Code: err.Code, Error: err.Message})
}

// replyLine is the one place that decides between the ok and error envelope.
// Callers own the output writer, its lock and stderr routing.
func replyLine(id int, result any, apiErr *APIError) ([]byte, error) {
	if apiErr != nil {
		return errorResponse(id, apiErr)
	}
	return okResponse(id, result)
}
