// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

// gitTimeout bounds ordinary git plumbing calls. Fetch and the build get
// their own longer timeouts at the call site.
const gitTimeout = 20 * time.Second

// gitRunner runs one pinned git command and returns its trimmed stdout. It
// is a var so tests can force failures without touching a real repository.
var gitRunner = func(ctx context.Context, repo string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	full := append([]string{"-C", repo}, args...)
	out, err := exec.CommandContext(ctx, gitBin, full...).Output()
	return strings.TrimSpace(string(out)), err
}

// gitHead returns the checked out commit.
func gitHead(repo string) (string, error) {
	return gitRunner(context.Background(), repo, "rev-parse", "HEAD")
}

// gitFetch pulls the remote main branch into FETCH_HEAD without touching
// the working tree. The network step gets its own longer deadline.
func gitFetch(repo string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	_, err := gitRunner(ctx, repo, "fetch", "--quiet", "origin", "main")
	return err
}

// gitFetchedHead returns the commit the last fetch brought in.
func gitFetchedHead(repo string) (string, error) {
	return gitRunner(context.Background(), repo, "rev-parse", "FETCH_HEAD")
}

// gitIsAncestor reports whether the first commit reaches the second, which
// is exactly the fast-forward condition.
func gitIsAncestor(repo, from, to string) bool {
	_, err := gitRunner(context.Background(), repo, "merge-base", "--is-ancestor", from, to)
	return err == nil
}

// gitRemoteURL returns the configured origin URL.
func gitRemoteURL(repo string) (string, error) {
	return gitRunner(context.Background(), repo, "remote", "get-url", "origin")
}

// gitDirty reports whether the working tree has any uncommitted change,
// including untracked files. An update must never race local work.
func gitDirty(repo string) (bool, error) {
	out, err := gitRunner(context.Background(), repo, "status", "--porcelain")
	if err != nil {
		return false, err
	}
	return out != "", nil
}

// gitNewCommits lists the commits an update would bring in, oldest first.
func gitNewCommits(repo, head string) ([]string, error) {
	out, err := gitRunner(context.Background(), repo, "rev-list", "--reverse", head+"..FETCH_HEAD")
	if err != nil {
		return nil, err
	}
	if out == "" {
		return nil, nil
	}
	return strings.Split(out, "\n"), nil
}

// gitVerifyCommit asks git itself whether a commit carries a good signature.
var gitVerifyCommit = func(repo, sha string) bool {
	_, err := gitRunner(context.Background(), repo, "verify-commit", sha)
	return err == nil
}

// gitMergeFastForward applies the fetched commit. It can only move the
// branch forward, never create a merge or touch diverged history. A var so
// the rollback path can be tested without racing a real merge.
var gitMergeFastForward = func(repo string) error {
	_, err := gitRunner(context.Background(), repo, "merge", "--ff-only", "FETCH_HEAD")
	return err
}

// gitWorktreeAdd checks the fetched commit out into a scratch directory so
// the build never happens inside the live checkout.
func gitWorktreeAdd(repo, dir, commit string) error {
	_, err := gitRunner(context.Background(), repo, "worktree", "add", "--detach", dir, commit)
	return err
}

// gitWorktreeRemove drops a scratch worktree, forcing past any build
// leftovers, and prunes the bookkeeping entry.
func gitWorktreeRemove(repo, dir string) {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	_, _ = gitRunner(ctx, repo, "worktree", "remove", "--force", dir)
	_, _ = gitRunner(ctx, repo, "worktree", "prune")
}
