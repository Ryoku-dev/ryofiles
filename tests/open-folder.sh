#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# A launch opens the folder it is given. A second launch hands its file to the
# window that is already open instead of doing nothing.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'pkill -f -- "-p $scratch/quickshell" || true; rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config,cache,runtime,home/one\ two,home/three}
chmod 700 "$scratch/runtime"
printf alpha > "$scratch/home/three/alpha.txt"
cp -R quickshell "$scratch/"
sed '$d' quickshell/shell.qml > "$scratch/quickshell/shell.qml"
cat >> "$scratch/quickshell/shell.qml" <<'P'
    Timer {
        interval: 100
        repeat: true
        running: true
        onTriggered: if (stage.main) console.log("At", stage.main.currentPath, "tabs", stage.main.tabs.length, "chosen", stage.main.selectedPath);
    }
}
P
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

launch() {
    env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 RYOKU_BIN= \
        XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
        QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
        LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
        ./ryoku-ryofiles-lock "${RYOKU_QS:-qs}" -p "$scratch/quickshell" -- "$@"
}
seen() {
    for _ in {1..100}; do
        grep -qF "$1" "$scratch/log" && return 0
        sleep 0.1
    done
    echo "never seen: $1"; tail -5 "$scratch/log"
    return 1
}

# help and a wrong option answer in the terminal, and nothing is started
for options in -h --help --hlep "/tmp --help" "/tmp -h" "--hlep --help" "/tmp --hlep"; do
    # shellcheck disable=SC2086 # several words
    env -i PATH="$PATH" ./ryoku-ryofiles-lock touch "$scratch/started" -- $options > "$scratch/said" 2>&1 && code=0 || code=$?
    grep -q '^usage: ryofiles' "$scratch/said"
    [ "$code" -eq "$([[ $options == *--hlep ]] && echo 2 || echo 0)" ]
    [ ! -e "$scratch/started" ]
done

# a window that is closed but lets a job end is waited for, not talked to
printf '#!/bin/sh\n[ "$1" = ipc ] && echo leaving && exit\necho "$RYOFILES_OPEN" >> "%s/starts"\nsleep 1.5\n' "$scratch" > "$scratch/leaving"
chmod +x "$scratch/leaving"
XDG_RUNTIME_DIR="$scratch/runtime" ./ryoku-ryofiles-lock "$scratch/leaving" -- /first &
sleep 0.5
XDG_RUNTIME_DIR="$scratch/runtime" ./ryoku-ryofiles-lock "$scratch/leaving" -- /second
wait
[ "$(tr '\n' ' ' < "$scratch/starts")" = "/first /second " ]

launch "$scratch/home/one two" > "$scratch/log" 2>&1 &
seen "At $scratch/home/one two tabs"
launch "$scratch/home/three/alpha.txt"
seen "At $scratch/home/three tabs 3 chosen $scratch/home/three/alpha.txt"
echo "Open folder passed"
