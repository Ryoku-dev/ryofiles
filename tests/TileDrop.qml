// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only
// Loaded only in the disposable checkout made by tile-drop.sh, over a disk made of
// one head (tests/slowdisk.c). A folder of it is opened, so its tiles ask for their
// cards, their picture shapes and their first lines, and the reader presses a file
// while that is still running. The press is the read the disk answers first, so tile
// reading is stopped: a stopped read is not an answer, and what is still on screen
// has to ask again and get its picture. Before this was fixed the stopped read was
// kept as "nothing here", and the tile stayed plain for the session.
import QtQuick
import QtTest
import Quickshell
import "Singletons"
ShellRoot {
    FloatingWindow {
        id: window
        implicitWidth: 1100
        implicitHeight: 760
        visible: true
        MainWindow {
            id: main
            anchors.fill: parent
        }
        Component {
            id: facts
            DetailsModel {
                firstRow: 0
                visibleRows: 200
                ascending: true
                showMetadata: true
            }
        }
        TestCase {
            id: probe
            name: "tiledrop"
            property int faults: 0
            // not named check: QtTest owns that name on a TestCase
            function fault(why) {
                probe.faults++;
                console.log("TILE FAULT " + why);
            }
            // the live folder is drawn on the front paper, whose board is not the
            // first one a findChild meets
            function liveBoard(item) {
                let picked = null;
                for (const child of item.children) {
                    if (picked) break;
                    if (child.objectName === "board" && child.live) picked = child;
                    else picked = liveBoard(child);
                }
                return picked;
            }
            function paths(kind) {
                const board = liveBoard(main);
                if (!board) return [];
                return Object.keys(board._tiles).filter(path => {
                    const tile = board._tiles[path];
                    return tile && tile.modelData && tile.modelData.kind === kind;
                });
            }
            function cards() {
                return paths("dir").filter(path => {
                    const cover = Backend.covers[path];
                    return cover && cover.peek;
                }).length;
            }
            function pictures() {
                return paths("image").filter(path => {
                    const shape = Backend.shapes[path];
                    return shape && shape.width > 0;
                }).length;
            }
            function lines() {
                return paths("text").filter(path => {
                    const glance = Backend._glances["text|" + path];
                    return glance && !glance.waiting && glance.answer;
                }).length;
            }
            function read() {
                return cards() + pictures() + lines();
            }
            function settled() {
                const dirs = paths("dir"), images = paths("image"), texts = paths("text");
                return dirs.length > 0 && cards() === dirs.length
                    && images.length > 0 && pictures() === images.length
                    && texts.length > 0 && lines() === texts.length;
            }
            when: main.usingBackend && main.files.length > 0
            function test_stopped_reads_come_back() {
                // tiles read while the rest of the folder still waits for the head
                for (let i = 0; i < 20 && !read(); i++) wait(500);
                const one = main.files.filter(entry => entry.kind !== "dir");
                if (!one.length || !read()) {
                    fault("no file to press, or no tile had read (" + read() + ")");
                    Qt.quit();
                    return;
                }
                const was = read();
                // the reader opens a text the folder does not show as a tile, the way
                // the preview pane and the reading drawer ask for words. Tile reading
                // of the same disk is still running, so this is the read that must not
                // stand behind it: one movement of this disk is 150 ms, and about
                // thirty tile reads are waiting, so waiting for them is many seconds.
                const deep = paths("dir")[0] ? paths("dir")[0] + "/n0.txt" : "";
                let words = null, paneWhy = "", paneAt = 0;
                const start = Date.now();
                Backend.readText(deep, 200, text => { words = text; paneAt = Date.now(); },
                    (cause, code) => { paneWhy = cause; });
                for (let i = 0; i < 120 && words === null && !paneWhy; i++) wait(100);
                const paneMs = words === null ? Date.now() - start : paneAt - start;
                console.log("TILE the words the reader opened took " + paneMs
                    + " ms, with " + (read() - was) + " tile reads answered beside it");
                if (words === null) fault("the words the reader opened did not answer: " + paneWhy);
                // one movement of this disk is 150 ms, so a read the reader waits for
                // is answered in a few of them: eight movements is the most to stand
                if (paneMs > 1200) fault("the words the reader opened waited " + paneMs
                    + " ms behind the reading of tiles");
                // the reader clicks through the folder the way one does on a slow
                // disk: a file is selected and the window asks what it is, which is
                // the read the disk answers first, so tile reading is stopped
                let slowest = 0;
                for (let k = 0; k < 6 && k < one.length; k++) {
                    main.pickFile(one[k].path, 0);
                    let told = null, why = "", at = Date.now();
                    Backend.stat([one[k].path], stats => { told = stats; },
                        (cause, code) => { why = cause; });
                    for (let i = 0; i < 40 && told === null && !why; i++) wait(50);
                    if (told === null) {
                        fault("the read the reader pressed did not answer: " + why);
                        break;
                    }
                    if (Date.now() - at > slowest) slowest = Date.now() - at;
                    wait(1200);
                }
                console.log("TILE the slowest pressed read took " + slowest + " ms");
                for (let i = 0; i < 120 && !settled(); i++) wait(500);
                console.log("TILE tiles=" + paths("dir").length + " dir, "
                    + paths("image").length + " picture, " + paths("text").length
                    + " text; " + was + " read before the presses, " + read() + " after: "
                    + cards() + " cards, " + pictures() + " shapes, " + lines() + " lines");
                if (!settled()) {
                    fault("a tile that stayed on screen did not get its picture again ("
                        + cards() + " cards of " + paths("dir").length + ", "
                        + pictures() + " shapes of " + paths("image").length + ", "
                        + lines() + " lines of " + paths("text").length + ")");
                }
                // a preview the disk stopped answers "cancelled" like any stopped read,
                // told here as the backend tells it. Who waits for it gets the picture,
                // not the news that there is none.
                const shot = paths("image")[0];
                let made = null;
                Backend.thumbnail(shot, 640, 0, file => { made = file; });
                const id = Backend._thumbIds[Backend.thumbnailKey(shot, 640)];
                Backend._dispatch(JSON.stringify({ id: id, ok: false, code: "cancelled", error: "cancelled" }));
                for (let i = 0; i < 100 && made === null; i++) wait(100);
                if (!made) fault("a preview the disk stopped was told as no preview: " + JSON.stringify(made));
                // sizes and dates for an order are tile reading: leaving drops them,
                // a read the reader waits for stays, and a list that is still
                // shown asks again instead of showing an error
                const all = main.files.map(file => file.path);
                let tileWhy = null, kept = null;
                Backend.stat(all, () => { tileWhy = "answered"; }, (cause, code) => { tileWhy = code; }, true);
                Backend.stat([all[0]], rows => { kept = rows; }, () => {});
                Backend.cancelTileReads();
                for (let i = 0; i < 100 && (tileWhy === null || kept === null); i++) wait(100);
                if (tileWhy !== "cancelled") fault("the facts of a folder that was left were not dropped: " + tileWhy);
                if (kept === null) fault("a read the reader waits for was dropped with the tiles");
                const model = facts.createObject(window, { entries: main.files });
                wait(40);
                Backend.cancelTileReads();
                for (let i = 0; i < 100 && model.received < model.entries.length; i++) wait(100);
                const broken = main.files.filter(file => model.lookup(file.path) && model.lookup(file.path).error).length;
                if (model.received < model.entries.length || broken)
                    fault("a list whose facts were dropped has " + model.received + " of " + model.entries.length + " and " + broken + " errors");
                // headers a press stopped are not read again for a folder that was left
                Backend._shapeStall.push({ paths: [shot], tell: () => {}, tile: true });
                Backend.cancelTileReads();
                if (Backend._shapeStall.length) fault("the headers of a folder that was left wait to be read again");
                // a folder ordered by size whose facts were stopped still ends in order
                Config.layout.sortKey = "size";
                main.navigate(main.currentPath + "/f02");
                const facing = () => Object.keys(Backend._pending).find(k => Backend._pending[k].kind === "stat" && Backend._pending[k].tile);
                // twice: the batch the folder opens with, and the one the list then asks
                for (let ask = 0; ask < 2; ask++) {
                    let asked;
                    for (let i = 0; i < 600 && !(asked = facing()); i++) wait(5);
                    if (asked) Backend._dispatch(JSON.stringify({ id: Number(asked), ok: false, code: "cancelled", error: "cancelled" }));
                    else fault("the facts for the order by size were not asked for, time " + (ask + 1));
                }
                const order = () => main.shownFiles.map(file => file.name).join(" ");
                const sized = "p0.png p1.png p2.png p3.png n0.txt n1.txt n2.txt n3.txt";
                for (let i = 0; i < 100 && order() !== sized; i++) wait(100);
                if (order() !== sized) fault("a folder ordered by size stayed out of order: " + order());
                console.log(probe.faults ? "TILE fail" : "TILE ok");
                Qt.quit();
            }
        }
        // a harness that cannot start says so instead of running empty
        Timer {
            interval: 150000
            running: true
            onTriggered: {
                console.log("NOT RUN files=" + main.files.length + " backend=" + main.usingBackend);
                Qt.quit();
            }
        }
    }
}
