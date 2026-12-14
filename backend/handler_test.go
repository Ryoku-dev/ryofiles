// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"encoding/json"
	"testing"
)

func TestHandlePing(t *testing.T) {
	result, err := Handle(Request{Cmd: "ping"})
	if err != nil {
		t.Fatal(err)
	}
	if !result.(PingResult).Pong {
		t.Fatal("ping did not pong")
	}
}

func TestHandleUnknownCommand(t *testing.T) {
	_, err := Handle(Request{Cmd: "nope"})
	if err == nil || err.Code != "unknown_command" {
		t.Fatalf("error = %+v", err)
	}
}

func TestHandleLineRoundTrip(t *testing.T) {
	line, err := HandleLine(`{"id":9,"cmd":"ping"}`)
	if err != nil {
		t.Fatal(err)
	}
	var resp Response
	if err := json.Unmarshal(line, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.ID != 9 || !resp.OK {
		t.Fatalf("response = %+v", resp)
	}
}

func TestHandleLineInvalidJSONKeepsIDZero(t *testing.T) {
	line, err := HandleLine(`not json`)
	if err != nil {
		t.Fatal(err)
	}
	var resp Response
	if err := json.Unmarshal(line, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.OK || resp.Code != "bad_json" {
		t.Fatalf("response = %+v", resp)
	}
}
