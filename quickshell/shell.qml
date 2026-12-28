// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Quickshell entry point: the Ryofiles window. Opens the app with `qs -c ryofiles`.
// Everything visible lives in MainWindow.qml below.

// OB-015: this capability is only for Lithic's startup palette reads. Ryofiles
// runs trusted QML only, has no web view and never reads local files via XHR
// itself. Removing the flag drops the palette to black, so it stays, guarded
// by lib/trusted-qml.test.mjs.
//@ pragma Env QML_XHR_ALLOW_FILE_READ=1
// words on turned tiles have no coloured edges
//@ pragma Env QSG_DISTANCEFIELD_ANTIALIASING=gray
//@ pragma AppId ryofiles

import QtQuick
import Quickshell
import Quickshell.Io
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/update.js" as Update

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

    // The backend and the icon index are processes of their own. Naming them here
    // starts both while the app compiles, so the first listing finds them ready.
    readonly property var warm: [Backend, Icons]

    // a second launch hands its folder to this window
    IpcHandler {
        target: "files"
        // a closed window that lets a job end can show nothing: the launcher waits for it
        function open(path: string): string {
            if (Backend.quitting) return "leaving";
            if (stage.main) stage.main.openFromOutside(path);
            return "";
        }
        // where the person is, for `ryofiles ask context`; "" until the window is up
        function context(): string { return stage.main ? JSON.stringify(Object.assign(stage.main.askContext(), { window: Backend.windowToken })) : ""; }
    }

    Component.onCompleted: Quickshell.watchFiles = Update.reloads(Quickshell.shellDir, root.configHome)

    FloatingWindow {
        id: window
        title: "Ryofiles"
        // Ryotunes 2.0.0: 1280x800 default, 480x560 floor, no hard ceiling.
        implicitWidth: 1280
        implicitHeight: 800
        minimumSize: Qt.size(480, 560)
        onClosed: Backend.quit()

        color: Tone.side

        // The window opens on its first frame, in the desktop's own colour, and the
        // app fills it. Its files compile off this thread while that frame is drawn.
        // That begins when all the rest here is made: a type that is still wanted then
        // would wait in line behind the whole app, and the window with it.
        property Component app: null
        property bool shown: false
        Component.onCompleted: window.app = Qt.createComponent("MainWindow.qml", Component.Asynchronous)

        Item {
            id: stage
            property var main: null
            anchors.fill: parent
            // The window has its own X, so it asks for no other frame before it
            // shows, or a desktop that frames floating windows puts a second beside it.
            // niri has no frames, and fills a window that wants none with its border.
            Binding {
                target: stage.Window.window
                when: target !== null && !Quickshell.env("NIRI_SOCKET")
                property: "flags"
                value: Qt.Window | Qt.FramelessWindowHint
            }
            Connections {
                target: stage.Window.window
                enabled: !window.shown
                function onFrameSwapped() { window.shown = true; }
            }
            Loader {
                anchors.fill: parent
                active: window.shown && window.app !== null && window.app.status !== Component.Loading
                sourceComponent: window.app
                onLoaded: {
                    stage.main = item;
                    item.forceActiveFocus();
                }
                readonly property bool broken: window.app !== null && window.app.status === Component.Error
                onBrokenChanged: if (broken) console.error(window.app.errorString())
            }
        }
    }
}
