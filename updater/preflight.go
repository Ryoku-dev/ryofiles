// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"strings"
)

// updateInfo is one fetch-and-compare result.
type updateInfo struct {
	current string
	remote  string
}

// pending reports whether the remote has a commit the checkout lacks.
func (info updateInfo) pending() bool {
	return info.current != info.remote
}

// failure carries a pinned code plus a technical detail for the log. The
// frontend shows its own sentence per code; the detail never reaches the
// user, so it may name paths and git output.
type failure struct {
	code   string
	detail string
}

// remoteAllowed accepts only remotes whose transport authenticates the
// server. Updating means executing whatever the remote sent, so a plain
// http or unexpected scheme is refused outright. The file-remote escape
// hatch exists for the test suite and is documented in SECURITY.md.
func remoteAllowed(url string) bool {
	if strings.HasPrefix(url, "https://") {
		return true
	}
	if os.Getenv(envAllowFileRemote) != "1" {
		return false
	}
	return strings.HasPrefix(url, "file://") || strings.HasPrefix(url, "/")
}

// inspect runs every gate that both check and apply share, then fetches and
// compares. It never touches the working tree.
func inspect(repo string) (*updateInfo, *failure) {
	if _, err := os.Stat(nixosMarker); err == nil {
		return nil, &failure{codeNixos, "the flake owns updates on NixOS"}
	}
	url, err := gitRemoteURL(repo)
	if err != nil || url == "" {
		return nil, &failure{codeNoOrigin, "no origin remote"}
	}
	if !remoteAllowed(url) {
		return nil, &failure{codeRemoteNotHTTPS, "remote is not https"}
	}
	if err := gitFetch(repo); err != nil {
		return nil, &failure{codeNetwork, err.Error()}
	}
	head, err := gitHead(repo)
	if err != nil {
		return nil, &failure{codeGit, err.Error()}
	}
	fetched, err := gitFetchedHead(repo)
	if err != nil {
		return nil, &failure{codeGit, err.Error()}
	}
	if head != fetched && !gitIsAncestor(repo, head, fetched) {
		return nil, &failure{codeDiverged, "HEAD does not reach the fetched commit"}
	}
	if os.Getenv(envRequireSignatures) == "1" && head != fetched {
		commits, err := gitNewCommits(repo, head)
		if err != nil {
			return nil, &failure{codeGit, err.Error()}
		}
		for _, commit := range commits {
			if !gitVerifyCommit(repo, commit) {
				return nil, &failure{codeUnsigned, "commit " + commit + " has no good signature"}
			}
		}
	}
	return &updateInfo{current: head, remote: fetched}, nil
}

// applyPreflight adds the gates that only matter before touching anything:
// the state channel must work and the tree must be clean, so an update can
// never race uncommitted local work.
func applyPreflight(repo string) *failure {
	if _, err := statePath(); err != nil {
		return &failure{codeNoRuntimeDir, err.Error()}
	}
	dirty, err := gitDirty(repo)
	if err != nil {
		return &failure{codeGit, err.Error()}
	}
	if dirty {
		return &failure{codeDirtyTree, "working tree is not clean"}
	}
	return nil
}
