// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by slow-trash.sh.
import QtQuick
import QtTest
import Quickshell
import "Singletons"
import "lib/protocol.js" as Protocol

ShellRoot {
    FloatingWindow {
        implicitWidth: 900
        implicitHeight: 650
        MainWindow {
            id: main
            anchors.fill: parent
        }

        TestCase {
            when: main.usingBackend && main.files.length >= 2

            function test_a_slow_trash() {
                const docs = main.currentPath;
                main.navigate(Protocol.trashLocation);
                compare(main.opening, "", "a quick place is opened without a word");
                tryCompare(main, "opening", Protocol.trashLocation, 1000);
                compare(main.selectionStatus, "Opening Trash...");
                compare(main.currentPath, docs);
                compare(main.shownFiles.length, 2, "the open folder stays");

                main.navigate(docs + "/sub");
                tryCompare(main, "currentPath", docs + "/sub", 1000);
                compare(main.opening, "");
                wait(2500);
                compare(main.currentPath, docs + "/sub", "a late Trash does not take the place of what was opened since");

                main.navigate(Protocol.trashLocation);
                tryCompare(main, "opening", Protocol.trashLocation, 1000);
                tryCompare(main, "currentPath", Protocol.trashLocation, 4000);
                compare(main.opening, "");
                compare(main.shownFiles.map(file => file.name).join(), "old.txt");
                main.navigate(docs + "/none");
                tryCompare(main, "noticeIsError", true);
                wait(400);
                compare(main.opening, "", "a place that cannot be opened is no longer waited for");
                console.log("SlowTrash passed");
                Qt.quit();
            }
        }
    }
}
