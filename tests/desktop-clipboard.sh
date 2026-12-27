#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Exercise desktop clipboard fallback and TransferDialog copy/cut flows
# end-to-end against the real QML window and backend.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config,cache,runtime,home/Documents/target}
chmod 700 "$scratch/runtime"
docs="$scratch/home/Documents"
mkdir -p "$scratch/config/ryofiles"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$docs" "$docs" > "$scratch/config/ryofiles/session.json"
printf alpha > "$docs/alpha.txt"
printf beta > "$docs/beta.txt"
printf extcopy > "$docs/extcopy.txt"
printf extcut > "$docs/extcut.txt"
printf gamma > "$docs/gamma.txt"
printf extdropcopy > "$docs/extdropcopy.txt"
printf extdropmove > "$docs/extdropmove.txt"
printf extdroplink > "$docs/extdroplink.txt"
cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/DesktopClipboard.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 45 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'DesktopClipboard passed' "$scratch/log"
grep -q 'ShortcutsWithoutPaneFocus passed' "$scratch/log"
grep -q 'ExternalDropMenu passed' "$scratch/log"
[[ $(cat "$docs/alpha.txt") == alpha ]]
[[ $(cat "$docs/target/alpha.txt") == alpha ]]
[[ ! -e "$docs/beta.txt" && $(cat "$docs/target/beta.txt") == beta ]]
[[ $(cat "$docs/extcopy.txt") == extcopy ]]
[[ $(cat "$docs/target/extcopy.txt") == extcopy ]]
[[ ! -e "$docs/extcut.txt" && $(cat "$docs/target/extcut.txt") == extcut ]]
[[ $(cat "$docs/gamma.txt") == gamma ]]
[[ $(cat "$docs/target/gamma.txt") == gamma ]]
[[ $(cat "$docs/extdropcopy.txt") == extdropcopy ]]
[[ $(cat "$docs/target/extdropcopy.txt") == extdropcopy ]]
[[ ! -e "$docs/extdropmove.txt" && $(cat "$docs/target/extdropmove.txt") == extdropmove ]]
[[ $(cat "$docs/extdroplink.txt") == extdroplink ]]
[[ $(readlink "$docs/target/extdroplink.txt") == "$docs/extdroplink.txt" ]]
