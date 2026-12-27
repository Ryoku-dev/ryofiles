#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Exercise copy and move conflict choices end-to-end against the real QML
# window and backend.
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
printf source > "$docs/copy.txt"
printf move1 > "$docs/move1.txt"
printf move2 > "$docs/move2.txt"
printf move3 > "$docs/move3.txt"
printf multi-a > "$docs/multi-a.txt"
printf multi-b > "$docs/multi-b.txt"
printf more-a > "$docs/more-a.txt"
printf more-b > "$docs/more-b.txt"
printf oldmore-a > "$docs/target/more-a.txt"
printf oldmore-b > "$docs/target/more-b.txt"
printf oldcopy > "$docs/target/copy.txt"
printf oldmove1 > "$docs/target/move1.txt"
printf oldmove2 > "$docs/target/move2.txt"
printf oldmove3 > "$docs/target/move3.txt"
printf oldmulti-a > "$docs/target/multi-a.txt"
printf oldmulti-b > "$docs/target/multi-b.txt"
touch -d '2026-05-01 22:14' "$docs/target/copy.txt"
touch -d '2026-05-02 22:14' "$docs/copy.txt"
cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/Conflict.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 45 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'Conflict passed' "$scratch/log"
[[ $(cat "$docs/target/copy.txt") == source ]]
[[ $(cat "$docs/target/copy (1).txt") == source ]]
[[ $(cat "$docs/target/copy (2).txt") == source ]]
[[ $(cat "$docs/target/custom copy.txt") == source ]]
[[ $(cat "$docs/target/custom copy (1).txt") == source ]]
[[ $(cat "$docs/target/final copy.txt") == source ]]
[[ ! -e "$docs/move1.txt" ]]
[[ $(cat "$docs/target/move1.txt") == oldmove1 ]]
[[ $(cat "$docs/target/move1 (1).txt") == move1 ]]
[[ ! -e "$docs/move2.txt" ]]
[[ $(cat "$docs/target/move2.txt") == move2 ]]
[[ ! -e "$docs/move3.txt" ]]
[[ $(cat "$docs/target/move3.txt") == oldmove3 ]]
[[ $(cat "$docs/target/moved custom.txt") == move3 ]]
[[ $(cat "$docs/target/multi-a.txt") == oldmulti-a ]]
[[ $(cat "$docs/target/multi-a (1).txt") == multi-a ]]
[[ $(cat "$docs/target/multi-b.txt") == oldmulti-b ]]
[[ $(cat "$docs/target/multi-b (1).txt") == multi-b ]]
[[ $(cat "$docs/target/more-a.txt") == more-a && $(cat "$docs/target/more-b.txt") == more-b ]]
grep -rq oldmore-b "$scratch/home/.local/share/Trash/files"
grep -rq oldcopy "$scratch/home/.local/share/Trash/files"
grep -rq oldmove2 "$scratch/home/.local/share/Trash/files"
