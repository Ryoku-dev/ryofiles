#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# A file job drawn on the files: every kind in tiles, list and days, right to
# left too, cleared, done, taken back and done again, and 1500 files at once.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "${scratch:?}"' EXIT
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "${scratch:?}/real" .)

one() {
    lang=$1
    run="${scratch:?}/$lang"
    mkdir -p "$run"/{backend/views,config/ryofiles,cache,runtime,bin,home/A/Old,home/B,home/Big}
    chmod 700 "$run/runtime"
    at="$run/home"
    printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$at/A" "$at/A" > "$run/config/ryofiles/session.json"
    cp "$scratch/real" "$run/backend/real"
    cp tests/job-backend.py "$run/backend/ryofiles-backend"
    chmod +x "$run/backend/ryofiles-backend"
    printf '#!/bin/sh\necho "$@" >> %q\n' "$run/decided" > "$run/bin/oni-helper"
    chmod +x "$run/bin/oni-helper"

    python3 - "$at" "$run/backend/views" <<'PY'
import json, os, sys, time
home, views = sys.argv[1:3]
a, big = home + "/A", home + "/Big"
for i, name in enumerate(["IMG_1.jpg", "IMG_2.jpg", "IMG_3.jpg", "copy.pdf", "film.mp4", "notes.txt", "report.pdf"]):
    with open(f"{a}/{name}", "w") as f:
        f.write(name)
    os.utime(f"{a}/{name}", (time.time() - 86400 * i,) * 2)
for i in range(1500):
    open(f"{big}/file {i:04}.txt", "w").close()
open(home + "/B/x.txt", "w").close()

def keep(name, marks, folder=a, stays=()):
    with open(f"{views}/{name}.json", "w") as f:
        json.dump({"id": name, "state": "planned", "folder": folder, "marks": marks, "stays": list(stays), "left": 0,
                   "drawn": name != "LISTED"}, f)

rename = [{"path": f"{a}/IMG_{i}.jpg", "do": "rename", "name": f"2026-05-0{i} harbour.jpg"} for i in (1, 2)]
keep("ASKED", rename)
keep("RENAME", rename)
keep("SORT", [{"path": f"{a}/IMG_{i}.jpg", "do": "move", "into": "2026-05", "isNew": True, "name": f"IMG_{i}.jpg"} for i in (1, 2, 3)]
     + [{"path": f"{a}/notes.txt", "do": "move", "into": "Old", "name": "notes.txt"}])
keep("TRASH", [{"path": f"{a}/copy.pdf", "do": "trash", "like": f"{a}/report.pdf", "note": "the same as report.pdf"},
               {"path": f"{a}/notes.txt", "do": "trash"}], stays=[f"{a}/report.pdf"])
keep("SMALL", [{"path": f"{a}/film.mp4", "do": "make", "name": "film smaller.mp4", "note": "at most 10 MB"}])
keep("SLOW", [{"path": f"{a}/IMG_3.jpg", "do": "rename", "name": "slow.jpg"}])
keep("CRASH", [{"path": f"{a}/IMG_3.jpg", "do": "rename", "name": "crash.jpg"}])
keep("LOST", [{"path": f"{a}/IMG_3.jpg", "do": "rename", "name": "lost.jpg"}])
keep("AWAY", [{"path": f"{a}/IMG_3.jpg", "do": "rename", "name": "away.jpg"}])
two = [{"path": f"{a}/{name}", "do": "make", "name": f"{name} smaller"} for name in ("film.mp4", "report.pdf")]
keep("PART", two)
keep("KILLED", [{"path": f"{a}/IMG_1.jpg", "do": "move", "into": "Old", "name": "IMG_1.jpg"}])
keep("PARTDONE", two[:1])
keep("THERE", [{"path": home + "/B/x.txt", "do": "rename", "name": "y.txt"}], home + "/B")
keep("LISTED", [{"path": home + "/B/x.txt", "do": "rename", "name": "y.txt"}], home + "/B")
keep("DEEP", [{"path": f"{a}/Old/deep.pdf", "do": "trash", "like": f"{a}/report.pdf", "note": "the same as report.pdf"}], stays=[f"{a}/report.pdf"])
keep("BIG", [{"path": f"{big}/file {i:04}.txt", "do": "rename", "name": f"page {i:04}.txt"} for i in range(1500)], big)
keep("BIGSORT", [{"path": f"{big}/file {i:04}.txt", "do": "move", "into": f"part {i % 30:02}", "isNew": True} for i in range(1500)], big)
PY

    cp -R quickshell "$run/"
    { grep '^//@ pragma' quickshell/shell.qml; cat tests/Job.qml; } > "$run/quickshell/shell.qml"
    cp tests/Case.qml "$run/quickshell/"

    env -i PATH="$run/bin:$PATH" HOME="$at" LANG="$lang" \
        XDG_RUNTIME_DIR="$run/runtime" XDG_CONFIG_HOME="$run/config" XDG_CACHE_HOME="$run/cache" \
        QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
        LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
        timeout 120 "${RYOKU_QS:-qs}" -p "$run/quickshell" 2>&1 | tee "$run/log"

    grep -q 'Job passed' "$run/log"
    if grep -E 'TypeError|ReferenceError|Binding loop' "$run/log"; then exit 1; fi
    # the window said where the reader was, and no to the plan it was drawing
    grep -q '"cmd":"jobAsk".*"mode":"draws"' "$run/backend/asked"
    grep -qx 'decide SORT no' "$run/decided"
}

one C.UTF-8 & left=$!
one ar_EG.UTF-8 & right=$!
wait "$left"
wait "$right"
