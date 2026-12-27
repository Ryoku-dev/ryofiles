#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# On a disk that takes a third of a second for every flush the window goes on: nothing
# it keeps is written in the thread that draws. What was kept or taken back last is
# what stays, also when the window closes at once, and what an older version left in
# view.ini counts.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
command -v cc > /dev/null || { echo "disk.sh needs a C compiler, skipped"; exit 0; }
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config/ryofiles,cache,runtime,home/A,home/B}
chmod 700 "$scratch/runtime"
printf one > "$scratch/home/A/one.txt"
printf two > "$scratch/home/B/two.txt"
cat > "$scratch/config/ryofiles/view.ini" << INI
[General]
homeOverview=false
drawerShare=0.62
sortKey=size
detailColumns="name,size"
customPlaces="[\"$scratch/home/B\"]"
INI

cc -shared -fPIC -o "$scratch/disk.so" tests/disk.c -ldl
cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/Disk.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    LD_PRELOAD="$scratch/disk.so" DISK_WAIT=300 DISK_LOG="$scratch/waited" \
    timeout 60 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'Disk passed' "$scratch/log"
if [[ -s "$scratch/waited" ]]; then
    echo "the window waited for the disk:"
    sort "$scratch/waited" | uniq -c
    exit 1
fi
cd "$scratch/config/ryofiles"
[[ $(grep -o '"sortKey":"[a-z]*"' view.json) == '"sortKey":"owner"' ]]
grep -q '"drawerShare":0.62' view.json
grep -q '"path":"[^"]*/home/B"' session.json
grep -q '"name":"Last"' kept.json
! grep -q '"name":"First"' kept.json
