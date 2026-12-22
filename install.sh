#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Install Ryofiles from this checkout: check tools, build the backend (or, on
# NixOS, the flake package), add a desktop entry that points at this folder,
# and refresh the desktop database.
set -euo pipefail

script="$(readlink -f -- "$0")"
here="$(cd "$(dirname "$script")" && pwd)"
data="${XDG_DATA_HOME:-}"
[[ $data = /* ]] || data="$HOME/.local/share"
apps="$data/applications"
if [[ $# -gt 1 || ( $# -eq 1 && $1 != --adaptive-icon ) ]]; then
    echo "usage: ./install.sh [--adaptive-icon]" >&2
    exit 2
fi

mkdir -p "$apps"

if [ -e /etc/NIXOS ]; then
    # NixOS has no /usr/bin, so the checkout's pinned tools would never be
    # found. Build the flake package instead: it pins every tool to a store
    # path and carries its own lock helper and Ryoku QML modules. The
    # out-link is a GC root, so garbage collection keeps the build alive
    # until the next ./install.sh replaces it.
    if ! command -v nix >/dev/null 2>&1; then
        echo "nix is missing from PATH; it is needed to build Ryofiles." >&2
        exit 1
    fi
    echo "Building Ryofiles with Nix..."
    nix --extra-experimental-features "nix-command flakes" \
        build "$here#ryofiles" --out-link "$here/.nix-ryofiles"
    target="\"$here/.nix-ryofiles/bin/ryofiles\""
else
    # Each required command maps to its Arch package. Only missing ones are
    # shown.
    need=()
    for pair in "qs:quickshell" "go:go" "gio:glib2" "flock:util-linux"; do
        cmd="${pair%%:*}"
        pkg="${pair##*:}"
        command -v "$cmd" >/dev/null 2>&1 || need+=("$pkg")
    done
    if [ "${#need[@]}" -gt 0 ]; then
        echo "Install the missing tools, then run ./install.sh again:" >&2
        echo "sudo pacman -S --needed ${need[*]}" >&2
        exit 1
    fi

    echo "Building the backend..."
    (cd "$here/backend" && go build -o ryofiles-backend .)

    echo "Building the updater..."
    (cd "$here/updater" && go build -o ryofiles-updater .)

    mkdir -p "$HOME/.local/bin"
    ln -sfn "$here/ryoku-ryofiles-lock" "$HOME/.local/bin/ryoku-ryofiles-lock"
    target="\"$here/ryoku-ryofiles-lock\" $(command -v qs) -p \"$here/quickshell\""
fi

# ryoku-summon focuses an open Ryofiles window instead of starting another.
if command -v ryoku-summon >/dev/null 2>&1; then
    launch="ryoku-summon \"Ryofiles\" $target"
else
    launch="$target"
fi

cat > "$apps/ryofiles.desktop" <<EOF
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

[Desktop Entry]
Type=Application
Name=Ryofiles
GenericName=File Manager
Comment=Browse files and places in the Ryoku style
Exec=$launch
Terminal=false
Icon=ryofiles
Categories=Utility;FileManager;System;
Keywords=file;manager;browser;files;folders;ryoku;
EOF
chmod 644 "$apps/ryofiles.desktop"

install -Dm644 "$here/assets/ryofiles.png" "$data/icons/hicolor/256x256/apps/ryofiles.png"
"$here/packaging/icons/install.sh" "$here/assets/icons" "$@"

if command -v update-desktop-database >/dev/null 2>&1; then
    update-desktop-database "$apps" >/dev/null 2>&1 || true
fi

echo "Installed Ryofiles from $here."
echo "Open your app menu and search for Ryofiles."
