// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by seen.sh.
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
            when: main.usingBackend && main.files.length === 5
            function part(name) { return findChild(main, name); }
            function pick(start) {
                const file = main.shownFiles.find(file => file.name.startsWith(start));
                main.pickFile(file.path, Qt.NoModifier);
                return file;
            }
            function step(name) { console.info("Seen: " + name); }
            function test_seen() {
                step("a long name stays inside Rename");
                pick("The minutes");
                main.startRename([main.selectedPath]);
                const asks = part("operationDialog"), says = findChild(asks.contentItem, "operationLabel");
                tryCompare(asks, "opened", true);
                verify(says.visible && says.text.includes("final version 3") && !says.truncated, says.text);
                verify(says.width <= asks.width && says.contentWidth <= says.width, says.contentWidth + " in " + says.width);
                asks.close();
                tryCompare(asks, "visible", false);

                step("a file no picture can be made of shows its kind");
                pick("broken");
                const pane = part("previewPane");
                tryVerify(() => pane.refused, 5000, "the backend has no picture of it");
                tryVerify(() => findChild(pane, "kindSign") && findChild(pane, "kindSign").visible, 2000, "an empty plate");
                main.chooseView(Config.detailsLayout);
                tryVerify(() => {
                    const row = main.activeListing.rows.itemAtIndex(main.shownFiles.findIndex(file => file.name === "song.mp3"));
                    const sign = row && findChild(row, "kindSign");
                    return sign && sign.visible;
                }, 3000, "a sound has no sign in the details");
                main.chooseView(Config.tilesLayout);

                console.log("Seen passed");
                Qt.quit();
            }
        }
    }
}
