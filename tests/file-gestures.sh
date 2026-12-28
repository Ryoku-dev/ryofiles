#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Run the actual window and backend against a disposable home and settings.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config,cache,runtime,home/{Documents/target,Downloads}}
chmod 700 "$scratch/runtime"
docs="$scratch/home/Documents"
mkdir -p "$scratch/config/ryofiles"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$docs" "$docs" > "$scratch/config/ryofiles/session.json"
printf alpha > "$docs/a"
printf beta > "$docs/b"
printf original > "$docs/target/b"
ln -s missing "$docs/z"
# with the backend of the tag slowcopy this takes a second or more to copy
mkdir "$scratch/home/heavy"
touch "$scratch/home/heavy/"{0001..3000}
mkdir "$scratch/home/many"
touch "$scratch/home/many/file-01 with a long name that wraps across all three lines of the grid even at the largest size"
for i in {02..60}; do touch "$scratch/home/many/file-$i"; done
cp -R quickshell "$scratch/"
# Reuse exactly the app's runtime flags for the Lithic palette.
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/FileGestures.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -tags slowcopy -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 90 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'Gestures passed' "$scratch/log"
[[ $(readlink "$scratch/home/target") == "$docs/target" ]]
cmp "$docs/target/a" "$scratch/home/a"
cmp "$docs/target/a" "$scratch/home/Downloads/a"
cmp "$docs/b" "$scratch/home/Downloads/b"
[[ ! -e "$docs/target/heavy" ]]
[[ ! -e "$docs/a" && $(cat "$docs/target/a") == alpha && $(cat "$docs/target/b") == original ]]
