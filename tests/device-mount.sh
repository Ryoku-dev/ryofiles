#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Exercise device mount and safe eject end-to-end against the real QML window
# and backend, with pinned fake lsblk and udisksctl helpers.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config,cache,runtime,home/Documents,media/USB,tools}
chmod 700 "$scratch/runtime"
mkdir -p "$scratch/config/ryofiles"
printf '{"version":1,"activeTabId":1,"tabs":[{"id":1,"path":"%s","history":["%s"],"historyIndex":0}]}\n' "$scratch/home/Documents" "$scratch/home/Documents" > "$scratch/config/ryofiles/session.json"
echo unmounted > "$scratch/state"
echo one > "$scratch/serial"
echo 8G > "$scratch/size"

cat > "$scratch/tools/lsblk" << EOF
#!/bin/sh
{
state=\$(cat "$scratch/state" 2>/dev/null || echo unmounted)
case "\$state" in
  mounted)
    cat <<'JSON'
{"blockdevices":[{"name":"sdb","type":"disk","rm":true,"hotplug":true,"serial":"SERIAL","fstype":null,"children":[{"name":"sdb1","label":"USB","type":"part","fstype":"vfat","mountpoint":"$scratch/media/USB","size":"8G"}]}]}
JSON
    ;;
  ejected)
    echo '{"blockdevices":[]}'
    ;;
  *)
    cat <<'JSON'
{"blockdevices":[{"name":"sdb","type":"disk","rm":true,"hotplug":true,"serial":"SERIAL","fstype":null,"children":[{"name":"sdb1","label":"USB","type":"part","fstype":"vfat","mountpoint":null,"size":"8G"}]}]}
JSON
    ;;
esac
} | sed "s/SERIAL/\$(cat "$scratch/serial")/; s/8G/\$(cat "$scratch/size")/"
EOF
cat > "$scratch/tools/udisksctl" << EOF
#!/bin/sh
echo "\$@" >> "$scratch/udisks.log"
case "\$1" in
  mount) echo mounted > "$scratch/state" ;;
  unmount) echo unmounted > "$scratch/state" ;;
  power-off) echo ejected > "$scratch/state" ;;
esac
exit 0
EOF
chmod 755 "$scratch/tools/lsblk" "$scratch/tools/udisksctl"

cp -R quickshell "$scratch/"
{ grep '^//@ pragma' quickshell/shell.qml; cat tests/DeviceMount.qml; } > "$scratch/quickshell/shell.qml"
cp tests/Case.qml "$scratch/quickshell/"
(cd backend && go build \
    -ldflags "${RYOFILES_LDFLAGS:-} -X main.lsblkBin=$scratch/tools/lsblk -X main.udisksctlBin=$scratch/tools/udisksctl" \
    -o "$scratch/backend/ryofiles-backend" .)

env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    DEVICE_MOUNT_PATH="$scratch/media/USB" DEVICE_SERIAL="$scratch/serial" \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 45 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'DeviceMount passed' "$scratch/log"
grep -q '^mount --block-device /dev/sdb1 --no-user-interaction$' "$scratch/udisks.log"
grep -q '^unmount --block-device /dev/sdb1 --no-user-interaction$' "$scratch/udisks.log"
# once: the other stick, which came while the question was open, was left alone
[[ $(grep -c '^power-off --block-device /dev/sdb --no-user-interaction$' "$scratch/udisks.log") == 1 ]]
