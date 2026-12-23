// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by keyboard.sh.
import QtQuick
import QtTest
import Quickshell
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 900
        implicitHeight: 650
        MainWindow {
            id: main
            anchors.fill: parent
        }

        TestCase {
            when: main.usingBackend && main.files.length >= 6

            function chosen(names) {
                tryVerify(() => main.selectedPaths.map(path => path.slice(path.lastIndexOf("/") + 1)).join() === names,
                    5000, main.selectedPaths.join());
            }

            function test_keyboard() {
                const root = main.currentPath;
                compare(main.shownFiles.map(file => file.name).join(), "alpha,beta,item 1,item 2,item 10,notes.txt");
                findChild(main, "fileListPane").forceActiveFocus();
                for (const layout of [1, 0, Config.detailsLayout]) {
                    main.chooseLayout(layout);
                    wait(100);
                    main.clearSelection();
                    main.cursorPath = "";
                    keyClick(Qt.Key_Down);
                    chosen("alpha");
                    keyClick(Qt.Key_End);
                    chosen("notes.txt");
                    keyClick(Qt.Key_Home, Qt.ShiftModifier);
                    compare(main.selectedPaths.length, 6);
                    keyClick(Qt.Key_Home);
                    chosen("alpha");
                }
                // typing a name, and the same letter again
                keyClick(Qt.Key_I);
                chosen("item 1");
                keyClick(Qt.Key_I);
                chosen("item 2");
                // into a folder and out of it, which stays selected
                keyClick(Qt.Key_Home);
                keyClick(Qt.Key_Return);
                tryCompare(main, "currentPath", root + "/alpha");
                keyClick(Qt.Key_Backspace);
                tryCompare(main, "currentPath", root);
                chosen("alpha");
                keyClick(Qt.Key_Return);
                tryCompare(main, "currentPath", root + "/alpha");
                main.goBack();
                tryCompare(main, "currentPath", root);
                chosen("alpha");
                keyClick(Qt.Key_Up, Qt.AltModifier);
                tryCompare(main, "currentPath", main.homePath);
                chosen("Documents");
                // keys typed into the location field stay there
                const field = findChild(main, "pathField");
                field.forceActiveFocus();
                keyClick(Qt.Key_Backspace);
                keyClick(Qt.Key_F2);
                wait(100);
                compare(main.currentPath, main.homePath);
                verify(!findChild(main, "operationDialog").visible);
                findChild(main, "fileListPane").forceActiveFocus();
                // a click beside the files keeps the selection
                chosen("Documents");
                mouseClick(findChild(main, "ryofilesSidebar"), 60, 640 - main.panesTop - 60);
                chosen("Documents");
                // a folder that does not open leaves no entry behind
                const before = main.history.join();
                main.navigate(root + "/missing");
                tryVerify(() => main.noticeIsError);
                compare(main.history.join(), before);
                compare(main.history[main.historyIndex], main.currentPath);
                // Recent lists what changed in Home, one row for each period
                main.showRecent("today");
                tryVerify(() => main.searchActive && !main.searchPending);
                const names = main.shownFiles.map(file => file.path.slice(file.path.lastIndexOf("/") + 1));
                verify(names.includes("notes.txt") && !names.includes("item 2"), names.join());
                main.showRecent("7d");
                tryVerify(() => main.shownFiles.some(file => file.path.endsWith("/item 2")));
                verify(!main.shownFiles.some(file => file.path.endsWith("/item 1")));
                console.log("Keyboard passed");
            }
        }
    }
}
