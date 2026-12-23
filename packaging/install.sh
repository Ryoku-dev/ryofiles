#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Install a Ryofiles release tarball for the current user. Run this from the
# unpacked archive:
#
#   tar xf ryofiles-0.13.0-x86_64.tar.gz
#   cd ryofiles-0.13.0
#   ./install.sh
#
# Everything lives under ~/.local/share/ryofiles, with a launcher symlink in
# ~/.local/bin and a desktop entry beside the other apps. Re-running this on
# a newer tarball replaces the tree the same way the in-app updater does.
set -euo pipefail

if [[ $# -gt 1 || ( $# -eq 1 && $1 != --adaptive-icon ) ]]; then
    echo "usage: ./install.sh [--adaptive-icon]" >&2
    exit 2
fi

here="$(cd "$(dirname "$(readlink -f -- "$0")")" && pwd)"
version_file="$here/share/ryofiles/VERSION"
if [ ! -x "$here/bin/ryofiles" ] || [ ! -f "$version_file" ]; then
    echo "install.sh must run from the unpacked Ryofiles release directory." >&2
    exit 1
fi
version="$(tr -d '[:space:]' < "$version_file")"

# The XDG spec says a relative XDG_DATA_HOME is invalid; use the default
# instead of writing into the current directory.
case "${XDG_DATA_HOME:-}" in
    /*) data="$XDG_DATA_HOME" ;;
    *) data="$HOME/.local/share" ;;
esac
target="$data/ryofiles"
stage="$data/.ryofiles-install.$$"
backup="$data/.ryofiles-old.$$"

cleanup() {
    rm -rf -- "$stage"
}
trap cleanup EXIT

install -d "$data" "$stage"
cp -a "$here/bin" "$here/share" "$stage/"
if [ ! -x "$stage/bin/ryofiles" ] || [ ! -f "$stage/share/ryofiles/VERSION" ]; then
    echo "The release directory is incomplete; nothing was installed." >&2
    exit 1
fi
for asset in "$stage"/share/icons/hicolor/256x256/apps/ryofiles.png \
             "$stage"/share/icons/hicolor/scalable/apps/ryofiles-ink-{lithic,material,adwaita,fluent}.svg \
             "$stage"/share/ryofiles/icons/{install.sh,ryofiles-icon,ryofiles-icon.path,ryofiles-icon.service}; do
    if [[ ! -f $asset || -L $asset || ! -s $asset ]]; then
        echo "The release is missing Ryofiles icon files. Nothing was installed." >&2
        exit 1
    fi
done
if [[ ! -x $stage/share/ryofiles/icons/install.sh || ! -x $stage/share/ryofiles/icons/ryofiles-icon ]]; then
    echo "The Ryofiles icon installer is not executable. Nothing was installed." >&2
    exit 1
fi

# Two renames leave the previous tree whole until the new one is in place.
# A running copy keeps its open files, exactly like the in-app swap.
if [ -e "$target" ] || [ -L "$target" ]; then
    mv -- "$target" "$backup"
fi
if ! mv -- "$stage" "$target"; then
    if [ -e "$backup" ]; then
        mv -- "$backup" "$target"
    fi
    echo "Could not move the new tree into $target; the previous copy is unchanged." >&2
    exit 1
fi
rm -rf -- "$backup"

bindir="$HOME/.local/bin"
install -d "$bindir"
ln -sfn "$target/bin/ryofiles" "$bindir/ryofiles"

apps="$data/applications"
install -d "$apps"
cat > "$apps/ryofiles.desktop" <<EOF
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

[Desktop Entry]
Type=Application
Name=Ryofiles
GenericName=File Manager
Comment=Browse files and places in the Ryoku style
Exec="$bindir/ryofiles" %F
MimeType=inode/directory;
Terminal=false
Icon=ryofiles
Categories=Utility;FileManager;System;
Keywords=file;manager;browser;files;folders;ryoku;
EOF
chmod 644 "$apps/ryofiles.desktop"

install -Dm644 "$here/share/icons/hicolor/256x256/apps/ryofiles.png" \
    "$data/icons/hicolor/256x256/apps/ryofiles.png"
"$target/share/ryofiles/icons/install.sh" "$target/share/icons/hicolor/scalable/apps" "$@"

if command -v update-desktop-database >/dev/null 2>&1; then
    update-desktop-database "$apps" >/dev/null 2>&1 || true
fi

echo "Installed Ryofiles $version in $target."
echo "Open your app menu and search for Ryofiles."
case ":$PATH:" in
    *":$bindir:"*) ;;
    *) echo "Add $bindir to your PATH to run ryofiles from a terminal." ;;
esac
