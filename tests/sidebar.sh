#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# The side bar: bare icons at first, open when the reader wants it, and as they
# left it at the next start. A view.json from before, a damaged one and one with
# words nobody knows open closed, and nothing writes them anew by itself.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config/ryofiles,cache,runtime} "$scratch"/home/{Documents,Downloads,Pictures,Videos,Attic,"A folder with a very long name that no side bar has room for"}
chmod 700 "$scratch/runtime"
printf one > "$scratch/home/Documents/one.txt"
printf two > "$scratch/home/Pictures/two.txt"
view=$scratch/config/ryofiles/view.json

cp -R quickshell "$scratch/"
cp tests/Case.qml "$scratch/quickshell/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/Sidebar.qml; } > "$scratch/quickshell/shell.qml"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

run() {
    env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
        XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
        QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
        LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
        SIDEBAR_PHASE="$1" timeout 60 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"
    grep -q "Sidebar $1 passed" "$scratch/log"
    if grep -E 'TypeError|ReferenceError|Unable to assign|Binding loop' "$scratch/log"; then return 1; fi
}

run first
grep -q '"sideOpen":true' "$view"
run kept
grep -q '"sideOpen":false' "$view"
run closed

echo '{"showHidden":true}' > "$view"
run before
for bad in 'damaged {"sideOpen":tr' 'unknown {"sideOpen":"wide","sideShut":"[\"attic\"]"}'; do
    printf '%s' "${bad#* }" > "$view"
    cp "$view" "$scratch/was"
    run "${bad%% *}"
    cmp "$view" "$scratch/was"
done
run stay

echo "Sidebar passed"
