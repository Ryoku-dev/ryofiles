// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestParseRequest(t *testing.T) {
	req, err := parseRequest(`{"id":7,"cmd":"listDir","path":"~/Pictures"}`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if req.ID != 7 || req.Cmd != "listDir" || req.Path != "~/Pictures" {
		t.Fatalf("request = %+v", req)
	}
}

func TestParseRejectsBadJSONAndMissingCmd(t *testing.T) {
	for _, line := range []string{`not json`, `{"id":1}`} {
		if _, err := parseRequest(line); err == nil {
			t.Errorf("accepted %q", line)
		}
	}
}

func TestErrorResponseCarriesStableCode(t *testing.T) {
	line, err := errorResponse(3, apiError(errBadJSON, msgInvalidRequest))
	if err != nil {
		t.Fatal(err)
	}
	var resp Response
	if err := json.Unmarshal(line, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.ID != 3 || resp.OK || resp.Code != errBadJSON || resp.Error != msgInvalidRequest {
		t.Fatalf("response = %+v", resp)
	}
}

func TestHandleContextDispatchesEveryCommand(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", "")
	// The Nix build sandbox has an unwritable HOME; the cache command must
	// still have somewhere to work.
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	useFakeLSBLKJSON(t, sampleLSBLK)
	cases := []struct {
		cmd  string
		req  Request
		ping bool
		ok   bool
	}{
		{"ping", Request{Cmd: "ping"}, true, false},
		{"listDir", Request{Cmd: "listDir", Path: "a\x00b"}, false, false},
		{"stat", Request{Cmd: "stat"}, false, false},
		{"devices", Request{Cmd: "devices"}, false, true},
		{"mountDevice", Request{Cmd: "mountDevice"}, false, false},
		{"unmountDevice", Request{Cmd: "unmountDevice"}, false, false},
		{"ejectDevice", Request{Cmd: "ejectDevice"}, false, false},
		{"rename", Request{Cmd: "rename"}, false, false},
		{"createFile", Request{Cmd: "createFile"}, false, false},
		{"createDocument", Request{Cmd: "createDocument"}, false, false},
		{"createFolder", Request{Cmd: "createFolder"}, false, false},
		{"copy", Request{Cmd: "copy"}, false, false},
		{"link", Request{Cmd: "link"}, false, false},
		{"move", Request{Cmd: "move"}, false, false},
		{"trash", Request{Cmd: "trash", Path: "a\x00b"}, false, false},
		{"open", Request{Cmd: "open", Path: "a\x00b"}, false, false},
		{"thumbnail", Request{Cmd: "thumbnail", Path: "a\x00b"}, false, false},
		{"refreshThumbnail", Request{Cmd: "refreshThumbnail", Path: "a\x00b"}, false, false},
		{"clearThumbnailCache", Request{Cmd: "clearThumbnailCache"}, false, true},
		{"setClipboard", Request{Cmd: "setClipboard", Mode: "bad"}, false, false},
		{"getClipboard", Request{Cmd: "getClipboard"}, false, true},
		{"clearClipboard", Request{Cmd: "clearClipboard"}, false, true},
		{"setPermissions", Request{Cmd: "setPermissions"}, false, false},
	}
	for _, tc := range cases {
		result, err := HandleContext(context.Background(), tc.req)
		if tc.ping {
			if err != nil || result.(PingResult).Pong != true {
				t.Errorf("%s: result = %+v, err = %+v", tc.cmd, result, err)
			}
			continue
		}
		if tc.ok {
			if err != nil {
				t.Errorf("%s: unexpected error %+v", tc.cmd, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: accepted an invalid request", tc.cmd)
			continue
		}
		if err.Code == errUnknownCommand {
			t.Errorf("%s: reached the default branch", tc.cmd)
		}
	}
	_, err := HandleContext(context.Background(), Request{Cmd: "nope"})
	if err == nil || err.Code != errUnknownCommand {
		t.Fatalf("unknown command error = %+v", err)
	}
}

func TestRequestSizeBoundary(t *testing.T) {
	if _, err := parseRequest(strings.Repeat("x", maxRequestBytes)); err == nil || err.Code != errBadJSON {
		t.Fatalf("line at the limit = %+v", err)
	}
	_, err := parseRequest(strings.Repeat("x", maxRequestBytes+1))
	if err == nil || err.Code != errBadRequest || err.Message != msgTooLarge {
		t.Fatalf("line over the limit = %+v", err)
	}
}

func TestStatPathBoundaries(t *testing.T) {
	_, err := statPaths(context.Background(), make([]string, maxStatPaths+1))
	if err == nil || err.Code != errBadRequest || err.Message != msgTooManyPaths {
		t.Fatalf("too many paths = %+v", err)
	}
	result, err := statPaths(context.Background(), []string{"a\x00b"})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Stats) != 1 || result.Stats[0].Error != msgBadPath {
		t.Fatalf("NUL path = %+v", result.Stats)
	}
}
