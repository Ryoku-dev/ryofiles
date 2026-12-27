#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# The window at a small and at a large size and back, as a compositor's
# "maximize" key does it, at two scales and with the settings of a real desktop:
# nothing breaks, nothing overlaps, and no click moves what stays on screen.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "${scratch:?}"' EXIT
mkdir -p "$scratch"/backend "$scratch"/home/{Pictures/trip,Papers/more,one/two/three/four/five/six/seven,Empty}
home="$scratch/home"
python3 - "$home/Pictures" << 'EOF'
import struct, sys, zlib

def png(path, width, height, colour):
    chunk = lambda tag, data: struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data) & 0xffffffff)
    raw = b"".join(b"\x00" + bytes((colour, y * 255 // height, 80)) * width for y in range(height))
    with open(path, "wb") as f:
        f.write(b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0)) + chunk(b"IDAT", zlib.compress(raw, 1)) + chunk(b"IEND", b""))

for i, (w, h) in enumerate([(600, 400), (400, 600), (900, 300), (500, 500)] * 6):
    png(f"{sys.argv[1]}/p{i:02}.png", w, h, i * 9)
png(f"{sys.argv[1]}/large.png", 3000, 2000, 200)
png(f"{sys.argv[1]}/tiny.png", 40, 40, 90)
EOF
for i in 1 2 3 4 5; do printf 'first line\nsecond line\n' > "$home/Papers/note $i.txt"; done
printf '# Title\n\nWords.\n' > "$home/Papers/page.md"
printf 'package main\n' > "$home/Papers/main.go"
printf 'x\n' > "$home/one/two/three/four/five/six/seven/last.txt"

(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)
cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/Layout.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
for scale in 1 1.6; do
    at="$scratch/at-$scale"
    mkdir -p "$at"/{config/ryofiles,cache,runtime}
    chmod 700 "$at/runtime"
    printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$home" "$home" > "$at/config/ryofiles/session.json"
    printf '[General]\ngridView=true\nviewSize=xlarge\nhomeOverview=true\nshowPreview=false\n' > "$at/config/ryofiles/view.ini"
    env -i PATH="$PATH" HOME="$home" LANG=C.UTF-8 \
        XDG_RUNTIME_DIR="$at/runtime" XDG_CONFIG_HOME="$at/config" XDG_CACHE_HOME="$at/cache" \
        QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software QT_SCALE_FACTOR="$scale" RYOFILES_AUTOUPDATE=0 \
        LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
        timeout 80 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$at/log"
    grep -q 'Layout passed' "$at/log"
done
