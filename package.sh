#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Build a relocatable Ryofiles package tree. The default run stages a DESTDIR
# tree under dist/ so nothing is written outside the checkout:
#
#   ./package.sh
#   ./package.sh --destdir "$pkgdir" --prefix /usr
#
# The tree holds the launcher, lock helper, QML, backend, desktop entry,
# icon and license. The target machine needs no Go or Node toolchain.
set -euo pipefail

script="$(readlink -f -- "$0")"
here="$(cd "$(dirname "$script")" && pwd)"
prefix=/usr
destdir=""

while [ $# -gt 0 ]; do
    case "$1" in
        --prefix)
            prefix="${2:?--prefix needs a value}"
            shift 2
            ;;
        --destdir)
            destdir="${2:?--destdir needs a value}"
            shift 2
            ;;
        *)
            echo "usage: $0 [--prefix /usr] [--destdir DIR]" >&2
            exit 2
            ;;
    esac
done

version="$(tr -d '[:space:]' < "$here/VERSION")"
if [ -z "$destdir" ]; then
    destdir="$here/dist/ryofiles-$version"
fi
out="$destdir$prefix"

command -v go >/dev/null 2>&1 || {
    echo "go is missing from PATH; it is needed to build Ryofiles." >&2
    exit 1
}

build="$(mktemp -d)"
trap 'rm -rf "$build"' EXIT

build_args=(-trimpath)
if [ -n "${RYOFILES_LDFLAGS:-}" ]; then
    build_args+=(-ldflags "$RYOFILES_LDFLAGS")
fi

echo "Building the backend..."
(cd "$here/backend" && go build "${build_args[@]}" -o "$build/ryofiles-backend" .)

echo "Staging Ryofiles $version..."
install -d "$out/bin" \
    "$out/share/ryofiles/backend" \
    "$out/share/applications" \
    "$out/share/icons/hicolor/256x256/apps"

install -m755 "$here/ryoku-ryofiles-lock" "$out/bin/ryoku-ryofiles-lock"
install -m755 "$build/ryofiles-backend" "$out/share/ryofiles/backend/ryofiles-backend"
rm -rf "$out/share/ryofiles/quickshell"
cp -a "$here/quickshell" "$out/share/ryofiles/quickshell"
sed "s|/usr/share/ryofiles|$prefix/share/ryofiles|g" \
    "$here/ryofiles.desktop" > "$out/share/applications/ryofiles.desktop"
chmod 644 "$out/share/applications/ryofiles.desktop"
install -m644 "$here/assets/ryofiles.png" \
    "$out/share/icons/hicolor/256x256/apps/ryofiles.png"
licenses="$out/share/licenses/ryofiles"
install -Dm644 -t "$licenses" "$here/LICENSE" "$here/NOTICE"
install -m644 "$here/third_party/go/LICENSE" "$licenses/LICENSE-Go"
ln -sfn ../licenses/ryofiles/LICENSE "$out/share/ryofiles/LICENSE"

cat > "$out/bin/ryofiles" <<'LAUNCHER'
#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Ryofiles launcher for a terminal in a packaged install. Updates come from
# the package manager, so the checkout updater stays off.
set -euo pipefail
here="$(cd "$(dirname "$(readlink -f -- "$0")")/.." && pwd)"
qs_bin="${RYOKU_QS:-/usr/bin/qs}"
if [ ! -x "$qs_bin" ]; then
    echo "ryofiles: quickshell is missing at $qs_bin" >&2
    exit 1
fi
export RYOFILES_AUTOUPDATE=0
exec "$here/bin/ryoku-ryofiles-lock" "$qs_bin" -p "$here/share/ryofiles/quickshell"
LAUNCHER
chmod 755 "$out/bin/ryofiles"

echo "Staged Ryofiles $version under $out."
echo "Install the tree under $prefix, or run $out/bin/ryofiles from here."
