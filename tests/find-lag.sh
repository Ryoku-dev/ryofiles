#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# How the window moves while the find bar closes. It closes the bar three ways in
# three shapes and says, for each, the longest gap between two frames: the pause a
# reader sees. FILES says how many files the folder holds.
#   FILES=3000 ./tests/find-lag.sh
set -euo pipefail
cd "$(dirname "$0")/.."
command -v qs > /dev/null 2>&1 || { echo "find-lag.sh needs Quickshell, skipped"; exit 0; }
files=${FILES:-30}
scratch=$(mktemp -d)
cleanup() {
    if [ -n "${LAG_KEEP:-}" ]; then
        echo "find-lag.sh: kept $scratch"
        return
    fi
    rm -rf -- "$scratch"
}
trap cleanup EXIT
mkdir -p "$scratch"/{backend,quickshell,config/ryofiles,cache,runtime,home/Documents}
chmod 700 "$scratch/runtime"
# LAG_SRC names a saved quickshell tree, so a before run keeps its word after the
# window is edited again
cp -R "${LAG_SRC:-$PWD/quickshell}"/. "$scratch/quickshell/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/FindLag.qml; } > "$scratch/quickshell/shell.qml"
docs="$scratch/home/Documents"
for ((n = 1; n <= files; n++)); do
    printf 'one file of words, number %s\n' "$n" > "$docs/$(printf 'file-%04d.txt' "$n")"
done
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' \
    "$docs" "$docs" > "$scratch/config/ryofiles/session.json"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

wrap=()
if command -v bwrap > /dev/null; then
    wrap=(bwrap --dev-bind / / --tmpfs /run/media --)
fi
bad=0
if [ -n "${SLOW_SHOTS:-}" ]; then
    mkdir -p "$SLOW_SHOTS"
fi
for shape in ${SHAPES:-plain asked listed filters}; do
    for way in ${WAYS:-escape cross beside again}; do
        # a click beside the bar leaves a listed search open: nothing to measure
        case "$shape:$way" in listed:beside|filters:beside) continue;; esac
        # opening again before the sheet is down is about the rows the sheet holds
        case "$shape:$way" in asked:again) ;; *:again) continue;; esac
        echo "-- $files $shape $way"
        log="$scratch/run.log"
        rc=0
        env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
            XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
            QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
            SLOW_FILES="$files" SLOW_SHAPE="$shape" SLOW_WAY="$way" SLOW_SHOTS="${SLOW_SHOTS:-}" \
            LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
            "${wrap[@]}" timeout "${LAG_TIMEOUT:-90}" "${RYOKU_QS:-qs}" -p "$scratch/quickshell" \
            > "$log" 2>&1 || rc=$?
        echo "-- $files $shape $way exit $rc"
        grep -E "LAG |MOVEMENT|SETUP|TWICE|WAY |CHECK |NOT RUN" "$log" | head -8 || true
        if [ -n "${LAG_RAW:-}" ]; then
            mkdir -p "$LAG_RAW"
            cp "$log" "$LAG_RAW/$files-$shape-$way.log"
        fi
        if grep -qE "FAIL!|BAD |QML .*: error|TypeError|ReferenceError|NOT RUN" "$log"; then
            echo "find-lag.sh: $files $shape $way did not close as one movement"
            grep -E "FAIL!|BAD |QML .*: error|TypeError|ReferenceError|NOT RUN" "$log" | head -4 || true
            bad=1
        fi
    done
done
if [ "$bad" -ne 0 ]; then
    echo "find-lag.sh: FAIL"
    exit 1
fi
echo "find-lag.sh: ok"
