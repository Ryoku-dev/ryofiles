#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Exercise a relocated package without installing it or opening a browser.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{config,cache,runtime,home/Documents}
chmod 700 "$scratch/runtime"
mkdir -p "$scratch/config/ryofiles"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$scratch/home/Documents" "$scratch/home/Documents" > "$scratch/config/ryofiles/session.json"
touch "$scratch/home/Documents/one"
ln -s missing "$scratch/home/Documents/two"
./package.sh --destdir "$scratch" --prefix /opt/ryofiles
prefix="$scratch/opt/ryofiles"
licenses="$prefix/share/licenses/ryofiles"
app="$prefix/share/ryofiles"
cmp LICENSE "$licenses/LICENSE"
cmp NOTICE "$licenses/NOTICE"
cmp third_party/go/LICENSE "$licenses/LICENSE-Go"
cmp LICENSE "$app/LICENSE"

{ grep '^//@ pragma' quickshell/shell.qml; cat tests/About.qml; } > "$app/quickshell/shell.qml"
cp tests/Case.qml "$app/quickshell/"
for state in present missing; do
    if [[ "$state" == missing ]]; then
        mv "$app/LICENSE" "$scratch/saved-license"
    fi
    env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 RYOFILES_AUTOUPDATE=0 \
        XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
        QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOKU_QS="${RYOKU_QS:-/usr/bin/qs}" \
        LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
        LICENSE_STATE="$state" timeout 25 "$prefix/bin/ryofiles" 2>&1 | tee "$scratch/log"
    grep -q "About passed $state" "$scratch/log"
done
