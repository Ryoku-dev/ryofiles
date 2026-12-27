#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# No user manager, running shell or real launcher is needed.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
export XDG_CONFIG_HOME="$scratch/test config" XDG_DATA_HOME="$scratch/test data"
settings="$XDG_CONFIG_HOME/ryoku/shell.json"
entry="$XDG_DATA_HOME/applications/ryofiles.desktop"
icons="$XDG_DATA_HOME/icons/hicolor/scalable/apps"
fallback="$icons/ryofiles.svg"
mkdir -p "$XDG_CONFIG_HOME/ryoku" "$XDG_DATA_HOME/applications"
cp ryofiles.desktop "$entry"
printf '\n[Desktop Action Test]\nIcon=ryofiles\n' >> "$entry"
cp "$entry" "$scratch/original"
grep -Fxq '//@ pragma AppId ryofiles' quickshell/shell.qml

packaging/icons/install.sh assets/icons
grep -Fxq 'Icon=ryofiles-ink-lithic' "$entry"
[[ $(readlink "$fallback") == ryofiles-ink-lithic.svg ]]
for style in material adwaita fluent lithic; do
    printf '{"theme":{"design":"%s"}}\n' "$style" > "$settings"
    packaging/icons/ryofiles-icon
    icon="ryofiles-ink-$style"
    [[ $(readlink "$fallback") == "$icon.svg" ]]
    cmp "assets/icons/$icon.svg" "$fallback"
    sed "0,/^Icon=ryofiles$/s//Icon=$icon/" "$scratch/original" | cmp - "$entry"
    # Unrelated preference saves must not cause a launcher rescan.
    inode=$(stat -c %i "$entry")
    link_inode=$(stat -c %i "$fallback")
    packaging/icons/ryofiles-icon
    [[ $(stat -c %i "$entry") == "$inode" ]]
    [[ $(stat -c %i "$fallback") == "$link_inode" ]]
done

printf '{"theme":{"design":"fluent"}}' > "$settings"
packaging/icons/ryofiles-icon
printf '{"theme":' > "$settings"
packaging/icons/ryofiles-icon
grep -Fxq 'Icon=ryofiles-ink-fluent' "$entry"
[[ $(readlink "$fallback") == ryofiles-ink-fluent.svg ]]
printf '{"theme":{"design":"../elsewhere"}}' > "$settings"
packaging/icons/ryofiles-icon
grep -Fxq 'Icon=ryofiles-ink-lithic' "$entry"

# The launcher can already be correct when the old fallback is removed.
rm "$fallback"
packaging/icons/ryofiles-icon
[[ $(readlink "$fallback") == ryofiles-ink-lithic.svg ]]
rm "$fallback"
printf 'custom artwork\n' > "$fallback"
printf '{"theme":{"design":"material"}}' > "$settings"
packaging/icons/ryofiles-icon
grep -Fxq 'custom artwork' "$fallback"
grep -Fxq 'Icon=ryofiles-ink-material' "$entry"
ln -sfT custom.svg "$fallback"
printf '{"theme":{"design":"lithic"}}' > "$settings"
packaging/icons/ryofiles-icon
[[ $(readlink "$fallback") == custom.svg ]]
grep -Fxq 'Icon=ryofiles-ink-lithic' "$entry"

sed -i 's/^Icon=ryofiles-ink-lithic$/Icon=custom/' "$entry"
packaging/icons/ryofiles-icon
grep -Fxq 'Icon=custom' "$entry"
rm "$entry"
packaging/icons/ryofiles-icon
[[ ! -e $entry ]]
ln -s "$scratch/original" "$entry"
packaging/icons/ryofiles-icon
[[ -L $entry ]]
grep -Fxq 'Icon=ryofiles' "$scratch/original"
