#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Exercise recursive search: menu dialog, name/content/type/size/hidden
# filters, validation, clear, per-tab state and opening a folder result.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
# the find bar's examples are typed queries that only English parses
if grep -qE 'property var ideas:.*I18n' quickshell/Answer.qml; then
    echo "search: the find bar's examples must not be translated" >&2
    exit 1
fi
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config,cache,runtime,home/Documents/sub,home/Documents/.hidden,home/Other}
chmod 700 "$scratch/runtime"
docs="$scratch/home/Documents"
mkdir -p "$scratch/config/ryofiles"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$docs" "$docs" > "$scratch/config/ryofiles/session.json"
printf 'needle in a haystack\n' > "$docs/report.txt"
printf 'nothing here\n' > "$docs/notes.txt"
printf 'deep needle\n' > "$docs/sub/report-deep.md"
base64 -d <<< 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGNocFAAAAIkAOGrWWInAAAAAElFTkSuQmCC' > "$docs/sub/photo.png"
printf 'secret needle\n' > "$docs/.hidden/report-hidden.txt"
printf 'needle elsewhere\n' > "$scratch/home/Other/report-other.txt"
dd if=/dev/zero of="$docs/big.txt" bs=1024 count=2048 status=none

cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/Search.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)
# what the bubble is opened with
mkdir "$scratch/bin"
printf '#!/bin/sh\necho "$*" >> "%s/asked"; cat >> "%s/asked"; echo >> "%s/asked"\n' "$scratch" "$scratch" "$scratch" > "$scratch/bin/oni-helper"
printf '#!/bin/sh\necho "$*" >> "%s/opened"\n' "$scratch" > "$scratch/bin/ryoku-shell"
chmod +x "$scratch/bin/oni-helper" "$scratch/bin/ryoku-shell"
# this computer's programs without its own Oni Helper, for the part where there is none
mkdir "$scratch/tools"
IFS=: read -ra places <<< "$PATH"
for place in "${places[@]}"; do cp -sn "$place"/* "$scratch/tools/" 2>/dev/null || true; done
rm -f "$scratch/tools/oni-helper"

env -i PATH="$scratch/bin:$scratch/tools" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 60 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'Search passed' "$scratch/log"
[ "$(grep -c '^ask files$' "$scratch/asked")" = 2 ]
[ "$(grep -c '"question":"what fills this disk"' "$scratch/asked")" = 2 ]
# only the button opened the page of Oni Helper
[ "$(grep -v '^icons$' "$scratch/opened")" = "$(printf 'button\nhub open oni-helper')" ]
