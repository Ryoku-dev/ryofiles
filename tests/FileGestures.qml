// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The test runner installs this entry point only in its temporary checkout.
import QtQuick
import QtQuick.Templates as T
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

        Case {
            when: main.files.length === 4

            function item(index) {
                const view = main.detailsView ? main.activeListing.rows : main.activeListing;
                return view.itemAtIndex(index).hitArea;
            }

            function select(index, modifiers = Qt.NoModifier) {
                const hit = item(index);
                mouseClick(hit, hit.width / 2, hit.height / 2, Qt.LeftButton, modifiers);
            }

            function checkBox(a, b) {
                const box = findChild(main, "selectionBox");
                const first = item(0), second = item(1);
                const from = first.mapToItem(box, -2, 1);
                const one = first.mapToItem(box, first.width / 2, first.height / 2);
                const two = second.mapToItem(box, second.width / 2, second.height / 2);
                mousePress(box, from.x, from.y, Qt.LeftButton);
                mouseMove(box, two.x, two.y, 10, Qt.LeftButton);
                verify(box.dragging);
                verify(main.highlighted.has(a) && main.highlighted.has(b));
                compare(main.highlighted.size, 2);
                // Shrinking restores the original state of the second item.
                mouseMove(box, one.x, one.y, 10, Qt.LeftButton);
                compare(main.highlighted.size, 1);
                mouseMove(box, two.x, two.y, 10, Qt.LeftButton);
                mouseRelease(box, two.x, two.y, Qt.LeftButton);
                compare(main.selectedPaths, [a, b]);

                mousePress(box, from.x, from.y, Qt.LeftButton, Qt.ControlModifier);
                mouseMove(box, one.x, one.y, 10, Qt.LeftButton);
                mouseRelease(box, one.x, one.y, Qt.LeftButton, Qt.ControlModifier);
                compare(main.selectedPaths, [b]);
                mousePress(box, from.x, from.y, Qt.LeftButton);
                mouseMove(box, one.x, one.y, 10, Qt.LeftButton);
                verify(main.highlighted.has(a) && !main.highlighted.has(b));
                keyClick(Qt.Key_Escape);
                mouseRelease(box, one.x, one.y, Qt.LeftButton);
                verify(!box.tracking);
                compare(main.selectedPaths, [b]);

                mousePress(box, from.x, from.y, Qt.LeftButton, Qt.ShiftModifier);
                mouseMove(box, one.x, one.y, 10, Qt.LeftButton);
                mouseRelease(box, one.x, one.y, Qt.LeftButton, Qt.ShiftModifier);
                compare(main.selectedPaths, [a, b]);
            }

            function checkBlank(box, point, label) {
                mousePress(box, point.x, point.y, Qt.LeftButton);
                verify(box.tracking, label + " gap captured by item");
                mouseRelease(box, point.x, point.y, Qt.LeftButton);
            }

            function checkSides(box, columns, label) {
                const first = item(0), last = item(columns - 1);
                const a = first.mapToItem(box, 0, first.height / 2);
                const b = last.mapToItem(box, 0, last.height / 2);
                const left = Math.min(a.x, b.x);
                const right = box.width - Math.max(a.x + first.width, b.x + last.width);
                verify(left >= 10, label + " left gap " + left);
                // the scroll bar's strip lies beyond it
                verify(right > 1.9, label + " right gap " + right);
                checkBlank(box, Qt.point(5, a.x <= b.x ? a.y : b.y), label + " left");
                checkBlank(box, Qt.point(box.width - 1, a.x <= b.x ? b.y : a.y), label + " right");
            }

            function checkGaps(box) {
                const originalStep = Config.sizeStep;
                for (const layout of [1, 0, Config.daysLayout, Config.detailsLayout]) {
                    main.chooseLayout(layout);
                    const view = box.view;
                    for (let step = 1; step <= Config.sizeCount; ++step) {
                        Config.setSizeStep(step);
                        view.positionViewAtBeginning();
                        wait(700);
                        const columns = main.detailsView ? 1 : view.plan.rows[0].last + 1;
                        const first = item(0);
                        const below = item(columns).mapToItem(first, 0, 0);
                        const vertical = below.y - first.height;
                        // the lines of a list lie close: a box starts beside them
                        const least = layout === 1 ? 1 : 10;
                        const label = "layout " + layout + ", step " + step;
                        checkSides(box, columns, label);
                        verify(vertical + 0.01 >= least, label + " vertical gap " + vertical);
                        if (columns > 1) {
                            const next = item(1).mapToItem(first, 0, 0);
                            const horizontal = Math.abs(next.x) - first.width;
                            verify(horizontal >= 10, label + " horizontal gap " + horizontal);
                            checkBlank(box, first.mapToItem(box, (first.width + next.x) / 2,
                                first.height / 2), label + " horizontal");
                        }
                        if (least > 5) checkBlank(box, first.mapToItem(box, first.width / 2,
                            first.height + 5), label + " vertical");
                    }
                }
                Config.setSizeStep(originalStep);
            }

            function checkBar(box) {
                const view = box.view;
                const bar = view.T.ScrollBar.vertical;
                const rail = bar.parent;
                verify(rail.visible && rail.width > 0);
                verify(rail.mapToItem(box, 0, 0).x >= box.width, "the bar and the files share no point");
                const thumb = bar.contentItem;
                verify(thumb.height > 0 && thumb.height < bar.height);
                select(0);
                // the panel comes in and the files make room for it
                wait(900);
                const selected = main.selectedPaths;
                const x = rail.width / 2;
                const start = thumb.y + thumb.height / 2;
                mousePress(rail, x, start, Qt.LeftButton);
                verify(bar.pressed && !box.tracking);
                mouseMove(rail, x, rail.height / 2, 10, Qt.LeftButton);
                verify(!view.atYBeginning && !view.atYEnd);
                mouseMove(rail, x, rail.height - 1, 10, Qt.LeftButton);
                mouseRelease(rail, x, rail.height - 1, Qt.LeftButton);
                tryVerify(() => view.atYEnd);
                compare(main.selectedPaths, selected);
                view.positionViewAtBeginning();
                tryVerify(() => view.atYBeginning && thumb.y < start);
                mouseWheel(rail, x, start, 0, -120);
                tryVerify(() => !view.atYBeginning && thumb.y > bar.topPadding);
                mouseWheel(rail, x, start, 0, 120);
                tryVerify(() => view.atYBeginning);
                compare(main.selectedPaths, selected);
                main.clearSelection();
            }

            function checkScrolling() {
                console.log("Checking item gaps at all sizes");
                main.navigate("~/many");
                tryVerify(() => main.shownFiles.length === 60);
                const box = findChild(main, "selectionBox");
                checkGaps(box);
                for (const layout of [1, 0, Config.daysLayout, Config.detailsLayout]) {
                    console.log("Checking scrollbar", layout);
                    main.chooseLayout(layout);
                    wait(900);
                    box.view.positionViewAtBeginning();
                    checkBar(box);
                }
                console.log("Checking selection across screens");
                for (const layout of [0, 1, Config.detailsLayout]) {
                    main.chooseLayout(layout);
                    const view = box.view;
                    // the files move to where the new view wants them
                    wait(900);
                    view.positionViewAtBeginning();
                    tryVerify(() => view.contentHeight > view.height && view.itemAtIndex(0) !== null);
                    mousePress(box, 1, 1, Qt.LeftButton);
                    mouseMove(box, box.width - 1, box.height - 1, 10, Qt.LeftButton);
                    tryVerify(() => view.atYEnd);
                    mouseRelease(box, box.width - 1, box.height - 1, Qt.LeftButton);
                    compare(main.selectedPaths, main.visiblePaths());
                }
                // A filter change must retire the drag before release.
                mousePress(box, 1, box.height - 1, Qt.LeftButton);
                mouseMove(box, box.width / 2, 1, 10, Qt.LeftButton);
                verify(box.dragging);
                tryVerify(() => box.view.atYBeginning);
                compare(main.highlighted.size, 60);
                main.runSearch("file-01", main.searchFilters, false);
                verify(!box.tracking);
                tryVerify(() => main.searchActive && !main.searchPending && main.shownFiles.length === 1);
                tryVerify(() => !box.view.T.ScrollBar.vertical.parent.visible);
                compare(box.width, box.parent.width);
                mouseRelease(box, box.width / 2, box.height / 2, Qt.LeftButton);
                compare(main.selectedPaths.length, 0);
                main.pickFile(main.shownFiles[0].path, Qt.NoModifier);
                compare(main.operationPaths(""), main.visiblePaths());
            }

            function drop(index, target, modifiers = Qt.NoModifier, cancel = false) {
                const hit = item(index);
                mousePress(hit, hit.width / 2, hit.height / 2, Qt.LeftButton, modifiers);
                mouseMove(hit, hit.width / 2 + 24, hit.height / 2, 10, Qt.LeftButton);
                mouseMove(target, target.width / 2, target.height / 2, 10, Qt.LeftButton);
                if (cancel) {
                    tryVerify(() => hit.transfer.snapshot !== null);
                    compare(hit.transfer.edge, hit.artwork.imageSize);
                    compare(String(hit.transfer.image), String(hit.transfer.snapshot.url));
                    keyClick(Qt.Key_Escape);
                }
                mouseRelease(target, target.width / 2, target.height / 2, Qt.LeftButton, modifiers);
            }

            function test_gestures() {
                const folder = main.currentPath;
                const a = folder + "/a";
                const b = folder + "/b";
                const menu = findChild(main, "fileDropMenu");
                const sidebar = findChild(main, "ryofilesSidebar");
                // by day the newest lies first, so its order is not a, b
                for (const layout of [1, 0, Config.detailsLayout]) {
                    main.chooseLayout(layout);
                    console.log("Checking layout", layout);
                    // the files move to where the new view wants them
                    wait(900);
                    verify(!findChild(main, "selectionBox").view.T.ScrollBar.vertical.parent.visible);
                    checkBox(a, b);
                    select(0);
                    select(1, Qt.ControlModifier);
                    compare(main.selectedPaths, [a, b]);
                    select(0, Qt.ControlModifier);
                    compare(main.selectedPaths, [b]);
                    select(1, Qt.ShiftModifier);
                    compare(main.selectedPaths, [a, b]);
                    drop(0, item(1));
                    verify(!menu.visible);
                    compare(main.selectedPaths, [a, b]);
                    drop(0, item(2), Qt.NoModifier, true);
                    verify(!menu.visible);
                    // one of the dragged files leaves the list, not the one in the hand: the drag ends
                    const hand = item(1), all = main.files, transfer = hand.transfer;
                    mousePress(hand, hand.width / 2, hand.height / 2);
                    mouseMove(hand, hand.width / 2 + 24, hand.height / 2, 10, Qt.LeftButton);
                    compare(transfer.paths, [a, b]);
                    main.files = all.filter(file => file.path !== a);
                    tryVerify(() => !transfer.active);
                    mouseRelease(main, 1, 1);
                    main.files = all;
                    main.selectedPaths = [a, b];
                    wait(300);
                    // the folder changes under the hand: the list waits for the drop
                    const held = item(0), goal = item(2);
                    mousePress(held, held.width / 2, held.height / 2);
                    mouseMove(held, held.width / 2 + 24, held.height / 2, 10, Qt.LeftButton);
                    Backend.dirChanged(folder, ["new"], true, false);
                    wait(500);
                    verify(held.transfer.active, "a change in the folder does not end a drag");
                    mouseMove(goal, goal.width / 2, goal.height / 2, 10, Qt.LeftButton);
                    mouseMove(goal, goal.width / 2 + 1, goal.height / 2, 10, Qt.LeftButton);
                    tryVerify(() => goal.dropping);
                    mouseRelease(goal, goal.width / 2, goal.height / 2);
                    // on one disk it moves at once, and Undo brings it back
                    // what clashes there is asked about
                    const clash = findChild(main, "conflictDialog");
                    tryVerify(() => clash.visible);
                    clash.choose("skip");
                    tryVerify(() => !clash.visible && !main.updateBusy && main.files.length === 3);
                    verify(!menu.visible);
                    main.undo();
                    tryVerify(() => !main.undoBusy && main.files.length === 4 && !main.updateBusy);
                    wait(700);
                    select(0);
                    select(1, Qt.ControlModifier);
                    drop(0, item(2), Qt.AltModifier);
                    tryCompare(menu, "opened", true);
                    compare(menu.sources, [a, b]);
                    compare(menu.destination, folder + "/target");
                    keyClick(Qt.Key_Escape);
                    tryCompare(menu, "visible", false);
                    verify(!main.updateBusy);
                    select(0);
                    compare(main.selectedPaths, [a]);
                    const pane = main.activeListing;
                    if (layout === 0) {
                        mouseClick(pane, 1, pane.look.tall / 2);
                        compare(main.selectedPaths, []);
                        select(0);
                    }
                    mouseClick(pane, pane.width - 6, pane.height - 20);
                    compare(main.selectedPaths, []);
                }

                const choices = findChild(menu, "dropChoices");
                const above = folder.replace(/\/Documents$/, "");
                const home = findChild(sidebar, "place-~");
                drop(2, home, Qt.AltModifier);
                tryCompare(menu, "opened", true);
                keyClick(Qt.Key_End);
                compare(choices.items[choices.focusedIndex].action, "cancel");
                keyClick(Qt.Key_Return);
                tryCompare(menu, "visible", false);
                verify(!main.updateBusy);
                // two presses at once in one place are a double click
                wait(500);
                drop(2, home, Qt.AltModifier);
                tryCompare(menu, "opened", true);
                keyClick(Qt.Key_Home);
                keyClick(Qt.Key_Down);
                keyClick(Qt.Key_Down);
                compare(choices.items[choices.focusedIndex].action, "link");
                // The operation finishes before its listing arrives. A new
                // drag during that refresh would be cancelled by design.
                let listing = main.lastListingId;
                keyClick(Qt.Key_Return);
                tryVerify(() => main.lastListingId > listing && !main.updateBusy && !menu.visible);
                verify(!main.noticeIsError);
                drop(0, home, Qt.AltModifier);
                tryCompare(menu, "opened", true);
                listing = main.lastListingId;
                mouseClick(choices, choices.width / 2, choices.height / 8);
                tryVerify(() => main.lastListingId > listing && !main.updateBusy && !menu.visible);
                verify(!main.noticeIsError);
                // the new list leaves the words and their Undo
                wait(300);
                compare(main.notice, "Copied 1 item to " + main.tabTitle(above));
                verify(findChild(main, "noticeUndo").visible);

                drop(2, findChild(sidebar, "pinArea"));
                compare(Config.pinnedPlaces, [folder + "/target"]);
                select(0);
                select(1, Qt.ControlModifier);
                listing = main.lastListingId;
                drop(0, findChild(sidebar, "place-~/Downloads"), Qt.ControlModifier);
                tryVerify(() => main.lastListingId > listing && !main.updateBusy);
                tryCompare(main, "selectedPaths", []);

                // the menu of a file opens at the pointer
                const tile = item(0), context = findChild(main, "fileMenu"), at = tile.mapToItem(main, 20, 20);
                mouseClick(tile, 20, 20, Qt.RightButton);
                tryCompare(context, "visible", true);
                const opened = context.mapToItem(main, 0, 0);
                verify(Math.abs(opened.x - at.x) < 2 && Math.abs(opened.y - at.y) < 2, "the menu is at " + opened + ", the pointer at " + at);
                keyClick(Qt.Key_Escape);
                tryCompare(context, "visible", false);

                // a step of the path takes files too
                drop(2, findChild(main, "step-" + above), Qt.AltModifier);
                tryCompare(menu, "opened", true);
                compare(menu.destination, above);
                keyClick(Qt.Key_Escape);
                tryCompare(menu, "visible", false);

                // One success and one clash. The conflict dialog asks what to
                // do with b; Skip keeps b in the source and clipboard.
                main.chooseLayout(0);
                wait(900);
                const card = () => main.activeListing.itemAtIndex(main.shownFiles.findIndex(file => file.name === "target")).preview.art;
                tryVerify(() => card().peek && card().peek.count === 1);
                main.setClipboard("cut", [a, b]);
                select(0);
                select(1, Qt.ControlModifier);
                drop(0, findChild(sidebar, "place-" + folder + "/target"));
                const conflictDialog = findChild(main, "conflictDialog");
                tryVerify(() => conflictDialog.visible);
                compare(conflictDialog.command, "move");
                conflictDialog.choose("skip");
                tryVerify(() => !conflictDialog.visible);
                tryVerify(() => !main.updateBusy && main.files.length === 3);
                compare(main.clipboard.paths, [b]);
                tryVerify(() => card().peek && card().peek.count === 2, 5000, "the folder's card counts what came in");
                verify(!main.noticeIsError);
                verify(main.notice.indexOf("Skipped 1 item") >= 0, main.notice);
                // An escaped source exceeding the wire limit must not leave
                // a task running indefinitely.
                main.transferFiles("copy", ["/" + "\u0001".repeat(200000)], folder);
                tryVerify(() => !main.updateBusy);
                compare(main.notice, "Request too large");

                // The cross on a running copy stops it and leaves nothing behind.
                const heavy = folder.replace(/\/Documents$/, "/heavy");
                main.transferFiles("copy", [heavy], folder + "/target");
                const work = main.tasks[main.tasks.length - 1];
                verify(!work.finished, main.notice);
                wait(50);
                main.dismissTask(work.id);
                tryVerify(() => !main.tasks.some(task => task.id === work.id));
                tryCompare(main, "notice", "Stopped");
                verify(!main.noticeIsError);
                checkScrolling();
                console.log("Gestures passed");
            }
        }
    }
}
