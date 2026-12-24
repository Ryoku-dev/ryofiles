// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by space.sh.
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

        TestCase {
            when: main.usingBackend && main.shownFiles.length === 4

            property var pane
            property var map
            property var list
            property var asks
            readonly property string home: Quickshell.env("HOME")
            function part(name) { return findChild(pane, name); }
            function names() { return list.model.map(row => row.part ? row.part.name : row.file ? row.file.name : "#" + row.group.files.length).join(); }
            function field(name) { return map.front.cells.find(cell => cell.top && cell.name === name); }
            function press(name) {
                const at = field(name);
                verify(at, name);
                mouseMove(map, at.x + at.w / 2, at.y + at.h / 2);
                mouseClick(map, at.x + at.w / 2, at.y + at.h / 2);
            }
            function settle(path, size) {
                tryVerify(() => pane.path === path && !pane.counting && pane.size === size && !map.turning, 5000,
                    path + " " + size + " is " + pane.path + " " + pane.size + " " + pane.problem);
                wait(200);
            }
            function row(name) {
                list.forceLayout();
                const index = list.model.findIndex(row => (row.part || row.file || { name: "" }).name === name);
                list.positionViewAtIndex(index, ListView.Contain);
                return list.itemAtIndex(index);
            }
            function agree() {
                tryCompare(asks, "opened", true);
                wait(100);
                keyClick(Qt.Key_Return);
                tryVerify(() => !asks.visible);
            }

            function test_space() {
                pane = findChild(main, "spacePane");
                map = part("spaceMap");
                list = part("spaceList");
                asks = findChild(main, "operationDialog");
                const tabs = part("spaceTabs"), menu = findChild(main, "fileMenu"), all = 7900006;
                main.Window.window.requestActivate();
                tryCompare(main.Window.window, "active", true);
                wait(400);

                // The tab says how many files there are, also when the hidden ones do
                // not fit in beside them.
                const sheet = findChild(main, "stage").front, told = findChild(sheet, "folderCount");
                compare(told.text, "4 items    1 hidden");
                sheet.count = "4 items    a good many more are hidden";
                compare(told.text, "4 items");
                verify(told.visible);
                sheet.count = main.statusText;

                // 1. Everything in the open folder, the hidden too, and the fields are
                // as large as their share.
                keyClick(Qt.Key_M, Qt.ControlModifier);
                settle(home + "/A", all);
                compare(names(), "Films,Backup,.hidden,notes.txt,Empty");
                compare(pane.told.files, 5);
                const films = field("Films"), backup = field("Backup");
                verify(Math.abs(films.w * films.h / (backup.w * backup.h) - 1.5) < 0.1);
                compare(films.group, "media");
                verify(!field("notes.txt"), "too small to press");
                verify(map.front.cells.some(cell => !cell.top && cell.name === "film.mkv"));
                mouseMove(map, films.x + 30, films.y + 30);
                tryVerify(() => part("spaceSays").text.startsWith("Films") && row("Films").lit);

                // 2. A press goes into a folder, at once with what is known of it, and
                // the way leads back.
                press("Films");
                verify(pane.path === home + "/A/Films" && pane.told.early && names() === "film.mkv,Old");
                settle(home + "/A/Films", 4500000);
                mouseClick(findChild(pane, "way-A"));
                settle(home + "/A", all);
                compare(names(), "Films,Backup,.hidden,notes.txt,Empty");

                // 3. The keys do the same in the list, and Delete does not reach the
                // files beside it.
                pane.enter();
                verify(row("Films").activeFocus);
                keyClick(Qt.Key_Return);
                settle(home + "/A/Films", 4500000);
                tryVerify(() => row("film.mkv").activeFocus);
                keyClick(Qt.Key_Backspace);
                settle(home + "/A", all);
                tryVerify(() => row("Films").activeFocus);

                // 4. A file is shown in its folder beside the map.
                tabs.currentIndex = 1;
                compare(names(), "again.mkv,film.mkv,short.mkv,cache.bin,notes.txt");
                mouseClick(row("short.mkv"), 100, 20);
                tryVerify(() => main.currentPath === home + "/A/Films/Old" && main.selectedPaths.join() === home + "/A/Films/Old/short.mkv");
                compare(main.drawer, "space");

                // 5. Into the Trash with a question, and both the map and Undo know.
                pane.enter();
                row("short.mkv").forceActiveFocus(Qt.TabFocusReason);
                keyClick(Qt.Key_Delete);
                agree();
                settle(home + "/A", all - 1500000);
                verify(!names().includes("short.mkv") && main.noticeUndo);
                main.undo();
                settle(home + "/A", all);

                // 6. Files with one content are found by it, and the oldest stays.
                tabs.currentIndex = 2;
                compare(names(), "");
                mouseClick(part("lookForCopies"));
                tryVerify(() => names() === "#2,film.mkv,again.mkv", 5000, names());
                mouseClick(findChild(list.itemAtIndex(0), "keepOne"));
                agree();
                settle(home + "/A", all - 3000000);
                mouseClick(part("lookForCopies"));
                tryVerify(() => pane.copies !== null && pane.copies.groups.length === 0);
                main.undo();
                settle(home + "/A", all);

                // 7. The other doors: the menu of a folder, and an empty one says so.
                main.navigate(home + "/A");
                tryVerify(() => main.shownFiles.length === 4);
                wait(300);
                main.showContextMenu(home + "/A/Empty", main, 300, 300);
                menu.trigger(menu.items.findIndex(item => item.action === "space"));
                settle(home + "/A/Empty", 0);
                compare(names(), "");
                mouseClick(part("spaceOpen"));
                tryCompare(main, "currentPath", home + "/A/Empty");
                keyClick(Qt.Key_Escape);
                tryVerify(() => main.drawer === "" && !pane.visible);

                console.info("Space passed");
                Qt.quit();
            }
        }
    }
}
