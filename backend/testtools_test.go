// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

// Programs the sandbox tests run as probes. The defaults match an FHS system.
// A Nix build sets them at link time, with
// `go test -ldflags "-X ryofiles-backend.testBash=/nix/store/..."`, as it pins
// the real decoders in tools.go.
var (
	testBash  = "/usr/bin/bash"
	testEnv   = "/usr/bin/env"
	testDf    = "/usr/bin/df"
	testSleep = "/usr/bin/sleep"
)

// bashProbe returns the program and argv that run bash inside the sandbox.
// With SHELL unset, bash asks NSS for the user's shell, and a glibc built
// with nscd support (NixOS) opens a socket to ask nscd. The allowlist kills
// socket(2) on purpose, so the probe sets SHELL first. Decoders are not
// shells and never need it, so the real sandbox environment stays as it is.
func bashProbe(args ...string) (string, []string) {
	return testEnv, append([]string{"SHELL=/bin/sh", testBash}, args...)
}
