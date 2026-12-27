#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# The time in 12 or 24 hours wherever it is told, whole in every language Ryoku ships.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
docs="$scratch/home/Documents"
mkdir -p "$scratch"/{backend,config/ryofiles,config/ryoku,cache,runtime} "$docs/target"
chmod 700 "$scratch/runtime"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$docs" "$docs" > "$scratch/config/ryofiles/session.json"
printf '{"general":{"clock_format_24_h":false}}\n' > "$scratch/config/ryoku/shell.json"
file() { printf '%s\n' "$1" > "$docs/$1"; touch -d "$2" "$docs/$1"; }
file early.txt 'today 00:05'
file noon.txt 'today 12:05'
file note.txt 'today 17:14'
file yesterday.txt 'yesterday 23:58'
file old.txt '2025-12-31 22:48'
printf other > "$docs/target/note.txt"
touch -d 'today 16:44' "$docs/target/note.txt"

cp -R quickshell "$scratch/"
cp tests/Case.qml "$scratch/quickshell/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/Clock.qml; } > "$scratch/quickshell/shell.qml"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 120 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'Clock passed' "$scratch/log"
