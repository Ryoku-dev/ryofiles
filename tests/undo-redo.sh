#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Exercise Undo and Redo end-to-end against the real QML window and backend.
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
printf gamma > "$docs/gamma.txt"
printf trash > "$docs/trashme.txt"
cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/UndoRedo.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 45 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'UndoRedo passed' "$scratch/log"
[[ $(cat "$docs/beta.txt") == "" ]]
[[ $(cat "$docs/target/beta.txt") == alpha ]]
[[ $(cat "$docs/target/gamma.txt") == gamma ]]
[[ -f "$docs/created.txt" ]]
[[ ! -e "$docs/alpha.txt" && ! -e "$docs/gamma.txt" && ! -e "$docs/trashme.txt" && ! -e "$docs/extra.txt" && ! -e "$docs/last.txt" ]]
[[ ! -e "$docs/made" && ! -e "$docs/target/created.txt" ]]
[[ $(stat -c '%a' "$docs/created.txt") == 600 ]]
[[ $(stat -c '%a' "$docs/beta.txt") == 600 ]]
