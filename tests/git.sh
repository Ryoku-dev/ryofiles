#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# See what changed in a repository, commit a part of it, take that back, and
# be asked before a repository runs its own programs.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
if [[ ! -x /usr/bin/git && -z "${RYOFILES_LDFLAGS:-}" ]]; then echo "no git here, skipped"; exit 0; fi
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config/ryofiles,cache,runtime,home/cards/src,home/strict}
chmod 700 "$scratch/runtime"
at="$scratch/home"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$at/cards" "$at/cards" > "$scratch/config/ryofiles/session.json"
printf '[user]\nname = Reader\nemail = reader@example.org\n[init]\ndefaultBranch = main\n' > "$at/.gitconfig"
g() { env -i PATH="$PATH" HOME="$at" git -C "$at/$1" "${@:2}"; }
printf '# Cards\n\nfor two\n' > "$at/cards/README.md"
printf 'package cards\n\nfunc a() {}\n' > "$at/cards/src/deck.go"
printf 'old\n' > "$at/cards/old.txt"
printf 'one\n' > "$at/strict/a.txt"
for name in cards strict; do g $name init -q; g $name add -A; g $name commit -qm First; done
# another branch wrote in a file that is changed here
g cards switch -qc other; printf 'package other\n' > "$at/cards/src/deck.go"; g cards commit -qam Other; g cards switch -q main
printf '# Cards\n\nfor three\n' > "$at/cards/README.md"
printf 'package cards\n\n\tfunc b() {}\n' > "$at/cards/src/deck.go"
rm "$at/cards/old.txt"
printf 'new\n' > "$at/cards/new.txt"
printf 'two\n' > "$at/strict/a.txt"
printf '#!/bin/sh\necho ran >> ran\necho "No tests, no commit"\nexit 1\n' > "$at/strict/.git/hooks/pre-commit"
chmod +x "$at/strict/.git/hooks/pre-commit"

cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/Git.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

env -i PATH="$PATH" HOME="$at" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 60 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'Git passed' "$scratch/log"
if grep -E 'TypeError|ReferenceError|Binding loop' "$scratch/log"; then exit 1; fi
[[ $(g cards log --format=%s,%an) == $'For three,Reader\nFirst,Reader' ]]
[[ $(g cards show --format= --name-status HEAD) == $'M\tREADME.md\nD\told.txt' ]]
[[ $(g cards status --porcelain) == $' M src/deck.go\n?? new.txt' ]]
# the program of the repository ran once: for the commit that was asked for
[[ $(cat "$at/strict/ran") == ran && $(g strict log --format=%s) == First ]]
