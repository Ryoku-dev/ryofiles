// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

// The codes the frontend maps to sentences. Like the backend's wire codes,
// every failure a user can see gets its own name, so the notice can say
// what happened instead of collapsing into one vague line (POLICIES.md P1).
const (
	codeOK             = ""
	codeNixos          = "nixos"
	codeNoOrigin       = "no_origin"
	codeRemoteNotHTTPS = "remote_not_https"
	codeNoRuntimeDir   = "no_runtime_dir"
	codeDirtyTree      = "dirty_tree"
	codeNetwork        = "network"
	codeGit            = "git_failed"
	codeDiverged       = "diverged"
	codeUnsigned       = "unsigned_commits"
	codeBuildFailed    = "build_failed"
	codeMergeFailed    = "merge_failed"
	codeBusy           = "busy"
	codeBadUsage       = "bad_usage"
)
