#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# What a person sees with long names, files without a picture, little room and work that failed.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config/ryofiles,config/ryoku,cache,runtime,home/Documents/folder}
chmod 700 "$scratch/runtime"
docs="$scratch/home/Documents"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$docs" "$docs" > "$scratch/config/ryofiles/session.json"
printf words > "$docs/The minutes of the yearly meeting of the allotment society with every appendix and the corrected list of members, final version 3.txt"
printf 'not a picture' > "$docs/broken.jpg"
printf 'not a sound' > "$docs/song.mp3"
printf words > "$docs/a.txt"
printf '{"desktop":{"appearance":{"titleBars":false}}}' > "$scratch/config/ryoku/desktop.json"

# a folder that is a shortcut to another place, as Downloads on a second disk
mkdir "$scratch/real"
printf words > "$scratch/real/came.txt"
ln -s "$scratch/real" "$scratch/home/Shortcut"

cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/Seen.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 UMBRIEL_SOCKET=none \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 60 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'Seen passed' "$scratch/log"
if grep -E 'TypeError|ReferenceError|Unable to assign|Binding loop' "$scratch/log"; then exit 1; fi
