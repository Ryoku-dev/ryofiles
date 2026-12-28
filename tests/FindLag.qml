// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by find-lag.sh. It closes the find
// bar once, in the shape SLOW_SHAPE says and the way SLOW_WAY says, and says how
// long the window stood still while it closed. A pause is the longest gap between
// two frames, not the length of one frame: a blocked window draws nothing.
//
// Shapes: plain is the open bar with nothing typed, asked the bar grown into its
// sheet with words and rows in it, listed the rows shown in place of the folder,
// filters the listed shape with a filter on. SLOW_FILES says how many files the
// folder holds. The MOVEMENT line is the closing as it happens, one note every
// tick: tests/find-frames.py draws its pictures. The sheet is 34 tall when it is
// down, and its rows are shown when the second number of rows is above nought.
// `at` is how far the rows have come in, in hundredths.
import QtQuick
import QtTest
import Quickshell
import "Singletons"

ShellRoot {
    FloatingWindow {
        id: window
        implicitWidth: 1000
        implicitHeight: 700
        visible: true
        MainWindow {
            id: main
            anchors.fill: parent
        }

        Component {
            id: lone
            Answer {}
        }

        FrameAnimation {
            id: frames
            property bool counting: false
            property real worst: 0
            property int tallies: 0
            property real last: 0
            property var gaps: []
            running: true
            // measured with the clock, not with frameTime, so the unit cannot lie
            onTriggered: {
                const at = Date.now();
                if (counting) {
                    tallies++;
                    if (last) {
                        const gap = at - last;
                        if (gap > 40) gaps.push(gap);
                        worst = Math.max(worst, gap);
                    }
                }
                last = at;
            }
        }

        // What the closing must not cost: the folder under the bar is the same
        // before and after, so its results never take its place on the way out
        // and it is not laid out anew.
        Connections {
            target: main
            function onShowsResultsChanged() { if (probe.closing && main.showsResults) probe.flashed++; }
            function onFilesChanged() { if (probe.closing) probe.relisted++; }
        }
        Connections {
            target: Backend
            function onListing() { if (probe.closing) probe.reads++; }
        }

        TestCase {
            id: probe
            name: "findlag"
            property bool finished: false
            when: main.usingBackend && main.files.length > 0
            readonly property string shape: Quickshell.env("SLOW_SHAPE") || "plain"
            readonly property string shots: Quickshell.env("SLOW_SHOTS") || ""
            readonly property string way: Quickshell.env("SLOW_WAY") || "escape"
            property var bar: null
            property var field: null
            property var sheet: null
            property var board: null
            property var outside: null
            property var samples: []
            property var checks: []
            property real closed: 0
            property bool closing: false
            property int flashed: 0
            property int relisted: 0
            property int reads: 0
            // the folder is not asked for in the step that closes: its answer would
            // be walked file by file while the bar is still moving
            function quiet() {
                const asked = Object.values(Backend._pending).filter(one => one.kind === "listDir").length;
                check(asked === 0, "the closing starts no reading of the folder (" + asked + ")");
            }

            // a plain note instead of TestCase.verify: a failed verify ends the run
            // here without a word, which is the last thing a check should do
            function check(ok, text) {
                checks.push((ok ? "ok " : "BAD ") + text);
            }

            function words(text) {
                for (let i = 0; i < text.length; i++) keyClick(text.charAt(i));
            }

            function note() {
                if (!bar) return;
                samples.push(String(Math.round(Date.now() - closed)).padStart(4, " ")
                    + " bar " + Math.round(bar.width) + "x" + Math.round(bar.height)
                    + " want " + Math.round(bar.wide)
                    + " sheet " + (sheet && sheet.visible ? Math.round(sheet.height) + "/" + Math.round(sheet.pose.h) : "-")
                    + " rows " + main.searchResults.length
                    + "/" + (sheet ? sheet.shown.length : -1)
                    + (main.searchPending ? "?" : "")
                    + " at " + (sheet ? Math.round(sheet.settled * 100) : -1)
                    + " open " + (main.searchBarOpen ? 1 : 0)
                    + (main.asking ? "A" : "")
                    + " entries " + (board ? board.count : -1)
                    + " tiles " + (board ? board.children.length : -1));
                // SLOW_SHOTS asks for the real frames, which costs time per frame,
                // so the gap runs leave it empty
                if (shots !== "") {
                    const which = String(samples.length).padStart(2, "0");
                    main.grabToImage(function (image) {
                        image.saveToFile(shots + "/" + shape + "-" + way + "-" + which + ".png");
                    });
                }
            }

            property int saved: 0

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

            function done() {
                frames.counting = false;
                finished = true;
                const left = frames.gaps.slice().sort((a, b) => b - a).slice(0, 4).join(",");
                console.log("LAG " + shape + "/" + way + " files=" + main.files.length
                    + " worst " + Math.round(frames.worst) + " ms in " + frames.tallies
                    + " frames, past 40 ms: " + (left || "none"));
                console.log("CHECK " + shape + "/" + way + ": "
                    + (checks.length ? checks.join(" ; ") : "none"));
                console.log("MOVEMENT " + samples.join(" | "));
                if (shots !== "") wait(1500);
                Qt.quit();
            }

            function test_close() {
                bar = findChild(main, "searchBar");
                field = findChild(main, "searchField");
                sheet = findChild(main, "answer");
                board = liveBoard(main) || findChild(main, "board");
                outside = findChild(main, "outsideClick");
                verify(bar !== null && field !== null && sheet !== null && board !== null, "parts are missing");
                // the bar opens the way the app opens it: its own call, since a
                // Quickshell Shortcut is not fed by synthetic keys here
                main.openSearchBar(false);
                tryVerify(() => main.searchBarOpen, 5000);
                if (shape !== "plain") {
                    if (shape === "filters") {
                        main.searchFilters = Object.assign(main.emptySearchFilters(), { type: "text" });
                    }
                    tryVerify(() => field.activeFocus, 5000);
                    words("file");
                    if (shape === "asked") {
                        tryVerify(() => main.asking && !main.searchPending && sheet.shown.length > 0
                            && sheet.settled > 0.99, 30000);
                    } else {
                        // Down is the reader asking for all of them in the folder
                        keyClick(Qt.Key_Down);
                        tryVerify(() => !main.asking && main.searchActive && !main.searchPending
                            && main.searchResults.length > 3, 30000);
                    }
                }
                console.log("SETUP " + shape + " rows=" + main.searchResults.length
                    + " asking=" + main.asking + " open=" + main.searchBarOpen
                    + " entries=" + board.count);
                verify(main.searchBarOpen, "the bar did not open");
                const hadRows = main.searchResults.length;
                // a sheet on its way out still carries the rows it is closing over
                const held = rows => {
                    wait(120);
                    check(bar.width < startW - 1 || !sheet.visible || sheet.height < startH - 1,
                        "the movement begins in the frame after the key");
                    if (rows && sheet.visible && !main.asking) {
                        check(sheet.shown.length > 0,
                        "the closing frame keeps its rows (" + sheet.shown.length + " of " + rows + ")");
                        // what is drawn, not only what is held
                        const hit = findChild(sheet, "hit-0");
                        check(hit !== null && hit.visible, "the closing sheet still draws its rows");
                    }
                };
                wait(400);
                frames.worst = 0;
                frames.tallies = 0;
                frames.gaps = [];
                samples = [];
                const startW = bar.width;
                const startH = sheet.visible ? sheet.height : 0;
                closing = way === "escape" || way === "cross";
                closed = Date.now();
                frames.counting = true;
                recorder.start();
                if (way === "again") {
                    // closed and opened again before the sheet is down: it must not
                    // still hold the answers of the line that is gone
                    mouseClick(findChild(main, "searchCloseButton"));
                    wait(30);
                    check(sheet.visible, "the bar is opened again while it closes");
                    main.openSearchBar(false);
                    tryVerify(() => field.activeFocus, 5000);
                    check(sheet.said || sheet.shown.length === 0,
                        "a bar opened on an empty line has no rows (" + sheet.shown.length + ")");
                    words("file-0001");
                    tryVerify(() => !main.searchPending && main.searchResults.length === 1, 10000);
                    wait(100);
                    check(sheet.shown.length === 1 && sheet.shown[0].path === main.searchResults[0].path,
                        "the rows are those of the new words (" + sheet.shown.length + ")");
                    // the sheet on its own: what it was told while it closed must be
                    // what it shows when it opens, whichever of the two is told first
                    const own = lone.createObject(window.contentItem, { bar: Qt.rect(0, 0, 340, 34), floor: 500, middle: 400 });
                    const row = name => ({ name: name, path: "/nowhere/" + name, kind: "file", parent: "/nowhere" });
                    const rows = () => own.shown.map(entry => entry.name).join(",");
                    own.line = "old";
                    own.open = true;
                    own.hits = [row("old")];
                    wait(100);
                    own.open = false;
                    own.hits = [row("new")];
                    own.line = "new";
                    wait(20);
                    check(own.visible && rows() === "old", "a closing sheet keeps what it had (" + rows() + ")");
                    own.open = true;
                    check(rows() === "new", "a sheet opened while it closes shows the new rows (" + rows() + ")");
                    own.open = false;
                    own.hits = [];
                    own.line = "";
                    wait(20);
                    own.open = true;
                    check(rows() === "", "a sheet opened on an empty line has no rows (" + rows() + ")");
                    own.destroy();
                } else if (way === "cross") { mouseClick(findChild(main, "searchCloseButton")); quiet(); held(hadRows); }
                else if (way === "beside") { mouseClick(outside, 300, 180); quiet(); held(hadRows); }
                else {
                    // out of the field, where Escape belongs; the listed shapes gave it
                    // to the folder, and a Shortcut here cannot be fed by synthetic keys
                    if (!field.activeFocus) main.clearSearch();
                    else keyClick(Qt.Key_Escape);
                    quiet();
                    // words are emptied first, which is a step and not a close
                    wait(150);
                    if (shape === "asked" && main.searchBarOpen) {
                        check(main.searchResults.length === 0,
                            "an emptied line drops its answers at once");
                    }
                    if (main.searchBarOpen && field.activeFocus) {
                        console.log("TWICE at " + Math.round(Date.now() - closed) + " ms");
                        const back = main.searchResults.length;
                        keyClick(Qt.Key_Escape);
                        quiet();
                        held(back);
                    } else {
                        held(main.searchResults.length);
                    }
                }
                // the movement is over in a few tenths of a second
                wait(1500);
                recorder.stop();
                frames.counting = false;
                if (closing) {
                    check(reads === 0, "a watched folder that did not change is not read again (" + reads + ")");
                    check(flashed === 0, "the folder keeps its place on the way out (" + flashed + " times the results took it)");
                    check(relisted === 0, "a folder that did not change is not laid out anew (" + relisted + " times)");
                    closing = false;
                }
                if (main.searchBarOpen && way !== "again") console.log("WAY " + way + " left the bar open");
                done();
            }

        }

        // one note of the movement every 50 ms
        Timer {
            id: recorder
            interval: 50
            repeat: true
            onTriggered: probe.note()
        }

        // a harness that cannot start says so instead of running empty
        Timer {
            interval: 40000
            running: true
            onTriggered: {
                if (probe.finished) return;
                console.log("NOT RUN files=" + main.files.length + " backend=" + main.usingBackend);
                Qt.quit();
            }
        }
    }
}
