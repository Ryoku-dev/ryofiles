// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

// Environment knobs. Every one is read in exactly one place.
const (
	// envInstallRoot names the extracted release tree the launcher started
	// from. The tarball launcher sets it; a source checkout never does, so a
	// checkout can never be replaced by a downloaded release.
	envInstallRoot = "RYOFILES_INSTALL_ROOT"
)

// nixosMarker is the file whose presence means the flake owns updates. A var
// so tests can point it at a fixture.
var nixosMarker = "/etc/NIXOS"

// releaseAPI is the endpoint that answers which release is current. It is
// the only address the updater asks for a release, and a var so tests can
// point it at a local fixture. The repository name is deliberately not a
// setting: an update replaces code, so moving it is a source change.
var releaseAPI = "https://api.github.com/repos/clem612/ryofiles"
