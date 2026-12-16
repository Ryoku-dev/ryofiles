#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Shared by checkout and tarball installs. The optional watch is independent
# of both the checkout and the replaceable release directory.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
data="${XDG_DATA_HOME:-}"
config="${XDG_CONFIG_HOME:-}"
[[ $data = /* ]] || data="$HOME/.local/share"
[[ $config = /* ]] || config="$HOME/.config"

install -Dm644 -t "$data/icons/hicolor/scalable/apps" \
    "$1"/ryofiles-ink-{lithic,material,adwaita,fluent}.svg
"$here/ryofiles-icon"

[[ ${2:-} = --adaptive-icon ]] || exit 0
if ! command -v jq >/dev/null 2>&1 || ! command -v systemctl >/dev/null 2>&1; then
    echo "Live Ryofiles icons need jq and a systemd user session. The installed icon is static." >&2
    exit 1
fi

# A scratch install must never enable a watch in the real desktop session.
units="$config/systemd/user"
if ! paths=$(systemctl --user show --property=UnitPath --value 2>/dev/null); then
    echo "Could not reach the systemd user session. The installed Ryofiles icon is static." >&2
    exit 1
fi
if [[ " $paths " != *" $units "* || " $paths " != *" $data/systemd/user "* ]] ||
    ! systemctl --user show-environment | grep -Fx -- "HOME=$HOME" >/dev/null; then
    echo "The Ryofiles install and the systemd user session use different directories. The icon is static." >&2
    exit 1
fi

install -Dm755 "$here/ryofiles-icon" "$HOME/.local/libexec/ryofiles-icon"
install -Dm644 -t "$units" "$here/ryofiles-icon.path" "$here/ryofiles-icon.service"
systemctl --user daemon-reload
systemctl --user enable --now ryofiles-icon.path
echo "The Ryofiles icon will follow Ryoku Settings > Appearance > Style."
