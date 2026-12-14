// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"encoding/json"
	"fmt"
	"os"
)

// envelope is the one-line answer shape, deliberately the same grammar the
// backend uses so the frontend validates both with one mindset.
type envelope struct {
	OK     bool   `json:"ok"`
	Result any    `json:"result,omitempty"`
	Code   string `json:"code,omitempty"`
	Error  string `json:"error,omitempty"`
}

func emit(value any, fail *failure) {
	out := envelope{OK: fail == nil}
	if fail == nil {
		out.Result = value
	} else {
		out.Code = fail.code
		out.Error = fail.detail
	}
	line, err := json.Marshal(out)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(string(line))
}

// main is a tiny dispatcher: check and apply do the work, status and ack
// move the state handshake. apply is meant to be launched detached by the
// frontend, because a successful fast-forward reloads the very QML that
// spawned it; every failure it can hit is recorded in the state file.
func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: ryofiles-updater {check|apply|status|ack}")
		os.Exit(2)
	}
	command := os.Args[1]
	if command == "status" {
		emit(readState(), nil)
		return
	}
	if command == "ack" {
		if err := clearState(); err != nil {
			emit(nil, &failure{codeNoRuntimeDir, err.Error()})
			os.Exit(1)
		}
		emit(struct{}{}, nil)
		return
	}
	repo, err := repoRoot()
	if err != nil {
		emit(nil, &failure{codeBadUsage, err.Error()})
		os.Exit(1)
	}
	switch command {
	case "check":
		result, fail := runCheck(repo)
		emit(result, fail)
		if fail != nil {
			os.Exit(1)
		}
	case "apply":
		result, fail := runApply(repo)
		emit(result, fail)
		if fail != nil {
			os.Exit(1)
		}
	default:
		fmt.Fprintln(os.Stderr, "usage: ryofiles-updater {check|apply|status|ack}")
		os.Exit(2)
	}
}
