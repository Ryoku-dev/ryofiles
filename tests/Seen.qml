// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by seen.sh.
import QtQuick
import QtTest
import Quickshell
import Quickshell.Io
import Lithic
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 1280
        implicitHeight: 800
        FileView {
            id: desktop
            path: Quickshell.env("XDG_CONFIG_HOME") + "/ryoku/desktop.json"
        }
        MainWindow {
            id: main
            anchors.fill: parent
        }
        Case {
            when: main.usingBackend && main.files.length === 5
            function part(name) { return findChild(main, name); }
            function pick(start) {
                const file = main.shownFiles.find(file => file.name.startsWith(start));
                main.pickFile(file.path, Qt.NoModifier);
                return file;
            }
            function step(name) { console.info("Seen: " + name); }
            function test_seen() {
                step("a long name stays inside Rename");
                pick("The minutes");
                main.startRename([main.selectedPath]);
                const asks = part("operationDialog"), says = findChild(asks.contentItem, "operationLabel");
                tryCompare(asks, "opened", true);
                verify(says.visible && says.text.includes("final version 3") && !says.truncated, says.text);
                verify(says.width <= asks.width && says.contentWidth <= says.width, says.contentWidth + " in " + says.width);
                asks.close();
                tryCompare(asks, "visible", false);

                step("a file no picture can be made of shows its kind");
                pick("broken");
                const pane = part("previewPane");
                tryVerify(() => pane.refused, 5000, "the backend has no picture of it");
                tryVerify(() => findChild(pane, "kindSign") && findChild(pane, "kindSign").visible, 2000, "an empty plate");
                main.chooseView(Config.detailsLayout);
                tryVerify(() => {
                    const row = main.activeListing.rows.itemAtIndex(main.shownFiles.findIndex(file => file.name === "song.mp3"));
                    const sign = row && findChild(row, "kindSign");
                    return sign && sign.visible;
                }, 3000, "a sound has no sign in the details");
                main.chooseView(Config.tilesLayout);


                step("every row of the menu has its sign's room, and the panel's says when there is no room for it");
                const menu = part("viewMenuItems"), row = action => menu.items.find(item => item.menuAction === action);
                compare(menu.items.filter(item => !item.divider && !item.glyph).map(item => item.label).join(), "");
                compare(menu.items.find(item => item.label === "View size").shortcut, Config.sizeSummary);
                verify(row("togglePreview").glyph === "check" && !row("togglePreview").disabled);
                main.navigate(main.homePath);
                tryVerify(() => main.overview && row("togglePreview").disabled && row("togglePreview").glyph !== "check");
                main.goBack();
                tryVerify(() => !main.overview && !row("togglePreview").disabled);


                step("work that failed says so");
                const task = main.startTask("copy", "Copying", 3);
                main.advanceTask(task, 1);
                main.finishTask(task, false);
                tryVerify(() => part("work-" + task) && findChild(part("work-" + task), "workStatus").text.startsWith("Failed"), 3000);


                step("what happened can be read while files are carried and work stands above it");
                const bar = part("searchBar"), told = part("noticeWords");
                main.clipboard = { mode: "cut", paths: [main.shownFiles[0].path] };
                for (const wide of [1280, 640]) {
                    main.Window.window.width = wide;
                    main.setNotice("The minutes of the yearly meeting could not be read: you may not open this folder", true);
                    tryVerify(() => main.width === wide && told.visible);
                    tryVerify(() => !told.truncated && told.height <= bar.line, 3000, wide + ": " + told.width + " of " + told.implicitWidth);
                }
                main.setNotice("", false);
                verify(part("carried").visible, "the carried files are back");
                main.Window.window.width = 1280;
                main.clipboard = null;
                main.dismissTask(task);


                step("the details keep the names readable in a small window");
                main.chooseView(Config.detailsLayout);
                main.Window.window.width = 640;
                tryVerify(() => main.width === 640 && main.activeListing.sizes.name >= 150, 3000, String(main.activeListing.sizes.name));
                compare(main.activeListing.columnKeys.join(), "name,size,modified");
                main.Window.window.width = 1280;
                tryVerify(() => main.activeListing.columnKeys.join() === "name,type,size,modified");


                step("the width of a column can be drawn in a small window too, and drawn widths do not cost the names");
                const table = main.activeListing;
                const draw = (name, by) => {
                    const it = findChild(table, name), at = it.mapToItem(main, it.width / 2, it.height / 2);
                    mousePress(main, at.x, at.y);
                    for (let way = 4; way <= Math.abs(by); way += 4) mouseMove(main, at.x + Math.sign(by) * way, at.y);
                    mouseRelease(main, at.x + by, at.y);
                };
                for (const width of [640, 520]) for (const [grip, by] of [["columnGrip0", -160], ["columnGrip0", 160], ["columnGrip1", 160]]) {
                    Config.layout.detailWidths = "{}";
                    main.Window.window.width = width;
                    tryVerify(() => main.width === width);
                    wait(100);
                    if (!findChild(table, grip)) continue;
                    draw(grip, by);
                    verify(Config.layout.detailWidths !== "{}" && !table.draftWidths && !table.heldKeys, width + " " + grip + " " + by + ": it was let go under the hand");
                }
                Config.layout.detailWidths = "{}";
                main.Window.window.width = 1280;
                tryVerify(() => table.columnKeys.length === 4);
                draw("columnGrip2", 12);
                verify(Config.layout.detailWidths.includes("type"));
                main.Window.window.width = 640;
                tryVerify(() => table.columnKeys.join() === "name,size,modified" && table.sizes.name >= 150, 3000, table.columnKeys + " " + table.sizes.name);
                draw("columnHead-size", 160);
                compare(Config.layout.detailColumns, "name,type,modified,size");
                Config.layout.detailColumns = "name,type,size,modified";
                Config.layout.detailWidths = "{}";
                main.Window.window.width = 1280;
                tryVerify(() => table.columnKeys.length === 4);
                main.chooseView(Config.tilesLayout);


                step("a page has an edge on a light sheet");
                const page = findChild(main.activeListing.itemAtIndex(main.shownFiles.findIndex(file => file.name === "a.txt")), "firstWords");
                verify(page.prose && page.strokeWidth === 1 && (Lithic.dark || page.strokeColor.a === 1 && !Qt.colorEqual(page.strokeColor, page.fill)));


                step("Properties keeps the distance of the other dialogs");
                pick("a.txt");
                main.openProperties([main.selectedPath]);
                const facts = part("propertiesDialog");
                tryCompare(facts, "opened", true);
                compare(facts.leftPadding, asks.leftPadding);
                verify(facts.y >= 0 && facts.y + facts.height <= main.height, facts.y + " " + facts.height);
                facts.close();
                tryCompare(facts, "visible", false);


                step("a move that lost the tags and notes says so, and picking a file does not wipe it");
                const known = Object.keys(Backend._pending);
                main.runOperations("move", main.pathFields([main.currentPath + "/a.txt"], { target: main.currentPath + "/folder" }), "Moved 1 item");
                const move = Object.keys(Backend._pending).find(id => !known.includes(id));
                Backend._dispatch(JSON.stringify({ id: Number(move), ok: true, crossDevice: true, notesLost: true, result: main.currentPath + "/folder/a.txt" }));
                compare(main.notice, "Moved 1 item; tags and notes were not kept, this drive cannot hold them");
                wait(500);
                pick("song");
                compare(main.notice, "Moved 1 item; tags and notes were not kept, this drive cannot hold them");


                step("the way back over two disks is offered, and it is this move that is taken back");
                const last = main.operationHistory.undo[main.operationHistory.undo.length - 1];
                verify(last && last.kind === "move" && last.items[0].across, JSON.stringify(last));
                main.undo();
                tryCompare(main, "notice", "Undid move of 1 item");
                tryVerify(() => main.shownFiles.some(file => file.name === "a.txt"), 3000, "it is not back");
                verify(main.operationHistory.redo[0].items[0].across, "done again it would be refused");
                main.setNotice("Copied 1 item", false);
                pick("broken");
                compare(main.notice, "");


                step("the window has its own X in its corner, on Home and in a folder, and what stands there makes room");
                const x = part("closeWindow"), box = item => item.mapToItem(main, 0, 0, item.width, item.height);
                const apart = (name, from) => {
                    const it = findChild(main, name);
                    if (!it || !it.visible || !it.opacity) return true;
                    const a = box(from || x), b = box(it);
                    return b.x + b.width <= a.x || b.y >= a.y + a.height;
                };
                for (const width of [1280, 640, 480]) for (const home of [true, false]) {
                    main.Window.window.width = width;
                    if (home) main.navigate(main.homePath);
                    else if (main.overview) main.goBack();
                    const at = width + (home ? " Home" : " folder");
                    tryVerify(() => main.width === width && main.overview === home, 3000, at);
                    wait(900);
                    verify(x.visible && box(x).x + box(x).width > width - 20 && box(x).y < 20, at + " " + box(x));
                    for (const name of ["viewTools", "homeSpace", "leaveFolder", "folderName"]) verify(apart(name), at + ": " + name);
                    if (home && width === 1280) fuzzyCompare(box(part("homeSpace")).y + part("homeSpace").height / 2, box(x).y + x.height / 2, 0.6);
                    if (!home) verify(apart("leaveFolder", part("viewTools")), at + ": the views lie over the tab");
                }
                main.Window.window.width = 1280;
                desktop.setText('{"desktop":{"appearance":{"titleBars":true}}}');
                tryVerify(() => !x.visible && main.cornerWidth === 0, 3000, "two of them under a title bar");
                desktop.setText('{"desktop":{"appearance":{"titleBars":false}}}');
                tryVerify(() => x.visible && main.cornerWidth > 0);


                step("how many were found is told whole in a small window");
                main.navigate(main.homePath + "/Documents");
                tryVerify(() => !main.overview);
                for (const width of [620, 480, 1280]) {
                    main.Window.window.width = width;
                    tryCompare(main, "width", width);
                    main.openSearchBar();
                    const line = part("searchField");
                    line.forceActiveFocus();
                    line.text = "broken";
                    const tells = () => [part("foundInRow"), part("foundAbove")].filter(label => label && label.visible);
                    tryVerify(() => tells().length === 1 && tells()[0].text === "1 found. Enter opens it.", 5000, width + ": " + tells().map(label => label.text));
                    wait(500);
                    verify(!tells()[0].truncated, width + ": it is cut");
                    if (width === 620) grabImage(main).save("/tmp/found.png");
                    keyClick(Qt.Key_Escape);
                    wait(300);
                    keyClick(Qt.Key_Escape);
                    wait(300);
                }


                step("what lands in a folder that is a shortcut is chosen there");
                main.navigate(main.homePath + "/Shortcut");
                tryVerify(() => main.shownFiles.length === 1);
                const before = Object.keys(Backend._pending);
                main.runOperations("copy", main.pathFields([main.homePath + "/Documents/song.mp3"], { target: main.currentPath }), "Copied 1 item");
                const copy = Object.keys(Backend._pending).find(id => !before.includes(id));
                Backend._dispatch(JSON.stringify({ id: Number(copy), ok: true, result: main.homePath + "/../real/came.txt" }));
                tryCompare(main, "selectedPath", main.homePath + "/Shortcut/came.txt");


                step("Properties fits a low window, and the keys reach all of it");
                main.navigate(main.homePath + "/Documents");
                tryVerify(() => !main.overview && main.shownFiles.length > 3);
                main.Window.window.width = 480;
                main.Window.window.height = 560;
                tryVerify(() => main.width === 480 && main.height === 560);
                pick("a.txt");
                main.openProperties([main.selectedPath]);
                tryCompare(facts, "opened", true);
                wait(500);
                verify(facts.y >= 0 && facts.y + facts.height <= main.height, facts.y + " " + facts.height);
                const held = () => main.Window.window.activeFocusItem, reached = [];
                for (let press = 0; press < 12; press++) {
                    const it = held();
                    if (it && it.objectName.startsWith("perm_")) {
                        const at = it.mapToItem(main, 0, 0).y;
                        verify(at >= facts.y && at + it.height <= facts.y + facts.height - facts.bottomPadding - 30, it.objectName + " is chosen out of sight");
                        reached.push(it.objectName);
                    }
                    keyClick(Qt.Key_Tab);
                }
                verify(reached.includes("perm_owner_read") && reached.includes("perm_other_exec"), "reached " + reached);
                grabImage(main).save("/tmp/low.png");
                facts.close();
                tryCompare(facts, "visible", false);


                step("what to do with an answer does not lie on where to look");
                main.openSearchBar();
                part("searchField").text = "broken";
                tryVerify(() => part("keepSearch") && part("keepSearch").visible, 5000);
                wait(400);
                verify(apart("keepSearch", part("searchScope")) && apart("keepSearch", part("searchFilterButton")), "it lies on them");
                verify(box(part("keepSearch")).x >= 0);
                grabImage(main).save("/tmp/keep.png");
                keyClick(Qt.Key_Escape);
                wait(300);
                keyClick(Qt.Key_Escape);
                wait(300);


                step("a file that comes back to a taken name says which one it has now, and keeps it in the way on");
                main.operationHistory = ({ undo: [{ kind: "trash", items: [{ from: main.homePath + "/Documents/a.txt", to: "/t/files/a.txt" }] }], redo: [] });
                const sent = Object.keys(Backend._pending);
                main.undo();
                const restore = Object.keys(Backend._pending).find(id => !sent.includes(id));
                Backend._dispatch(JSON.stringify({ id: Number(restore), ok: true, result: main.homePath + "/Documents/a (1).txt" }));
                tryCompare(main, "notice", "Restored 1 item; Renamed to a (1).txt");
                compare(main.operationHistory.redo[0].items[0].from, main.homePath + "/Documents/a (1).txt");


                step("the way back from another disk can be held and stopped, and what is left can still be taken back");
                const far = n => ({ from: main.homePath + "/Documents/f" + n, to: "/t/f" + n, across: true });
                main.operationHistory = ({ undo: [{ kind: "move", items: [1, 2, 3, 4, 5, 6].map(far) }], redo: [] });
                const others = Object.keys(Backend._pending);
                const mine = () => Object.keys(Backend._pending).filter(id => !others.includes(id) && Backend._pending[id].cmd === "move").map(Number);
                main.undo();
                const four = mine(), job = main.tasks.find(one => !one.finished).id;
                compare(four.length, 4);
                main.pauseTask(job, true);
                verify(main.tasks.find(one => one.id === job).paused, "Pause does nothing");
                Backend._dispatch(JSON.stringify({ id: four[0], ok: true, result: far(1).from }));
                compare(mine().length, 3, "it went on while held");
                main.pauseTask(job, false);
                compare(mine().length, 4);
                main.pauseTask(job, true);
                Backend._dispatch(JSON.stringify({ id: four[1], ok: true, result: far(2).from }));
                main.dismissTask(job);
                mine().forEach(id => Backend._dispatch(JSON.stringify({ id: id, ok: false, code: "cancelled", error: "request cancelled" })));
                verify(!main.undoBusy, "Stop does nothing");
                verify(!main.tasks.some(one => one.id === job));
                compare(main.notice, "Stopped after 2 items");
                verify(!main.noticeIsError);
                compare(main.operationHistory.redo[0].items, [far(1), far(2)]);
                compare(main.operationHistory.undo[0].items, [far(3), far(4), far(5), far(6)]);

                console.log("Seen passed");
                Qt.quit();
            }
        }
    }
}
