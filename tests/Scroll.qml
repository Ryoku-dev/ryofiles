// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by scroll.sh.
import QtQuick
import QtTest
import QtQuick.Templates as T
import Quickshell
import "Singletons"

ShellRoot {
    FloatingWindow {
        id: win
        implicitWidth: 1100
        implicitHeight: 800
        MainWindow {
            id: main
            anchors.fill: parent
        }

        TestCase {
            when: main.usingBackend && main.files.length > 0

            property var stage

            // as Qt on Wayland tells it: whole pixels, and an angle of twelve
            // times the true way
            function fingers(pad, way, times) {
                pad.take(Qt.ScrollBegin, 0, 0, Date.now());
                for (let i = 0; i < times; i++) {
                    pad.take(Qt.ScrollUpdate, Math.round(-way), Math.round(-way * 12), Date.now());
                    wait(8);
                }
            }
            function lift(pad) { pad.take(Qt.ScrollEnd, 0, 0, Date.now()); }

            function checkPad(view, label) {
                const pad = findChild(view, "padScroll");
                verify(pad, label);
                compare(pad.view, view, label);
                const from = view.contentY;
                fingers(pad, 4.5, 20);
                fuzzyCompare(view.contentY - from, 4.5 * 20 * 2.5, 0.5, label + ": it follows the fingers");
                const left = view.contentY;
                lift(pad);
                tryVerify(() => view.contentY > left + 60, 1000, label + ": it coasts");
                tryVerify(() => !pad.coasting, 4000, label + ": and comes to rest");
                const rest = view.contentY;
                wait(80);
                compare(view.contentY, rest, label);

                // fingers that rest before they leave let go of nothing
                fingers(pad, 4.5, 8);
                wait(120);
                lift(pad);
                verify(!pad.coasting, label + ": no push, no coasting");

                // a press takes hold of it
                fingers(pad, -4.5, 12);
                lift(pad);
                verify(pad.coasting, label);
                mousePress(main, main.width / 2, 4);
                verify(!pad.coasting, label + ": a press stops it");
                mouseRelease(main, main.width / 2, 4);

                // whatever else moves it wins
                fingers(pad, 4.5, 12);
                lift(pad);
                view.contentY = 900;
                tryVerify(() => !pad.coasting, 500, label + ": a jump ends it");
                compare(view.contentY, 900, label);

                // and it ends where the sheet does
                fingers(pad, -400, 6);
                lift(pad);
                tryVerify(() => !pad.coasting, 500, label);
                compare(view.contentY, view.originY, label + ": the top is the top");
            }
            function checkWheel(view, label) {
                view.contentY = view.originY;
                mouseWheel(view, view.width / 2, view.height / 2, 0, -120);
                tryVerify(() => view.contentY > view.originY + 20, 1000, label + ": a notch moves it");
                wait(700);
                verify(view.contentY < view.originY + 300, label + ": one notch is a step: " + view.contentY);
                view.cancelFlick();
            }

            // the bar names the place under the pointer, a press goes there, and a
            // long way down says where it is
            function checkRail() {
                const board = stage.board, rail = findChild(stage.front, "fileScrollRail"), bar = board.T.ScrollBar.vertical;
                board.contentY = 0;
                wait(700);
                compare(findChild(bar, "railTag"), null);
                mouseMove(rail, 8, rail.height / 2);
                tryVerify(() => findChild(bar, "railTag") !== null);
                const tag = findChild(bar, "railTag");
                verify(Math.abs(bar.told - 1500) < 60, "the middle of the bar is the middle of the folder: " + bar.told);
                compare(tag.title, main.shownFiles[bar.told].name);
                // before the press and after it, wherever on the bar
                for (const share of [0.5, 0.2, 0.9, 0.35]) {
                    mouseMove(rail, 8, rail.height * share);
                    wait(50);
                    const told = bar.told;
                    mouseClick(rail, 8, rail.height * share);
                    tryVerify(() => told >= board.firstIndex && told <= board.lastIndex, 1000, "a press goes to what the bar said");
                    mouseMove(rail, 8, rail.height * share + 8);
                    wait(50);
                    verify(bar.told >= board.firstIndex && bar.told <= board.lastIndex, "on its thumb the bar names what is in view: " + bar.told);
                }
                mouseMove(main, 300, 300);
                tryVerify(() => findChild(bar, "railTag") === null, 2000);
                for (let i = 0; i < 30; i++) { board.contentY += 60; wait(10); }
                tryVerify(() => findChild(bar, "railTag") !== null, 1000, "a long way tells");
                verify(bar.told >= board.firstIndex && bar.told <= board.lastIndex);
                tryVerify(() => findChild(bar, "railTag") === null, 2000, "and is silent at rest");
                board.contentY = board.contentHeight - board.height;
                compare(bar.told, -1, "a jump of the app's own says nothing");
            }

            // A folder ordered by date opens once, in that order, however full it
            // is. Its files keep their places when it is read again, and the sheet
            // of a folder that is gone back to still has its tiles.
            function checkSteady() {
                const many = main.currentPath;
                Config.setSortAscending(true);
                Config.layout.sortKey = "modified";
                tryVerify(() => main.shownFiles[0].name === "z2999.txt");
                main.navigate(main.homePath);
                tryVerify(() => main.currentPath === main.homePath && !stage.turning);
                const orders = [], note = () => { if (main.currentPath === many && main.shownFiles.length === 3000) orders.push(main.shownFiles[0].name); };
                main.currentPathChanged.connect(note);
                main.shownFilesChanged.connect(note);
                main.navigate(many);
                tryVerify(() => main.currentPath === many && !stage.turning);
                wait(400);
                verify(orders.length > 0 && orders.every(name => name === "z2999.txt"), orders.join());
                const tile = stage.board.itemAtIndex(0), at = tile.x + " " + tile.y;
                const read = main.lastListingId;
                main.refreshListing();
                tryVerify(() => main.lastListingId > read);
                for (let i = 0; i < 20; i++) { wait(16); compare(tile.x + " " + tile.y, at); }
                compare(stage.board.itemAtIndex(0), tile);
                main.navigate(main.homePath);
                tryVerify(() => main.currentPath === main.homePath && !stage.turning);
                main.goBack();
                tryVerify(() => main.currentPath === many && !stage.turning);
                compare(stage.board.itemAtIndex(0), tile);
                verify(orders.every(name => name === "z2999.txt"), orders.join());
                // a jump to the other end fills the sheet
                stage.board.positionViewAtIndex(2999, GridView.Contain);
                tryVerify(() => { for (let i = stage.board.firstIndex; i <= stage.board.lastIndex; i++) if (!stage.board._tiles[main.shownFiles[i].path]) return false; return stage.board.lastIndex === 2999; });
            }

            function test_scroll() {
                stage = findChild(main, "stage");
                compare(main.files.length, 3000);
                for (const [layout, label] of [[Config.tilesLayout, "tiles"], [Config.listLayout, "list"], [Config.daysLayout, "days"], [Config.detailsLayout, "details"]]) {
                    Config.chooseLayout(layout);
                    wait(700);
                    tryVerify(() => !stage.turning);
                    const view = main.detailsView ? main.activeListing.rows : stage.board;
                    checkWheel(view, label);
                    checkPad(view, label);
                }
                // files of less than two years are marked by their months
                Config.chooseLayout(Config.daysLayout);
                tryVerify(() => !stage.turning && stage.board.plan.heads.length > 3);
                const rail = findChild(stage.front, "fileScrollRail"), bar = stage.board.T.ScrollBar.vertical;
                mouseMove(rail, 8, 200);
                tryVerify(() => bar.monthly);
                compare([main.shownFiles[0], main.shownFiles[2999]].map(bar.sign), ["Nov", "Dec"]);
                // and they have an order of their own, which the menu says
                compare(findChild(main, "viewMenu").sortSummary, "Newest first");
                mouseMove(main, 300, 300);
                Config.chooseLayout(Config.tilesLayout);
                wait(700);
                checkRail();
                checkSteady();
                console.log("Scroll passed");
                Qt.quit();
            }
        }
    }
}
