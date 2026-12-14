#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Start the private Ryofiles surface from this checkout.
# OB-016: resolve symlinks and build the backend the README requires.
set -euo pipefail

script="$(readlink -f -- "$0")"
here="$(cd "$(dirname "$script")" && pwd)"

# On NixOS, `nix develop` sets RYOFILES_LDFLAGS to pin the backend's tools to
# store paths and RYOKU_QS to a qs that can find Ryoku's QML modules.
build=(go build)
if [ -n "${RYOFILES_LDFLAGS:-}" ]; then
    build+=(-ldflags "$RYOFILES_LDFLAGS")
fi
(cd "$here/backend" && "${build[@]}" -o ryofiles-backend .)
# The updater is its own module; the backend's ldflags pins do not apply to
# it and NixOS refuses it at runtime anyway, so it builds with plain go.
(cd "$here/updater" && go build -o ryofiles-updater .)
qs_bin="${RYOKU_QS:-/usr/bin/qs}"
exec "$qs_bin" -p "$here/quickshell"
