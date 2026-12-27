#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# A window whose files are newer than its running backend: the backend does not
# know a command, so the window starts the new one and nobody notices. When the
# program on the disk is itself the old one, the window says so and keeps saying.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config,cache,runtime,home/Documents/sub}
chmod 700 "$scratch/runtime"
docs="$scratch/home/Documents"
mkdir -p "$scratch/config/ryofiles"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$docs" "$docs" > "$scratch/config/ryofiles/session.json"
printf alpha > "$docs/alpha.txt"
printf beta > "$docs/beta.txt"
printf inside > "$docs/sub/inside.txt"
head -c 1000000 /dev/zero > "$docs/big.bin"

cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/OldBackend.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/new" .)
cat > "$scratch/backend/ryofiles-backend" <<'STUB'
#!/usr/bin/env bash
here="$(dirname "$0")"
echo start >> "$here/starts"
[ -z "${STAYS_OLD:-}" ] && [ "$(wc -l < "$here/starts")" -gt 1 ] && exec "$here/new"
unknown='s/"cmd":"(peekFolder|readText)"/"cmd":"notYet"/'
# one that knows its number but not pause and resume
[ "${STAYS_OLD:-}" = pause ] && { sed -uE 's/"cmd":"(pause|resume)"/"cmd":"notYet"/' | "$here/new"; exit; }
[ -n "${STAYS_OLD:-}" ] || { sed -uE "$unknown" | "$here/new"; exit; }
sed -uE "$unknown" | "$here/new" | sed -uE 's/,"api":[0-9]+//'
STUB
chmod +x "$scratch/backend/ryofiles-backend"

run() {
    rm -f "$scratch/backend/starts"
    env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 STAYS_OLD="$1" \
        XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
        QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
        LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
        timeout 60 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"
    grep -q 'OldBackend passed' "$scratch/log"
    [ "$(wc -l < "$scratch/backend/starts")" -eq "${2:-2}" ]
}
run ""
run 1
run pause 1
