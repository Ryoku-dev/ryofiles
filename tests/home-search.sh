#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Home's one search for the latest files: what follows it when it ends or fails,
# and that it stops with Home. The backend holds each search until the test
# says how it ends.
set -euo pipefail
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config/ryofiles,cache,runtime,home/Documents}
chmod 700 "$scratch/runtime"
home="$scratch/home"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$home" "$home" > "$scratch/config/ryofiles/session.json"
printf report > "$home/Documents/report.txt"

cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/HomeSearch.qml; } > "$scratch/quickshell/shell.qml"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/new" .)
cat > "$scratch/backend/ryofiles-backend" <<'STUB'
#!/usr/bin/env bash
# go-<id> says how that search ends: ok, or fail for a folder that is not there.
here="$(dirname "$0")"
while IFS= read -r line; do
    if [[ $line == *'"cmd":"search"'* && $line =~ \"id\":([0-9]+) ]]; then
        go="$here/go-${BASH_REMATCH[1]}"
        (
            until [ -e "$go" ]; do [ -d "$here" ] || exit 0; sleep 0.05; done
            from='"path":"' to='"path":"/nowhere'
            [ "$(<"$go")" != fail ] || line=${line/"$from"/"$to"}
            printf '%s\n' "$line"
        ) &
    else
        printf '%s\n' "$line"
    fi
done | "$here/new"
STUB
chmod +x "$scratch/backend/ryofiles-backend"
env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 60 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"
grep -q 'HomeSearch passed' "$scratch/log"
