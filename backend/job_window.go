// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Asking from the window: what the person has in front of them goes to Oni
// Helper, from the ask button or, through `ask context`, from its key.

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// windowToken tells the plans asked from this window from all others. It is no
// secret and gives no right. A window whose backend had to be started again
// hands its token on, so that its plans and its Undo stay its own.
var (
	windowBefore = os.Getenv("RYOFILES_WINDOW")
	windowToken  = tokenOf(windowBefore)
)

func tokenOf(before string) string {
	_ = os.Unsetenv("RYOFILES_WINDOW") // not for the apps opened from here
	if jobIDPattern.MatchString(before) {
		return before
	}
	return rand.Text()[:12]
}

const (
	contextWords    = 80
	contextQuestion = 4000 // keeps the whole context under the contract's 64 KB
)

// Vars for tests.
var (
	bubbleWait = 10 * time.Second
	windowWait = 250 * time.Millisecond // `ask context` has 300 ms in all
)

// AskResult says what became of the ask button's press.
type AskResult struct {
	Status string `json:"status"` // open, off, missing, failed
	Said   string `json:"said"`
}

type askButton struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

type askData struct {
	Window string `json:"window"`
	Here   string `json:"here"`
	Draws  bool   `json:"draws"`
}

type askContext struct {
	Where    string     `json:"where"`
	About    string     `json:"about"`
	Button   *askButton `json:"button,omitempty"`
	Question string     `json:"question"`
	Data     askData    `json:"data"`
}

// herePath is the snapshot of what one window has open and chosen.
func herePath(window string) (string, error) {
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if !filepath.IsAbs(runtime) {
		return "", errors.New("no runtime folder")
	}
	return filepath.Join(runtime, "ryofiles", "here-"+window+".json"), nil
}

func dropHere(window string) {
	if path, err := herePath(window); err == nil {
		_ = os.Remove(path)
	}
}

// dropOldHeres takes away what a window that was killed left behind. One that is
// still open writes its own anew with every question.
func dropOldHeres() {
	pattern, err := herePath("*")
	if err != nil {
		return
	}
	left, _ := filepath.Glob(pattern)
	for _, path := range left {
		if info, err := os.Lstat(path); err == nil && time.Since(info.ModTime()) > 24*time.Hour {
			_ = os.Remove(path)
		}
	}
}

// saveHere keeps the snapshot whole and private.
func saveHere(window string, here jobHere) (string, error) {
	path, err := herePath(window)
	if err != nil {
		return "", err
	}
	var data bytes.Buffer
	encoder := json.NewEncoder(&data)
	encoder.SetEscapeHTML(false) // a name full of & must not grow six times
	if err := encoder.Encode(here); err != nil {
		return "", err
	}
	if data.Len() > hereBytes {
		return "", errors.New("too many chosen files")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return "", errors.New("not a folder")
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return "", err
	}
	file, err := os.CreateTemp(dir, ".here-*") // 0600
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data.Bytes())
	if err = errors.Join(err, file.Close()); err != nil {
		return "", err
	}
	return path, os.Rename(file.Name(), path)
}

// bubbleContext keeps the snapshot and makes the Helper's context from what a
// window said: the folder in path, the chosen files in paths, the folder's
// name in words, mode "draws" and the button's box.
func bubbleContext(window string, said Request) ([]byte, *APIError) {
	folder := said.Path
	if folder != trashLocation {
		var err *APIError
		if folder, err = expandPath(folder); err != nil {
			return nil, err
		}
	}
	here := jobHere{Folder: folder, Chosen: []string{}}
	for _, raw := range said.Paths {
		path, err := expandPath(raw)
		if err != nil {
			return nil, err
		}
		here.Chosen = append(here.Chosen, path)
	}
	file, err := saveHere(window, here)
	if err != nil {
		return nil, apiError(errOperation, msgOperation)
	}
	c := askContext{Where: said.Name, Data: askData{Window: window, Here: file, Draws: said.Mode == "draws"}}
	// the folder with the person's drives has the account's name
	if folder != trashLocation && (c.Where == "" || slices.Contains(ownDrives(), folder)) {
		c.Where = shownName(folder)
	}
	c.Where = fit(c.Where, contextWords)
	switch n := len(here.Chosen); {
	case n == 1:
		c.About = fit(filepath.Base(here.Chosen[0]), contextWords)
	case n > 1:
		c.About = fmt.Sprintf("%d chosen", n)
	}
	if box := said.Box; len(box) == 4 {
		at := func(i int) int { return int(math.Round(max(-1e6, min(1e6, box[i])))) }
		c.Button = &askButton{X: at(0), Y: at(1), W: at(2), H: at(3)}
	}
	question := []rune(said.Text)
	c.Question = string(question[:min(contextQuestion, len(question))])
	raw, err := json.Marshal(c)
	if err != nil {
		return nil, apiError(errOperation, msgOperation)
	}
	return raw, nil
}

// noRyoniFor is this system's name where Ryoni, which brings Oni Helper, has no
// package and is not there by other means. Ryoku's own list of apps goes by the
// package manager too (ryoku-cli, internal/ryokuapps/list.go).
func noRyoniFor() string {
	has := func(program string) bool { _, err := exec.LookPath(program); return err == nil }
	switch {
	case has("pacman") || has("ryoku-ryoni"):
		return ""
	case has("xbps-install"):
		return "Void Linux"
	case has("rpm") && (has("dnf5") || has("dnf")):
		return "Fedora"
	}
	return ""
}

// jobAsk opens Oni Helper's bubble about what the window shows.
func jobAsk(ctx context.Context, req Request) (any, *APIError) {
	helper, err := exec.LookPath("oni-helper")
	// who only searched and pressed Enter did not ask for Oni Helper
	if err != nil && req.Entered {
		return AskResult{Status: "missing"}, nil
	}
	if err != nil {
		if system := noRyoniFor(); system != "" {
			return AskResult{Status: "missing", Said: "Ask needs Ryoni, and Ryoni is not available for " + system + " yet."}, nil
		}
		// its page is where it is installed from
		if _, _, err := runBriefly(ctx, nil, "ryoku-shell", "hub", "open", "oni-helper"); err != nil {
			return AskResult{Status: "missing", Said: "Oni Helper is not installed"}, nil
		}
		return AskResult{Status: "missing"}, nil
	}
	raw, apiErr := bubbleContext(windowToken, req)
	if apiErr != nil {
		return nil, apiErr
	}
	code, said, err := runBriefly(ctx, raw, helper, "ask", "files")
	switch {
	case code == 0:
		return AskResult{Status: "open"}, nil
	case code == 3:
		return AskResult{Status: "off"}, nil
	case errors.Is(err, context.DeadlineExceeded):
		said = "Oni Helper did not answer"
	case said == "":
		said = "Oni Helper could not be opened"
	case strings.Contains(strings.ToLower(said), "usage:"):
		// one from before there was anything to ask; Ryoni renews it when it starts
		said = "Oni Helper is too old for this. Update Ryoni, then close it and open it again"
	}
	return AskResult{Status: "failed", Said: said}, nil
}

// runBriefly runs a program that answers at once. code is -1 when it never
// ended on its own; said is the first line it wrote to stderr.
func runBriefly(ctx context.Context, input []byte, name string, args ...string) (code int, said string, err error) {
	ctx, stop := context.WithTimeout(ctx, bubbleWait)
	defer stop()
	cmd := exec.CommandContext(ctx, name, args...)
	var errs bytes.Buffer
	cmd.Stdin, cmd.Stderr = bytes.NewReader(input), &errs
	cmd.WaitDelay = time.Second // one that leaves a child behind holds the pipe
	err = cmd.Run()
	code = -1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	said, _, _ = strings.Cut(strings.TrimSpace(errs.String()), "\n")
	return code, fit(said, 200), err
}

// askWindow is `ask context`: the running window says what it shows, and it is
// told the same way as from the button.
func askWindow(ctx context.Context, out, errs io.Writer) int {
	no := func() int {
		fmt.Fprintln(errs, "Ryofiles has no window open that answers")
		return 1
	}
	qs := os.Getenv("RYOKU_QS")
	if qs == "" {
		var err error
		if qs, err = exec.LookPath("qs"); err != nil {
			qs = "/usr/bin/qs"
		}
	}
	// the window's files lie beside this program, installed or in a checkout
	self, err := os.Executable()
	if err != nil {
		return no()
	}
	ctx, stop := context.WithTimeout(ctx, windowWait)
	defer stop()
	cmd := exec.CommandContext(ctx, qs, "ipc", "-p", filepath.Join(filepath.Dir(self), "..", "quickshell"), "call", "files", "context")
	cmd.WaitDelay = 20 * time.Millisecond
	answer, err := cmd.Output()
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return no()
	}
	var said struct {
		Request
		Window string `json:"window"`
	}
	lines := strings.Split(strings.TrimSpace(string(answer)), "\n")
	// the token names a file, so nothing but a token will do
	if json.Unmarshal([]byte(lines[len(lines)-1]), &said) != nil || !jobIDPattern.MatchString(said.Window) {
		return no()
	}
	raw, apiErr := bubbleContext(said.Window, said.Request)
	if apiErr != nil {
		return no()
	}
	fmt.Fprintln(out, string(raw))
	return 0
}

// jobPlaces is where each file of a job is now.
func jobPlaces(plan *JobPlan) []string {
	at := make([]string, len(plan.Changes))
	for i, c := range plan.Changes {
		if at[i] = c.Path; c.Done && (c.Do == jobRename || c.Do == jobMove) {
			at[i] = c.To
		}
	}
	return at
}

// followChosen lets what is chosen in the asking window's snapshot go where its
// files went, so that "now sort them" after new names means the same files. What
// is in the Trash keeps its old place, for when it comes back.
func followChosen(plan *JobPlan, before []string) {
	if !jobIDPattern.MatchString(plan.Window) {
		return
	}
	path, err := herePath(plan.Window)
	if err != nil {
		return
	}
	here, err := readHere(path)
	if err != nil || len(here.Chosen) == 0 {
		return
	}
	went, moved := map[string]string{}, false
	for i, now := range jobPlaces(plan) {
		if before[i] != "" && before[i] != now {
			went[before[i]] = now
		}
	}
	for i, chosen := range here.Chosen {
		real, err := jobResolve(chosen)
		if err != nil {
			real = chosen // its folder went away with the undo that brought the file back
		}
		if went[real] != "" {
			here.Chosen[i], moved = went[real], true
		}
	}
	if moved {
		_, _ = saveHere(plan.Window, here)
	}
}
