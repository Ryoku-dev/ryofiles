// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bufio"
	"encoding/json"
	"strings"
	"testing"
)

func TestReadLineShort(t *testing.T) {
	line, err := readLine(bufio.NewReader(strings.NewReader(`{"id":1,"cmd":"ping"}` + "\n")))
	if err != nil || !strings.Contains(line, "ping") {
		t.Fatalf("line = %q, err = %v", line, err)
	}
}

func TestReadLineAcrossBufferFull(t *testing.T) {
	payload := strings.Repeat("x", 12000)
	input := `{"id":1,"cmd":"ping","path":"` + payload + `"}` + "\n"
	line, err := readLine(bufio.NewReader(strings.NewReader(input)))
	if err != nil || !strings.Contains(line, payload) {
		t.Fatalf("long line was not assembled: len=%d err=%v", len(line), err)
	}
}

func TestReadLineSurvivesOversizedRequest(t *testing.T) {
	input := `{"id":123,"cmd":"thumbnail","path":"` + strings.Repeat("x", maxRequestBytes+100) + `"}` + "\n" +
		`{"id":2,"cmd":"ping"}` + "\n"
	reader := bufio.NewReader(strings.NewReader(input))

	first, err := readLine(reader)
	if err != nil {
		t.Fatal(err)
	}
	req, apiErr := parseRequest(first)
	if apiErr == nil || apiErr.Code != "request_too_large" {
		t.Fatalf("oversized line was not rejected: %+v", apiErr)
	}
	if req.ID != protocolNoticeID {
		t.Fatalf("reply id = %d, want reserved notice id %d", req.ID, protocolNoticeID)
	}

	second, err := readLine(reader)
	if err != nil || !strings.Contains(second, "ping") {
		t.Fatalf("next request was lost: %q, err = %v", second, err)
	}
}

func TestReadLineLastLineWithoutNewline(t *testing.T) {
	line, err := readLine(bufio.NewReader(strings.NewReader(`{"id":3,"cmd":"ping"}`)))
	if err != nil || !strings.Contains(line, "ping") {
		t.Fatalf("last line = %q, err = %v", line, err)
	}
}

func TestTooLongLineIgnoresFakeEarlyID(t *testing.T) {
	line := `{"extra":"id":777,"cmd":"thumbnail","path":"` + strings.Repeat("x", maxRequestBytes+100) + `"}` + "\n"
	got, err := readLine(bufio.NewReader(strings.NewReader(line)))
	if err != nil {
		t.Fatal(err)
	}
	req, apiErr := parseRequest(got)
	if apiErr == nil || apiErr.Code != "request_too_large" {
		t.Fatalf("oversized line was not rejected: %+v", apiErr)
	}
	if req.ID != protocolNoticeID {
		t.Fatalf("reply id = %d, want reserved notice id %d", req.ID, protocolNoticeID)
	}
}

func TestOversizedReplyUsesReservedID(t *testing.T) {
	line := `{"id":777,"cmd":"thumbnail","path":"` + strings.Repeat("x", maxRequestBytes+100) + `"}`
	parsed, err := readLine(bufio.NewReader(strings.NewReader(line)))
	if err != nil {
		t.Fatal(err)
	}
	req, apiErr := parseRequest(parsed)
	if apiErr == nil {
		t.Fatal("oversized line parsed as a request")
	}
	reply, err := errorResponse(req.ID, apiErr)
	if err != nil {
		t.Fatal(err)
	}
	var response Response
	if err := json.Unmarshal(reply, &response); err != nil {
		t.Fatal(err)
	}
	if response.ID != protocolNoticeID {
		t.Fatalf("reply id = %d, want reserved notice id %d", response.ID, protocolNoticeID)
	}
	if response.Code != errRequestLarge {
		t.Fatalf("reply code = %q, want %s", response.Code, errRequestLarge)
	}
}
