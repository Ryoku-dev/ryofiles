#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# A recipe is built with the keyboard, shown before it runs, run on real
# pictures, and taken back by one Undo. A step that fails stops it and says
# which; a kept recipe with a step nobody understands still opens.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config/ryofiles,cache,runtime,home/P}
chmod 700 "$scratch/runtime"
at="$scratch/home"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$at/P" "$at/P" > "$scratch/config/ryofiles/session.json"
printf '%s\n' '{"version":1,"kept":[{"id":1,"kind":"recipe","name":"Odd","at":1,"data":{"steps":[{"do":"shrink","longest":1280},{"do":"format"},{"do":"trash"}]}}]}' > "$scratch/config/ryofiles/kept.json"

# pictures that are larger than the smaller ones a recipe makes
ffmpeg -v error -f lavfi -i testsrc=size=2400x1600 -frames:v 1 "$at/P/a.jpg"
ffmpeg -v error -f lavfi -i testsrc=size=1600x2400 -frames:v 1 "$at/P/b.jpg"
ffmpeg -v error -f lavfi -i testsrc=size=2000x1200 -frames:v 1 "$at/P/c.png"
printf 'notes\n' > "$at/P/notes.txt"
mkdir "$at/Q"
printf 'others\n' > "$at/Q/notes.txt"

cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/Recipe.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

env -i PATH="$PATH" HOME="$at" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 150 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'Recipe passed' "$scratch/log"
if grep -E 'TypeError|ReferenceError|Binding loop' "$scratch/log"; then exit 1; fi
# the Trash holds what was taken back, and the files are as they began
[[ $(cd "$at/P" && ls | LC_ALL=C sort | tr '\n' ' ') == "a.jpg b.jpg notes.txt " ]]
[[ $(cat "$at/P/notes.txt" "$at/Q/notes.txt" | tr '\n' ' ') == "notes others " ]]
