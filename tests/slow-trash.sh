#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# A full Trash on a slow stick takes seconds to list. The window says what it
# waits for, keeps the open folder and still opens others.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config/ryofiles,cache,runtime,home/Documents/sub,home/.local/share/Trash/files}
chmod 700 "$scratch/runtime"
docs="$scratch/home/Documents"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$docs" "$docs" > "$scratch/config/ryofiles/session.json"
printf alpha > "$docs/alpha.txt"
printf inside > "$docs/sub/inside.txt"
printf old > "$scratch/home/.local/share/Trash/files/old.txt"

cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/SlowTrash.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/new" .)
cat > "$scratch/backend/ryofiles-backend" <<'STUB'
#!/usr/bin/env bash
while IFS= read -r line; do
    case "$line" in
        *'"cmd":"listTrash"'*) (sleep 2; printf '%s\n' "$line") & ;;
        *) printf '%s\n' "$line" ;;
    esac
done | "$(dirname "$0")/new"
STUB
chmod +x "$scratch/backend/ryofiles-backend"
env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 60 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"
grep -q 'SlowTrash passed' "$scratch/log"
