// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

// A repository's own files name programs that git runs: hooks, filters, a file
// monitor. So what Ryofiles asks by itself, git answers in the sandbox, where
// it can only read and has no network. Only what the reader presses for runs
// outside, and a repository with programs of its own needs their word first.

const (
	gitMaxEntries = 2000
	gitMaxDiff    = 1 << 20
	gitMaxLines   = 4000
	gitMaxLine    = 2000
	gitPatience   = 8 * time.Second
	modeTrust     = "trust"
)

// GitEntry is one file that differs. Name is its path inside the repository;
// Staged and Work say how, "" for not at all: changed, new, gone, moved, clash.
type GitEntry struct {
	Name   string `json:"name"`
	From   string `json:"from,omitempty"`
	Kind   Kind   `json:"kind"`
	Staged string `json:"staged,omitempty"`
	Work   string `json:"work,omitempty"`
}

// GitStatusResult is the reply to gitStatus. An empty Root is no repository.
type GitStatusResult struct {
	Path string `json:"path"`
	Root string `json:"root"`
	// where Path lies in it, "" for its top
	Inside   string     `json:"inside"`
	Branch   string     `json:"branch"`
	Detached bool       `json:"detached"`
	Upstream bool       `json:"upstream"`
	Ahead    int        `json:"ahead"`
	Behind   int        `json:"behind"`
	Entries  []GitEntry `json:"entries"`
	Partial  bool       `json:"partial"`

	folder string // what to watch
}

// GitLine is one line of a diff: its sign, its numbers before and after, and
// its words in coloured pieces.
type GitLine struct {
	Sign   string  `json:"sign"`
	Old    int     `json:"old,omitempty"`
	New    int     `json:"new,omitempty"`
	Pieces []piece `json:"pieces"`
}

// GitDiffResult is the reply to gitDiff.
type GitDiffResult struct {
	Name    string    `json:"name"`
	Lines   []GitLine `json:"lines"`
	Added   int       `json:"added"`
	Removed int       `json:"removed"`
	Binary  bool      `json:"binary"`
	Partial bool      `json:"partial"`
}

// GitDoneResult is the reply to everything that writes. Programs is not empty
// when nothing was done yet, because the repository would run them.
type GitDoneResult struct {
	Commit   string   `json:"commit,omitempty"`
	Programs []string `json:"programs,omitempty"`
	// what git or a hook had to say when it refused
	Said string `json:"said,omitempty"`
}

// GitBranch is one branch. Remote is one that so far lies only on a server.
type GitBranch struct {
	Name   string `json:"name"`
	When   int64  `json:"when"`
	Words  string `json:"words"`
	Remote bool   `json:"remote,omitempty"`
}

// GitBranchesResult is the reply to gitBranches, the last used first.
type GitBranchesResult struct {
	Branches []GitBranch `json:"branches"`
}

type repository struct{ root, folder, common, inside string }

// findRepository looks for .git from a folder upwards. Like git it takes only
// what belongs to this user, since another one could have planted it.
func findRepository(path string) (repository, bool) {
	clean, pathErr := expandPath(path)
	if pathErr != nil {
		return repository{}, false
	}
	real, err := filepath.EvalSymlinks(clean)
	if err != nil || slices.Contains(strings.Split(real, "/"), ".git") {
		return repository{}, false
	}
	for root := real; root != "/"; root = filepath.Dir(root) {
		mark := filepath.Join(root, ".git")
		info, err := os.Lstat(mark)
		if err != nil {
			continue
		}
		folder := mark
		if info.Mode().IsRegular() {
			folder = pointedFolder(mark, "gitdir: ")
		}
		common := folder
		if other := pointedFolder(filepath.Join(folder, "commondir"), ""); other != "" {
			common = other
		}
		if !ours(folder) || !ours(filepath.Join(folder, "HEAD")) || !ours(common) || !ours(filepath.Join(common, "objects")) {
			return repository{}, false
		}
		inside, _ := filepath.Rel(root, real)
		if inside == "." {
			inside = ""
		}
		return repository{root: root, folder: folder, common: common, inside: inside}, true
	}
	return repository{}, false
}

func ours(path string) bool {
	var stat unix.Stat_t
	return path != "" && unix.Lstat(path, &stat) == nil && int(stat.Uid) == os.Getuid() && stat.Mode&unix.S_IFMT != unix.S_IFLNK
}

// pointedFolder reads a file of git that names another folder.
func pointedFolder(file, before string) string {
	in, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer in.Close()
	data, _ := io.ReadAll(io.LimitReader(in, unix.PathMax+16))
	name, ok := strings.CutPrefix(strings.TrimSpace(string(data)), before)
	if !ok || name == "" {
		return ""
	}
	if !filepath.IsAbs(name) {
		name = filepath.Join(filepath.Dir(file), name)
	}
	return filepath.Clean(name)
}

// The few habits of the reader's own git that change what counts as a change.
var gitHabits = sync.OnceValue(func() []string {
	ctx, stop := context.WithTimeout(context.Background(), 2*time.Second)
	defer stop()
	command := exec.CommandContext(ctx, gitBin, "config", "--global", "--list", "-z")
	command.Dir = "/"
	out, _ := command.Output()
	var habits []string
	for _, line := range strings.Split(string(out), "\x00") {
		key, value, _ := strings.Cut(line, "\n")
		if key == "core.autocrlf" || key == "core.eol" {
			habits = append(habits, "-c", key+"="+value)
		}
	}
	return habits
})

// gitIgnores is the reader's own list of files git leaves alone, or "".
var gitIgnores = sync.OnceValue(func() string {
	ctx, stop := context.WithTimeout(context.Background(), 2*time.Second)
	defer stop()
	command := exec.CommandContext(ctx, gitBin, "config", "--global", "--type=path", "--get", "core.excludesfile")
	command.Dir = "/"
	out, _ := command.Output()
	file := strings.TrimSpace(string(out))
	if file == "" {
		folder, err := os.UserConfigDir()
		if err != nil {
			return ""
		}
		file = filepath.Join(folder, "git", "ignore")
	}
	if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return file
})

// gitQuiet keeps git from everything that is not the question: no other
// server, no questions, no editor, no upkeep, no paths that are patterns.
var gitQuiet = []string{
	"GIT_TERMINAL_PROMPT=0", "GIT_LITERAL_PATHSPECS=1", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=none",
	"GIT_EDITOR=true", "GIT_PAGER=cat", "LC_ALL=C.UTF-8",
}

func (r repository) args(args ...string) []string {
	return append([]string{"--no-pager", "-C", r.root, "--git-dir=" + r.folder, "--work-tree=" + r.root,
		"-c", "core.fsmonitor=false", "-c", "maintenance.auto=false", "-c", "gc.auto=0"}, args...)
}

// read asks git something in the sandbox. It sees the repository, its git
// folder and nothing else of the reader's.
func (r repository) read(ctx context.Context, most int64, args ...string) ([]byte, bool, *APIError) {
	if err := sandboxReady("git"); err != nil {
		return nil, false, err
	}
	limits := sandboxLimits{memory: gitMemory, cpu: gitCPU, fileSize: 1 << 20, calls: gitSyscalls()}
	for _, one := range append(gitQuiet, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_OPTIONAL_LOCKS=0") {
		key, value, _ := strings.Cut(one, "=")
		limits.more = append(limits.more, "--setenv", key, value)
	}
	bind := func(path string) { limits.more = append(limits.more, "--ro-bind", path, path) }
	bind(r.root)
	for _, folder := range []string{r.common, r.folder} {
		if folder != filepath.Join(r.root, ".git") {
			bind(folder)
		}
	}
	// a clone can lean on the objects of another one
	if file, err := os.Open(filepath.Join(r.common, "objects", "info", "alternates")); err == nil {
		lines, _ := io.ReadAll(io.LimitReader(file, 8*unix.PathMax))
		file.Close()
		for _, line := range strings.SplitN(string(lines), "\n", 9) {
			if filepath.IsAbs(line) && filepath.Base(line) == "objects" && ours(line) {
				bind(filepath.Clean(line))
			}
		}
	}
	all := r.args(gitHabits()...)
	if ignores := gitIgnores(); ignores != "" {
		limits.more = append(limits.more, "--ro-bind", ignores, "/ignore")
		all = append(all, "-c", "core.excludesFile=/ignore")
	}
	command, err := sandboxWith(ctx, gitBin, append(all, args...), "", "", limits)
	if err != nil {
		return nil, false, apiError(errSandbox, msgSandbox)
	}
	out := &boundedOutput{most: most}
	command.Stdout = out
	runErr := runSandbox(command)
	if ctx.Err() != nil {
		return nil, false, apiError(errCancelled, msgCancelled)
	}
	// comparing two files answers with 1 when they differ
	var exit *exec.ExitError
	if runErr != nil && !out.cut && !(errors.As(runErr, &exit) && exit.ExitCode() == 1 && slices.Contains(args, "--no-index")) {
		return nil, false, apiError(errOperation, msgGit)
	}
	return out.Bytes(), out.cut, nil
}

// boundedOutput takes so much and then breaks the pipe.
type boundedOutput struct {
	bytes.Buffer
	most int64
	cut  bool
}

func (b *boundedOutput) ReadFrom(r io.Reader) (int64, error) {
	n, err := io.Copy(&b.Buffer, io.LimitReader(r, b.most))
	if err == nil && n == b.most {
		b.cut = true
	}
	return n, err
}

// A repository that takes too long once is not asked again.
var gitSlow sync.Map

func gitStatus(ctx context.Context, path string) (GitStatusResult, *APIError) {
	repo, ok := findRepository(path)
	if !ok || sandboxReady("git") != nil {
		return GitStatusResult{Path: path, Entries: []GitEntry{}}, nil
	}
	if _, slow := gitSlow.Load(repo.root); slow {
		return GitStatusResult{Path: path, Entries: []GitEntry{}}, nil
	}
	timed, stop := context.WithTimeout(ctx, gitPatience)
	defer stop()
	out, cut, apiErr := repo.read(timed, 8<<20, "status", "--porcelain=v2", "-z", "--branch", "--untracked-files=normal", "--ignore-submodules=dirty")
	if apiErr != nil {
		if timed.Err() != nil && ctx.Err() == nil {
			gitSlow.Store(repo.root, true)
		}
		return GitStatusResult{}, apiErr
	}
	result := parseGitStatus(string(out))
	result.Path, result.Root, result.Inside, result.folder = path, repo.root, repo.inside, repo.folder
	result.Partial = result.Partial || cut
	return result, nil
}

var gitSigns = map[byte]string{'M': "changed", 'T': "changed", 'A': "new", 'C': "new", 'D': "gone", 'R': "moved", 'U': "clash", '?': "new"}

func parseGitStatus(out string) GitStatusResult {
	result := GitStatusResult{Entries: []GitEntry{}}
	parts := strings.Split(out, "\x00")
	for i := 0; i < len(parts); i++ {
		line := parts[i]
		if len(line) < 3 {
			continue
		}
		entry := GitEntry{}
		// how many words stand before the name
		words := 0
		switch line[0] {
		case '#':
			head := strings.Fields(line)
			switch {
			case len(head) == 3 && head[1] == "branch.head":
				if result.Detached = head[2] == "(detached)"; !result.Detached {
					result.Branch = head[2]
				}
			case len(head) == 3 && head[1] == "branch.oid":
				result.Branch = head[2][:min(7, len(head[2]))]
			case len(head) == 3 && head[1] == "branch.upstream":
				result.Upstream = true
			case len(head) == 4 && head[1] == "branch.ab":
				result.Ahead, _ = strconv.Atoi(head[2])
				behind, _ := strconv.Atoi(head[3])
				result.Behind = -behind
			}
			continue
		case '1':
			words = 8
		case '2':
			words = 9
		case 'u':
			words = 10
		case '?':
			words = 1
		default:
			continue
		}
		fields := strings.SplitN(line, " ", words+1)
		if len(fields) <= words {
			continue
		}
		entry.Name = fields[words]
		switch line[0] {
		case '?':
			entry.Work = "new"
		case 'u':
			entry.Work = "clash"
		default:
			entry.Staged, entry.Work = gitSigns[fields[1][0]], gitSigns[fields[1][1]]
		}
		if line[0] == '2' && i+1 < len(parts) {
			i++
			entry.From = parts[i]
		}
		if !utf8.ValidString(entry.Name) || !utf8.ValidString(entry.From) || len(result.Entries) == gitMaxEntries {
			result.Partial = true
			continue
		}
		entry.Kind = kindOfName(entry.Name)
		if folder, ok := strings.CutSuffix(entry.Name, "/"); ok {
			entry.Name, entry.Kind = folder, KindDir
		}
		result.Entries = append(result.Entries, entry)
	}
	return result
}

// gitDiff says what is different in one file since the last commit. names is the
// file and, if it was moved, where it was. fresh is for one git does not know yet.
func gitDiff(ctx context.Context, path string, names []string, fresh bool) (GitDiffResult, *APIError) {
	repo, ok := findRepository(path)
	if !ok {
		return GitDiffResult{}, apiError(errBadPath, msgBadPath)
	}
	if _, err := gitNames(names); err != nil {
		return GitDiffResult{}, err
	}
	name := names[0]
	ctx, stop := context.WithTimeout(ctx, gitPatience)
	defer stop()
	args := []string{"diff", "--no-color", "--no-ext-diff", "--no-textconv", "--submodule=short"}
	switch {
	case fresh:
		args = append(args, "--no-index", "--", "/dev/null", name)
	default:
		args = append(append(args, "-M", "HEAD", "--"), names...)
	}
	out, cut, apiErr := repo.read(ctx, gitMaxDiff, args...)
	if apiErr != nil && !fresh && len(names) == 1 {
		// before the first commit there is nothing to compare with
		if _, _, none := repo.read(ctx, 256, "rev-parse", "--verify", "--quiet", "HEAD"); none != nil {
			return gitDiff(ctx, path, names, true)
		}
	}
	if apiErr != nil {
		return GitDiffResult{}, apiErr
	}
	result := parseGitDiff(string(out), name)
	result.Partial = result.Partial || cut
	return result, nil
}

var gitHunk = regexp.MustCompile(`^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@ ?(.*)$`)

func parseGitDiff(out, name string) GitDiffResult {
	result := GitDiffResult{Name: name, Lines: []GitLine{}}
	var text strings.Builder
	old, now, in := 0, 0, false
	for line := range strings.Lines(out) {
		line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		if hunk := gitHunk.FindStringSubmatch(line); hunk != nil {
			old, _ = strconv.Atoi(hunk[1])
			now, _ = strconv.Atoi(hunk[2])
			in = true
			result.Lines = append(result.Lines, GitLine{Sign: "@", Old: old, New: now})
			text.WriteString("\n")
			continue
		}
		if !in {
			result.Binary = result.Binary || strings.HasPrefix(line, "Binary files ")
			continue
		}
		if line == "" || strings.HasPrefix(line, `\`) {
			continue
		}
		if strings.HasPrefix(line, "diff ") {
			in = false
			continue
		}
		if len(result.Lines) >= gitMaxLines {
			result.Partial = true
			break
		}
		row := GitLine{Sign: line[:1]}
		switch line[0] {
		case '+':
			row.New = now
			now++
			result.Added++
		case '-':
			row.Old = old
			old++
			result.Removed++
		default:
			row.Sign, row.Old, row.New = " ", old, now
			old++
			now++
		}
		words := line[1:]
		if len(words) > gitMaxLine {
			words = words[:gitMaxLine] + "…"
		}
		// a lone return would begin a line of its own
		words = strings.ReplaceAll(strings.ToValidUTF8(words, "\uFFFD"), "\r", "\uFFFD")
		text.WriteString(shownText(words) + "\n")
		result.Lines = append(result.Lines, row)
	}
	inks := highlight(strings.TrimSuffix(text.String(), "\n"), languageFor(name, ""))
	for i := range result.Lines {
		result.Lines[i].Pieces = []piece{}
		if i < len(inks) && inks[i] != nil {
			result.Lines[i].Pieces = inks[i]
		}
	}
	return result
}

// The hooks that a stage, a commit or another branch sets off.
var gitHooks = []string{"pre-commit", "prepare-commit-msg", "commit-msg", "post-commit", "post-checkout", "post-index-change", "reference-transaction"}

// programs names what a repository would run by itself if git wrote in it now.
func (r repository) programs(ctx context.Context) ([]string, *APIError) {
	out, _, apiErr := r.read(ctx, 1<<20, "config", "--list", "-z")
	if apiErr != nil {
		return nil, apiErr
	}
	var found []string
	hooks := filepath.Join(r.common, "hooks")
	for _, line := range strings.Split(string(out), "\x00") {
		key, value, _ := strings.Cut(line, "\n")
		first, rest, _ := strings.Cut(key, ".")
		last := rest[strings.LastIndexByte(rest, '.')+1:]
		switch {
		case key == "core.hookspath":
			if hooks = value; !filepath.IsAbs(value) {
				hooks = filepath.Join(r.root, value)
			}
		case first == "filter" && (last == "clean" || last == "smudge" || last == "process") && value != "",
			first == "gpg" && (last == "program" || last == "defaultkeycommand"),
			first == "include", first == "includeif":
			found = append(found, key)
		}
	}
	for _, name := range gitHooks {
		if info, err := os.Stat(filepath.Join(hooks, name)); err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
			found = append(found, name)
		}
	}
	slices.Sort(found)
	return slices.Compact(found), nil
}

// write runs git as the reader would, with their own settings, name and keys.
func (r repository) write(ctx context.Context, input string, args ...string) (string, error) {
	command := exec.CommandContext(ctx, gitBin, r.args(args...)...)
	command.Dir = r.root
	command.Env = append(os.Environ(), gitQuiet...)
	command.Stdin = strings.NewReader(input)
	var said bytes.Buffer
	command.Stdout, command.Stderr = &said, &said
	// git takes its lock files away when it is asked to stop
	command.Cancel = func() error { return command.Process.Signal(unix.SIGTERM) }
	command.WaitDelay = 5 * time.Second
	err := command.Run()
	words := strings.ToValidUTF8(strings.TrimSpace(said.String()), "\uFFFD")
	return words[:min(len(words), 4000)], err
}

// ready finds the repository to write in, and stops at programs nobody allowed.
func gitReady(ctx context.Context, path, mode string) (repository, []string, *APIError) {
	repo, ok := findRepository(path)
	if !ok {
		return repo, nil, apiError(errBadPath, msgBadPath)
	}
	if mode == modeTrust {
		return repo, nil, nil
	}
	programs, apiErr := repo.programs(ctx)
	return repo, programs, apiErr
}

func gitNames(names []string) (string, *APIError) {
	if err := checkBatch(names); err != nil {
		return "", err
	}
	for _, name := range names {
		if !filepath.IsLocal(name) || strings.ContainsRune(name, 0) {
			return "", apiError(errBadPath, msgBadPath)
		}
	}
	return strings.Join(names, "\x00") + "\x00", nil
}

// gitPick puts files into the next commit, or takes them out of it. The files
// themselves stay as they are.
func gitPick(ctx context.Context, path string, names []string, in bool, mode string) (GitDoneResult, *APIError) {
	input, apiErr := gitNames(names)
	if apiErr != nil {
		return GitDoneResult{}, apiErr
	}
	args := []string{"add", "--all"}
	if !in {
		args = []string{"reset", "--quiet"}
	}
	repo, programs, apiErr := gitReady(ctx, path, mode)
	if apiErr != nil || len(programs) > 0 {
		return GitDoneResult{Programs: programs}, apiErr
	}
	said, err := repo.write(ctx, input, append(args, "--pathspec-from-file=-", "--pathspec-file-nul")...)
	return gitAnswer(ctx, "", said, err)
}

func gitCommit(ctx context.Context, path, message, mode string) (GitDoneResult, *APIError) {
	if strings.TrimSpace(message) == "" || strings.ContainsRune(message, 0) || len(message) > 64<<10 {
		return GitDoneResult{}, apiError(errBadRequest, msgGitWords)
	}
	repo, programs, apiErr := gitReady(ctx, path, mode)
	if apiErr != nil || len(programs) > 0 {
		return GitDoneResult{Programs: programs}, apiErr
	}
	said, err := repo.write(ctx, message, "commit", "--quiet", "--file=-", "--cleanup=whitespace")
	if err != nil {
		return gitAnswer(ctx, "", said, err)
	}
	head, _, apiErr := repo.read(ctx, 256, "rev-parse", "HEAD")
	return GitDoneResult{Commit: strings.TrimSpace(string(head))}, apiErr
}

// gitUncommit takes the last commit back and keeps its files ready for the next
// one. Not when something came after it, or when a server has it already.
func gitUncommit(ctx context.Context, path, commit, mode string) (GitDoneResult, *APIError) {
	repo, programs, apiErr := gitReady(ctx, path, mode)
	if apiErr != nil || len(programs) > 0 {
		return GitDoneResult{Programs: programs}, apiErr
	}
	head, _, apiErr := repo.read(ctx, 256, "rev-parse", "HEAD")
	if apiErr != nil || commit == "" || strings.TrimSpace(string(head)) != commit {
		return GitDoneResult{}, apiError(errChanged, msgGitMoved)
	}
	sent, _, apiErr := repo.read(ctx, 1<<10, "for-each-ref", "--count=1", "--contains", commit, "refs/remotes")
	if apiErr != nil || len(sent) > 0 {
		return GitDoneResult{}, apiError(errChanged, msgGitSent)
	}
	args := []string{"reset", "--quiet", "--soft", commit + "^"}
	if _, _, first := repo.read(ctx, 256, "rev-parse", "--verify", "--quiet", commit+"^"); first != nil {
		args = []string{"update-ref", "-d", "HEAD", commit}
	}
	said, err := repo.write(ctx, "", args...)
	return gitAnswer(ctx, "", said, err)
}

func gitBranches(ctx context.Context, path string) (GitBranchesResult, *APIError) {
	result := GitBranchesResult{Branches: []GitBranch{}}
	repo, ok := findRepository(path)
	if !ok {
		return result, apiError(errBadPath, msgBadPath)
	}
	ctx, stop := context.WithTimeout(ctx, gitPatience)
	defer stop()
	out, _, apiErr := repo.read(ctx, 1<<20, "for-each-ref", "--sort=-committerdate", "--count=1000",
		"--format=%(refname)%00%(committerdate:unix)%00%(contents:subject)", "refs/heads", "refs/remotes")
	if apiErr != nil {
		return result, apiErr
	}
	known := map[string]bool{}
	// what is here already is not offered from a server again
	for _, remote := range []bool{false, true} {
		for line := range strings.Lines(string(out)) {
			parts := strings.SplitN(strings.TrimSuffix(line, "\n"), "\x00", 3)
			if len(parts) < 3 || strings.HasPrefix(parts[0], "refs/remotes/") != remote {
				continue
			}
			name := strings.TrimPrefix(parts[0], "refs/heads/")
			if remote {
				_, name, _ = strings.Cut(strings.TrimPrefix(parts[0], "refs/remotes/"), "/")
			}
			if name == "" || name == "HEAD" && remote || known[name] || !utf8.ValidString(name) {
				continue
			}
			known[name] = true
			when, _ := strconv.ParseInt(parts[1], 10, 64)
			result.Branches = append(result.Branches, GitBranch{Name: name, When: when, Words: strings.ToValidUTF8(parts[2], "\uFFFD"), Remote: remote})
		}
	}
	return result, nil
}

// gitSwitch goes to another branch, or begins one here. Work that is not
// committed goes along; git refuses when it would be lost.
func gitSwitch(ctx context.Context, path, name string, begin bool, mode string) (GitDoneResult, *APIError) {
	repo, programs, apiErr := gitReady(ctx, path, mode)
	if apiErr != nil {
		return GitDoneResult{}, apiErr
	}
	if name == "" || name == "HEAD" || strings.HasPrefix(name, "-") || strings.ContainsRune(name, 0) || len(name) > 200 || !utf8.ValidString(name) {
		return GitDoneResult{}, apiError(errBadName, msgGitBranch)
	}
	if _, _, bad := repo.read(ctx, 256, "check-ref-format", "refs/heads/"+name); bad != nil {
		return GitDoneResult{}, apiError(errBadName, msgGitBranch)
	}
	if len(programs) > 0 {
		return GitDoneResult{Programs: programs}, nil
	}
	args := []string{"switch", "--quiet", "--no-recurse-submodules"}
	if begin {
		args = append(args, "--create")
	}
	said, err := repo.write(ctx, "", append(args, name)...)
	return gitAnswer(ctx, "", said, err)
}

func gitAnswer(ctx context.Context, commit, said string, err error) (GitDoneResult, *APIError) {
	switch {
	case ctx.Err() != nil:
		return GitDoneResult{}, apiError(errCancelled, msgCancelled)
	case err == nil:
		return GitDoneResult{Commit: commit}, nil
	case said == "":
		return GitDoneResult{}, apiError(errOperation, msgGit)
	}
	return GitDoneResult{Said: said}, nil
}
