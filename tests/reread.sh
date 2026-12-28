#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Closing the find bar reads nothing while the folder under it is watched and as
# it was. What changed during the search is there afterwards, and the read owed
# to an unwatched folder gives way to a folder or a tab pressed before it.
set -Eeuo pipefail
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
command -v python3 > /dev/null || { echo "reread.sh needs python3, skipped"; exit 0; }
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config/ryofiles,cache,runtime,home/Documents/held}
chmod 700 "$scratch/runtime"
docs="$scratch/home/Documents"
printf one > "$docs/one.txt"
printf two > "$docs/held/two.txt"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$docs" "$docs" > "$scratch/config/ryofiles/session.json"

cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/Reread.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/real" .)

# the backend behind a door that holds the answer about "held", as a slow disk
# does, and writes down every folder asked for
cat > "$scratch/backend/ryofiles-backend" <<'P'
#!/usr/bin/env python3
import json, os, subprocess, sys, threading
here = os.path.dirname(os.path.abspath(__file__))
real = subprocess.Popen([here + "/real"] + sys.argv[1:], stdin=subprocess.PIPE, stdout=subprocess.PIPE)
held, lock = set(), threading.Lock()

def say(line):
    with lock:
        sys.stdout.buffer.write(line)
        sys.stdout.buffer.flush()

def answers():
    for line in real.stdout:
        if json.loads(line).get("id") in held:
            threading.Timer(1.5, say, [line]).start()
        else:
            say(line)

threading.Thread(target=answers, daemon=True).start()
for line in sys.stdin.buffer:
    asked = json.loads(line)
    if asked.get("cmd") == "listDir":
        with open(here + "/asked", "a") as log:
            log.write(asked["path"] + "\n")
        if asked["path"].endswith("/held"):
            held.add(asked["id"])
    real.stdin.write(line)
    real.stdin.flush()
real.stdin.close()
real.wait()
P
chmod +x "$scratch/backend/ryofiles-backend"

env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 90 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'Reread passed' "$scratch/log"
