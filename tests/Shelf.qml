// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by shelf.sh.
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
            when: main.usingBackend && main.shownFiles.length === 3

            property var pane
            property var list
            property var bar
            readonly property string home: Quickshell.env("HOME")
            function named() { return Config.shelf.map(path => path.slice(home.length + 1)).join(); }
            function go(folder, count) {
                main.navigate(home + "/" + folder);
                tryVerify(() => main.currentPath === home + "/" + folder && main.shownFiles.length === count, 5000, folder);
                wait(400);
            }
            function tile(name) { return main.activeListing.itemAtIndex(main.shownFiles.findIndex(file => file.name === name)); }
            function row(name) {
                tryVerify(() => list.count > 0);
                const at = pane.rows.findIndex(row => row.name === name);
                verify(at >= 0, name);
                return list.itemAtIndex(at);
            }
            // from the middle of one to the middle of the other
            function drag(from, to) {
                mousePress(from, 30, 25);
                mouseMove(from, 50, 35, 20);
                mouseMove(from, 70, 45, 20);
                mouseMove(to, to.width / 2, to.height / 2, 30);
                mouseMove(to, to.width / 2 + 3, to.height / 2, 30);
            }

            function test_shelf() {
                pane = findChild(main, "shelfPane");
                list = findChild(main, "shelfList");
                bar = findChild(main, "searchBar");
                const chip = findChild(main, "shelfChip"), side = findChild(main, "sidePane");
                main.Window.window.requestActivate();
                tryCompare(main.Window.window, "active", true);
                wait(400);
                verify(!chip.visible);

                // 1. Two from one folder by the key, one from another by the hand.
                main.pickFile(home + "/A/a.txt", Qt.NoModifier);
                main.pickFile(home + "/A/one.txt", Qt.ControlModifier);
                keyClick(Qt.Key_B, Qt.ControlModifier);
                compare(named(), "A/a.txt,A/one.txt");
                verify(chip.visible);
                go("B", 1);
                drag(tile("b.txt"), bar);
                verify(bar.offers);
                tryCompare(findChild(bar, "shelfOffer"), "opacity", 1);
                mouseRelease(bar, bar.width / 2 + 3, bar.height / 2);
                compare(named(), "A/a.txt,A/one.txt,B/b.txt");
                // nothing has moved
                verify(main.shownFiles.length === 1 && !main.noticeIsError);

                // 2. It opens in the place of the panel and moves nothing.
                const wide = side.width;
                mouseClick(chip);
                tryVerify(() => pane.shown && pane.opacity === 1 && pane.came === 1);
                compare(side.width, wide);
                compare(pane.rows.map(row => row.name + row.kind).join(), "a.txttext,one.txttext,b.txttext");

                // 3. All of them are put down at once, and one Undo takes them back.
                go("C", 0);
                mouseClick(findChild(pane, "shelfMove"));
                tryVerify(() => main.shownFiles.length === 3, 5000, main.notice);
                tryVerify(() => Config.shelf.length === 0 && main.drawer === "");
                verify(!chip.visible);
                tryVerify(() => main.canUndo);
                main.undo();
                tryVerify(() => main.shownFiles.length === 0 && !main.undoBusy, 5000, main.notice);

                // 4. A new name is followed, a copy leaves them on the shelf.
                main.shelve([home + "/A/a.txt", home + "/B/b.txt"]);
                main.runOperations("rename", [{ path: home + "/A/a.txt", name: "c.txt" }], "");
                tryVerify(() => named() === "A/c.txt,B/b.txt", 5000, named());
                mouseClick(chip);
                tryVerify(() => pane.shown && pane.opacity === 1 && pane.came === 1);
                tryVerify(() => pane.rows.length === 2 && !pane.rows.some(row => row.missing));
                mouseClick(findChild(pane, "shelfCopy"));
                tryVerify(() => main.shownFiles.length === 2, 5000, main.notice);
                compare(named(), "A/c.txt,B/b.txt");
                main.undo();
                tryVerify(() => main.shownFiles.length === 0 && !main.undoBusy, 5000, main.notice);

                // 5. One is dragged out of it onto the sheet, and is off it then.
                tryVerify(() => pane.rows.length === 2);
                const sheet = findChild(main, "stage");
                drag(row("c.txt"), sheet);
                verify(!bar.offers);
                mouseRelease(sheet, sheet.width / 2 + 3, sheet.height / 2);
                tryVerify(() => main.shownFiles.length === 1, 5000, main.notice);
                tryVerify(() => named() === "B/b.txt", 5000, named());

                // 6. Delete in the list takes it off, and never the chosen file.
                go("A", 2);
                main.shelve([home + "/A/one.txt"]);
                main.pickFile(home + "/A/stays.txt", Qt.NoModifier);
                tryVerify(() => pane.rows.length === 2);
                pane.enter();
                keyClick(Qt.Key_Down);
                verify(row("one.txt").activeFocus);
                keyClick(Qt.Key_Delete);
                tryVerify(() => named() === "B/b.txt");
                verify(!findChild(main, "operationDialog").opened);
                compare(main.selectedPath, home + "/A/stays.txt");

                // 7. What is not there is kept, and left out of the work.
                main.shelve([home + "/usb/film.mkv"]);
                tryVerify(() => pane.rows.length === 2 && pane.rows[1].missing);
                go("C", 1);
                mouseClick(findChild(pane, "shelfCopy"));
                tryVerify(() => main.shownFiles.length === 2, 5000, main.notice);
                verify(!main.noticeIsError, main.notice);
                console.log("Shelf passed");
                wait(400);
                Qt.quit();
            }
        }
    }
}
