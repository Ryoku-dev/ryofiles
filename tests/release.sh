#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Exercise --push against a disposable local remote only.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch="$(mktemp -d)"
trap 'rm -rf -- "$scratch"' EXIT
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR
export GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null GIT_ALLOW_PROTOCOL=file
git init -q --bare -b unstable "$scratch/remote.git"
git init -q -b main "$scratch/work"
cp --parents scripts/release.sh quickshell/lib/version.test.mjs "$scratch/work"
cd "$scratch/work"
git config user.name "Release test"
git config user.email "test@example.invalid"
git remote add origin "$scratch/remote.git"
mkdir -p quickshell/Singletons
echo 0.1.0 > VERSION
echo 'readonly property string version: "0.1.0"' > quickshell/Singletons/Config.qml
touch CHANGELOG.md
git add .
git commit -qm "Start release test"
git branch unstable
git push -q origin main unstable
initial="$(git rev-parse HEAD)"

reject() {
    if ./scripts/release.sh "$@" >"$scratch/log" 2>&1; then
        echo "Unexpected success for $*" >&2
        exit 1
    fi
    test -z "$(git status --porcelain)"
}

reject 0.1.1 --push
git switch -q --detach
reject 0.1.1 --push
git switch -q unstable
reject 0.1.0
reject 0.0.9
reject 0.01.1
reject 0.1.1234567890
reject 0.1.1-alpha
./scripts/release.sh 0.1.1 > "$scratch/plan"
grep -Fq 'git switch -c release/v0.1.1' "$scratch/plan"
test "$(git branch --show-current)" = unstable
test "$(git rev-parse HEAD)" = "$initial"
git restore -- VERSION quickshell/Singletons/Config.qml
./scripts/release.sh 0.1.1 --push
test "$(git branch --show-current)" = release/v0.1.1
test "$(git show origin/release/v0.1.1:VERSION)" = 0.1.1
git switch -q -c fix/example
./scripts/release.sh 0.1.2 --push
test "$(git show origin/fix/example:VERSION)" = 0.1.2
for ref in main unstable origin/main origin/unstable; do
    test "$(git rev-parse "$ref")" = "$initial"
done
test -z "$(git -C "$scratch/remote.git" tag)"
