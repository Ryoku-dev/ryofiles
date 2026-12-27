#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Exercise the real app and verify the effects outside the QML model.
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
printf original > "$docs/taken"
ln -s target "$docs/link"
cp -R quickshell/. "$scratch/quickshell"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/FileCreation.qml; } > "$scratch/entry.qml"
mv -f "$scratch/entry.qml" "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 30 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"
grep -q 'Creation passed' "$scratch/log"
[[ $(cat "$docs/taken") == original && ! -e "$scratch/home/outside" ]]
[[ -d "$docs/projects" && -d "$docs/target/sub" && ! -e "$docs/sub" ]]
[[ -f "$docs/note.txt" && ! -s "$docs/note.txt" && -f "$docs/.hidden" ]]
[[ -f "$docs/t.txt" && ! -s "$docs/t.txt" ]]
[[ -f "$docs/table.csv" && ! -s "$docs/table.csv" ]]
[[ -f "$docs/empty" && ! -s "$docs/empty" && -f "$docs/example.sql" ]]
[[ -s "$docs/notes.docx" && -s "$docs/budget.xlsx" && ! -e "$docs/wrong.txt" ]]
[[ -f "$docs/target/n.md" && ! -e "$docs/n.md" && ! -e "$docs/New Folder" ]]
