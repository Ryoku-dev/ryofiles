// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by layout.sh.
import QtQuick
import QtTest
import Quickshell
import "Singletons"

ShellRoot {
    FloatingWindow {
        id: win
        implicitWidth: 940
        implicitHeight: 900
        MainWindow {
            id: main
            anchors.fill: parent
        }

        Case {
            when: main.usingBackend && main.files.length > 0

            property var stage
            property var home
            property var look
            property var pane
            property var strip

            function size(w, h) {
                main.Window.window.width = w;
                main.Window.window.height = h;
                tryVerify(() => main.width === w && main.height === h);
            }
            function rested() {
                tryVerify(() => !stage.turning);
                wait(500);
            }
            function at(path) {
                main.navigate(path);
                tryCompare(main, "currentPath", path);
                rested();
            }
            function box(item) { return item.mapToItem(main, 0, 0, item.width, item.height); }
            function inside(item, label) {
                const r = box(item);
                verify(r.x >= -0.5 && r.y >= -0.5 && r.x + r.width <= main.width + 0.5 && r.y + r.height <= main.height + 0.5, label + " leaves the window: " + r);
            }
            function apart(a, b, label) {
                const p = box(a), q = box(b);
                verify(p.x + p.width <= q.x + 0.5 || q.x + q.width <= p.x + 0.5 || p.y + p.height <= q.y + 0.5 || q.y + q.height <= p.y + 0.5,
                    label + " overlap: " + p + " and " + q);
            }

            // What must hold at every size once nothing moves any more.
            function sound(label) {
                tryVerify(() => !stage.turning, 5000, label);
                wait(700);
                label += " at " + main.width + "x" + main.height;
                const tools = findChild(main, "viewTools");
                inside(tools, label + ": view tools");
                inside(findChild(main, "searchBar"), label + ": bar");
                compare(stage.back.opacity, 0, label + ": the other sheet is gone");
                if (main.overview) {
                    compare(stage.front.opacity, 0, label + ": no sheet over Home");
                    verify(home.visible && home.opacity === 1 && home.risen === 1, label);
                    compare(home.width, stage.place.width, label);
                    return;
                }
                verify(!home.visible, label);
                compare(stage.front.opacity, 1, label);
                for (const [a, b] of [["x", "x"], ["y", "y"], ["w", "width"], ["h", "height"]])
                    compare(Math.round(stage.front.pose[a]), Math.round(stage.place[b]), label + ": the sheet lies in its place");
                if (pane.visible) {
                    inside(pane, label + ": panel");
                    apart(pane, tools, label + ": panel and tools");
                    if (!main.drawerOver && !main.drawerExpanded) verify(stage.place.x + stage.place.width <= pane.x, label + ": the files end before the panel");
                }
                apart(strip, tools, label + ": way and tools");
                if (main.detailsView) return;
                const board = stage.board, cells = board.plan.cells;
                compare(cells.length, main.shownFiles.length, label);
                for (let i = 0; i < cells.length; i++) {
                    const cell = cells[i], next = cells[i + 1], tile = board.itemAtIndex(i);
                    verify(cell.x >= 0 && cell.x + cell.w <= board.width + 0.5, label + ": tile " + i + " leaves the sheet");
                    if (tile) tryVerify(() => Math.abs(tile.x - cell.x) < 1 && Math.abs(tile.width - cell.w) < 1, 5000, label + ": tile " + i + " is not in its place");
                    if (next) verify(next.y >= cell.y + cell.h - 0.5 || next.x >= cell.x + cell.w - 0.5, label + ": tile " + i + " overlaps the next");
                }
            }
            // small, then large in one step, and back
            function through(label) {
                sound(label);
                size(1908, 1000);
                sound(label + ", larger");
                size(940, 900);
                sound(label + ", small again");
            }

            function checkSizes(root) {
                tryVerify(() => home.kept.length > 0);
                through("Home");
                // back before the first size has settled
                size(1908, 1000);
                wait(30);
                size(940, 900);
                sound("Home, twice at once");
                at(root + "/Pictures");
                for (const layout of [0, 1, Config.daysLayout, Config.detailsLayout]) {
                    main.chooseLayout(layout);
                    through("layout " + layout);
                }
                main.chooseLayout(0);
                Config.setShowPreview(true);
                main.pickFile(root + "/Pictures/p03.png", Qt.NoModifier);
                through("with the panel");
            }

            // The chosen file stays in sight, clear of the bar, whatever the window
            // or the view does.
            function checkChosen(root) {
                Config.setShowPreview(false);
                at(root + "/Pictures");
                const board = stage.board, last = main.shownFiles.length - 1;
                const seen = label => {
                    rested();
                    const cell = board.plan.cells[board.indexOf(main.selectedPath)];
                    verify(cell.y >= board.contentY - 0.5 && cell.y + Math.min(cell.h, 60) <= board.contentY + board.height - board.footRoom + 0.5,
                        label + ": the chosen file is in sight: " + cell.y + " of " + board.contentY + " + " + board.height);
                };
                for (const i of [last, last - 6, 9]) {
                    main.pickFile(main.shownFiles[i].path, Qt.NoModifier);
                    main.revealIndex(i);
                    seen("chosen " + i);
                    size(1908, 1000);
                    seen(i + " in a larger window");
                    size(940, 700);
                    seen(i + " in a smaller window");
                    main.chooseLayout(1);
                    seen(i + " as a list");
                    main.chooseLayout(0);
                    seen(i + " as tiles");
                    size(940, 900);
                }
                // but one that was scrolled away does not call the reader back
                main.pickFile(main.shownFiles[last].path, Qt.NoModifier);
                board.contentY = 0;
                rested();
                size(1908, 1000);
                rested();
                compare(board.contentY, 0);
                size(940, 900);
                main.clearSelection();
            }

            function shut() {
                keyClick(Qt.Key_Escape);
                tryVerify(() => !look.open);
            }
            function checkLook(root) {
                const image = findChild(look, "lookImage");
                main.lookLarge(root + "/Pictures/large.png");
                for (const [w, h] of [[940, 900], [1908, 1000], [940, 900]]) {
                    size(w, h);
                    tryVerify(() => image.status === Image.Ready
                        && image.implicitWidth >= Math.min(3000, image.width * main.Window.window.devicePixelRatio) - 2,
                        8000, "a large picture is made at the size it is shown");
                    wait(400);
                    inside(image, "the picture");
                    verify(image.width > main.width * 0.8 || image.height > main.height * 0.8, "it uses the window: " + image.width + "x" + image.height);
                    verify(Math.abs(image.width / image.height - 1.5) < 0.02);
                }
                shut();
                main.lookLarge(root + "/Pictures/tiny.png");
                tryVerify(() => image.status === Image.Ready && image.implicitWidth === 40);
                wait(500);
                verify(image.width < 162, "a tiny picture is not blown up: " + image.width);
                shut();

                const papers = root + "/Papers", text = findChild(main, "textPane");
                at(papers);
                for (const name of ["page.md", "main.go", "note 1.txt"]) {
                    main.activateEntry(papers + "/" + name);
                    tryVerify(() => text.shown && text.path === papers + "/" + name, 5000, name + " is read here");
                    compare(text.file.form === "markdown", name === "page.md");
                    compare(text.problem, "");
                    through("the drawer with " + name);
                    main.drawerExpanded = true;
                    through("the whole window with " + name);
                    keyClick(Qt.Key_Escape);
                    tryCompare(main, "drawer", "");
                }
                sound("after the pages");
                // where it lies over the files, it leaves with the folder it was opened in
                main.lookAt(main.shownFiles[0].path);
                tryCompare(main, "drawerOver", true);
                main.goUp();
                tryCompare(main, "drawer", "");
                sound("up, out of the drawer");
            }

            function checkFolders(root) {
                at(root);
                verify(main.overview);
                main.chooseView(0);
                rested();
                const art = name => stage.board.itemAtIndex(main.shownFiles.findIndex(file => file.name === name)).preview.art;
                const full = () => art("Pictures").prints.length === 3 && art("Pictures").prints.every(print => print.file !== "");
                tryVerify(full);
                tryVerify(() => art("Papers").prints.length > 0, 5000, "a folder without pictures has something to show too");
                verify(art("Papers").prints.every(print => print.kind !== "image"));
                compare(art("Empty").prints.length, 0);
                // pictures dropped on the way out are asked for again
                at(root + "/Pictures");
                at(root);
                tryVerify(full);
            }

            function step(path) { return findChild(strip, "step-" + path); }
            function checkWay(root) {
                size(1500, 900);
                at(root + "/one");
                const tab = stage.front.pose.tab, close = box(findChild(stage.front, "leaveFolder")).x, start = stage.place.x;
                const first = box(step(root + "/one")).x;
                let path = root + "/one";
                for (const name of ["two", "three", "four", "five", "six", "seven"]) {
                    path += "/" + name;
                    const tile = stage.board.itemAtIndex(main.shownFiles.findIndex(file => file.path === path));
                    mouseDoubleClickSequence(tile, tile.width / 2, tile.height / 2);
                    tryCompare(main, "currentPath", path);
                    rested();
                    compare(stage.place.x, start, "the sheet stays where it is");
                    compare(stage.front.pose.tab, tab, "its tab keeps its length");
                    compare(box(findChild(stage.front, "leaveFolder")).x, close, "so does the button on it");
                    const here = step(path);
                    verify(here !== null && here.x >= 0 && here.x + here.width <= strip.width + 0.5, "the open folder is on the way: " + path);
                    if (step(root + "/one")) compare(box(step(root + "/one")).x, first, "a step keeps its place");
                }
                // up by a step: those below it stay
                const six = root + "/one/two/three/four/five/six", five = root + "/one/two/three/four/five";
                const seat = box(step(five)).x;
                mouseClick(step(five), 20, 20);
                tryCompare(main, "currentPath", five);
                rested();
                compare(box(step(five)).x, seat, "the step that was clicked stays under the pointer");
                verify(step(six) !== null, "the way back down is still there");
                mouseClick(step(six), step(six).width - 30, 20);
                tryCompare(main, "currentPath", six);
                rested();
                // what does not fit is in a list
                size(700, 700);
                sound("deep in a small window");
                verify(step("more") !== null && step(six) !== null && strip.plan.folded.length > 0);
                mouseClick(step("more"), 12, 20);
                const more = findChild(strip, "pathMore");
                tryVerify(() => more.opened);
                compare(findChild(more, "pathMoreList").items.filter(item => !item.divider).map(item => item.action), strip.plan.folded.map(i => strip.steps[i].path));
                keyClick(Qt.Key_Escape);
                tryVerify(() => !more.visible);
            }

            // a click on a file moves nothing
            function checkStill(root) {
                size(1500, 900);
                at(root + "/Pictures");
                main.clearSelection();
                rested();
                const places = () => JSON.stringify([stage.place, stage.board.plan.cells]);
                const were = places();
                const some = stage.board.itemAtIndex(4);
                mouseClick(some, some.width / 2, some.height / 2);
                compare(main.selectedPaths.length, 1);
                wait(700);
                compare(places(), were);

                // The way and the view stay while one folder turns into another,
                // and take a click in the middle of it.
                const tools = findChild(main, "viewTools"), seat = box(tools);
                main.navigate(root + "/Pictures/" + main.shownFiles.find(file => file.kind === "dir").name);
                tryVerify(() => stage.turning);
                let least = 1;
                for (let i = 0; i < 12 && stage.turning; i++) { least = Math.min(least, tools.opacity, strip.opacity); wait(16); }
                compare(least, 1);
                compare(box(tools), seat);
                main.navigate(root + "/Pictures");
                tryVerify(() => stage.turning);
                mouseClick(findChild(main, "menuButton"));
                tryCompare(findChild(main, "viewMenu"), "opened", true);
                keyClick(Qt.Key_Escape);
                rested();
            }

            function test_layout() {
                stage = findChild(main, "stage");
                home = findChild(main, "home");
                look = findChild(main, "look");
                pane = findChild(main, "sidePane");
                strip = findChild(main, "pathStrip");
                const root = Quickshell.env("HOME");
                checkSizes(root);
                checkChosen(root);
                checkLook(root);
                checkFolders(root);
                checkWay(root);
                checkStill(root);
                console.log("Layout passed");
                Qt.quit();
            }
        }
    }
}
