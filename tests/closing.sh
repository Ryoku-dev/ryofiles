#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# The window is closed while a job is done again: it ends whole, and the list of
# chosen files a question left goes too. An Oni Helper from before Ask is named.
set -euo pipefail
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "${scratch:?}"' EXIT
mkdir -p "$scratch"/{backend,bin,config/ryofiles,cache,state,runtime/ryofiles,home/K}
chmod 700 "$scratch/runtime" "$scratch/runtime/ryofiles"
at="$scratch/home/K"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$at" "$at" > "$scratch/config/ryofiles/session.json"
for i in $(seq -w 0001 3000); do printf '%s' "$i" > "$at/file $i.txt"; done
printf '#!/bin/sh\necho "oni-helper: Usage: oni-helper serve | toggle | open" >&2\nexit 2\n' > "$scratch/bin/oni-helper"
chmod +x "$scratch/bin/oni-helper"
# one that a killed window left, and one of a window that is open
touch -d '2 days ago' "$scratch/runtime/ryofiles/here-OLDWINDOW234.json"
touch "$scratch/runtime/ryofiles/here-NEWWINDOW234.json"

cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/Closing.qml; } > "$scratch/quickshell/shell.qml"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

env -i PATH="$scratch/bin:$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" XDG_STATE_HOME="$scratch/state" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 60 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'Closing passed' "$scratch/log"
if grep -E 'TypeError|ReferenceError|Binding loop' "$scratch/log"; then exit 1; fi
sleep 0.5
new=$(find "$at" -name 'n *.txt' | wc -l)
echo "$new of 3000 files have the new name"
[[ $new == 3000 ]]
left=$(ls "$scratch/runtime/ryofiles")
echo "left: $left"
[[ $left == here-NEWWINDOW234.json ]]
