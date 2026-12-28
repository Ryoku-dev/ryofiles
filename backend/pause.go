// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// pausableCommand lists the jobs whose loops wait at a gate. Trash, listings
// and thumbnails are short or have nothing to hold.
func pausableCommand(cmd string) bool {
	switch cmd {
	case "copy", "move", "extract", "compress":
		return true
	}
	return false
}

// PauseResult says whether the job is paused now; ResumeResult whether it was
// paused and goes on.
type PauseResult struct {
	Paused bool `json:"paused"`
}

type ResumeResult struct {
	Resumed bool `json:"resumed"`
}

// seat is one of the places of the long pool. A paused job gives its seat back,
// so four paused copies never keep a fifth from starting, and takes one again
// when it goes on.
type seat struct {
	sem  chan struct{}
	mu   sync.Mutex
	held bool
}

func (s *seat) take(ctx context.Context) bool {
	if s == nil {
		return true
	}
	// The lock is held across the send, so one goroutine claims the place while the
	// rest wait on the lock, not on their context. When the claimer lets the lock
	// go the next waiter takes it and reads the outcome: the place is held, or the
	// context the whole job shares has ended and this claim fails too. Letting go
	// before the send let two loops waking from a pause each take a place and hand
	// back only one, so a place of the pool was lost for good.
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.held {
		return true
	}
	select {
	case s.sem <- struct{}{}:
		s.held = true
		return true
	case <-ctx.Done():
		return false
	}
}

// drop is safe to call twice, and when the seat was never taken.
func (s *seat) drop() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.held {
		s.held = false
		<-s.sem
	}
}

// pauseGate is the one switch of a job. The loops of the job wait at it; a
// cancel always gets through, since every wait also ends with the context.
type pauseGate struct {
	mu      sync.Mutex
	paused  bool
	changed chan struct{} // closed at every change, then made anew
	seat    *seat
}

type pauseKey struct{}

func withPause(ctx context.Context) context.Context {
	return context.WithValue(ctx, pauseKey{}, &pauseGate{changed: make(chan struct{})})
}

// pauseOf is nil for work that cannot pause.
func pauseOf(ctx context.Context) *pauseGate {
	gate, _ := ctx.Value(pauseKey{}).(*pauseGate)
	return gate
}

func (g *pauseGate) state() (bool, <-chan struct{}) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.paused, g.changed
}

// set reports whether the state changed.
func (g *pauseGate) set(paused bool) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.paused == paused {
		return false
	}
	g.paused = paused
	close(g.changed)
	g.changed = make(chan struct{})
	return true
}

// waitWhilePaused returns when the job may go on, or with the error of its
// context. A paused job waits without a seat.
func waitWhilePaused(ctx context.Context) error {
	gate := pauseOf(ctx)
	if gate == nil {
		return ctx.Err()
	}
	for {
		paused, changed := gate.state()
		if !paused {
			gate.seat.take(ctx) // false only when the context ended, which Err tells
			return ctx.Err()
		}
		gate.seat.drop()
		select {
		case <-changed:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// guard is waitWhilePaused for work that sits in a child process and cannot
// ask: it calls hold at a pause and free at the end of it. The returned func
// ends the watch.
func (g *pauseGate) guard(ctx context.Context, hold, free func()) (end func()) {
	quit, ended := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		frozen := false
		for {
			paused, changed := g.state()
			switch {
			case paused && !frozen:
				hold()
				g.seat.drop()
				frozen = true
			case !paused && frozen:
				if !g.seat.take(ctx) {
					return
				}
				free()
				frozen = false
			}
			select {
			case <-changed:
			case <-ctx.Done():
				return
			case <-quit:
				return
			}
		}
	}()
	return func() { close(quit); <-ended }
}

type processTable map[int]process

type process struct {
	parent, group int
	state         byte
}

// processes reads the table of this machine: who is whose child, in which group.
func processes() processTable {
	all := processTable{}
	entries, _ := os.ReadDir("/proc")
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		raw, err := os.ReadFile("/proc/" + entry.Name() + "/stat")
		if err != nil {
			continue
		}
		// the name in front may hold blanks and brackets, so count from the last one
		rest := strings.Fields(string(raw[bytes.LastIndexByte(raw, ')')+1:]))
		if len(rest) < 3 {
			continue
		}
		parent, _ := strconv.Atoi(rest[1])
		group, _ := strconv.Atoi(rest[2])
		all[pid] = process{parent: parent, group: group, state: rest[0][0]}
	}
	return all
}

// below says whether pid is a descendant of root in the table.
func (table processTable) below(pid, root int) bool {
	for range 64 {
		pid = table[pid].parent
		if pid == root {
			return true
		}
		if pid <= 1 {
			return false
		}
	}
	return false
}

// sandboxGroups lists the groups that lead below a sandbox: bwrap forks, and
// the child makes a session of its own (--new-session) that holds the tool.
// Our own group is never one of them.
func sandboxGroups(root int) []int {
	table, ours := processes(), unix.Getpgrp()
	var groups []int
	for pid, one := range table {
		if one.group == pid && pid != ours && pid > 1 && table.below(pid, root) {
			groups = append(groups, pid)
		}
	}
	return groups
}

// signalSandbox stops or goes on with the tool in a sandbox and all it started.
// It waits a moment for the groups to exist, and gives up once the sandbox was
// reaped, since its numbers could be somebody else's by then.
func signalSandbox(pid int, gone <-chan struct{}, sig unix.Signal) {
	for range 200 {
		select {
		case <-gone:
			return
		default:
		}
		if groups := sandboxGroups(pid); len(groups) > 0 {
			for _, group := range groups {
				_ = unix.Kill(-group, sig)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// runPausable is runSandbox that can be paused: the tool and everything it
// started stop with SIGSTOP and go on with SIGCONT. A cancel kills them as it
// does a running one, which works on a stopped process too.
func runPausable(ctx context.Context, cmd *exec.Cmd) error {
	gate := pauseOf(ctx)
	if gate == nil {
		return runSandbox(cmd)
	}
	defer closeSandboxExtras(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	pid, gone := cmd.Process.Pid, make(chan struct{})
	end := gate.guard(ctx, func() { signalSandbox(pid, gone, unix.SIGSTOP) }, func() { signalSandbox(pid, gone, unix.SIGCONT) })
	err := cmd.Wait()
	close(gone)
	end()
	return err
}
