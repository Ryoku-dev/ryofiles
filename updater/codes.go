// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

// The codes the frontend maps to sentences. Like the backend's wire codes,
// every failure a user can see gets its own name, so the notice can say what
// happened instead of collapsing into one vague line (POLICIES.md P1).
const (
	codeOK            = ""
	codeSourceBuild   = "source_build"
	codeNixos         = "nixos"
	codeSystemInstall = "system_install"
	codeNotWritable   = "not_writable"
	codeNoRuntimeDir  = "no_runtime_dir"
	codeBadInstall    = "bad_install"
	codeNetwork       = "network"
	codeBadRelease    = "bad_release"
	codeChecksum      = "checksum"
	codeUnpack        = "unpack"
	codeInstallFailed = "install_failed"
	codeBusy          = "busy"
	codeBadUsage      = "bad_usage"
)

// failure carries a pinned code plus a technical detail for the log. The
// frontend shows its own sentence per code; the detail never reaches the
// user, so it may name paths and URLs.
type failure struct {
	code   string
	detail string
}
