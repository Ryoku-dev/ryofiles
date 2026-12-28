// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by old-names.sh.
import QtQuick
import QtTest
import Quickshell
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 1280
        implicitHeight: 800
        MainWindow {
            id: main
            anchors.fill: parent
        }

        Case {
            when: main.usingBackend && main.shownFiles.length === 3

            readonly property string mark: "\u{E0E00}"
            property var asks
            function here() { return main.shownFiles.map(file => file.name).sort().join(); }
            function until(check, what) { tryVerify(check, 20000, what); }
            function settle() { until(() => main.canUndo && !asks.visible); wait(300); }
            // F2, then the cursor behind the name and before its ending
            function rename(name, keys) {
                main.selectedPaths = main.shownFiles.filter(file => file.name === name).map(file => file.path);
                compare(main.selectedPaths.length, 1);
                wait(60);
                keyClick(Qt.Key_F2);
                until(() => asks.opened);
                keyClick(Qt.Key_Right);
                for (const key of keys) keyClick(key);
            }

            function test_old_names() {
                asks = findChild(main, "operationDialog");
                main.Window.window.requestActivate();
                until(() => main.Window.window.active, "the window is not active");
                wait(400);
                compare(here(), ["caf\u00e9.txt", "caf\u00e9" + mark + ".txt", "dos\u00e9" + mark].sort().join());

                // 1. A letter more, and Undo gives the same bytes back.
                rename("caf\u00e9" + mark + ".txt", ["s"]);
                if (Quickshell.env("SHOT")) { grabImage(main).save(Quickshell.env("SHOT")); }
                keyClick(Qt.Key_Return);
                until(() => here().includes("caf\u00e9" + mark + "s.txt"), here() + main.notice);
                settle();
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                until(() => here().includes("caf\u00e9" + mark + ".txt"), here() + main.notice);
                rename("caf\u00e9" + mark + ".txt", ["s"]);
                keyClick(Qt.Key_Return);
                until(() => here().includes("caf\u00e9" + mark + "s.txt"), here() + main.notice);
                settle();

                // 2. It opens, and what lies in it is there.
                main.selectedPaths = main.shownFiles.filter(file => file.kind === "dir").map(file => file.path);
                wait(60);
                keyClick(Qt.Key_Return);
                until(() => here() === "inside.txt", here() + main.notice);
                keyClick(Qt.Key_Up, Qt.AltModifier);
                until(() => main.shownFiles.length === 3, here());

                // 3. Without its letter nothing of it stays.
                rename("dos\u00e9" + mark, [Qt.Key_Backspace, Qt.Key_Backspace]);
                keyClick(Qt.Key_Return);
                until(() => here().includes("dos") && !here().includes("dos\u00e9"), here() + main.notice);
                console.log("OldNames passed");
                Backend.quit();
            }
        }
    }
}
