#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# A big folder dresses its entries in the tick of the reply and lands one
# frame later; a small one opens in the tick itself, and a folder pressed in
# between is the only one the reader ever sees.
set -Eeuo pipefail
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config/ryofiles,cache,runtime,home/Documents}
chmod 700 "$scratch/runtime"
docs="$scratch/home/Documents"
for n in a b c; do printf x > "$docs/$n.txt"; done
mkdir -p "$docs"/{big,empty,other}
seq -f "$docs/big/f%03g.txt" 1 600 | xargs -n1 touch
mkdir -p "$scratch/home"/huge
seq -f "$scratch/home/huge/f%05g.txt" 1 20000 | xargs -n400 touch
mkdir -p "$scratch/home/three"
seq -f "$scratch/home/three/f%04g.txt" 1 3000 | xargs -n400 touch
mkdir -p "$scratch/home/hundred/a-sub" "$scratch/home/forty"
printf x > "$scratch/home/hundred/a-sub/x.txt"
seq -f "$scratch/home/hundred/f%03g.txt" 1 100 | xargs touch
seq -f "$scratch/home/forty/g%02g.txt" 1 40 | xargs touch
printf x > "$docs/empty/g.txt"
for n in p q r; do printf x > "$docs/other/$n.txt"; done
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$docs" "$docs" > "$scratch/config/ryofiles/session.json"

cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/BigFolder.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
# the copy tells the test of each sort of a big list, and of each list let go
printf '.pragma library\nvar gone = [];\nvar sorted = [];\nfunction seen(count) { if (count > 500) sorted.push(count); }\n' > "$scratch/quickshell/lib/tally.js"
sed -i -e '1i .import "tally.js" as Tally' -e '/^function sort(rows, key, ascending, stats) {$/a\    Tally.seen(rows.length);' -e 's/^function forget(files) {/& Tally.gone.push(files);/' "$scratch/quickshell/lib/details.js"
grep -q 'Tally.seen' "$scratch/quickshell/lib/details.js" && grep -q 'Tally.gone' "$scratch/quickshell/lib/details.js"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 90 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'BigFolder passed' "$scratch/log"
! grep -a 'Binding loop' "$scratch/log"
