#!/bin/sh
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only
set -eu
dir=$(mktemp -d)
trap 'rm -f "$dir/user-dirs.dirs"; rmdir "$dir"' EXIT
cat > "$dir/user-dirs.dirs" <<'DIRS'
XDG_DOWNLOAD_DIR="$HOME/Descargas con %20 ñ"
XDG_DOCUMENTS_DIR="$HOME/Documentos"
XDG_VIDEOS_DIR="$HOME/Vídeos"
XDG_PICTURES_DIR="$HOME/Imágenes"
DIRS
XDG_CONFIG_HOME="$dir" QT_QPA_PLATFORM=offscreen qml6 "$(dirname "$0")/UserDirs.qml"
