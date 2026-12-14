// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// git runs one fixture command with the real git binary. Only the test
// setup uses it this way; production code goes through the pinned gitBin.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", dir}, args...)...)
	command.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// newUpdateFixture builds an origin bare repo and a clone that tracks it,
// points every environment knob at temp dirs and fakes the build. It
// returns the clone and a function that publishes one new origin commit.
func newUpdateFixture(t *testing.T) (repo string, pushCommit func(change string) string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skipf("git is not available: %v", err)
	}
	t.Setenv(envAllowFileRemote, "1")
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	t.Setenv(envRepo, "")

	originalMarker := nixosMarker
	nixosMarker = filepath.Join(t.TempDir(), "absent")
	t.Cleanup(func() { nixosMarker = originalMarker })

	originalBuild := buildRunner
	buildRunner = func(tree, moduleDir, target string) error {
		return os.WriteFile(target, []byte("new-"+moduleDir), 0o755)
	}
	t.Cleanup(func() { buildRunner = originalBuild })

	origin := t.TempDir()
	git(t, origin, "init", "--bare", "-b", "main", ".")
	repo = t.TempDir()
	git(t, repo, "clone", origin, ".")
	for _, moduleDir := range []string{"backend", "updater"} {
		if err := os.Mkdir(filepath.Join(repo, moduleDir), 0o755); err != nil {
			t.Fatal(err)
		}
		bin := "ryofiles-backend"
		if moduleDir == "updater" {
			bin = "ryofiles-updater"
		}
		if err := os.WriteFile(filepath.Join(repo, moduleDir, bin), []byte("old-"+moduleDir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-m", "seed")
	git(t, repo, "push", "origin", "main")

	remote := t.TempDir()
	git(t, remote, "clone", origin, ".")
	pushCommit = func(change string) string {
		name := strings.Map(func(r rune) rune {
			if r == ' ' || r == '/' {
				return '_'
			}
			return r
		}, change)
		if err := os.WriteFile(filepath.Join(remote, name), []byte(change), 0o644); err != nil {
			t.Fatal(err)
		}
		git(t, remote, "add", ".")
		git(t, remote, "commit", "-m", change)
		git(t, remote, "push", "origin", "main")
		return git(t, remote, "rev-parse", "HEAD")
	}
	return repo, pushCommit
}

func TestCheckReportsNoUpdate(t *testing.T) {
	repo, _ := newUpdateFixture(t)
	result, fail := runCheck(repo)
	if fail != nil {
		t.Fatalf("check failed: %+v", fail)
	}
	if result.(checkResult).Update {
		t.Fatal("a fresh clone reports an update")
	}
}

func TestCheckSeesRemoteCommit(t *testing.T) {
	repo, push := newUpdateFixture(t)
	remote := push("first change")

	result, fail := runCheck(repo)
	if fail != nil {
		t.Fatalf("check failed: %+v", fail)
	}
	info := result.(checkResult)
	if !info.Update || info.Remote != remote {
		t.Fatalf("check = %+v, want update to %s", info, remote)
	}
}

func TestApplyFastForwardsAndSwapsBinary(t *testing.T) {
	repo, push := newUpdateFixture(t)
	remote := push("the change")

	if _, fail := runApply(repo); fail != nil {
		t.Fatalf("apply failed: %+v", fail)
	}
	if head := git(t, repo, "rev-parse", "HEAD"); head != remote {
		t.Fatalf("HEAD = %s, want %s", head, remote)
	}
	for _, want := range []struct{ path, body string }{
		{filepath.Join(repo, "backend", "ryofiles-backend"), "new-backend"},
		{filepath.Join(repo, "updater", "ryofiles-updater"), "new-updater"},
	} {
		body, err := os.ReadFile(want.path)
		if err != nil || string(body) != want.body {
			t.Fatalf("%s = %q, err = %v, want %q", want.path, body, err, want.body)
		}
	}
	for _, leftover := range []string{
		filepath.Join(repo, "backend", ".ryofiles-backend.old"),
		filepath.Join(repo, "updater", ".ryofiles-updater.old"),
	} {
		if _, err := os.Stat(leftover); !os.IsNotExist(err) {
			t.Fatalf("rollback copy was left behind: %s", leftover)
		}
	}
	state := readState()
	if state.State != stateDone || state.To != remote {
		t.Fatalf("state = %+v, want done to %s", state, remote)
	}
	if lines := git(t, repo, "worktree", "list"); strings.Count(lines, "\n") != 0 {
		t.Fatalf("scratch worktree survived: %s", lines)
	}
	if _, err := os.Stat(filepath.Join(repo, "the_change")); err != nil {
		t.Fatal("the fetched commit did not land in the tree")
	}
}

func TestApplyRefusesDirtyTree(t *testing.T) {
	repo, push := newUpdateFixture(t)
	push("a change")
	if err := os.WriteFile(filepath.Join(repo, "local-work.txt"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := git(t, repo, "rev-parse", "HEAD")

	_, fail := runApply(repo)
	if fail == nil || fail.code != codeDirtyTree {
		t.Fatalf("apply failure = %+v, want dirty_tree", fail)
	}
	if after := git(t, repo, "rev-parse", "HEAD"); after != before {
		t.Fatal("a dirty tree was updated")
	}
	if state := readState(); state.State != stateFailed || state.Code != codeDirtyTree {
		t.Fatalf("state = %+v, want failed dirty_tree", state)
	}
}

func TestApplyRefusesDivergedHistory(t *testing.T) {
	repo, push := newUpdateFixture(t)
	push("their change")
	if err := os.WriteFile(filepath.Join(repo, "mine.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-m", "local divergent commit")

	_, fail := runApply(repo)
	if fail == nil || fail.code != codeDiverged {
		t.Fatalf("apply failure = %+v, want diverged", fail)
	}
}

// The transaction promise: a build failure must leave the checkout and the
// running binary exactly as they were.
func TestBuildFailureChangesNothing(t *testing.T) {
	repo, push := newUpdateFixture(t)
	push("a change")
	buildRunner = func(tree, moduleDir, target string) error {
		return errors.New("toolchain exploded")
	}
	before := git(t, repo, "rev-parse", "HEAD")

	_, fail := runApply(repo)
	if fail == nil || fail.code != codeBuildFailed {
		t.Fatalf("apply failure = %+v, want build_failed", fail)
	}
	if after := git(t, repo, "rev-parse", "HEAD"); after != before {
		t.Fatal("the tree moved despite a failed build")
	}
	if _, err := os.Stat(filepath.Join(repo, "the_change")); !os.IsNotExist(err) {
		t.Fatal("the fetched commit landed despite a failed build")
	}
	for _, want := range []struct{ path, body string }{
		{filepath.Join(repo, "backend", "ryofiles-backend"), "old-backend"},
		{filepath.Join(repo, "updater", "ryofiles-updater"), "old-updater"},
	} {
		body, err := os.ReadFile(want.path)
		if err != nil || string(body) != want.body {
			t.Fatalf("%s = %q, err = %v, want it untouched", want.path, body, err)
		}
	}
	for _, leftover := range []string{
		filepath.Join(repo, "backend", ".ryofiles-backend.fresh"),
		filepath.Join(repo, "backend", ".ryofiles-backend.old"),
		filepath.Join(repo, "updater", ".ryofiles-updater.fresh"),
		filepath.Join(repo, "updater", ".ryofiles-updater.old"),
	} {
		if _, err := os.Stat(leftover); !os.IsNotExist(err) {
			t.Fatalf("%s was left behind", leftover)
		}
	}
	if state := readState(); state.State != stateFailed || state.Code != codeBuildFailed {
		t.Fatalf("state = %+v, want failed build_failed", state)
	}
}

func TestMergeFailureRollsBackBinary(t *testing.T) {
	repo, push := newUpdateFixture(t)
	push("a change")
	originalMerge := gitMergeFastForward
	gitMergeFastForward = func(string) error { return errors.New("merge exploded") }
	t.Cleanup(func() { gitMergeFastForward = originalMerge })
	before := git(t, repo, "rev-parse", "HEAD")

	_, fail := runApply(repo)
	if fail == nil || fail.code != codeMergeFailed {
		t.Fatalf("apply failure = %+v, want merge_failed", fail)
	}
	if after := git(t, repo, "rev-parse", "HEAD"); after != before {
		t.Fatal("the tree moved despite a failed merge")
	}
	for _, want := range []struct{ path, body string }{
		{filepath.Join(repo, "backend", "ryofiles-backend"), "old-backend"},
		{filepath.Join(repo, "updater", "ryofiles-updater"), "old-updater"},
	} {
		body, err := os.ReadFile(want.path)
		if err != nil || string(body) != want.body {
			t.Fatalf("%s = %q, want the rollback to restore %q", want.path, body, want.body)
		}
	}
	if state := readState(); state.State != stateFailed || state.Code != codeMergeFailed {
		t.Fatalf("state = %+v, want failed merge_failed", state)
	}
}

func TestRemoteMustBeHTTPS(t *testing.T) {
	repo, _ := newUpdateFixture(t)
	git(t, repo, "remote", "set-url", "origin", "http://example.invalid/ryofiles.git")
	t.Setenv(envAllowFileRemote, "0")

	if _, fail := runCheck(repo); fail == nil || fail.code != codeRemoteNotHTTPS {
		t.Fatalf("check failure = %+v, want remote_not_https", fail)
	}
}

func TestNixosIsRefused(t *testing.T) {
	repo, _ := newUpdateFixture(t)
	marker := filepath.Join(t.TempDir(), "NIXOS")
	if err := os.WriteFile(marker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	nixosMarker = marker

	if _, fail := runCheck(repo); fail == nil || fail.code != codeNixos {
		t.Fatalf("check failure = %+v, want nixos", fail)
	}
}

func TestSignatureGateRefusesUnsignedCommits(t *testing.T) {
	repo, push := newUpdateFixture(t)
	push("a change")
	t.Setenv(envRequireSignatures, "1")
	originalVerify := gitVerifyCommit
	gitVerifyCommit = func(repo, sha string) bool { return false }
	t.Cleanup(func() { gitVerifyCommit = originalVerify })

	if _, fail := runCheck(repo); fail == nil || fail.code != codeUnsigned {
		t.Fatalf("check failure = %+v, want unsigned_commits", fail)
	}
}

func TestStatusAckLifecycle(t *testing.T) {
	repo, push := newUpdateFixture(t)
	push("a change")
	if _, fail := runApply(repo); fail != nil {
		t.Fatalf("apply failed: %+v", fail)
	}
	if state := readState(); state.State != stateDone {
		t.Fatalf("state = %+v, want done", state)
	}
	if err := clearState(); err != nil {
		t.Fatal(err)
	}
	if state := readState(); state.State != stateNone {
		t.Fatalf("state = %+v, want none after ack", state)
	}
}

func TestApplyLockRejectsSecondRun(t *testing.T) {
	repo, push := newUpdateFixture(t)
	push("a change")
	release, err := acquireLock()
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	if _, fail := runApply(repo); fail == nil || fail.code != codeBusy {
		t.Fatalf("apply failure = %+v, want busy", fail)
	}
}
