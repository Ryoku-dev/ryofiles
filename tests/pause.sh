#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Big copies are paused by their button and by the keys: the folder stops
# growing, other work goes on, it ends whole, and a stop of a paused one leaves
# nothing behind.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config/ryofiles,cache,runtime,home/K,home/src/small}
chmod 700 "$scratch/runtime"
at="$scratch/home"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$at/K" "$at/K" > "$scratch/config/ryofiles/session.json"
printf 'keep\n' > "$at/K/keep.txt"
for name in a b c; do printf '%s\n' "$name" > "$at/src/small/$name.txt"; done
# with the backend of the tag slowcopy these take seconds to copy, also on a fast PC
python3 - "$at/src/big" <<'PY'
import os, sys
root = sys.argv[1]
for d in range(20):
    os.makedirs(f"{root}/d{d}")
    for f in range(300):
        open(f"{root}/d{d}/f{f}", "w").close()
PY
mkdir -p "$at"/D{1,2,3,4,5,6,7}

cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/Pause.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -tags slowcopy -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

env -i PATH="$PATH" HOME="$at" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 150 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'Pause passed' "$scratch/log"
if grep -E 'TypeError|ReferenceError|Binding loop' "$scratch/log"; then exit 1; fi
for d in D1 D4 D5 D6 D7; do diff -r "$at/src/big" "$at/$d/big"; done
diff -r "$at/src/small" "$at/D2/small"
# the stopped copy left nothing, the chosen file was not touched
[[ -z $(ls -A "$at/D3") ]]
[[ $(cat "$at/K/keep.txt") == keep ]]
[[ -z $(find "$at" -name '.ryofiles-*') ]]
