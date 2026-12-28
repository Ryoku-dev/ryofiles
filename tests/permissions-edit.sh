#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Exercise editable basic permissions in Properties against the real QML window and backend.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config,cache,runtime,home/Documents/folder}
chmod 700 "$scratch/runtime"
docs="$scratch/home/Documents"
mkdir -p "$scratch/config/ryofiles"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$docs" "$docs" > "$scratch/config/ryofiles/session.json"
printf '#!/bin/sh\n' > "$docs/script.sh"
chmod 644 "$docs/script.sh"
chmod 755 "$docs/folder"
printf a > "$docs/group_a.txt"
printf b > "$docs/group_b.txt"
chmod 644 "$docs/group_a.txt" "$docs/group_b.txt"
ln -s script.sh "$docs/shortcut"

cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/PermissionsEdit.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 45 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'PermissionsEdit passed' "$scratch/log"
[[ $(stat -c '%a' "$docs/script.sh") == 744 ]]
[[ $(stat -c '%a' "$docs/folder") == 775 ]]
[[ $(stat -c '%a' "$docs/group_a.txt") == 640 ]]
[[ $(stat -c '%a' "$docs/group_b.txt") == 640 ]]
