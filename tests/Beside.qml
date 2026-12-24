// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by beside.sh.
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
            when: main.usingBackend && main.shownFiles.length === 5

            property var pane
            property var board
            readonly property string home: Quickshell.env("HOME")
            function here() { return main.shownFiles.map(file => file.name).join(); }
            function there() { return pane.rows.map(file => file.name).join(); }
            function tile(name) { return main.activeListing.itemAtIndex(main.shownFiles.findIndex(file => file.name === name)); }
            function other(name) {
                tryVerify(() => pane.tileOf(pane.path + "/" + name) !== null, 5000, name);
                wait(60);
                return pane.tileOf(pane.path + "/" + name);
            }
            function press(name) { mouseClick(findChild(pane, name)); }
            function go(path, names) {
                pane.go(path);
                tryVerify(() => pane.read && there() === names, 5000, names);
                wait(400);
            }
            function settle(left, right) {
                tryVerify(() => here() === left && there() === right, 5000, left + " | " + right + " is " + here() + " | " + there() + " " + main.notice);
                wait(400);
            }
            function drag(from, to) {
                mousePress(from, 30, 25);
                mouseMove(from, 50, 35, 20);
                mouseMove(from, 70, 45, 20);
                mouseMove(to, to.width / 2, to.height - 90, 30);
                mouseMove(to, to.width / 2 + 3, to.height - 90, 30);
                mouseRelease(to, to.width / 2 + 3, to.height - 90);
            }

            function test_two_folders() {
                pane = findChild(main, "besidePane");
                board = findChild(main, "besideBoard");
                const side = findChild(main, "sidePane"), menu = findChild(main, "fileMenu"), asks = findChild(main, "operationDialog");
                main.Window.window.requestActivate();
                tryCompare(main.Window.window, "active", true);
                wait(400);

                // 1. It is there again from the last time, F3 takes it away and
                // brings it back, and the files keep a place of their own.
                tryVerify(() => pane.shown && pane.opacity === 1);
                keyClick(Qt.Key_F3);
                tryVerify(() => main.drawer === "" && Config.beside === "");
                keyClick(Qt.Key_F3);
                tryVerify(() => pane.opacity === 1 && there() === "Deep,c.txt,d.txt,same.txt,twin.txt", 5000, there());
                wait(500);
                verify(!main.drawerOver && side.width >= 400 && main.activeListing.width >= 250);
                verify(!pane.canPut);

                // 2. What is chosen in the first goes to the second, also while the
                // reader still looks for the place there.
                main.pickFile(home + "/A/a.txt", Qt.NoModifier);
                verify(pane.canPut && !pane.out);
                mouseClick(other("Deep"));
                verify(pane.out);
                mouseDoubleClickSequence(other("Deep"));
                tryVerify(() => pane.path === home + "/B/Deep" && pane.read);
                verify(pane.canPut && !pane.out);
                compare(pane.carried.join(), home + "/A/a.txt");
                press("besideMove");
                settle("Sub,b.txt,same.txt,twin.txt", "a.txt");
                // and not back again by a second press
                verify(!pane.canPut);
                main.undo();
                settle("Sub,a.txt,b.txt,same.txt,twin.txt", "");

                // 3. The way up, and the other direction.
                mouseClick(findChild(pane, "way-B"));
                tryVerify(() => pane.path === home + "/B" && pane.rows.length === 5);
                wait(400);
                mouseClick(other("c.txt"));
                mouseClick(other("d.txt"), 20, 20, Qt.LeftButton, Qt.ControlModifier);
                compare(pane.chosen.length, 2);
                verify(pane.canPut && pane.out);
                press("besideCopy");
                settle("Sub,a.txt,b.txt,c.txt,d.txt,same.txt,twin.txt", "Deep,c.txt,d.txt,same.txt,twin.txt");
                verify(!pane.canPut && !main.selectedPaths.length);
                main.undo();
                settle("Sub,a.txt,b.txt,same.txt,twin.txt", "Deep,c.txt,d.txt,same.txt,twin.txt");

                // 4. By the hand, both ways.
                drag(tile("b.txt"), board);
                settle("Sub,a.txt,same.txt,twin.txt", "Deep,b.txt,c.txt,d.txt,same.txt,twin.txt");
                drag(other("b.txt"), findChild(main, "stage"));
                settle("Sub,a.txt,b.txt,same.txt,twin.txt", "Deep,c.txt,d.txt,same.txt,twin.txt");

                // 5. Keys are meant for the side that has the keyboard.
                main.pickFile(home + "/A/a.txt", Qt.NoModifier);
                keyClick(Qt.Key_F6);
                verify(main.atBeside && pane.activeFocus);
                compare(pane.chosen.join(), home + "/B/Deep");
                keyClick(Qt.Key_C);
                compare(pane.chosen.join(), home + "/B/c.txt");
                wait(1100);
                keyClick(Qt.Key_Delete);
                tryVerify(() => asks.visible);
                verify(asks.fieldLabel.includes("c.txt"), asks.fieldLabel);
                keyClick(Qt.Key_Escape);
                tryVerify(() => !asks.visible);
                verify(pane.activeFocus);
                main.setClipboard("copy", main.operationPaths(""));
                compare(main.clipboard.paths.join(), home + "/B/c.txt");
                keyClick(Qt.Key_F2);
                tryVerify(() => asks.opened);
                asks.contentItem.Window.activeFocusItem.text = "e.txt";
                keyClick(Qt.Key_Return);
                settle("Sub,a.txt,b.txt,same.txt,twin.txt", "Deep,d.txt,e.txt,same.txt,twin.txt");
                tryVerify(() => !asks.visible);
                compare(pane.chosen.join(), home + "/B/e.txt");
                keyClick(Qt.Key_F6);
                verify(!main.atBeside);
                compare(main.operationPaths("").join(), "");

                // 6. Its menu opens over it and makes things there.
                mouseClick(board, board.width / 2, board.height - 60, Qt.RightButton);
                tryVerify(() => menu.visible);
                verify(menu.mapToItem(main, 0, 0).x >= side.mapToItem(main, 0, 0).x);
                compare(main.workPath, home + "/B");
                keyClick(Qt.Key_Escape);
                tryVerify(() => !menu.visible);
                verify(pane.activeFocus);

                // 7. What another program does there shows.
                Backend.operation("createFile", { path: home + "/B", name: "new.txt" }, () => {});
                settle("Sub,a.txt,b.txt,same.txt,twin.txt", "Deep,d.txt,e.txt,new.txt,same.txt,twin.txt");

                // 8. Compared: the same ones fade, the others say how they differ.
                press("besideCompare");
                tryVerify(() => pane.verdict !== null);
                compare(JSON.stringify(pane.verdict.here), '{"Deep":"new","d.txt":"new","e.txt":"new","new.txt":"new","twin.txt":"changed"}');
                tryVerify(() => tile("same.txt").carried && other("same.txt").carried);
                verify(!tile("twin.txt").carried && tile("twin.txt").mark === "changed" && tile("a.txt").mark === "new");
                wait(400);
                press("besideMissing");
                compare(main.selectedPaths.map(path => path.slice(home.length)).sort().join(), "/A/Sub,/A/a.txt,/A/b.txt");
                verify(pane.canPut && !pane.out);
                // one with another name and another time is known by its content
                Backend.operation("copy", { path: home + "/A/a.txt", target: home + "/B" },
                    () => Backend.operation("rename", { path: home + "/B/a.txt", name: "renamed.txt" }, () => {}));
                tryVerify(() => pane.verdict !== null && pane.verdict.renamed === 1, 5000, JSON.stringify(pane.verdict));
                verify(!pane.verdict.onlyHere.includes(home + "/A/a.txt") && tile("a.txt").mark === "moved" && tile("a.txt").carried);
                Backend.operation("trash", { path: home + "/B/renamed.txt" }, () => {});
                tryVerify(() => pane.rows.length === 6 && pane.verdict.renamed === 0);
                press("besideCompare");
                tryVerify(() => !tile("same.txt").carried && tile("a.txt").mark === "");

                // 9. A look at a file takes its place and gives it back.
                main.lookAt(home + "/A/a.txt");
                tryCompare(main, "drawer", "read");
                main.closeDrawer();
                compare(main.drawer, "beside");
                go(home + "/B", there());

                // 10. Swapped, and the same folder twice is no pair.
                press("besideSwap");
                settle("Deep,d.txt,e.txt,new.txt,same.txt,twin.txt", "Sub,a.txt,b.txt,same.txt,twin.txt");
                go(home + "/B", here());
                main.pickFile(home + "/B/d.txt", Qt.NoModifier);
                verify(pane.same && !pane.canPut);

                // 11. Open in the menu opens a folder where it is.
                main.pickFile(home + "/B/Deep", Qt.NoModifier);
                main.startOperation("open", home + "/B/Deep");
                tryVerify(() => main.currentPath === home + "/B/Deep");
                mouseClick(other("Deep"));
                main.startOperation("open", home + "/B/Deep");
                tryVerify(() => pane.path === home + "/B/Deep");
                go(home + "/A", "Sub,a.txt,b.txt,same.txt,twin.txt");

                // 12. Without room for two it steps aside for the open one, and is there
                // again with the room. Asked for all the same, it lies over the files.
                main.anchors.rightMargin = 740;
                tryVerify(() => main.crowded && main.drawer === "" && main.besideWaits);
                const kept = pane.path;
                compare(Config.beside, kept);
                main.toggleBeside();
                compare(main.drawer, "beside");
                verify(main.drawerOver && !main.besideWaits);
                main.activeListing.forceActiveFocus();
                main.navigate(home + "/B");
                tryVerify(() => main.currentPath === home + "/B" && main.drawer === "");
                main.anchors.rightMargin = 0;
                tryVerify(() => main.drawer === "beside" && !main.drawerOver && pane.path === kept);
                // also when something else lay over it as the room went
                main.openDrawer("shelf");
                main.anchors.rightMargin = 740;
                tryVerify(() => main.crowded);
                main.navigate(home + "/A");
                tryVerify(() => main.currentPath === home + "/A" && main.drawer === "" && main.besideWaits);
                main.openDrawer("shelf");
                main.closeDrawer();
                tryVerify(() => main.drawer === "" && main.besideWaits);
                main.anchors.rightMargin = 0;
                tryVerify(() => main.drawer === "beside" && pane.path === kept);
                console.log("Beside passed");
                wait(400);
                Qt.quit();
            }
        }
    }
}
