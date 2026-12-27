#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# What a spinning USB disk used to do to the window. Sixty folder tiles ask for
# their card and their covers, and five folders are pressed one second apart while
# that is still running: a press is the reader waiting, so it must be answered
# within a few movements of the disk and not behind the tile reading. The disk is
# made here, under one lock, at 150 ms a movement and 40 MB/s (tests/slowdisk.c);
# the owner's drive is never opened, and /run/media is hidden from the backend.
#
# SLOW_BACKEND runs the same scene against another binary, which is how the wait
# before this change was measured.
set -euo pipefail
cd "$(dirname "$0")/.."
for need in cc fusermount3 python3; do
    command -v "$need" > /dev/null || { echo "slow-drive.sh needs $need, skipped"; exit 0; }
done
[ -e /dev/fuse ] || { echo "slow-drive.sh needs /dev/fuse, skipped"; exit 0; }
pkg-config --exists fuse3 || { echo "slow-drive.sh needs the fuse3 headers, skipped"; exit 0; }

scratch=$(mktemp -d)
mount_pid=
cleanup() {
    if [[ -n "$mount_pid" ]]; then
        kill "$mount_pid" 2>/dev/null || true
    fi
    fusermount3 -u "$scratch/mnt" 2>/dev/null || true
    wait 2>/dev/null || true
    rm -rf -- "$scratch"
}
trap cleanup EXIT
mkdir -p "$scratch"/{scene/photos,mnt,home,cache,config/ryofiles,runtime,bin}
chmod 700 "$scratch/runtime"
scene="$scratch/scene/photos"

# half of every folder is a picture, some folders hold a film as well
if command -v ffmpeg > /dev/null; then
    ffmpeg -v error -f lavfi -i testsrc=size=800x600 -frames:v 1 "$scratch/pic.jpg"
    ffmpeg -v error -f lavfi -i testsrc=size=320x240 -t 1 -pix_fmt yuv420p "$scratch/film.mp4"
fi
for n in $(seq -w 1 60); do
    folder="$scene/f$n"
    mkdir -p "$folder"
    for i in $(seq 1 10); do
        [[ -f "$scratch/pic.jpg" ]] && cp "$scratch/pic.jpg" "$folder/p$i.jpg" || printf x > "$folder/p$i.jpg"
    done
    for i in $(seq 11 19); do
        printf 'one line of a text a tile shows\n%.0s' $(seq 1 24) > "$folder/n$i.txt"
    done
    if [[ $((10#$n % 4)) -eq 0 ]] && [[ -f "$scratch/film.mp4" ]]; then
        cp "$scratch/film.mp4" "$folder/k.mp4"
    fi
done

backend=${SLOW_BACKEND:-}
if [[ -z "$backend" ]]; then
    (cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/bin/ryofiles-backend" .)
    backend="$scratch/bin/ryofiles-backend"
fi
cc -O2 -o "$scratch/slowdisk" tests/slowdisk.c $(pkg-config --cflags --libs fuse3)

"$scratch/slowdisk" "$scratch/scene" "$scratch/mnt" > "$scratch/mount.log" 2>&1 &
mount_pid=$!
for _ in $(seq 1 50); do
    [[ -d "$scratch/mnt/photos/f01" ]] && break
    sleep 0.1
done
if [[ ! -d "$scratch/mnt/photos/f01" ]]; then
    echo "slow-drive.sh: the slow mount did not appear:"
    cat "$scratch/mount.log"
    exit 1
fi

# the kernel cannot tell a made-up disk from a real one, so the mount is named
wrap=()
if command -v bwrap > /dev/null; then
    wrap=(bwrap --dev-bind / / --tmpfs /run/media --)
fi
env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    XDG_RUNTIME_DIR="$scratch/runtime" RYOFILES_AUTOUPDATE=0 \
    RYOFILES_SLOW_MOUNT="$scratch/mnt" \
    SLOW_FLOODS="${SLOW_FLOODS:-60}" SLOW_PRESSES="${SLOW_PRESSES:-5}" \
    SLOW_STEP="${SLOW_STEP:-1}" SLOW_BOUND="${SLOW_BOUND:-1.5}" \
    "${wrap[@]}" timeout "${SLOW_TIMEOUT:-900}" \
    python3 tests/slowdrive.py "$backend" "$scratch/mnt" "$scratch/report.txt" 2>&1 | tee "$scratch/log"
rc=${PIPESTATUS[0]}
if grep -q "FAILED" "$scratch/log"; then
    echo "slow-drive.sh: a folder did not open"
    exit 1
fi
if [[ "$rc" -ne 0 ]]; then
    echo "slow-drive.sh: a press waited longer than the bound"
fi
if [[ -n "${SLOW_KEEP:-}" ]]; then
    mkdir -p "$SLOW_KEEP"
    cp "$scratch/log" "$scratch/report.txt" "$SLOW_KEEP/"
fi
exit "$rc"
