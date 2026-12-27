#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# The places of the side bar, of Home and of the search bar lead to the folders
# this person's system made, whatever their names are (issue 1304).
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
# another disk than the home of the test is on, by its size, if there is one
size() { df -B1 --output=size "$1" | tail -1 | tr -d ' '; }
disk=
for place in /var/tmp /dev/shm "${XDG_RUNTIME_DIR:-/run}"; do
    [[ -w $place && $(size "$place") != "$(size "$scratch")" ]] && disk=$(mktemp -d -p "$place") && break
done
[[ $disk ]] || echo 'places: only one disk here, so whose space Home tells of is not looked at' >&2
trap 'rm -rf -- "$scratch" ${disk:+"$disk"}' EXIT
mkdir -p "$scratch"/{backend,runtime}
chmod 700 "$scratch/runtime"
cp -R quickshell "$scratch/"
cp tests/Case.qml "$scratch/quickshell/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/Places.qml; } > "$scratch/quickshell/shell.qml"
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

# case, language, then where Downloads, Pictures, Documents and Videos are
run() {
    local home="$scratch/$1" config="$scratch/$1/.config" case=$1 language=$2 keys=(DOWNLOAD PICTURES DOCUMENTS VIDEOS) i=0 path
    shift 2
    mkdir -p "$config"/{ryofiles,ryoku} "$home/.cache"
    printf '{"language":"%s"}\n' "$language" > "$config/ryoku/shell.json"
    for path; do
        mkdir -p "$home/$path"
        printf 'words\n' > "$home/$path/new.txt"
        printf 'words\n' > "$home/$path/old.txt"
        touch -d '3 months ago' "$home/$path/old.txt"
        [[ $case == plain ]] || printf 'XDG_%s_DIR="%s"\n' "${keys[i++]}" "$(realpath -s "$home/$path" | sed "s|^$home/|\$HOME/|")" >> "$config/user-dirs.dirs"
    done
    # nearly every start brings back what was open last
    [[ $case != kept ]] || printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' \
        "$home" "$home" > "$config/ryofiles/session.json"
    [[ $case != gone ]] || rm -r -- "${home:?}/$1"
    env -i PATH="$PATH" HOME="$home" LANG=C.UTF-8 CASE="$case" SIZE="$(size "$home")" \
        PLACES="$(for path; do realpath -sm "$home/$path"; done)" \
        XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$config" XDG_CACHE_HOME="$home/.cache" \
        QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
        LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
        timeout 60 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"
    grep -q 'Places passed' "$scratch/log"
}
run plain en Downloads Pictures Documents Videos
run es es Descargas Imágenes Documentos Vídeos
run de de Downloads Bilder Dokumente Videos
run gone es Descargas Imágenes Documentos Vídeos
run kept es Descargas Imágenes Documentos Vídeos
run outside es "$(realpath --relative-to="$scratch/outside" "${disk:-$scratch/disk}")"/{Cosas,Fotos} Documentos Vídeos
