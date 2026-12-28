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

        Case {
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

                // The open folder is read again while the next place is on its way: it
                // shows what is new, and the press still leads where it was meant to.
                main.navigate(docs);
                tryCompare(main, "currentPath", docs);
                main.navigate(Protocol.trashLocation);
                let made = false;
                Backend.operation("createFile", { path: docs, name: "new.txt" }, ok => { made = ok; });
                tryVerify(() => made);
                main.refreshListing();
                tryVerify(() => main.files.some(file => file.name === "new.txt"), 1500);
                compare(main.currentPath, docs);
                tryCompare(main, "currentPath", Protocol.trashLocation, 4000);
                compare(main.history[main.historyIndex], Protocol.trashLocation);
                // but a step back calls it off
                main.navigate(docs);
                tryCompare(main, "currentPath", docs);
                main.navigate(Protocol.trashLocation);
                main.goBack();
                wait(2500);
                compare(main.currentPath, docs);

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
