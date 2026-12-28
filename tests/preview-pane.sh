#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Exercise the details panel, the look at a file and the Settings/menu toggles
# end-to-end against the real QML window and backend.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config,cache,runtime,home/Documents/folder}
chmod 700 "$scratch/runtime"
docs="$scratch/home/Documents"
mkdir -p "$scratch/config/ryofiles"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$docs" "$docs" > "$scratch/config/ryofiles/session.json"
printf 'hello preview\n' > "$docs/note.txt"
printf '# Title\n\nWords and [a link](https://example.org).\n' > "$docs/page.md"
printf 'inside\n' > "$docs/folder/inside.txt"

python3 - "$docs/photo.png" "$docs/tone.wav" << 'EOF'
import struct, sys, wave, zlib

def chunk(tag, data):
    return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data) & 0xffffffff)

width, height = 64, 48
raw = b"".join(b"\x00" + b"\x20\x80\xff" * width for _ in range(height))
ihdr = struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0)
with open(sys.argv[1], "wb") as f:
    f.write(b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr) + chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b""))

with wave.open(sys.argv[2], "wb") as w:
    w.setnchannels(1)
    w.setsampwidth(1)
    w.setframerate(8000)
    w.writeframes(b"\x80" * 8000)
EOF
touch -d 'today 17:14' "$docs/note.txt"
mkdir -p "$scratch/config/ryoku"
printf '{"general":{"clock_format_24_h":false}}\n' > "$scratch/config/ryoku/shell.json"

cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/PreviewPane.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 45 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'Preview passed' "$scratch/log"
grep -q '"showDetails":true' "$scratch/config/ryofiles/view.json"
[[ $(ls "$scratch/cache/ryofiles/thumbnails/normal/"*.png | wc -l) -ge 1 ]]
