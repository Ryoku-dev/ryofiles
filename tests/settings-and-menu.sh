#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Exercise the extended three-dot menu, persisted view state across launches,
# and the Settings window across View, Thumbnails, Updates, and Shortcuts tabs.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,updater,config,cache,runtime,home/Documents/empty}
chmod 700 "$scratch/runtime"
docs="$scratch/home/Documents"
mkdir -p "$scratch/config/ryofiles"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$docs" "$docs" > "$scratch/config/ryofiles/session.json"
printf alpha > "$docs/alpha.txt"
printf secret > "$docs/.secret"

# Write a minimal valid 16x16 PNG for thumbnail cache refresh and clear tests.
python3 - "$docs/photo.png" << 'EOF'
import struct, sys, zlib
def chunk(tag, data):
    return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data) & 0xffffffff)
raw = b"".join(b"\x00" + b"\xff\x00\x00" * 16 for _ in range(16))
ihdr = struct.pack(">IIBBBBB", 16, 16, 8, 2, 0, 0, 0)
with open(sys.argv[1], "wb") as f:
    f.write(b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr) + chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b""))
EOF

cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/SettingsAndMenu.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

# Keep the update feedback fixture local. The test delivers each result to
# the singleton and verifies that the Settings action can start a retry.
cat > "$scratch/updater/ryofiles-updater" <<'EOF'
#!/bin/sh
case "$1" in
    status) printf '%s\n' '{"ok":true,"result":{"state":"none"}}' ;;
    ack|apply) printf '%s\n' '{"ok":true,"result":{}}' ;;
    check) printf '%s\n' '{"ok":false,"code":"source_build"}' ;;
    *) exit 2 ;;
esac
EOF
chmod +x "$scratch/updater/ryofiles-updater"

env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    SETTINGS_PHASE=setup timeout 45 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/setup.log"

grep -q 'Settings setup passed' "$scratch/setup.log"
[[ ! -e "$scratch/cache/ryofiles/thumbnails/normal/"*.png ]]

env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    SETTINGS_PHASE=verify timeout 45 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/verify.log"

grep -q 'Settings verify passed' "$scratch/verify.log"
