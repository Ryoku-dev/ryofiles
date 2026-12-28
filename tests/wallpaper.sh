#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# A picture becomes the wallpaper from its menu. The desktop's own program does it,
# here a stand-in. What the desktop cannot show, and a desktop without it, offer nothing,
# and a damaged picture is not handed on.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,bin,config/ryofiles,cache,runtime,home/A/folder.jpg,home/B}
chmod 700 "$scratch/runtime"
at="$scratch/home"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$at/A" "$at/A" > "$scratch/config/ryofiles/session.json"
printf 'words\n' | tee "$at/A/drawing.svg" "$at/A/notes.txt" > "$at/A/words.png"
python3 - "$at/A/sea.jpg" "$at/A/refused  one.PNG" "$at/B/hill.webp" << 'P'
import struct, sys, zlib
chunk = lambda tag, data: struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data))
for path in sys.argv[1:]:  # a picture goes by what is in it, not by its ending
    with open(path, "wb") as file:
        file.write(b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", 120, 90, 8, 2, 0, 0, 0)) + chunk(b"IDAT", zlib.compress((b"\0" + b"\x40\x70\xb0" * 120) * 90)) + chunk(b"IEND", b""))
P
cat > "$scratch/bin/ryogami" <<'R'
#!/bin/sh
printf '%s\n' "$*" >> "$TOLD"
case $3 in *refused*) echo "ryogami: wallpaper: no" >&2; exit 1 ;; esac
R
chmod +x "$scratch/bin/ryogami"

cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/Wallpaper.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

env -i PATH="$scratch/bin:$PATH" HOME="$at" LANG=C.UTF-8 TOLD="$scratch/told" \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 60 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'Wallpaper passed' "$scratch/log"
if grep -E 'TypeError|ReferenceError|Binding loop' "$scratch/log"; then exit 1; fi
diff "$scratch/told" - <<R
wallpaper import $at/A/sea.jpg
wallpaper import $at/A/refused  one.PNG
wallpaper import $at/B/hill.webp
R
