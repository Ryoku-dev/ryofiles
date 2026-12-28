#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

# Launch the shipped shell.qml. The window opens before the app is built, so a
# fault in that hand-over would leave a blank window no other test looks at. Nor may
# the window wait until the whole app is compiled.
set -Eeuo pipefail
# a failing line says which one it was; 124 means the time ran out
trap 'code=$?; echo "FAILED at $0:$LINENO, exit $code: $BASH_COMMAND" >&2' ERR
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch"/{backend,config,cache,runtime,home}
chmod 700 "$scratch/runtime"
printf alpha > "$scratch/home/alpha.txt"
cp -R quickshell "$scratch/"
# the shipped file, with a probe added before its last brace
sed '$d' quickshell/shell.qml > "$scratch/quickshell/shell.qml"
cat >> "$scratch/quickshell/shell.qml" <<'E'
    property bool early: false
    property bool framed: true
    Connections {
        target: window
        // the frame that lets the app in
        function onShownChanged() {
            early = window.app !== null && window.app.status === Component.Loading;
            framed = (stage.Window.window.flags & Qt.FramelessWindowHint) === 0;
        }
    }
    Timer {
        interval: 100
        repeat: true
        running: true
        function app(item) {
            if (item.usingBackend !== undefined && item.shownFiles !== undefined) return item;
            for (const child of item.children) { const hit = app(child); if (hit) return hit; }
            return null;
        }
        onTriggered: {
            const main = app(window.contentItem);
            if (!main || !main.shownFiles.length) return;
            if (!early) { console.log("Launch waited for the app with an empty screen"); Qt.quit(); return; }
            if (framed) { console.log("Launch asked the desktop for a frame, with a second X"); Qt.quit(); return; }
            if (main.settingsWindow !== null) { console.log("Launch built Settings"); Qt.quit(); return; }
            if (main.devices.some(device => !device.device)) { console.log("Launch drew a made-up drive"); Qt.quit(); return; }
            console.log("Launch passed");
            Qt.quit();
        }
    }
}
E
(cd backend && go build -ldflags "${RYOFILES_LDFLAGS:-}" -o "$scratch/backend/ryofiles-backend" .)

env -i PATH="$PATH" HOME="$scratch/home" LANG=C.UTF-8 \
    XDG_RUNTIME_DIR="$scratch/runtime" XDG_CONFIG_HOME="$scratch/config" XDG_CACHE_HOME="$scratch/cache" \
    QT_QPA_PLATFORM=offscreen QT_QUICK_BACKEND=software RYOFILES_AUTOUPDATE=0 \
    LITHIC_DESIGN="${LITHIC_DESIGN:-lithic}" LITHIC_MODE="${LITHIC_MODE:-dark}" \
    timeout 20 "${RYOKU_QS:-qs}" -p "$scratch/quickshell" 2>&1 | tee "$scratch/log"

grep -q 'Launch passed' "$scratch/log"
