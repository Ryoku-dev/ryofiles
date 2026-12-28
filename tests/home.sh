#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Exercise Home: what it tells, the way into a folder and back, and the double
# click that must hold while the panel moves the files.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,runtime,home/Pictures/deep,home/Documents}
chmod 700 "$scratch/runtime"
home="$scratch/home"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$home" "$home" > "$scratch/session.json"
for name in a b c d e f g h n{10..39}; do printf 'words\n' > "$home/Pictures/$name.txt"; done
for name in inside one two three four; do printf 'inside\n' > "$home/Pictures/deep/$name.txt"; done
printf 'report\n' > "$home/Documents/report.txt"
mkdir "$home/Documents/logos"
python3 - "$home/Documents/logos" << 'EOF'
import struct, sys, zlib
part = lambda kind, data: struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))
for name in "abcd":
    rows = b"".join(b"\0" + bytes([200, 60, 90]) * 24 for _ in range(24))
    with open(f"{sys.argv[1]}/{name}.png", "wb") as file:
        file.write(b"\x89PNG\r\n\x1a\n" + part(b"IHDR", struct.pack(">IIBBBBB", 24, 24, 8, 2, 0, 0, 0)) + part(b"IDAT", zlib.compress(rows)) + part(b"IEND", b""))
EOF

cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/Home.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

# once in English and once from right to left
for language in en ar; do
rm -rf -- "$scratch/config" "$scratch/cache"
mkdir -p "$scratch"/{config/ryofiles,config/ryoku,cache}
cp "$scratch/session.json" "$scratch/config/ryofiles/"
printf '{"language":"%s"}\n' "$language" > "$scratch/config/ryoku/shell.json"
env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 60 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'Home passed' "$scratch/log"
done
