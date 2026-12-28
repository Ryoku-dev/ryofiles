#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# A folder of a disk with one head (tests/slowdisk.c) is opened in the window, and a
# file is pressed while its tiles are still reading. The press is answered first, so
# the tile reading is stopped; the test says whether every tile that stayed on screen
# got its card and its picture again. Run from a checkout:
#   ./tests/tile-drop.sh
# TILE_KEEP names a folder to leave the log in, TILE_SEEK the milliseconds one movement
# of the made disk costs, and TILE_SRC another quickshell tree or TILE_BACK another
# backend tree to run, which is how the change was measured before it was made.
set -euo pipefail
cd "$(dirname "$0")/.."
for need in qs cc fusermount3 python3; do
    command -v "$need" > /dev/null || { echo "tile-drop.sh needs $need, skipped"; exit 0; }
done
[ -e /dev/fuse ] || { echo "tile-drop.sh needs /dev/fuse, skipped"; exit 0; }
pkg-config --exists fuse3 || { echo "tile-drop.sh needs the fuse3 headers, skipped"; exit 0; }

scratch=$(mktemp -d)
mount_pid=
cleanup() {
    if [ -n "${mount_pid:-}" ]; then
        kill "$mount_pid" 2>/dev/null || true
    fi
    # lazy: the backend may still hold a file for a moment after the window quits
    fusermount3 -uz "$scratch/mnt" 2>/dev/null || true
    wait 2>/dev/null || true
    if [ -n "${TILE_KEEP:-}" ]; then
        mkdir -p "$TILE_KEEP"
        cp "$scratch/run.log" "$TILE_KEEP/" 2>/dev/null || true
        echo "tile-drop.sh: kept $scratch"
        return
    fi
    rm -rf -- "$scratch"
}
trap cleanup EXIT
mkdir -p "$scratch"/{backend,quickshell,scene/photos,mnt,home,cache,config/ryofiles,runtime}
chmod 700 "$scratch/runtime" "$scratch/home"

python3 - "$scratch" <<'SCENE'
import pathlib, struct, sys, zlib
root = pathlib.Path(sys.argv[1]) / "scene" / "photos"
def chunk(tag, data):
    return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data) & 0xffffffff)
raw = b"".join(b"\x00" + bytes([90, 120, 200] * 8) for _ in range(8))
pic = (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", 8, 8, 8, 2, 0, 0, 0))
       + chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b""))
for n in range(1, 13):
    (root / ("v%02d.png" % n)).write_bytes(pic)
for n in range(1, 7):
    (root / ("t%02d.txt" % n)).write_text("the first line a tile shows\n" * 30)
for n in range(1, 13):
    folder = root / ("f%02d" % n)
    folder.mkdir(parents=True)
    for i in range(4):
        (folder / ("p%d.png" % i)).write_bytes(pic)
    for i in range(4):
        (folder / ("n%d.txt" % i)).write_text("one line of a text a tile shows\n" * 24)
SCENE

(cd "${TILE_BACK:-$PWD}"/backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)
cc -O2 -o "$scratch/slowdisk" tests/slowdisk.c $(pkg-config --cflags --libs fuse3)
cp -R "${TILE_SRC:-$PWD/quickshell}"/. "$scratch/quickshell/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/TileDrop.qml; } > "$scratch/quickshell/shell.qml"

SLOWDISK_SEEK=${TILE_SEEK:-150} "$scratch/slowdisk" "$scratch/scene" "$scratch/mnt" > "$scratch/mount.log" 2>&1 &
mount_pid=$!
for _ in $(seq 1 50); do
    [ -d "$scratch/mnt/photos/f01" ] && break
    sleep 0.1
done
if [ ! -d "$scratch/mnt/photos/f01" ]; then
    echo "tile-drop.sh: the slow mount did not appear:"
    cat "$scratch/mount.log"
    exit 1
fi
docs="$scratch/mnt/photos"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' \
    "$docs" "$docs" > "$scratch/config/ryofiles/session.json"

# the kernel cannot tell a made-up disk from a real one, so the mount is named, and
# the owner's drives stay hidden from the backend
wrap=()
if command -v bwrap > /dev/null; then
    wrap=(bwrap --dev-bind / / --tmpfs /run/media --)
fi
env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    XDG_RUNTIME_DIR="$scratch/runtime" RYOFILES_AUTOUPDATE=0 \
    RYOFILES_SLOW_MOUNT="$scratch/mnt" QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    "${wrap[@]}" timeout "${TILE_TIMEOUT:-120}" "${RYOKU_QS:-qs}" -p "$scratch/quickshell" \
    > "$scratch/run.log" 2>&1 || true

grep -E "TILE |NOT RUN|FAIL!|QML .*: error|TypeError|ReferenceError" "$scratch/run.log" | head -8 || true
if grep -qE "TypeError|Cannot call method|ReferenceError|QML .*: error" "$scratch/run.log"; then
    echo "tile-drop.sh: FAIL (the window threw while reading its tiles)"
    exit 1
fi
if grep -q "TILE ok" "$scratch/run.log"; then
    echo "tile-drop.sh: ok"
    exit 0
fi
echo "tile-drop.sh: FAIL"
exit 1
