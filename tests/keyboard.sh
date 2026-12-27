#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Browse with the keyboard alone, go up and back, rename and open the Recent rows.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config,cache,runtime,home/Documents/alpha,home/Documents/beta}
chmod 700 "$scratch/runtime"
docs="$scratch/home/Documents"
mkdir -p "$scratch/config/ryofiles"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$docs" "$docs" > "$scratch/config/ryofiles/session.json"
touch "$docs"/{item\ 1,item\ 2,item\ 10,notes.txt}
touch -d '3 days ago' "$docs/item 2"
touch -d '30 days ago' "$docs/item 1"
printf inside > "$docs/alpha/inside.txt"

cp -R quickshell "$scratch/"
# opening is only written down, never done
mkdir "$scratch/bin"
printf '#!/bin/sh\n[ "$1" = open ] || exec %s "$@"\necho "$@" >> %s/opened\n' "$(command -v gio)" "$scratch" > "$scratch/bin/gio"
chmod +x "$scratch/bin/gio"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/Keyboard.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-} -X main.gioBin=$scratch/bin/gio" -o "$scratch/backend/ryofiles-backend" .)

env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 45 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'Keyboard passed' "$scratch/log"
grep -q 'Sort speed passed' "$scratch/log"
grep -q "notes.txt" "$scratch/opened"
