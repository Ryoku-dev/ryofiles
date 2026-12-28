#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Right-click a file and another app opens it. The desktop's own program stands
# in here, and every answer it gives is made up, so nothing reads this PC's apps.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,bin,config/ryofiles,cache,runtime}
chmod 700 "$scratch/runtime"
at="$scratch/home"
mkdir -p "$at/A/keep" "$at/.local/share/applications"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$at/A" "$at/A" > "$scratch/config/ryofiles/session.json"
printf 'words\n' | tee "$at/A/note.txt" "$at/A/alone.txt" > /dev/null
printf '[Desktop Entry]\nType=Application\nName=A Note\n' > "$at/A/entry.desktop"
python3 - "$at/paint.png" << 'P'
import struct, sys, zlib
chunk = lambda tag, data: struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data))
with open(sys.argv[1], "wb") as file:
    file.write(b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", 24, 24, 8, 2, 0, 0, 0)) + chunk(b"IDAT", zlib.compress((b"\0" + b"\x40\x70\xb0" * 24) * 24)) + chunk(b"IEND", b""))
P
apps="$at/.local/share/applications"
for one in first:First\ App second:Second\ App bad:Bad\ App hidden:Hidden\ App nodisp:No\ Show ghost:Ghost\ App; do
    id=${one%%:*}; name=${one#*:}
    {
        printf '[Desktop Entry]\nType=Application\nName=%s\n' "$name"
        [ "$id" = first ] && printf 'Name[de]=Erste App\nIcon=%s/paint.png\n' "$at"
        [ "$id" = bad ] && printf 'Icon=there-is-no-such-icon\n'
        [ "$id" = hidden ] && printf 'Hidden=true\n'
        [ "$id" = nodisp ] && printf 'NoDisplay=true\n'
        [ "$id" = ghost ] && printf 'TryExec=/no/such/thing\n'
        printf 'Exec=cat %%f\n'
    } > "$apps/$id.desktop"
done
cat > "$scratch/bin/gio" <<'R'
#!/bin/sh
printf 'gio %s\n' "$*" >> "$TOLD"
case $1 in
info) case $5 in
        *alone.txt) printf '  standard::content-type: application/x-never\n' ;;
        *) printf '  standard::content-type: text/plain\n' ;;
      esac ;;
mime) case $2 in
        text/plain) printf 'Default application for “text/plain”: first.desktop\nRecommended applications:\n\tfirst.desktop\n\thidden.desktop\n\tnodisp.desktop\n\tghost.desktop\n\tsecond.desktop\n\tbad.desktop\n' ;;
        *) printf 'No default applications for “%s”\n' "$2" ;;
      esac ;;
launch) case $2 in
        *bad.desktop) printf 'gio: there is no such thing\n' >&2; exit 1 ;;
      esac ;;
esac
R
chmod +x "$scratch/bin/gio"

cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/OpenWith.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-} -X main.gioBin=$scratch/bin/gio" -o "$scratch/backend/ryofiles-backend" .)

# mode, the picture to write (empty for none), and where the fake gio logs
run_window() {
    env -i PATH="$scratch/bin:$PATH" HOME="$at" LANG=C.UTF-8 TOLD="$3" \
        XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
        QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
        LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="$1" OPEN_WITH_SHOT="$2" \
        timeout 60 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1
}

run_window "${LITHIC_MODE:-dark}" "" "$scratch/told" | tee "$scratch/log"

grep -q 'Open With passed' "$scratch/log"
if grep -E 'TypeError|ReferenceError|Binding loop' "$scratch/log"; then exit 1; fi
# the type was asked, then the apps for it, and the click named both files
grep -q '^gio mime text/plain$' "$scratch/told"
grep -q "^gio launch $apps/first.desktop $at/A/note.txt\$" "$scratch/told"
grep -q "^gio launch $apps/bad.desktop $at/A/note.txt\$" "$scratch/told"
# one time only: the usual app is left where it was
if grep -qE '^gio (set|default)' "$scratch/told"; then echo 'an app became the usual one' >&2; exit 1; fi
# a desktop entry is refused before anything is asked about it
if grep -q 'entry.desktop' "$scratch/told"; then echo 'gio was asked about a desktop entry' >&2; exit 1; fi

# OPEN_WITH_SHOTS asks for the frames a person would see, in both colours
if [[ -n "${OPEN_WITH_SHOTS:-}" ]]; then
    mkdir -p "$OPEN_WITH_SHOTS"
    for mode in light dark; do
        run_window "$mode" "$OPEN_WITH_SHOTS/openwith-$mode.png" "$scratch/told-$mode" \
            > "$scratch/shot-$mode.log"
        grep -q 'Open With passed' "$scratch/shot-$mode.log"
        if [[ ! -s "$OPEN_WITH_SHOTS/openwith-$mode.png" ]]; then
            echo "no picture written in $mode" >&2
            exit 1
        fi
    done
fi
