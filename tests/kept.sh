#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Keep a search and a workspace under a name and open them again from another
# folder: the scope of a kept search, rename, forget and Undo, a workspace round
# trip with its Undo, a kept file that is broken, and folders that are gone.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config/ryofiles,cache,runtime,home/A,home/B,home/C,home/D}
chmod 700 "$scratch/runtime"
at="$scratch/home"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$at/A" "$at/A" > "$scratch/config/ryofiles/session.json"
for name in A/photo-one.png A/notes.txt B/photo-two.png B/other.txt C/c.txt D/d.txt; do printf '%s\n' "$name" > "$at/$name"; done

# what an earlier run, or somebody else, left in the file: a workspace with two folders that are gone,
# one whose only folder is gone, a search with nonsense in it and one that looked in a folder that is gone
tabs() { printf '{"id":%s,"path":"%s","history":["%s"],"historyIndex":0}' "$1" "$2" "$2"; }
{
    printf '{"version":1,"kept":['
    printf '{"id":1,"kind":"workspace","name":"Mixed","at":1,"data":{"session":{"version":1,"activeTabId":1,"tabs":[%s,%s,%s]},"beside":"","shelf":[]}},' "$(tabs 1 "$at/A")" "$(tabs 2 "$at/Gone1")" "$(tabs 3 "$at/Gone2")"
    printf '{"id":2,"kind":"workspace","name":"Lost","at":1,"data":{"session":{"version":1,"activeTabId":1,"tabs":[%s]},"beside":"","shelf":[]}},' "$(tabs 1 "$at/Gone1")"
    printf '{"id":3,"kind":"search","name":"Broken","at":1,"data":{"line":5,"root":"relative","scope":"mars","filters":"x"}},'
    printf '{"id":4,"kind":"search","name":"Away","at":1,"data":{"line":"photo","names":[],"filters":{},"type":"","scope":"here","root":"%s"}}' "$at/Gone1"
    printf ']}\n'
} > "$scratch/config/ryofiles/kept.json"

cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/Kept.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

env -i PATH="$PATH" HOME="$at" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 120 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'Kept passed' "$scratch/log"
if grep -E 'TypeError|ReferenceError|Binding loop' "$scratch/log"; then exit 1; fi
# only the two files the test made were written, and the others are all still there
[[ $(cd "$at" && find . -type f -not -path './.local/*' -not -path './.cache/*' | LC_ALL=C sort | tr '\n' ' ') == "./A/notes.txt ./A/photo-four.png ./A/photo-one.png ./A/photo-three.png ./B/other.txt ./B/photo-two.png ./C/c.txt ./D/d.txt " ]]
# what was kept is on disk, in a file that reads back
grep -q '"kind":"search"' "$scratch/config/ryofiles/kept.json"
