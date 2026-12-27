#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Look into archives in the drawer, take things out, pack things up, and undo it.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
if [[ ! -x /usr/bin/bsdtar && -z "${RYOFILES_LDFLAGS:-}" ]]; then echo "no bsdtar here, skipped"; exit 0; fi
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config/ryofiles,cache,runtime,home/Box,make/site/img}
chmod 700 "$scratch/runtime"
box="$scratch/home/Box"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$box" "$box" > "$scratch/config/ryofiles/session.json"
printf 'home\n' > "$scratch/make/site/index.md"
printf 'one\n' > "$scratch/make/site/img/a 1.txt"
printf 'two\n' > "$scratch/make/site/img/b.txt"
bsdtar -C "$scratch/make" -caf "$box/site.zip" site
# secret.txt with the words "hush", locked with "sesame"
base64 -d > "$box/locked.zip" <<< "$(sed -n 's/^const lockedZip = "\(.*\)"$/\1/p' backend/archive_test.go)"
printf 'no archive\n' > "$box/odd.zip"
printf 'words\n' > "$box/words.txt"

cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/Archive.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 60 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'Archive passed' "$scratch/log"
if grep -E 'TypeError|ReferenceError|Binding loop' "$scratch/log"; then exit 1; fi
[[ $(cat "$box/site/img/a 1.txt") == one && $(cat "$box/b.txt") == two ]]
[[ $(cat "$box/secret.txt") == hush ]]
[[ $(bsdtar -tf "$box/pair.tar.gz" | LC_ALL=C sort | tr '\n' ' ') == "site/ site/img/ site/img/a 1.txt site/img/b.txt site/index.md words.txt " ]]
# nothing half done stays behind
[[ -z $(find "$box" -name '.ryofiles-*') ]]
# what was only looked at went with the window
[[ -d "$scratch/cache/ryofiles/looks" && -z $(ls "$scratch/cache/ryofiles/looks") ]]
