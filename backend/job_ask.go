// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// `ryofiles-backend ask VERB`: the command line of the file jobs. Only mcp and
// call are for a model. apply, drop and undo are for the person's yes and no.

package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
)

const askUsage = `usage: ryofiles --ask VERB
  mcp                the tool server, on stdin and stdout
  context            what the open window shows, for Oni Helper's key
  call NAME JSON     one tool call [--folder DIR] [--chosen PATH]... [--json]
  show ID            the whole plan as JSON
  apply ID           do it
  drop ID            forget it
  undo ID            put it back
  open PATH          show it in its folder`

const hereBytes = 4 << 20

// askHere reads where the person is from RYOKU_ASK_CONTEXT. A list that cannot
// be read is an error: without it a job would take the whole folder instead.
func askHere() (jobHere, error) {
	raw := os.Getenv("RYOKU_ASK_CONTEXT")
	var said struct {
		Data struct {
			Folder   string   `json:"folder"`
			Selected []string `json:"selected"`
			Here     string   `json:"here"`
			Window   string   `json:"window"`
			Draws    bool     `json:"draws"`
		} `json:"data"`
	}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &said); err != nil {
			return jobHere{}, errors.New("what Ryofiles said about the open folder cannot be read")
		}
	}
	here := jobHere{Folder: said.Data.Folder, Chosen: said.Data.Selected}
	if said.Data.Here != "" {
		var err error
		if here, err = readHere(said.Data.Here); err != nil {
			return jobHere{}, errors.New("the list of chosen files cannot be read. Ask again from the window")
		}
	}
	here.Window, here.Draws = said.Data.Window, said.Data.Draws
	for i, name := range here.Chosen {
		if !filepath.IsAbs(name) {
			here.Chosen[i] = filepath.Join(here.open(), name)
		}
	}
	return here, nil
}

// readHere takes a large selection from a file of the person's own runtime
// folder, and from nowhere else.
func readHere(path string) (jobHere, error) {
	var here jobHere
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if !filepath.IsAbs(runtime) {
		return here, errors.New("no runtime folder")
	}
	own, err := filepath.EvalSymlinks(filepath.Join(runtime, "ryofiles"))
	if err != nil {
		return here, err
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil || dir != own {
		return here, errors.New("not in the runtime folder")
	}
	file, err := os.OpenFile(filepath.Join(dir, filepath.Base(path)), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return here, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > hereBytes {
		return here, errors.New("not a list")
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || int(stat.Uid) != os.Getuid() {
		return here, errors.New("not the person's own")
	}
	err = json.NewDecoder(io.LimitReader(file, hereBytes)).Decode(&here)
	return here, err
}

// ask runs one verb and answers with the exit code.
func ask(args []string, in io.Reader, out, errs io.Writer) int {
	// A window that went away must not end a job halfway.
	signal.Ignore(syscall.SIGPIPE)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	usage := func() int {
		fmt.Fprintln(errs, askUsage)
		return 2
	}
	if len(args) == 0 {
		return usage()
	}
	verb, args := args[0], args[1:]
	one := json.NewEncoder(out)
	one.SetEscapeHTML(false)
	switch {
	case verb == "mcp" && len(args) == 0:
		// a signal ends the server at once: it has nothing to finish
		stop()
		if err := serveMCP(context.Background(), in, out, askHere); err != nil {
			return 1
		}
		return 0
	case verb == "context" && len(args) == 0:
		return askWindow(ctx, out, errs)
	case verb == "call":
		return askCall(ctx, args, out, errs)
	case len(args) != 1:
		return usage()
	}
	id := args[0]
	switch verb {
	case "show":
		plan, err := loadPlan(id)
		if err != nil {
			fmt.Fprintln(errs, err.Message)
			return 1
		}
		_ = one.Encode(plan)
		return 0
	case "apply":
		return askApply(ctx, id, one)
	case "undo":
		return askUndo(ctx, id, one)
	case "drop":
		dropJob(id)
		return 0
	case "open":
		if err := openTarget(ctx, id); err != nil {
			fmt.Fprintln(errs, err)
			return 1
		}
		return 0
	}
	return usage()
}

func askCall(ctx context.Context, args []string, out, errs io.Writer) int {
	var folder string
	var chosen, rest []string
	full := false
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--json":
			full = true
		case args[i] == "--folder" && i+1 < len(args):
			i++
			folder = args[i]
		case args[i] == "--chosen" && i+1 < len(args):
			i++
			chosen = append(chosen, args[i])
		default:
			rest = append(rest, args[i])
		}
	}
	if len(rest) < 1 || len(rest) > 2 {
		fmt.Fprintln(errs, askUsage)
		return 2
	}
	here, err := askHere()
	if folder != "" {
		here, err = jobHere{Folder: folder}, nil
	}
	if len(chosen) > 0 {
		here.Chosen = chosen
	}
	var answer jobAnswer
	if err == nil {
		var raw json.RawMessage
		if len(rest) == 2 {
			raw = json.RawMessage(rest[1])
		}
		answer, err = runTool(ctx, here, rest[0], raw)
	}
	if err != nil {
		fmt.Fprintln(errs, err)
		return 1
	}
	if full {
		encoder := json.NewEncoder(out)
		encoder.SetEscapeHTML(false)
		_ = encoder.Encode(map[string]any{"text": answer.Text, "structuredContent": structured(answer)})
		return 0
	}
	fmt.Fprintln(out, answer.Text)
	return 0
}

type jobResult struct {
	OK   bool   `json:"ok"`
	Code string `json:"code,omitempty"`
	Said string `json:"said"`
	Undo string `json:"undo"`
	// Again: nothing was done but a yes was given, and the question can go out again.
	Again bool `json:"again,omitempty"`
}

// reporting tells the window how many files are done, and which is next.
func reporting(ctx context.Context, plan *JobPlan, out *json.Encoder) context.Context {
	var order []int
	if plan != nil {
		order = jobOrder(plan)
	}
	var mu sync.Mutex
	return withProgress(ctx, func(done, total int64) {
		mu.Lock()
		defer mu.Unlock()
		text := ""
		if n := int(done / 1000); n < len(order) {
			c := plan.Changes[order[n]]
			if text = filepath.Base(c.Path); c.Path == "" {
				text = filepath.Base(c.To)
			}
			if percent := done % 1000 / 10; percent > 0 {
				text = fmt.Sprintf("%s %d%%", text, percent)
			}
		}
		done, total = done/1000, total/1000
		if total == 1 {
			done, total = 0, 0 // nobody counts to one
		}
		_ = out.Encode(map[string]any{"progress": map[string]any{"done": done, "total": total, "text": text}})
	})
}

func counted(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// doneFiles counts the files that are changed; a new folder is not one.
func doneFiles(plan *JobPlan) (n int) {
	for _, c := range plan.Changes {
		if c.Done && c.Do != jobFolder {
			n++
		}
	}
	return n
}

// saidDone is what is true after a job, in one plain sentence or two.
func saidDone(plan *JobPlan) string {
	count := map[string]int{}
	failed, made := 0, int64(0)
	for _, c := range plan.Changes {
		if c.Done {
			count[c.Do]++
			if c.Do == jobMake {
				if info, err := os.Lstat(c.To); err == nil {
					made += info.Size()
				}
			}
		} else if c.Do == jobMake && c.Failed != "" { // one not begun has not failed
			failed++
		}
	}
	var parts []string
	for _, kind := range []struct{ do, one, many string }{
		{jobRename, "file renamed", "files renamed"},
		{jobMove, "file moved", "files moved"},
		{jobTrash, "file moved to the Trash", "files moved to the Trash"},
		{jobMake, "smaller copy made", "smaller copies made"},
	} {
		if n := count[kind.do]; n > 0 {
			parts = append(parts, counted(n, kind.one, kind.many))
		}
	}
	said := strings.Join(parts, ", ")
	// whether it is small enough is what was asked
	if made > 0 && count[jobMake] == 1 {
		said += ", " + sizeText(made)
	} else if made > 0 {
		said += ", " + sizeText(made) + " together"
	}
	if failed > 0 {
		said += ". " + counted(failed, "copy could not be made", "copies could not be made")
	}
	return said
}

// refusal says a plain sentence for a job that did not finish.
func refusal(plan *JobPlan, err *APIError) jobResult {
	result := jobResult{Code: "failed", Said: err.Message}
	switch {
	case err.Code == errJobGone:
		result.Code = "gone"
		return result
	case err.Code == errBusy || err.Message == msgJobRecord:
		return result
	case err.Code == errChanged:
		result.Code, result.Said = "stale", saidWrong(plan, err.Message)
	case err.Message == msgWriteDenied:
		result.Code, result.Said = "denied", "You may not change anything in this folder"
	case err.Message == msgReadOnly:
		result.Code, result.Said = "denied", "This disk can only be read"
	case err.Message == msgNoSpace:
		result.Said = "There is not enough room on this disk"
	case err.Code == errCancelled:
		result.Said = "Stopped"
	case err.Message == msgTrashLost:
		return result // the others are back, and no undo reaches these
	}
	if plan.State == jobRunning {
		result.Undo = plan.ID
		return result
	}
	switch {
	case doneFiles(plan) > 0:
		result.Said, result.Undo = result.Said+". "+saidDone(plan), plan.ID
	case result.Code == "stale":
		result.Said += ". Nothing was done. Ask again"
	default:
		result.Said += ". Nothing was changed"
	}
	return result
}

// saidWrong names the first file that is not as it was, why, and how many more.
func saidWrong(plan *JobPlan, said string) string {
	first, more := "", 0
	for _, c := range plan.Changes {
		if c.Failed == "" {
			continue
		}
		if more++; first == "" {
			first = oneLine(filepath.Base(cmp.Or(c.Path, c.To))) + " " + c.Failed
		}
	}
	switch more {
	case 0:
		return said
	case 1:
		return first
	case 2:
		return first + ", and 1 more like it"
	}
	return fmt.Sprintf("%s, and %d more like it", first, more-1)
}

// saidStays tells how many files a putting back left where they are, and of the
// first one the reason. With no file left it is a new folder that stays.
func saidStays(plan *JobPlan) string {
	said := counted(doneFiles(plan), "stays", "stay")
	if doneFiles(plan) == 0 {
		said = "A new folder stays"
	}
	for _, c := range plan.Changes {
		if c.Done && c.Failed != "" && (c.Do != jobFolder || doneFiles(plan) == 0) {
			return said + ". " + oneLine(filepath.Base(cmp.Or(c.To, c.Path))) + ": " + c.Failed
		}
	}
	return said
}

func askApply(ctx context.Context, id string, out *json.Encoder) int {
	before, _ := loadPlan(id)
	if before != nil && before.Asks != "" {
		result := jobResult{OK: true, Said: "Documents are looked into from now on. Ask again", Again: true}
		if err := answerDocuments(id, true); err != nil {
			result = jobResult{Code: "gone", Said: err.Message}
			if err.Code != errJobGone {
				result.Code = "failed"
			}
		}
		_ = out.Encode(result)
		if !result.OK {
			return 1
		}
		return 0
	}
	plan, err := applyJob(reporting(ctx, before, out), id)
	result := jobResult{OK: true, Undo: id}
	if err != nil {
		result = refusal(&plan, err)
	} else {
		result.Said = saidDone(&plan)
		_ = out.Encode(map[string]any{"progress": map[string]any{"done": len(plan.Changes), "total": len(plan.Changes), "text": ""}})
	}
	_ = out.Encode(result)
	if !result.OK {
		return 1
	}
	return 0
}

func askUndo(ctx context.Context, id string, out *json.Encoder) int {
	result, _ := undoJob(reporting(ctx, nil, out), id)
	_ = out.Encode(result)
	if !result.OK {
		return 1
	}
	return 0
}

// undoJob puts a job back and says what is true then, and how many files are.
func undoJob(ctx context.Context, id string) (result jobResult, undone int) {
	total, one, many := 0, "file is back", "files are back"
	if before, err := loadPlan(id); err == nil {
		if before.State == jobRunning {
			recoverDone(before, true)
		}
		total = doneFiles(before)
		if len(before.Changes) > 0 && before.Changes[0].Do == jobMake {
			one, many = "copy is in the Trash", "copies are in the Trash" // the files never changed
		}
	}
	plan, err := backJob(ctx, id)
	switch left := doneFiles(&plan); {
	case err == nil && total == 0:
		result = jobResult{OK: true, Said: "Nothing had changed, so nothing was put back"}
	case err == nil:
		result, undone = jobResult{OK: true, Said: counted(total, one, many)}, total
	case err.Code == errJobGone && plan.State == jobBack:
		result = jobResult{Code: "gone", Said: "Nothing changed, it was put back before"}
	case err.Code == errJobGone:
		result = jobResult{Code: "gone", Said: "There is nothing to put back"}
	case err.Message == msgJobStayed || err.Code == errCancelled:
		why := saidStays(&plan)
		if err.Code == errCancelled {
			why = "It was stopped, so the rest stays"
		}
		undone = total - left
		result = jobResult{Code: "failed", Said: fmt.Sprintf("%d of %s. %s", total-left, counted(total, one, many), why), Undo: id}
	default:
		result = jobResult{Code: "failed", Said: err.Message}
		if slices.Contains([]string{jobDone, jobRunning}, plan.State) {
			result.Undo = id
		}
	}
	return result, undone
}

// openTarget shows a found file in its folder. The window only selects it;
// nothing is run, and without the window just the folder is opened.
func openTarget(ctx context.Context, path string) error {
	path, err := (jobHere{}).jobFile("", path)
	if err != nil {
		return errors.New(msgSourceGone)
	}
	info, err := os.Lstat(path)
	if err != nil {
		return errors.New(msgSourceGone)
	}
	if launcher, err := exec.LookPath("ryofiles"); err == nil {
		cmd := exec.Command(launcher, path)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err := cmd.Start(); err != nil {
			return errors.New(msgOperation)
		}
		return cmd.Process.Release()
	}
	if !info.IsDir() {
		path = filepath.Dir(path)
	}
	// only ever a folder: openEntry would hand a file to its program
	if stat, err := os.Stat(path); err != nil || !stat.IsDir() {
		return errors.New(msgBadFolder)
	}
	if apiErr := openEntry(ctx, path); apiErr != nil {
		return errors.New(apiErr.Message)
	}
	return nil
}
