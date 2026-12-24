// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// gitWorld is a repository with one commit, and the reader's own git settings.
func gitWorld(t *testing.T) (string, func(args ...string) string) {
	t.Helper()
	if err := sandboxReady("git"); err != nil {
		t.Skip(err)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	root := filepath.Join(home, "work")
	run := func(args ...string) string {
		t.Helper()
		command := exec.Command(gitBin, args...)
		command.Dir = root
		out, err := command.CombinedOutput()
		if err != nil {
			t.Fatal(args, string(out), err)
		}
		return strings.TrimSpace(string(out))
	}
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	run("config", "--global", "user.name", "Reader")
	run("config", "--global", "user.email", "reader@example.org")
	run("init", "-q", "-b", "main")
	put(t, root, "a.go", "package a\n\nfunc a() {}\n")
	put(t, root, "docs/old name.md", "# One\n\nfirst\nsecond\nthird\nfourth\nfifth\n")
	put(t, root, ".gitignore", "*.log\n")
	run("add", "-A")
	run("commit", "-q", "-m", "start")
	return root, run
}

func put(t *testing.T, root, name, text string) {
	t.Helper()
	file := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func seen(t *testing.T, path string) (GitStatusResult, string) {
	t.Helper()
	status, err := gitStatus(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, one := range status.Entries {
		rows = append(rows, fmt.Sprintf("%s %s/%s", one.Name, one.Staged, one.Work))
	}
	slices.Sort(rows)
	return status, strings.Join(rows, ", ")
}

func TestGitStatus(t *testing.T) {
	root, run := gitWorld(t)
	status, rows := seen(t, filepath.Join(root, "docs"))
	if status.Root != root || status.Inside != "docs" || status.Branch != "main" || status.Upstream || rows != "" {
		t.Fatal(status)
	}
	put(t, root, "a.go", "package a\n")
	put(t, root, "new folder/x", "x")
	put(t, root, "noise.log", "x")
	put(t, root, "b\nc", "a name of two lines")
	run("mv", "docs/old name.md", "docs/new name.md")
	if status, rows = seen(t, root); rows != "a.go /changed, b\nc /new, docs/new name.md moved/, new folder /new" {
		t.Fatal(rows)
	}
	for _, one := range status.Entries {
		if one.Staged == "moved" && one.From != "docs/old name.md" || one.Name == "new folder" && one.Kind != KindDir {
			t.Fatal(one)
		}
	}
	// the reader's own list of files to leave alone counts here as well
	put(t, os.Getenv("HOME"), ".config/git/ignore", "new folder\n")
	run("checkout", "-q", "--detach")
	out, err := exec.Command(gitBin, "-C", root, "rev-parse", "--short=7", "HEAD").Output()
	if status, _ = seen(t, root); err != nil || !status.Detached || status.Branch != strings.TrimSpace(string(out)) {
		t.Fatal(status, err)
	}
	if status, _ = seen(t, t.TempDir()); status.Root != "" {
		t.Fatal("a repository out of nothing", status)
	}
	if status, _ = seen(t, filepath.Join(root, ".git", "hooks")); status.Root != "" {
		t.Fatal("inside .git is no place for it", status)
	}
}

// A second work tree and a clone that borrows its objects lie in two places.
func TestGitStatusOfSplitRepositories(t *testing.T) {
	root, run := gitWorld(t)
	other, borrowed := filepath.Join(filepath.Dir(root), "other"), filepath.Join(filepath.Dir(root), "borrowed")
	run("worktree", "add", "-q", "-b", "side", other)
	run("clone", "-q", "--shared", root, borrowed)
	put(t, other, "a.go", "")
	if status, rows := seen(t, other); status.Branch != "side" || rows != "a.go /changed" {
		t.Fatal(status)
	}
	put(t, borrowed, "a.go", "")
	run("-C", borrowed, "commit", "-qam", "ahead")
	if status, rows := seen(t, borrowed); !status.Upstream || status.Ahead != 1 || status.Behind != 0 || rows != "" {
		t.Fatal(status, rows)
	}
}

func shape(diff GitDiffResult) string {
	var out strings.Builder
	for _, line := range diff.Lines {
		out.WriteString(line.Sign)
		if line.Sign != "@" {
			for _, piece := range line.Pieces {
				out.WriteString(string(piece)[1:])
			}
		}
		out.WriteString("|")
	}
	return out.String()
}

func TestGitDiff(t *testing.T) {
	root, run := gitWorld(t)
	put(t, root, "a.go", "package a\n\nfunc b() {}\n")
	diff, err := gitDiff(t.Context(), root, []string{"a.go"}, false)
	if err != nil || shape(diff) != "@| package a| |-func a() {}|+func b() {}|" || diff.Added != 1 || diff.Removed != 1 ||
		diff.Lines[3].Old != 3 || diff.Lines[4].New != 3 || !strings.HasPrefix(string(diff.Lines[4].Pieces[0]), "kfunc") {
		t.Fatal(shape(diff), diff, err)
	}
	put(t, root, "-new.txt", "one\n\ntwo")
	if diff, err = gitDiff(t.Context(), root, []string{"-new.txt"}, true); err != nil || shape(diff) != "@|+one|+|+two|" {
		t.Fatal(shape(diff), err)
	}
	// a tab keeps its room, and nothing in a line can turn or break it
	put(t, root, "signs", "\tin\nx \u202e y\rz\nend")
	if diff, err = gitDiff(t.Context(), root, []string{"signs"}, true); err != nil || shape(diff) != "@|+    in|+x \ufffd y\ufffdz|+end|" {
		t.Fatalf("%q %v", shape(diff), err)
	}
	run("mv", "docs/old name.md", "docs/n.md")
	put(t, root, "docs/n.md", "# One\n\nfirst\nsecond\nthird\nfourth\nlast\n")
	if diff, err = gitDiff(t.Context(), root, []string{"docs/n.md", "docs/old name.md"}, false); err != nil || diff.Added != 1 || diff.Removed != 1 {
		t.Fatal(shape(diff), err)
	}
	put(t, root, "p.png", "\x00\x01")
	if diff, err = gitDiff(t.Context(), root, []string{"p.png"}, true); err != nil || !diff.Binary || len(diff.Lines) != 0 {
		t.Fatal(diff, err)
	}
	put(t, root, "long", strings.Repeat("line\n", 9000))
	if diff, err = gitDiff(t.Context(), root, []string{"long"}, true); err != nil || !diff.Partial || len(diff.Lines) != gitMaxLines {
		t.Fatal(len(diff.Lines), err)
	}
	put(t, root, "longer", strings.Repeat("a rather long line, over and over\n", 90000))
	if diff, err = gitDiff(t.Context(), root, []string{"longer"}, true); err != nil || !diff.Partial {
		t.Fatal(len(diff.Lines), err)
	}
	for _, name := range []string{"../x", "/etc/passwd", ""} {
		if _, err = gitDiff(t.Context(), root, []string{name}, true); err == nil {
			t.Fatal("left the repository", name)
		}
	}
}

func TestGitCommits(t *testing.T) {
	root, run := gitWorld(t)
	ctx := t.Context()
	put(t, root, "a.go", "package b\n")
	put(t, root, "*", "a name that is a pattern")
	put(t, root, "c", "c")
	if err := os.Remove(filepath.Join(root, "docs/old name.md")); err != nil {
		t.Fatal(err)
	}
	done, err := gitPick(ctx, root, []string{"*", "docs/old name.md"}, true, "")
	if _, rows := seen(t, root); err != nil || done.Said != "" || rows != "* new/, a.go /changed, c /new, docs/old name.md gone/" {
		t.Fatal(rows, done, err)
	}
	if done, err = gitPick(ctx, root, []string{"*"}, false, ""); err != nil || done.Said != "" {
		t.Fatal(done, err)
	}
	if done, err = gitCommit(ctx, root, "One gone\n\n# a line of its own\n", ""); err != nil || len(done.Commit) != 40 {
		t.Fatal(done, err)
	}
	if words := run("log", "-1", "--format=%an %B"); words != "Reader One gone\n\n# a line of its own" {
		t.Fatal(words)
	}
	if _, rows := seen(t, root); rows != "* /new, a.go /changed, c /new" {
		t.Fatal(rows)
	}
	if _, err = gitUncommit(ctx, root, strings.Repeat("0", 40), ""); err == nil || err.Message != msgGitMoved {
		t.Fatal(err)
	}
	run("update-ref", "refs/remotes/origin/main", done.Commit)
	if _, err = gitUncommit(ctx, root, done.Commit, ""); err == nil || err.Message != msgGitSent {
		t.Fatal(err)
	}
	run("update-ref", "-d", "refs/remotes/origin/main")
	if done, err = gitUncommit(ctx, root, done.Commit, ""); err != nil || done.Said != "" {
		t.Fatal(done, err)
	}
	if _, rows := seen(t, root); rows != "* /new, a.go /changed, c /new, docs/old name.md gone/" {
		t.Fatal(rows)
	}
	if _, err = gitCommit(ctx, root, " \n", ""); err == nil {
		t.Fatal("a commit without words")
	}
	for _, name := range []string{"../work", "/etc", ""} {
		if _, err = gitPick(ctx, root, []string{name}, true, ""); err == nil {
			t.Fatal("left the repository", name)
		}
	}
}

func TestGitFirstCommit(t *testing.T) {
	root, run := gitWorld(t)
	first := filepath.Join(filepath.Dir(root), "first")
	run("init", "-q", "-b", "main", first)
	put(t, first, "a", "a")
	put(t, first, "b", "b")
	if status, rows := seen(t, first); status.Branch != "main" || rows != "a /new, b /new" {
		t.Fatal(status)
	}
	for _, how := range []bool{true, false, true} {
		if done, err := gitPick(t.Context(), first, []string{"a"}, how, ""); err != nil || done.Said != "" {
			t.Fatal(done, err)
		}
	}
	for _, fresh := range []bool{true, false} {
		if diff, err := gitDiff(t.Context(), first, []string{"a"}, fresh); err != nil || diff.Added != 1 {
			t.Fatal(diff, err)
		}
	}
	done, err := gitCommit(t.Context(), first, "First", "")
	if err != nil || done.Commit == "" {
		t.Fatal(done, err)
	}
	if done, err = gitUncommit(t.Context(), first, done.Commit, ""); err != nil || done.Said != "" {
		t.Fatal(done, err)
	}
	if _, rows := seen(t, first); rows != "a new/, b /new" {
		t.Fatal(rows)
	}
}

// A repository from somewhere else names programs in its own settings. Looking
// at it runs none outside the sandbox, and writing asks first.
func TestGitRunsNothingUnasked(t *testing.T) {
	root, run := gitWorld(t)
	sign := filepath.Join(filepath.Dir(root), "sign")
	program := "touch " + sign + "; touch " + root + "/sign; cat"
	for _, key := range []string{"core.fsmonitor", "filter.x.clean", "diff.x.textconv", "diff.x.command", "diff.external", "core.pager", "core.sshCommand", "gpg.program", "core.editor"} {
		run("config", key, program)
	}
	put(t, root, ".gitattributes", "*.go filter=x diff=x\n")
	hook := "#!/bin/sh\ntouch " + sign + "\n"
	for _, name := range []string{"pre-commit", "post-index-change", "commit-msg.sample"} {
		put(t, root, ".git/hooks/"+name, hook)
		if err := os.Chmod(filepath.Join(root, ".git/hooks", name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	put(t, root, "a.go", "package c\n")
	ctx := t.Context()
	_, _ = gitStatus(ctx, root)
	_, _ = gitDiff(ctx, root, []string{"a.go"}, false)
	done, err := gitPick(ctx, root, []string{"a.go"}, true, "")
	want := []string{"filter.x.clean", "gpg.program", "post-index-change", "pre-commit"}
	if err != nil || !slices.Equal(done.Programs, want) {
		t.Fatal(done.Programs, err)
	}
	if done, err = gitCommit(ctx, root, "x", ""); err != nil || !slices.Equal(done.Programs, want) || done.Commit != "" {
		t.Fatal(done, err)
	}
	for _, file := range []string{sign, filepath.Join(root, "sign")} {
		if _, err := os.Lstat(file); err == nil {
			t.Fatal("a program of the repository ran", file)
		}
	}
	// with the reader's word it runs them, and says what they said
	put(t, root, ".git/hooks/pre-commit", "#!/bin/sh\necho The words are too short\nexit 1\n")
	if done, err = gitPick(ctx, root, []string{"a.go"}, true, modeTrust); err != nil || done.Said != "" {
		t.Fatal(done, err)
	}
	if _, err := os.Lstat(sign); err != nil {
		t.Fatal("the filter was left out")
	}
	if done, err = gitCommit(ctx, root, "x", modeTrust); err != nil || done.Commit != "" || !strings.Contains(done.Said, "The words are too short") {
		t.Fatal(done, err)
	}
}

func TestGitBranches(t *testing.T) {
	root, run := gitWorld(t)
	ctx := t.Context()
	names := func() string {
		result, err := gitBranches(ctx, root)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, one := range result.Branches {
			name := one.Name
			if one.Remote {
				name += "!"
			}
			if one.When == 0 || one.Words == "" {
				t.Fatal(one)
			}
			out = append(out, name)
		}
		// all of them are of one second
		slices.Sort(out)
		return strings.Join(out, " ")
	}
	run("update-ref", "refs/remotes/origin/main", "HEAD")
	run("update-ref", "refs/remotes/origin/team/far", "HEAD")
	run("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	run("remote", "add", "origin", "https://example.org/x")
	run("config", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
	if got := names(); got != "main team/far!" {
		t.Fatal(got)
	}

	// work that is not committed goes along
	put(t, root, "a.go", "package mine\n")
	if done, err := gitSwitch(ctx, root, "try/this", true, ""); err != nil || done.Said != "" {
		t.Fatal(done, err)
	}
	if status, rows := seen(t, root); status.Branch != "try/this" || rows != "a.go /changed" {
		t.Fatal(status)
	}
	run("commit", "-qam", "Mine")
	if done, err := gitSwitch(ctx, root, "team/far", false, ""); err != nil || done.Said != "" {
		t.Fatal(done, err)
	}
	if status, _ := seen(t, root); status.Branch != "team/far" || !status.Upstream || names() != "main team/far try/this" {
		t.Fatal(status, names())
	}
	// what would be lost keeps git where it is, and it says why
	put(t, root, "a.go", "package other\n")
	done, err := gitSwitch(ctx, root, "try/this", false, "")
	if status, _ := seen(t, root); err != nil || status.Branch != "team/far" || !strings.Contains(done.Said, "a.go") {
		t.Fatal(done, err)
	}
	if text, _ := os.ReadFile(filepath.Join(root, "a.go")); string(text) != "package other\n" {
		t.Fatal(string(text))
	}
	for _, name := range []string{"", "-", "-f", "--detach", "HEAD", "@{-1}", "a b", "a..b", "x.lock", "a\x00b"} {
		for _, begin := range []bool{true, false} {
			if _, err := gitSwitch(ctx, root, name, begin, modeTrust); err == nil || err.Message != msgGitBranch {
				t.Fatalf("%q was taken: %v", name, err)
			}
		}
	}

	// a repository with programs for this asks first
	for _, key := range []string{"filter.x.smudge", "include.path"} {
		run("config", key, "x")
		if done, err := gitSwitch(ctx, root, "main", false, ""); err != nil || !slices.Equal(done.Programs, []string{key}) {
			t.Fatal(done, err)
		}
		run("config", "--unset", key)
	}
	put(t, root, ".git/hooks/post-checkout", "#!/bin/sh\ntouch ran\n")
	if err := os.Chmod(filepath.Join(root, ".git/hooks/post-checkout"), 0o755); err != nil {
		t.Fatal(err)
	}
	if done, err := gitSwitch(ctx, root, "new", true, ""); err != nil || !slices.Equal(done.Programs, []string{"post-checkout"}) {
		t.Fatal(done, err)
	}
	if status, _ := seen(t, root); status.Branch != "team/far" {
		t.Fatal(status)
	}
}
