#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Two folders side by side: move and copy between them by button, key and hand,
# compare them, and never touch the choice of the wrong side.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config/ryofiles,cache,runtime,home/A/Sub,home/B/Deep}
chmod 700 "$scratch/runtime"
at="$scratch/home"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$at/A" "$at/A" > "$scratch/config/ryofiles/session.json"
# it stood there when the window was closed
printf '[General]\nbeside=%s\n' "$at/B" > "$scratch/config/ryofiles/view.ini"
for name in A/a A/b A/same A/twin B/c B/d B/same B/twin; do printf '%s\n' "$name" | cut -c3- > "$at/$name.txt"; done
printf 'twix\n' > "$at/B/twin.txt"
touch -d '2026-05-01 10:00' "$at"/{A,B}/same.txt "$at/A/twin.txt"

cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/Beside.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

env -i PATH="$PATH" HOME="$at" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 90 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'Beside passed' "$scratch/log"
if grep -E 'TypeError|ReferenceError|Binding loop' "$scratch/log"; then exit 1; fi
grep -q '"beside":"[^"]*/home/A"' "$scratch/config/ryofiles/view.json"
