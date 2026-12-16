// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Quickshell entry point: the Ryofiles window. Opens the app with `qs -c ryofiles`.
// Everything visible lives in MainWindow.qml below.

// OB-015: this capability is only for Lithic's startup palette reads. Ryofiles
// runs trusted QML only, has no web view and never reads local files via XHR
// itself. Removing the flag drops the palette to black, so it stays, guarded
// by lib/trusted-qml.test.mjs.
//@ pragma Env QML_XHR_ALLOW_FILE_READ=1
//@ pragma AppId ryofiles

import QtQuick
import Quickshell
import Quickshell.Io
import Lithic
import Ryoku.Ui.Singletons

ShellRoot {
    id: root

    readonly property string configHome: Quickshell.env("XDG_CONFIG_HOME") || (Quickshell.env("HOME") + "/.config")
    readonly property string cacheHome: Quickshell.env("XDG_CACHE_HOME") || (Quickshell.env("HOME") + "/.cache")

    // The look follows the files Lithic resolves it from, the way the Hub does:
    // style, palette, light/dark, contrast, tint and design are the desktop's.
    component PaletteFile: FileView {
        watchChanges: true
        printErrors: false
        onFileChanged: Lithic.reload()
    }

    PaletteFile { path: root.configHome + "/ryoku/shell.json" }
    PaletteFile { path: root.configHome + "/ryoku/theme.json" }
    PaletteFile { path: root.cacheHome + "/ryoku/colors.json" }
    PaletteFile { path: root.configHome + "/ryoku/matugen.json" }

    Component.onCompleted: Quickshell.watchFiles = !Quickshell.shellDir.startsWith(
        (Quickshell.env("XDG_CONFIG_HOME") || Quickshell.env("HOME") + "/.config") + "/quickshell/")

    FloatingWindow {
        id: window
        title: "Ryofiles"
        // Ryotunes 2.0.0: 1280x800 default, 480x560 floor, no hard ceiling.
        implicitWidth: 1280
        implicitHeight: 800
        minimumSize: Qt.size(480, 560)
        onClosed: Qt.quit()

        MainWindow {
            anchors.fill: parent
        }
    }
}
