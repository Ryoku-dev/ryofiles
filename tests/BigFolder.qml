// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by big-folder.sh.
import QtQuick
import QtTest
import Quickshell
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/board.js" as Plan
import "lib/files.js" as Files
import "lib/selection.js" as Selection
import "lib/beside.js" as Beside
import "lib/tally.js" as Tally

ShellRoot {
    FloatingWindow {
        implicitWidth: 900
        implicitHeight: 650
        MainWindow {
            id: main
            anchors.fill: parent
        }

        Case {
            id: deep
            when: main.usingBackend && main.files.length === 6

            property string pathAtTick: ""
            property string pathLater: ""
            property int countLater: 0
            property bool hadReply: false
            property bool interrupt: false
            property string pressed: ""
            property var board: null
            property var snap: null
            property real wheeled: 0
            property var rises: []
            property real last: -1
            property var pane: null
            property int frame: 0
            property bool watching: false
            property var tells: []
            property int sortsLater: -1

            // both papers hold a board with that name, so the tree is walked for them
            function dig(node, out) {
                for (const kid of node.children || []) {
                    if (kid.objectName === "board") out.push(kid);
                    deep.dig(kid, out);
                }
                return out;
            }

            // A look at both papers while a big folder lands. The sheet is caught
            // while a piece of it is laid and the rest still waits, and the heights
            // the sheet was told are kept in order.
            function lookAtSheet() {
                for (const found of deep.dig(main, [])) {
                    if (found._build && found.plan.rows.length) deep.board = found;
                }
                const board = deep.board;
                if (!board) return;
                if (board.contentHeight !== deep.last) {
                    deep.last = board.contentHeight;
                    deep.rises.push(board.contentHeight);
                }
                if (deep.snap || !board._build) return;
                const laid = board._build.left, rows = board.plan.rows;
                deep.snap = { left: laid, cover: rows.length ? rows[rows.length - 1].y + rows[rows.length - 1].height : 0,
                    tall: board.height, cells: JSON.stringify(board.plan.cells.slice(0, laid)),
                    rows: JSON.stringify(rows), height: board.plan.height,
                    bar: findChild(main, "selectionBox").rail };
                deep.rises = [board.contentHeight];
                deep.last = board.contentHeight;
            }

            function walk(node, out) {
                for (const kid of node.children || []) { out.push(kid); deep.walk(kid, out); }
                return out;
            }

            // the print the panel stands on: the file preview inside its loader
            function art(pane) {
                for (const kid of deep.walk(pane, []))
                    if (kid.rich === true && kid.parent && kid.parent.sourceComponent !== undefined) return kid;
                return null;
            }

            // one of the pane's own buttons, whichever it shows now
            function action(pane) {
                for (const name of ["pane-open", "pane-createFile", "pane-copy"]) {
                    const at = findChild(pane, name);
                    if (at) return at;
                }
                return null;
            }

            // what the panel says at this moment of the landing
            function sample(why) {
                if (!deep.watching || !deep.pane) return;
                const at = deep.pane.place;
                deep.tells.push({ why: why, path: at ? at.path : "", title: at ? at.title : "",
                    sum: at ? Object.keys(at.counts).reduce((n, kind) => n + at.counts[kind], 0) : -1,
                    files: main.shownFiles.length, art: deep.art(deep.pane), button: deep.action(deep.pane) });
            }

            // the longest gap between two frames, which is the standstill a reader feels
            FrameAnimation {
                id: frames
                property real stood: 0
                property bool counting: false
                property real last: 0
                running: true
                onTriggered: {
                    const at = Date.now();
                    if (counting && last) stood = Math.max(stood, at - last);
                    last = at;
                }
            }

            Connections {
                target: deep.pane
                enabled: deep.watching
                function onPlaceChanged() { deep.sample("place"); }
                function onEntryChanged() { deep.sample("entry"); }
                function onPathChanged() { deep.sample("path"); }
                function onSelectedCountChanged() { deep.sample("count"); }
                function onChosenChanged() { deep.sample("chosen"); }
                function onStatChanged() { deep.sample("stat"); }
                function onFolderSizeChanged() { deep.sample("size"); }
            }

            // the sheet of the details list, whichever paper shows it
            function sheet() {
                for (const kid of deep.dig(main, [])) if (kid.columnKeys !== undefined) return kid;
                return null;
            }

            // every row of a sheet with the words it shows, in their order
            function lines(view, out) {
                for (const kid of view.rows.contentChildren || []) {
                    if (kid.value === undefined) continue;
                    const cells = deep.fields(kid, []);
                    out.push({ row: kid, words: cells.map(cell => cell.text), name: cells[0] });
                }
                return out;
            }

            // every row of a list that is there, from the top
            function rowsOf(view) {
                const out = [];
                for (let i = 0; i < view.rows.count; i++) {
                    const at = view.rows.itemAtIndex(i);
                    if (at) out.push(at);
                }
                return out;
            }

            function wordsOf(row) { return JSON.stringify(deep.fields(row, []).map(cell => cell.text)); }

            function wash(row) {
                return deep.walk(row, []).find(kid => kid.pressSource !== undefined && kid.selected !== undefined);
            }

            // while set, the timer that draws the waiting rows stands, so a row can be
            // looked at before its turn. Stopped in the tick of the landing.
            property var filler: null
            property var stale: null
            property string leaving: ""
            property var fills: []
            Connections {
                target: main
                function onCurrentPathChanged() {
                    if (!deep.filler) return;
                    deep.filler.stop();
                    if (deep.leaving) deep.stale = main.activeListing._waiting.filter(row => row.modelData.path.startsWith(deep.leaving));
                }
            }

            function fields(node, out) {
                for (const kid of node.children || []) {
                    if (typeof kid.text === "string" && kid.text !== "") out.push(kid);
                    deep.fields(kid, out);
                }
                return out;
            }

            // the tiles that stand on the screen, and how many hold a file
            function onScreen(board) {
                const seen = Plan.span(board.plan.rows, board.contentY, board.contentY + board.height);
                let have = 0, want = 0;
                for (let i = seen.first; i <= seen.last; i++) { want++; if (board._tiles[board.entries[i].path]) have++; }
                return { have: have, want: want };
            }

            // the sheet of the whole folder, as one call to Plan.tiles makes it
            function planOf(board) {
                const files = board.entries, marks = board.drawn ? board.drawn.marks : {};
                const all = Plan.tiles(files.map(entry => board._ratio(entry)), Object.assign({
                    names: files.map(entry => (marks[entry.path] && marks[entry.path].fresh || Files.fileName(entry)).length * board.letter),
                    deep: false }, board.look));
                if (I18n.rtl) for (const cell of all.cells) {
                    cell.x = board.width - cell.x - cell.w;
                    cell.ax = cell.w - cell.ax - cell.aw;
                    cell.nx = cell.w - cell.nx - cell.nw;
                }
                return all;
            }

            // open a folder and take hold of its sheet while a piece of it is laid
            function catchSheet(path) {
                deep.snap = null; deep.rises = []; deep.board = null; deep.last = -1;
                frames.stood = 0; frames.counting = true;
                main.navigate(path);
                for (let tries = 0; tries < 900 && !deep.snap; tries++) { deep.lookAtSheet(); wait(2); }
                deep.frame = Math.round(frames.stood);
                frames.counting = false;
                return deep.snap;
            }

            // wait out the frames that lay the rest, and say how long they took
            function waitWhole(turn) {
                const board = deep.board;
                if (!board) return 0;
                const began = Date.now();
                if (turn) {
                    // an offscreen wheel does not scroll a Flickable, so the reader's
                    // turn is put on the sheet by hand, part way through the rest.
                    wait(40);
                    console.log("BIGFOLDER turn height " + Math.round(board.height) + " contentHeight " + Math.round(board.contentHeight) + " building " + (board._build ? 1 : 0));
                    board.contentY = 3000;
                    deep.wheeled = board.contentY;
                    console.log("BIGFOLDER turn asked 3000, stands at " + Math.round(board.contentY));
                }
                for (let tries = 0; tries < 900 && board._build; tries++) { deep.lookAtSheet(); wait(2); }
                return Date.now() - began;
            }

            // any order is fine: the callLater below runs after the whole tick,
            // while a frame is still a further wait off
            Connections {
                target: Backend
                function onListing(id, path, entries, stamp) {
                    deep.pathAtTick = main.currentPath;
                    deep.countLater = main.files.length;
                    deep.hadReply = true;
                    if (deep.interrupt) {
                        deep.interrupt = false;
                        main.navigate(deep.pressed);
                        return;
                    }
                    Qt.callLater(() => {
                        deep.pathLater = main.currentPath;
                        deep.sortsLater = Tally.sorted.length;
                        deep.countLater = main.files.length;
                    });
                }
            }

            function test_open() {
                const docs = main.currentPath;
                const big = docs + "/big", other = docs + "/other";
                deep.pressed = docs + "/empty";

                // 1. six hundred entries: nothing lands in the tick itself.
                deep.hadReply = false;
                deep.pathLater = "";
                main.navigate(big);
                tryVerify(() => deep.pathLater !== "", 5000);
                compare(deep.pathLater, docs, "a big folder is not shown in the tick of its reply");
                compare(deep.countLater, 6, "and none of its files show yet");
                tryVerify(() => main.currentPath === big && main.files.length === 600, 3000);
                compare(main.files[0].name, "f001.txt", "it still comes in order");
                compare(main.files[599].name, "f600.txt");
                compare(main.shownFiles.length, 600, "and the tiles show this folder");
                compare(main.shownFiles[0].path, big + "/f001.txt");

                // 2. three entries: no frame is waited for.
                deep.hadReply = false;
                deep.pathLater = "";
                main.navigate(other);
                tryVerify(() => deep.pathLater !== "", 5000);
                compare(deep.pathLater, other, "a small folder opens in the tick itself");
                compare(main.currentPath, other);
                compare(main.files.length, 3);
                compare(main.shownFiles.map(file => file.name), ["p.txt", "q.txt", "r.txt"], "with its own files on the tiles");

                // 3. another folder pressed between the reply and the frame.
                deep.hadReply = false;
                deep.interrupt = true;
                main.navigate(big);
                tryVerify(() => main.currentPath === deep.pressed && main.files.length === 1, 5000);
                wait(500);
                compare(main.currentPath, deep.pressed, "the pressed folder keeps the screen");
                compare(main.files.length, 1, "and nothing of the big one shows");

                // 4. everything chosen: the work grows with the files, not with their square. Asked
                // here, for Node's Set is quick and Qt's is not. 16 times 1,000 weighs 16,000.
                const many = Array.from({ length: 16000 }, (_, i) => main.currentPath + "/file " + i);
                const least = act => {
                    let best = Infinity;
                    for (let i = 0; i < 3; i++) { const began = Date.now(); act(); best = Math.min(best, Date.now() - began); }
                    return best;
                };
                const parts = least(() => { for (let i = 0; i < 16; i++) main.selectedPaths = many.slice(i * 1000, i * 1000 + 1000); });
                const atOnce = least(() => main.selectedPaths = many.slice());
                verify(main.highlighted.has(many[15999]) && main.highlighted.size === 16000);
verify(atOnce < 2 * parts + 20, "16,000 chosen at once took " + atOnce + " ms, in 16 parts " + parts);
                main.clearSelection();

                // a box drawn with Ctrl over a few tiles, everything chosen: asked at every movement
                const over = new Map([[many[0], Qt.rect(0, 0, 5, 5)], ["/elsewhere", Qt.rect(0, 0, 5, 5)]]);
                const drawn = chosen => Selection.inBox(over, Qt.point(0, 0), Qt.point(9, 9), chosen, true, false);
                const boxes = least(() => { for (let i = 0; i < 16; i++) drawn(many.slice(i * 1000, i * 1000 + 1000)); });
                const oneBox = least(() => drawn(many));
                verify(drawn(many).size === 16000 && !drawn(many).has(many[0]) && drawn(many).has("/elsewhere"));
                verify(oneBox < 2 * boxes + 20, "a box over 16,000 chosen took " + oneBox + " ms, in 16 parts " + boxes);

                // two big folders side by side, every name on both and every other one only on one
                const side = (root, from, count) => Array.from({ length: count }, (_, i) =>
                    ({ path: root + "/" + (from + i), name: (i % 2 ? root : "") + "file " + (from + i), kind: "text" }));
                const facts = () => ({ size: 3, modified: 1 });
                const compared = (from, count) => {
                    const here = side("/a", from, count), there = side("/b", from, count);
                    return () => { Beside.asked(here, there); Beside.unsure(here, there, facts); return Beside.compare(here, there, facts, []); };
                };
                const eighths = Array.from({ length: 8 }, (_, i) => compared(i * 1000, 1000));
                const whole8 = compared(0, 8000);
                const small = least(() => eighths.forEach(act => act()));
                const big8 = least(whole8);
                compare([whole8().same.length, whole8().onlyHere.length, whole8().onlyThere.length], [8000, 4000, 4000]);
                verify(big8 < 2 * small + 20, "8,000 names on each side took " + big8 + " ms, in 8 parts " + small);

                // 5. twenty thousand files: this frame places the tiles that stand
                // on the screen, the frames after it the rest of the sheet.
                const home = docs.slice(0, docs.lastIndexOf("/"));
                const huge = home + "/huge", three = home + "/three";
                const near = (a, b) => Math.abs(a - b) < b / 20;
                let snap = deep.catchSheet(huge);
                console.log("BIGFOLDER 20000 the frame stood " + deep.frame + " ms, laid " + (snap ? snap.left : 0) + " files");
                verify(snap !== null, "a piece of the big sheet was caught while the rest waited");
                snap = snap || { left: 0, cover: 0, tall: 0, cells: "[]", rows: "[]", height: 0 };
                verify(snap.cover > snap.tall, "the first frame lays past the screen: " + snap.cover + " over " + snap.tall);
                verify(snap.left > 0 && snap.left < 20000, "and only a piece of the folder is laid, " + snap.left + " files");
                const waited = deep.waitWhole(false);
                const board = deep.board;
                wait(250);
                const shown = deep.onScreen(board);
                compare(shown.want, shown.have, "and every file that stands on the screen holds a tile");
                const ref = deep.planOf(board);
                compare(snap.cells, JSON.stringify(ref.cells.slice(0, snap.left)), "a tile laid by a piece stands where the whole plan puts it");
                compare(snap.rows, JSON.stringify(ref.rows.slice(0, JSON.parse(snap.rows).length)), "and its row is a row of the whole plan");
                verify(snap.bar > 0, "the scroll bar has its room with the first frame");
                verify(near(snap.height, ref.height), "and nearly its size: " + Math.round(snap.height) + " for " + Math.round(ref.height));
                compare(JSON.stringify(board.plan), JSON.stringify(ref), "and the sheet it made is the plan made at once");
                verify(deep.rises.length <= 3, "the sheet changed its height " + deep.rises.length + " times: " + deep.rises.join(" "));
                verify(deep.rises.every(high => near(high, board.contentHeight)), "and never by much: " + deep.rises.join(" "));
                compare(board.contentHeight, ref.height + board.footRoom, "it ends at the height of the whole plan");
                console.log("BIGFOLDER 20000 the rest came in " + waited + " ms");

                // a wheel turned while the rest of the sheet is still coming.
                main.navigate(other);
                wait(400);
                snap = deep.catchSheet(huge);
                verify(snap !== null);
                const turned = deep.waitWhole(true);
                wait(250);
                const on = deep.onScreen(board);
                compare(on.want, on.have, "and the screen holds its tiles after a turn in that time");
                verify(board.contentY > 0, "and it stands where the reader put it, at " + Math.round(board.contentY));
                compare(board.contentHeight, deep.planOf(board).height + board.footRoom, "and the sheet keeps the height it ends with");
                console.log("BIGFOLDER 20000 a turn in that time waited " + turned + " ms, held at " + Math.round(deep.wheeled) + " of 3000 asked, the sheet then " + Math.round(board.contentHeight));

                // three thousand files take the same way.
                main.navigate(other);
                wait(400);
                snap = deep.catchSheet(three);
                console.log("BIGFOLDER 3000 the frame stood " + deep.frame + " ms, laid " + (snap ? snap.left : 0) + " files");
                verify(snap !== null, "a piece of the sheet of three thousand was caught");
                verify(snap.cover > snap.tall, "the first frame lays past the screen: " + snap.cover + " over " + snap.tall);
                verify(snap.left < 3000, "and only a piece is laid, " + snap.left + " files");
                const little = deep.waitWhole(false);
                compare(JSON.stringify(board.plan), JSON.stringify(deep.planOf(board)), "the sheet of three thousand is the plan made at once");
                console.log("BIGFOLDER 3000 the rest came in " + little + " ms");

                // A frame drawn while the rest waits keeps its files when the rest comes,
                // and a reader who goes past what is laid finds the files there.
                main.navigate(other);
                wait(400);
                snap = deep.catchSheet(three);
                const rest = findChild(board, "sheetBuilder"), box = findChild(main, "selectionBox");
                rest.stop();
                verify(board._build !== null, "the rest of the sheet waits");
                mousePress(box, 3, 30);
                mouseMove(box, 60, 60, 10, Qt.LeftButton);
                mouseMove(box, 500, 400, 10, Qt.LeftButton);
                const framed = main.highlighted.size;
                verify(framed > 0, "the frame marks files");
                verify(board._build !== null, "while the rest still waits");
                rest.start();
                tryVerify(() => !board._build, 5000);
                wait(50);
                compare(main.highlighted.size, framed, "the frame lives when the rest has come");
                mouseRelease(box, 500, 400);
                compare(main.selectedPaths.length, framed, "and chooses its files");
                main.clearSelection();
                main.navigate(other);
                wait(400);
                snap = deep.catchSheet(three);
                rest.stop();
                verify(board._build !== null);
                board.contentY = (board.contentHeight - board.height) / 2;
                verify(!board._build, "half way down the rest is laid in that call");
                wait(250);
                const halfway = deep.onScreen(board);
                verify(halfway.want > 0 && halfway.have === halfway.want, "and every file there has a tile");

                // End right after the landing goes to the last file and takes the
                // whole sheet in that call.
                main.navigate(other);
                wait(400);
                snap = deep.catchSheet(huge);
                verify(snap !== null);
                verify(board._build !== null, "and the rest of it waits when the key comes");
                findChild(main, "fileListPane").forceActiveFocus();
                keyClick(Qt.Key_End);
                compare(main.chosenPath, huge + "/f20000.txt", "End goes to the last file of the folder");
                verify(!board._build, "the key finished the sheet in its call");
                deep.lookAtSheet();
                const whole = deep.planOf(board);
                compare(snap.cells, JSON.stringify(whole.cells.slice(0, snap.left)), "a tile laid by a piece stands where the whole plan puts it");
                compare(snap.rows, JSON.stringify(whole.rows.slice(0, JSON.parse(snap.rows).length)), "and its row is a row of the whole plan");
                compare(JSON.stringify(board.plan), JSON.stringify(whole), "and the sheet it made is the plan made at once");
                verify(deep.rises.length <= 3, "the sheet changed its height " + deep.rises.length + " times: " + deep.rises.join(" "));
                compare(board.contentHeight, whole.height + board.footRoom, "it ends at the height of the whole plan");
                const last = whole.cells[whole.cells.length - 1];
                // on a busy PC the last tile comes a frame later
                const held = () => board._tiles[board.entries[board.entries.length - 1].path];
                tryVerify(() => held() && Math.abs(held().y - last.y) < 1, 5000, "and the last file stands where the whole plan puts it");

                // by days a big folder is laid at once, under its headings
                main.navigate(other);
                wait(400);
                main.chooseLayout(Config.daysLayout);
                main.navigate(three);
                tryVerify(() => main.currentPath === three, 8000);
                tryVerify(() => main.activeListing.plan.heads.length > 0, 8000, "a big folder by days has its days");
                compare(main.activeListing.plan.cells.length, main.shownFiles.length, "and all its files");
                main.navigate(other);
                wait(400);
                main.chooseLayout(Config.tilesLayout);

                // 6. the details list by name: a big folder is sorted once, in the tick
                // of its reply, and the folder that is left is not sorted again.
                main.navigate(other);
                wait(400);
                main.chooseLayout(Config.detailsLayout);
                tryVerify(() => main.detailsView, 3000);
                main.goUp();
                tryVerify(() => main.currentPath === docs, 5000);
                wait(300);
                Tally.sorted.length = 0;
                deep.pathLater = "";
                main.navigate(big);
                tryVerify(() => deep.pathLater !== "", 5000);
                compare(deep.pathLater, docs, "the big folder is not shown yet");
                compare(deep.sortsLater, 1, "and its order is worked out in the tick of the reply");
                tryVerify(() => main.currentPath === big && main.shownFiles.length === 600, 8000);
                wait(300);
                compare(Tally.sorted.length, 1, "going into a big folder sorts it once at most");
                compare(main.shownFiles[0].name, "f001.txt", "and it stands in that order");
                compare(main.shownFiles[599].name, "f600.txt");
                Tally.sorted.length = 0;
                Tally.gone.length = 0;
                const leaving = main.files;
                main.goUp();
                tryVerify(() => main.currentPath === docs, 8000);
                wait(300);
                compare(Tally.sorted.length, 0, "going up from a big folder sorts no big list");
                verify(Tally.gone.some(list => list === leaving), "and the list that was left is let go");

                // 7. the rows of another folder come in turns; all of them are there at
                // once for the pointer, the keys and the scroll bar.
                const hundred = home + "/hundred", forty = home + "/forty";
                const view = main.activeListing;
                const rows = view.rows;
                const turns = findChild(view, "rowFiller");
                verify(turns !== null);
                const room = view.room;
                const bar = () => deep.walk(main, []).find(kid => kid.view === rows && kid.placeOf !== undefined);
                const away = () => { deep.filler = null; main.navigate(other); tryVerify(() => main.currentPath === other, 5000); wait(100); };
                const landHeld = () => {
                    away();
                    view.room = 0;
                    deep.filler = turns;
                    main.navigate(hundred);
                    tryVerify(() => main.currentPath === hundred && rows.count === 101, 5000);
                    wait(150);
                };
                const drawAll = () => {
                    turns.start();
                    tryVerify(() => !view.filling, 5000);
                    wait(50);
                };

                // the same folder with room for every row, to compare with
                view.room = 100000;
                main.navigate(hundred);
                tryVerify(() => main.currentPath === hundred && rows.count === 101, 5000);
                wait(150);
                verify(!view.filling);
                const said = {};
                for (const row of deep.rowsOf(view)) said[row.modelData.path] = deep.wordsOf(row);
                const sizes = JSON.stringify(view.sizes), tall = rows.contentHeight;
                const barSize = bar().size, barShown = bar().visible;

                console.log("BIGFOLDER rows a");
                landHeld();
                let there = deep.rowsOf(view);
                verify(there.length > 5 && view.filling);
                for (const row of there) {
                    verify(!row.drawn, "no row is drawn right after landing: " + row.modelData.name);
                    compare(deep.fields(row, []).length, 0, "and none says a word");
                }
                compare(rows.count, 101, "the number of rows is the final one");
                compare(rows.contentHeight, tall, "and so is the height");
                compare(rows.contentHeight, 101 * view.rowHeight + view.footRoom);
                compare(bar().visible, barShown, "and the scroll bar");
                compare(bar().size, barSize);
                compare(JSON.stringify(view.sizes), sizes, "and the widths of the columns");

                console.log("BIGFOLDER rows b");
                const second = rows.itemAtIndex(2), third = rows.itemAtIndex(3);
                mouseClick(second, 40, view.rowHeight / 2);
                compare(main.chosenPath, second.modelData.path, "a click on a row that is not drawn chooses its file");
                keyClick(Qt.Key_Down);
                compare(main.chosenPath, third.modelData.path, "Down chooses the next file");
                verify(!third.drawn);
                keyClick(Qt.Key_End);
                compare(main.chosenPath, hundred + "/f100.txt", "End chooses the last file");
                wait(100);
                const foot = rows.itemAtIndex(100);
                verify(foot && !foot.drawn && !second.drawn, "all before anything is drawn");
                drawAll();
                verify(foot.drawn && foot.isSelected && deep.wash(foot).selected, "once drawn it shows as chosen");

                landHeld();
                const dir = rows.itemAtIndex(0);
                compare(dir.modelData.path, hundred + "/a-sub");
                verify(!dir.drawn);
                mouseDoubleClickSequence(dir, 40, view.rowHeight / 2);
                tryVerify(() => main.currentPath === hundred + "/a-sub", 5000, "a double click on a row that is not drawn opens it");

                console.log("BIGFOLDER rows c");
                landHeld();
                there = deep.rowsOf(view);
                const order = [];
                there.forEach((row, at) => row.drawnChanged.connect(() => order.push(at)));
                drawAll();
                compare(order.join(" "), there.map((row, at) => at).join(" "), "the rows are drawn from the top");
                for (const row of deep.rowsOf(view)) {
                    verify(row.drawn, "when the turns are through every row in sight is drawn: " + row.modelData.name);
                    compare(deep.wordsOf(row), said[row.modelData.path], "and says what it says when all are drawn at once");
                }

                console.log("BIGFOLDER rows d");
                landHeld();
                verify(view._waiting.length > 5, "rows of the first folder wait");
                deep.leaving = hundred + "/";
                main.navigate(forty);
                tryVerify(() => main.currentPath === forty && rows.count === 40, 5000);
                deep.leaving = "";
                compare(deep.stale.length, 0, "none of the first folder's rows wait any more");
                wait(150);
                verify(view._waiting.length > 5 && view._waiting.every(row => row.modelData.path.startsWith(forty + "/")), "only the second folder's rows wait");
                drawAll();
                for (const row of deep.rowsOf(view)) verify(row.drawn, "and all of them get drawn");

                // the same when the tiles become the details list
                main.chooseLayout(Config.tilesLayout);
                tryVerify(() => !main.detailsView, 3000);
                wait(300);
                main.chooseLayout(Config.detailsLayout);
                turns.stop();
                tryVerify(() => main.detailsView && rows.count === 40, 3000);
                wait(150);
                verify(view._waiting.length > 5, "after a change of view the rows wait for their turn");
                drawAll();
                for (const row of deep.rowsOf(view)) verify(row.drawn, "and all of them get drawn after it");

                console.log("BIGFOLDER rows e");
                away();
                view.room = 0;
                main.navigate(hundred);
                tryVerify(() => main.currentPath === hundred && rows.count === 101, 5000);
                tryVerify(() => !view.filling, 5000);
                wait(100);
                const fill = () => deep.fills.push(view.filling);
                view.fillingChanged.connect(fill);
                rows.contentY = rows.originY + 60 * view.rowHeight;
                wait(100);
                const low = rows.itemAtIndex(62);
                verify(low && low.drawn, "a row that comes with scrolling is drawn at once");
                for (const row of deep.rowsOf(view)) verify(row.drawn, "drawn at once: " + row.modelData.name);
                rows.contentY = rows.originY;
                wait(100);
                Backend.operation("createFile", { path: hundred, name: "0.txt" }, () => {});
                tryVerify(() => rows.count === 102, 8000);
                wait(150);
                compare(rows.itemAtIndex(0).modelData.name, "0.txt");
                for (const row of deep.rowsOf(view)) verify(row.drawn, "a file that comes into the open folder is drawn at once: " + row.modelData.name);
                compare(deep.fills.length, 0, "and no turns are started for it");
                view.fillingChanged.disconnect(fill);
                view.room = room;

                // a tab lands like a folder: the panel is told once, and the rows
                // come in turns, already there for the pointer and the keys
                console.log("BIGFOLDER tabs");
                const wide = main.Window.window.width, preview = Config.showPreview;
                main.Window.window.width = 1300;
                Config.setShowPreview(true);
                tryVerify(() => !main.isCompact, 3000);
                const beside = findChild(main, "previewPane");
                const first = main.activeTabId;
                main.selectShown(main.shownFiles[2]);
                const mine = main.shownFiles[2].path;
                const second_ = main.newTab(forty);
                tryVerify(() => main.currentPath === forty && rows.count === 40, 5000);
                main.selectShown(main.shownFiles[4]);
                const theirs = main.shownFiles[4].path;
                wait(200);
                compare(beside.path, theirs);
                const heard = [];
                // facts that come later set the same entry again, so each word counts once
                const hear = word => { if (!heard.includes(word)) heard.push(word); };
                const onPath = () => hear("path " + beside.path);
                const onEntry = () => hear("entry " + (beside.entry ? beside.entry.path : ""));
                beside.pathChanged.connect(onPath);
                beside.entryChanged.connect(onEntry);
                view.room = 0;
                deep.filler = turns;
                main.selectTab(first);
                // in the tick of the change: the choice is the tab's, the panel not yet told
                compare(main.selectedPaths.join(), mine);
                compare(heard.length, 0, "the panel is not told in the middle of the change: " + heard.join());
                wait(150);
                compare(heard.sort().join(), ["entry " + mine, "path " + mine].join(), "told once, of the tab that is open");
                verify(view._waiting.length > 5 && view.filling, "the rows of the other folder come in turns");
                const next = rows.itemAtIndex(3);
                verify(!next.drawn);
                keyClick(Qt.Key_Down);
                compare(main.selectedPaths.join(), next.modelData.path, "Down before a row is drawn");
                const tapped = rows.itemAtIndex(5);
                verify(!tapped.drawn);
                mouseClick(tapped, 40, view.rowHeight / 2);
                compare(main.selectedPaths.join(), tapped.modelData.path, "and so does a click");
                drawAll();
                heard.length = 0;
                main.selectTab(second_);
                wait(150);
                compare(heard.sort().join(), ["entry " + theirs, "path " + theirs].join(), "and once on the way back");
                beside.pathChanged.disconnect(onPath);
                beside.entryChanged.disconnect(onEntry);
                drawAll();
                main.closeTab(second_);
                wait(150);
                deep.filler = null;
                view.room = room;
                main.clearSelection();
                Config.setShowPreview(preview);
                main.Window.window.width = wide;
                wait(150);
                // 8. the panel beside the files is told once for a landing, and it
                // never speaks of one folder with the name of another.
                main.chooseLayout(Config.tilesLayout);
                tryVerify(() => !main.detailsView, 3000);
                main.Window.window.width = 1300;
                wait(300);
                tryVerify(() => !main.isCompact, 3000, "the window is wide enough for the panel");
                Config.setShowPreview(true);
                main.navigate(other);
                wait(300);
                deep.pane = findChild(main, "previewPane");
                verify(deep.pane !== null, "the panel stands beside the files");
                deep.tells = []; deep.watching = true; deep.sample("before");
                main.navigate(big);
                for (let tries = 0; tries < 900 && main.files.length !== 600; tries++) wait(5);
                wait(80);
                deep.watching = false;
                const told = deep.tells;
                compare(told.filter(t => t.why === "place").length, 1, "a landing tells the panel of its folder once");
                for (const word of ["path", "count", "entry"])
                    verify(told.filter(t => t.why === word).length <= 1, "and its " + word + " once at most");
                for (const t of told.slice(1)) {
                    compare(t.path, big, "the panel never speaks of another folder than the open one");
                    compare(t.sum, t.files, "and its counts are the files of that folder: " + t.sum + " of " + t.files);
                }
                let made = 0, dressed = 0;
                for (let i = 1; i < told.length; i++) {
                    if (told[i].art && told[0].art && told[i].art !== told[0].art) made++;
                    if (told[i].button && told[0].button && told[i].button !== told[0].button) dressed++;
                }
                verify(made <= 1, "the panel's picture was made " + made + " times in the landing");
                verify(dressed <= 1, "and its buttons " + dressed + " times");
                console.log("BIGFOLDER pane told " + told.length + " times, picture " + made + ", buttons " + dressed);

                // while the panel fades in, the heading over what changed last is
                // never ahead of the buttons above it
                const latest = findChild(deep.pane, "paneLatest");
                tryVerify(() => latest.visible, 5000, "the panel says what changed last");
                wait(300);
                const heading = latest.children[0], buttons = deep.action(deep.pane).parent;
                compare(heading.text, "Changed last");
                const settled = deep.pane.settled;
                for (const at of [0, 0.3, 0.6, 0.8, 0.95]) {
                    deep.pane.settled = at;
                    verify(heading.opacity <= buttons.opacity, "at " + at + " the heading stands at " + heading.opacity + ", the buttons at " + buttons.opacity);
                }
                deep.pane.settled = 1;
                compare(heading.opacity, 1, "and at the end it is all there");
                deep.pane.settled = settled;

                // going back, after a file was chosen there
                findChild(main, "fileListPane").forceActiveFocus();
                keyClick(Qt.Key_Down);
                wait(120);
                main.navigate(other);
                wait(300);
                deep.tells = []; deep.watching = true; deep.sample("before");
                main.goBack();
                for (let tries = 0; tries < 900 && main.currentPath !== big; tries++) wait(5);
                wait(80);
                deep.watching = false;
                const back = deep.tells;
                compare(back.filter(t => t.why === "place").length, 1, "going back tells the panel of its folder once");
                for (const word of ["path", "count", "entry"])
                    verify(back.filter(t => t.why === word).length <= 1, "and its " + word + " once at most");
                for (const t of back.slice(1)) {
                    compare(t.path, big, "going back speaks of the folder it goes to");
                    compare(t.sum, t.files, "and counts its files");
                }
                made = 0; dressed = 0;
                for (let i = 1; i < back.length; i++) {
                    if (back[i].art && back[0].art && back[i].art !== back[0].art) made++;
                    if (back[i].button && back[0].button && back[i].button !== back[0].button) dressed++;
                }
                verify(made <= 1, "going back makes the picture " + made + " times");
                verify(dressed <= 1, "and the buttons " + dressed + " times");

                // a landing in the middle of another, both before the next frame: the
                // panel hears of the last one alone, and of a choice made right after
                main.navigate(docs);
                tryVerify(() => main.currentPath === docs, 5000);
                wait(300);
                const listed = (dir, names) => names.map(name => ({ name: name, path: dir + "/" + name, kind: "text" }));
                const land = (id, dir, names) => {
                    main._tabListingPending[main.activeTabId] = id;
                    main._showListing(main.activeTabId, id, dir, listed(dir, names), "s" + id);
                };
                deep.tells = []; deep.watching = true;
                land(9001, big, ["f001.txt", "f002.txt"]);
                land(9002, other, ["p.txt", "q.txt", "r.txt"]);
                wait(150);
                deep.watching = false;
                compare(deep.tells.filter(t => t.why === "place").length, 1, "two landings in a frame tell the panel once");
                for (const t of deep.tells) {
                    compare(t.path, other, "and never of the folder that was passed");
                    compare(t.sum, 3);
                }

                land(9003, big, ["f001.txt", "f002.txt"]);
                main.selectShown(main.shownFiles[1]);
                wait(150);
                compare(deep.pane.path, big + "/f002.txt", "a choice made right after a landing is shown");
                compare(deep.pane.entry.name, "f002.txt");

                main.selectedPaths = [big + "/f001.txt", big + "/f002.txt"];
                main.selectedPaths = [big + "/f002.txt", big + "/f001.txt"];
                wait(50);
                compare(deep.pane.path, main.selectedPath, "with several chosen the panel knows the one that leads");

                Config.setShowPreview(false);
                main.Window.window.width = 900;

                console.log("BigFolder passed");
                Qt.quit();
            }
        }
    }
}
