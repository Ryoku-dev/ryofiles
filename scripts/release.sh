#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Bump the single version source for a release. Pushing the resulting commit
# makes .github/workflows/release.yml build and publish the tarball.
#
#   ./scripts/release.sh 0.36.0
#   ./scripts/release.sh 0.36.0 --push
#
# Without --push the files change and the commands to commit are printed; the
# script never commits or pushes on its own.
set -euo pipefail

script="$(readlink -f -- "$0")"
root="$(cd "$(dirname "$script")/.." && pwd)"
push=0

if [ $# -eq 0 ]; then
    echo "usage: $0 VERSION [--push]" >&2
    exit 2
fi
version="$1"
shift
while [ $# -gt 0 ]; do
    case "$1" in
        --push) push=1; shift ;;
        *) echo "usage: $0 VERSION [--push]" >&2; exit 2 ;;
    esac
done

if ! [[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "version must be MAJOR.MINOR.PATCH, got: $version" >&2
    exit 1
fi

current="$(tr -d '[:space:]' < "$root/VERSION")"
if [ "$version" = "$current" ]; then
    echo "VERSION already reads $version" >&2
    exit 1
fi
if [ "$(printf '%s\n%s\n' "$current" "$version" | sort -V | tail -n 1)" != "$version" ]; then
    echo "refusing to go backwards from $current to $version" >&2
    exit 1
fi

if [ -n "$(git -C "$root" status --porcelain)" ]; then
    echo "the worktree has changes; commit or stash them before a release bump" >&2
    exit 1
fi

printf '%s\n' "$version" > "$root/VERSION"
sed -i "s/readonly property string version: \"[0-9][0-9.]*\"/readonly property string version: \"$version\"/" \
    "$root/quickshell/Singletons/Config.qml"
node "$root/quickshell/lib/version.test.mjs"

echo "Ryofiles $current -> $version."
echo "On a NixOS install, ./install.sh rebuilds the flake package."
echo "Commit and push to publish:"
echo "  git add VERSION quickshell/Singletons/Config.qml CHANGELOG.md"
echo "  git commit -m \"[release] ryofiles: bump to $version\""
echo "  git push"

if [ "$push" -eq 1 ]; then
    git -C "$root" add VERSION quickshell/Singletons/Config.qml CHANGELOG.md
    git -C "$root" commit -m "[release] ryofiles: bump to $version"
    git -C "$root" push
fi
