// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

// Trusted helper binaries, pinned by absolute path so a planted PATH entry
// can never supply the git or the toolchain that runs fetched code. The
// defaults match an FHS distribution such as Arch; a different layout
// replaces them at link time, exactly like the backend's tools.go.
var (
	gitBin = "/usr/bin/git"
	goBin  = "/usr/bin/go"
)

// nixosMarker is the file whose presence means the checkout is updated by
// rebuilding the flake, not by this helper. A var so tests can point it at
// a fixture.
var nixosMarker = "/etc/NIXOS"

// Environment knobs. Every one is read in exactly one place.
const (
	// envAutoUpdateOff disables the feature from the frontend side; the
	// updater itself always answers when invoked.
	envAutoUpdateOff = "RYOFILES_AUTOUPDATE"
	// envAllowFileRemote lets the test suite use a local bare repository as
	// the origin. Production requires an https remote.
	envAllowFileRemote = "RYOFILES_UPDATER_ALLOW_FILE_REMOTE"
	// envRequireSignatures turns on the commit signature gate: every commit
	// the update would bring in must carry a good signature.
	envRequireSignatures = "RYOFILES_UPDATER_REQUIRE_SIGNATURES"
	// envRepo overrides the checkout location. Tests and probes use it;
	// the frontend never sets it.
	envRepo = "RYOFILES_UPDATER_REPO"
)
