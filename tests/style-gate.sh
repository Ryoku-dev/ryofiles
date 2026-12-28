#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Open the real window in each style and check where Lithic's ornaments show.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
# The window mirrors anchors and rows by itself, so asking again turns them back.
if grep -nE '(anchors\.(left|right)|layoutDirection): I18n\.rtl' quickshell/*.qml; then
    echo "style gate failed: mirrored twice" >&2
    exit 1
fi
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config,cache,runtime,home/Documents/folder}
chmod 700 "$scratch/runtime"
printf alpha > "$scratch/home/Documents/a"
deep=clients/northwind/archive/2026/december/reports/quarterly/final-figures-for-review
mkdir -p "$scratch/home/Documents/folder/$deep"
printf report > "$scratch/home/Documents/folder/$deep/report"
docs="$scratch/home/Documents"
mkdir -p "$scratch/config/ryofiles"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$docs" "$docs" > "$scratch/config/ryofiles/session.json"
cp -R quickshell "$scratch/"
# Reuse exactly the app's runtime flags for the Lithic palette.
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/StyleGate.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

for design in lithic material adwaita fluent; do
    for mode in dark light; do
        env -i PATH="$PATH" ${QML_IMPORT_PATH:+QML_IMPORT_PATH="$QML_IMPORT_PATH"} HOME="$scratch/home" LANG=C.UTF-8 \
            XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
            QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
            LITHIC_DESIGN="$design" LITHIC_MODE="$mode" RYOFILES_DEEP="$deep" \
            timeout 45 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" > "$scratch/log" 2>&1 || true
        if ! grep -q "Style gate passed $design" "$scratch/log"; then
            cat "$scratch/log"
            echo "style gate failed: $design $mode" >&2
            exit 1
        fi
    done
done
echo "style gate passed"
