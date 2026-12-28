// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by home.sh.
import QtQuick
import QtTest
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 1000
        implicitHeight: 660
        MainWindow {
            id: main
            anchors.fill: parent
        }

        Case {
            when: main.usingBackend && main.files.length > 0

            function at(path) {
                main.navigate(path);
                tryCompare(main, "currentPath", path);
                tryVerify(() => !findChild(main, "stage").turning && main.shownFiles.length > 0);
            }

            // Words and signs that lie over other words, in the parts that are drawn.
            function covered(item, seen) {
                for (const child of Array.from(item.children)) {
                    if (!child.visible || child.opacity === 0 || child.prints !== undefined) continue; // papers in a folder do lie on each other
                    const text = child.paintedWidth !== undefined && child.text !== undefined;
                    if (text && child.text !== "") {
                        const left = child.effectiveHorizontalAlignment === Text.AlignRight ? child.width - child.paintedWidth
                            : child.effectiveHorizontalAlignment === Text.AlignHCenter ? (child.width - child.paintedWidth) / 2 : 0;
                        const r = child.mapToItem(main, left, 0, child.paintedWidth, child.height);
                        for (const [words, q] of seen)
                            if (Math.min(r.x + r.width, q.x + q.width) - Math.max(r.x, q.x) > 1 && Math.min(r.y + r.height, q.y + q.height) - Math.max(r.y, q.y) > 3)
                                { console.warn("'" + child.text + "' lies on '" + words + "'"); fail("words lie on words"); }
                        seen.push([child.text, r]);
                    }
                    covered(child, seen);
                }
                return seen;
            }

            function test_home() {
                const root = Quickshell.env("HOME");
                const home = findChild(main, "home");
                const stage = findChild(main, "stage");
                const look = findChild(main, "look"), text = findChild(main, "textPane");
                const pane = findChild(main, "previewPane");

                // 1. Home opens on the overview: the folders that are there, and no
                // word about those that are not.
                verify(main.overview && home.visible);
                tryVerify(() => home.kept.length === 2);
                compare(home.kept.map(place => place.name), ["Pictures", "Documents"]);
                tryVerify(() => home.disk !== null && home.disk.total > 0);
                compare(main.notice, "");
                // a look stopped half way says nothing of which folders are there
                Backend.lookAgain();
                home.refresh();
                Backend.cancelTileReads();
                wait(100);
                compare(home.kept.map(place => place.name), ["Pictures", "Documents"]);
                wait(Backend.restallWait + 500);
                compare(home.kept.map(place => place.name), ["Pictures", "Documents"]);
                // nor whether there is a Downloads to look into (there is none here,
                // so the answer before is made to say there was one)
                home.unseen = false;
                home.refresh();
                for (const id of Object.keys(Backend._pending).filter(id => Backend._pending[id].kind === "overview"))
                    Backend._dispatch(JSON.stringify({ id: Number(id), ok: false, code: "cancelled", error: "cancelled" }));
                compare(home.unseen, false);
                wait(Backend.restallWait + 500);
                compare(home.unseen, true);
                tryCompare(home, "risen", 1);
                wait(300);
                verify(covered(main, []).length > 8);
                main.Window.window.width = 620;
                main.Window.window.height = 1400;
                wait(700);
                verify(covered(home, []).length > 8);
                main.Window.window.width = 1000;
                main.Window.window.height = 660;
                wait(700);

                // The outlines beside the pointer light up on Home too, in Lithic alone.
                const lights = item => (item.lit === true && item.points ? 1 : 0) + Array.from(item.children).reduce((sum, child) => sum + lights(child), 0);
                mouseMove(main, main.width / 2, main.height / 2);
                if (Tone.engraved) tryVerify(() => lights(home) > 1);
                else compare(lights(home), 0);

                // The keys go through the folders and never to files out of sight.
                const held = () => { const item = main.Window.activeFocusItem; return item && item.objectName === "home-folder" ? item.modelData.name : ""; };
                keyClick(Qt.Key_Down);
                compare(held(), "Pictures");
                keyClick(I18n.rtl ? Qt.Key_Left : Qt.Key_Right);
                compare(held(), "Documents");
                keyClick(Qt.Key_P);
                compare(held(), "Pictures");
                keyClick(Qt.Key_End);
                compare(held(), "Documents");
                compare(main.shownFiles.length > 0, true);
                keyClick(Qt.Key_Return);
                tryCompare(main, "currentPath", root + "/Documents");
                keyClick(Qt.Key_Backspace);
                tryVerify(() => main.overview && !stage.turning && home.opacity === 1);

                // 2. The view switch goes from the overview to the files and back.
                tryVerify(() => findChild(main, "viewTools").opacity === 1 && home.risen === 1);
                mouseClick(findChild(main, "layout-grid"));
                tryVerify(() => !main.overview && !home.visible && stage.front.opacity === 1);
                tryVerify(() => findChild(main, "layout-overview") !== null);
                mouseClick(findChild(main, "layout-overview"));
                tryVerify(() => main.overview && home.visible && home.opacity === 1);
                verify(stage.front.opacity === 0, "no sheet lies under the overview");

                // The search for the latest files walks all of Home: refreshes that come
                // together share one, and it stops when the reader goes on.
                const searches = () => Object.values(Backend._pending).filter(pending => pending.kind === "search").length;
                home.refresh();
                home.refresh();
                compare(searches(), 1);
                Config.setHomeOverview(false);
                compare(searches(), 0);
                Config.setHomeOverview(true);
                compare(searches(), 1);
                tryVerify(() => searches() === 0 && home.lately.length > 0);
                tryVerify(() => main.overview && !stage.turning && home.visible && home.opacity === 1);

                // 3. A folder opens out of its drawing, which keeps its place until then.
                tryVerify(() => home.folder(root + "/Pictures") !== null);
                const art = home.folder(root + "/Pictures");
                const before = home.x;
                mouseClick(art, art.width / 2, art.height * 0.8);
                compare(home.x, before);
                tryCompare(main, "currentPath", root + "/Pictures");
                tryVerify(() => !stage.turning && !home.visible && stage.front.opacity === 1);
                compare(stage.front.pose.w, stage.place.width);

                // The habit of a double click opens the folder and touches no file
                // that lies there now.
                const covers = (x, y) => stage.board.entries.some(file => { const it = stage.board.itemAtIndex(stage.board.indexOf(file.path)); return it && it.contains(it.mapFromItem(main, x, y)); });
                Lithic.reduceMotion = true;
                main.navigate(root);
                tryVerify(() => main.overview && !stage.turning && home.opacity === 1);
                const door = home.folder(root + "/Pictures").mapToItem(main, 0, 0, art.width, art.height);
                main.navigate(root + "/Pictures");
                tryVerify(() => main.currentPath === root + "/Pictures" && !stage.turning && main.shownFiles.length > 0);
                // tiles have taken their places, and any size of them leaves gaps
                main.Window.window.width = 1000;
                wait(300);
                let hit = null;
                for (let y = door.y + 4; !hit && y < door.y + door.height; y += 6) for (let x = door.x + 4; !hit && x < door.x + door.width; x += 6) if (covers(x, y)) hit = { x: x, y: y };
                verify(hit, "a file lies where the folder was: " + door + ", " + stage.board.entries.map(file => { const it = stage.board.itemAtIndex(stage.board.indexOf(file.path)); return it ? it.mapToItem(main, 0, 0, it.width, it.height) : null; }));
                main.navigate(root);
                tryVerify(() => main.overview && !stage.turning && home.opacity === 1);
                mouseClick(main, hit.x, hit.y);
                tryVerify(() => main.currentPath === root + "/Pictures" && !stage.turning && covers(hit.x, hit.y), 380);
                mouseClick(main, hit.x, hit.y);
                wait(100);
                compare(main.selectedPaths, []);
                Lithic.reduceMotion = false;

                // 4. One click tells about a file and opens nothing. The panel comes in
                // and the files move, but a second click at the same place still means
                // the file of the first.
                const tile = stage.board.itemAtIndex(main.shownFiles.findIndex(file => file.name === "c.txt"));
                const spot = tile.mapToItem(main, tile.width / 2, tile.height / 2);
                mouseClick(main, spot.x, spot.y);
                tryVerify(() => pane.visible);
                verify(!look.open);
                wait(130);
                mouseClick(main, spot.x, spot.y);
                tryVerify(() => text.shown);
                compare(text.path, root + "/Pictures/c.txt");
                compare(main.selectedPaths, [root + "/Pictures/c.txt"]);
                keyClick(Qt.Key_Escape);
                tryCompare(main, "drawer", "");

                // 5. Home remembers where the reader was.
                main.navigate(root);
                tryVerify(() => main.overview && !stage.turning);
                tryCompare(home, "opacity", 1);
                tryVerify(() => home.last.path === root + "/Pictures" && home.last.file === root + "/Pictures/c.txt");
                compare(home.last.pictures[0].path, home.last.file, "the file it names is the one it shows");
                compare(home.last.pictures[0].kind, "text");

                // 6. In and out quickly, and nothing is left halfway.
                for (const path of [root + "/Pictures", root + "/Pictures/deep", root, root + "/Documents"]) {
                    main.navigate(path);
                    tryCompare(main, "currentPath", path);
                    wait(40);
                }
                tryVerify(() => !stage.turning && stage.front.opacity === 1 && !home.visible);
                compare(stage.front.pose.w, stage.place.width);
                compare(stage.back.opacity, 0);

                // 7. The panel of a folder and a search keep their words apart too.
                main.Window.window.width = 1400;
                main.navigate(root + "/Pictures/deep");
                tryVerify(() => main.currentPath === root + "/Pictures/deep" && !stage.turning && pane.visible);
                tryVerify(() => findChild(main, "paneLatest").list.length > 3);
                wait(700);
                verify(covered(pane, []).length > 8);
                // two quick presses on a name there open it, whatever button the first
                // one brought under the pointer
                const deep = findChild(main, "paneLatest"), first = deep.list[0].path, line = deep.children.find(child => child.modelData && child.modelData.path === first);
                const point = line.mapToItem(main, 60, line.height / 2);
                mouseClick(main, point.x, point.y);
                mouseClick(main, point.x, point.y);
                compare(main.selectedPaths.join(), first);
                tryCompare(main, "drawer", "read");
                main.closeDrawer();
                main.clearSelection();
                wait(600);
                main.openSearchBar(true);
                tryVerify(() => findChild(main, "searchField").activeFocus);
                keyClick("o");
                tryVerify(() => findChild(main, "showAll").visible);
                wait(700);
                verify(covered(findChild(main, "searchScope").parent, []).length >= 3);

                // 8. Home keeps its width while folders come and go: another one would
                // build all of it anew.
                main.clearSearch();
                main.navigate(root);
                tryVerify(() => main.overview && !stage.turning);
                // its folders have the menu they have everywhere
                const menu = findChild(main, "fileMenu"), there = home.folder(root + "/Documents");
                mouseClick(there, there.width / 2, there.height * 0.7, Qt.RightButton);
                tryVerify(() => menu.visible && menu.filePath === root + "/Documents" && menu.isFolder);
                verify(there.chosen);
                keyClick(Qt.Key_Escape);
                tryVerify(() => !menu.visible && !there.chosen && main.overview);
                main.clearSelection();
                at(root + "/Pictures");
                const widths = [], note = () => widths.push(home.width);
                home.widthChanged.connect(note);
                main.navigate(root);
                tryVerify(() => main.overview && !stage.turning && home.opacity === 1);
                compare(widths, []);

                // 9. Pictures too small for the tile are not blown up in it: the folder
                // shows its files as they lie there.
                at(root + "/Documents/logos");
                main.navigate(root);
                const few = findChild(home, "home-files");
                tryVerify(() => main.overview && !stage.turning && few.visible && few.entries.length === 4);
                const print = item => item._cover !== undefined ? item : Array.from(item.children).reduce((found, child) => found || print(child), null);
                tryVerify(() => few.itemAtIndex(0) !== null && print(few.itemAtIndex(0)) !== null && print(few.itemAtIndex(0)).ready);
                verify(print(few.itemAtIndex(0))._w <= 24 * 1.5 + 0.1, "drawn " + print(few.itemAtIndex(0))._w + " wide");
                // and a press goes to that file
                mouseClick(few.itemAtIndex(1));
                tryCompare(main, "currentPath", root + "/Documents/logos");
                console.log("Home passed");
                Qt.quit();
            }
        }
    }
}
