// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// checkResult is the answer to one poll.
type checkResult struct {
	Update  bool   `json:"update"`
	Current string `json:"current"`
	Remote  string `json:"remote"`
}

// runCheck fetches and compares without touching the working tree. A dirty
// tree does not fail the check; apply gates on it, and the UI explains the
// skip when it tries.
func runCheck(repo string) (any, *failure) {
	if _, err := statePath(); err != nil {
		return nil, &failure{codeNoRuntimeDir, err.Error()}
	}
	info, fail := inspect(repo)
	if fail != nil {
		return nil, fail
	}
	return checkResult{Update: info.pending(), Current: info.current, Remote: info.remote}, nil
}

// runApply is the transactional update. Order matters: everything that can
// fail happens before the working tree moves, and the binary swap keeps a
// rollback until the fast-forward has landed. The fast-forward is the step
// that makes the shell reload the frontend, so this function runs detached
// and reports through the state file.
func runApply(repo string) (any, *failure) {
	release, err := acquireLock()
	if err != nil {
		return nil, &failure{codeBusy, err.Error()}
	}
	defer release()

	if fail := applyPreflight(repo); fail != nil {
		failApply(fail)
		return nil, fail
	}
	info, fail := inspect(repo)
	if fail != nil {
		failApply(fail)
		return nil, fail
	}
	if !info.pending() {
		writeState(UpdateState{State: stateDone, From: info.current, To: info.remote})
		return checkResult{Update: false, Current: info.current, Remote: info.remote}, nil
	}
	writeState(UpdateState{State: stateStaged, From: info.current, To: info.remote})

	tree, err := os.MkdirTemp("", "ryofiles-update-")
	if err != nil {
		fail := &failure{codeBuildFailed, err.Error()}
		failApply(fail)
		return nil, fail
	}
	if err := gitWorktreeAdd(repo, tree, info.remote); err != nil {
		os.RemoveAll(tree)
		fail := &failure{codeGit, err.Error()}
		failApply(fail)
		return nil, fail
	}
	rollback, err := buildAndSwap(repo, tree)
	gitWorktreeRemove(repo, tree)
	os.RemoveAll(tree)
	if err != nil {
		fail := &failure{codeBuildFailed, err.Error()}
		failApply(fail)
		return nil, fail
	}
	if err := gitMergeFastForward(repo); err != nil {
		rollback()
		fail := &failure{codeMergeFailed, err.Error()}
		failApply(fail)
		return nil, fail
	}
	commitSwap(repo)
	writeState(UpdateState{State: stateDone, From: info.current, To: info.remote})
	return checkResult{Update: true, Current: info.current, Remote: info.remote}, nil
}

// failApply records the failure for whichever frontend instance reads the
// state next. A state channel that is itself broken has no reader to
// inform; the envelope on stdout is the last resort.
func failApply(fail *failure) {
	writeState(UpdateState{State: stateFailed, Code: fail.code, Error: fail.detail})
}

// repoRoot locates the checkout. The binary lives at <root>/updater/, so
// the executable's own position answers without trusting the launch
// directory. The environment override exists for tests and probes.
func repoRoot() (string, error) {
	if override := os.Getenv(envRepo); override != "" {
		return filepath.Clean(override), nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("cannot locate the updater binary: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		resolved = exe
	}
	return filepath.Dir(filepath.Dir(resolved)), nil
}
