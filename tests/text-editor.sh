#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Write in files with the drawer's editor and compare every byte on the disk.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config/ryofiles,cache,runtime,home/Texts}
chmod 700 "$scratch/runtime"
texts="$scratch/home/Texts"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$texts" "$texts" > "$scratch/config/ryofiles/session.json"
# a hard blank, a tab, signs of other fonts, Windows line ends and no last one
printf 'one\xc2\xa0two\tthree\r\n\xe7\x8c\xab \xf0\x9f\x91\xa9\xe2\x80\x8d\xf0\x9f\x9a\x80 end\r\nlast' > "$texts/ends.txt"
printf 'package main\n\nfunc main() {\n\tprintln("hi")\n}\n' > "$texts/main.go"
printf '# Notes\n\nSome words.\n' > "$texts/notes.md"
printf 'API_TOKEN=abcdefghijklmnop\n' > "$texts/app.env"
printf 'caf\xe9 in an old encoding\n' > "$texts/old.txt"
for i in $(seq 1 6000); do printf 'line %d with some words in it\n' "$i"; done > "$texts/zlong.txt"
chmod 640 "$texts/main.go"

cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/TextEditor.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 60 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'Text editor passed' "$scratch/log"
if grep -E 'TypeError|ReferenceError|Binding loop' "$scratch/log"; then exit 1; fi
same() { cmp <(printf "$1") "$2"; }
same 'oneX\xc2\xa0two\tthree\r\n\xe7\x8c\xab \xf0\x9f\x91\xa9\xe2\x80\x8d\xf0\x9f\x9a\x80 end\r\nlast' "$texts/ends.txt"
same 'package main\n\nfunc main() {\n\tif true {\n\t\tx\n\tprintln("hi")\n}\n' "$texts/main.go"
same '# Notes\n\nSome words.\nMore\n' "$texts/notes.md"
same 'API_TOKEN=abcdefghijklmnop\n' "$texts/app.env"
[[ $(stat -c %a "$texts/main.go") == 640 ]]
[[ $(ls -A "$texts" | wc -l) == 6 ]]
