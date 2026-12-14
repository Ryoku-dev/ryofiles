// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// The updater runs detached, because the fast-forward it performs makes the
// shell reload the QML that spawned it. The state file is how a detached
// run talks to whatever frontend instance is alive afterwards: staged before
// the merge, done or failed after, and acknowledged once the UI has read it.
const (
	stateNone   = "none"
	stateStaged = "staged"
	stateDone   = "done"
	stateFailed = "failed"
)

// UpdateState is one step of an apply run.
type UpdateState struct {
	State  string `json:"state"`
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
	Code   string `json:"code,omitempty"`
	Error  string `json:"error,omitempty"`
	AtUnix int64  `json:"at"`
}

// stateDir is the per-user runtime directory, matching the launcher lock's
// choice so no update bookkeeping ever lands in /tmp or in the checkout.
func stateDir() (string, error) {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		return "", fmt.Errorf("no runtime directory")
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("runtime directory is not usable")
	}
	return dir, nil
}

func statePath() (string, error) {
	dir, err := stateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "ryofiles-updater.json"), nil
}

// writeState stores the state atomically and privately, so a reader can
// never observe a half-written handshake.
func writeState(state UpdateState) error {
	path, err := statePath()
	if err != nil {
		return err
	}
	state.AtUnix = time.Now().Unix()
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".ryofiles-updater-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// readState returns the stored state, or stateNone when there is none. A
// file that cannot be parsed counts as none: a corrupt handshake must not
// wedge the frontend.
func readState() UpdateState {
	path, err := statePath()
	if err != nil {
		return UpdateState{State: stateNone}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return UpdateState{State: stateNone}
	}
	var state UpdateState
	if err := json.Unmarshal(data, &state); err != nil || state.State == "" {
		return UpdateState{State: stateNone}
	}
	return state
}

// clearState acknowledges the handshake.
func clearState() error {
	path, err := statePath()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// lockPath is the single-instance guard for apply runs.
func lockPath() (string, error) {
	dir, err := stateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "ryofiles-updater.lock"), nil
}

// acquireLock takes the apply lock. A lock whose owner is gone is stale and
// is replaced, so a killed updater cannot block updates forever.
func acquireLock() (release func(), err error) {
	path, err := lockPath()
	if err != nil {
		return nil, err
	}
	for attempt := 0; attempt < 2; attempt++ {
		file, openErr := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if openErr == nil {
			fmt.Fprintf(file, "%d\n", os.Getpid())
			file.Close()
			return func() { os.Remove(path) }, nil
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, readErr
		}
		pid, convErr := strconv.Atoi(strings.TrimSpace(string(data)))
		if convErr == nil && !processAlive(pid) {
			os.Remove(path)
			continue
		}
		return nil, fmt.Errorf("another update is running")
	}
	return nil, fmt.Errorf("another update is running")
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return process.Signal(syscall.Signal(0)) == nil
}
