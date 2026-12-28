// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by job.sh.
import QtQuick
import QtTest
import Quickshell
import Ryoku.Ui.Singletons
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 1280
        implicitHeight: 800
        MainWindow {
            id: main
            anchors.fill: parent
        }
        // the longest the window stood still while a drawing came
        FrameAnimation { id: frames; property real stood: 0; property bool counting: false; running: true; onTriggered: if (counting) stood = Math.max(stood, frameTime) }

        Case {
            when: main.usingBackend && main.shownFiles.length === 8

            property var stage
            readonly property string home: Quickshell.env("HOME")
            readonly property string backend: Quickshell.shellDir + "/../backend/ryofiles-backend"
            function here() { return main.shownFiles.map(file => file.name).join(); }
            function tile(name) { const board = stage.board; return board.itemAtIndex(board.indexOf(main.currentPath + "/" + name)); }
            function heads() { return stage.board.plan.heads.map(head => head.title).join(); }
            function at(name) { return main.shownFiles.findIndex(file => file.name === name); }
            function plan(id) {
                Backend.jobChanged(id, "planned");
                tryVerify(() => main.planView && main.planView.id === id && main.job !== null, 5000, "no drawing for " + id);
                wait(450);
            }
            function gone(id) {
                Backend.jobChanged(id, "gone");
                tryVerify(() => main.job === null);
                wait(350);
            }
            // Every place that tells what is in the folder: the count at the top, the
            // panel's kinds and what it says changed last.
            function told() {
                const all = here().split(","), pane = findChild(main, "previewPane"), list = findChild(pane, "paneLatest").list;
                return {
                    count: main.statusText,
                    kinds: pane.place ? Object.values(pane.place.counts).reduce((sum, one) => sum + one, 0) : -1,
                    latest: list.map(one => one.path.split("/").pop()),
                    strays: list.map(one => one.path.split("/").pop()).filter(name => !all.includes(name))
                };
            }
            // All of them are true together, and soon after the job said it is over.
            function truth(count, latest, what) {
                const began = Date.now();
                let listed = 0, now = null;
                tryVerify(() => {
                    main.selectedPaths = [];
                    now = told();
                    if (!listed && now.count === I18n.tr("%1 items").arg(count) && here().includes(latest)) listed = Date.now();
                    return listed && now.kinds === count && !now.strays.length && now.latest.includes(latest);
                }, 2000, what + ": " + JSON.stringify(told()));
                console.log(what + ": the count after " + (listed - began) + " ms, the panel after " + (Date.now() - began));
            }
            function view(layout) { main.chooseView(layout); wait(450); }

            function test_job() {
                stage = findChild(main, "stage");
                main.Window.window.requestActivate();
                tryCompare(main.Window.window, "active", true);
                wait(600);
                const start = here();

                // 0. It carries its word in a wide window, and only its sign in a narrow one.
                const button = findChild(main, "askButton"), room = main.Window.window.width;
                main.Window.window.width = 1100;
                tryVerify(() => button.text !== "" && button.width > 32);
                main.Window.window.width = 560;
                tryCompare(button, "text", "");
                compare(button.width, 32);
                main.Window.window.width = room;
                wait(600);

                // 1. The button tells where the reader is, and the plan that
                // comes of it is drawn: new names over the old ones.
                mouseClick(findChild(main, "askButton"));
                tryVerify(() => main.job !== null);
                wait(450);
                compare(here(), start);
                compare(tile("IMG_1.jpg").fresh, "2026-05-01 harbour.jpg");
                compare(tile("IMG_1.jpg").under, "IMG_1.jpg");
                verify(tile("notes.txt").pale && !tile("IMG_2.jpg").pale);
                const context = main.askContext();
                compare(context.path, home + "/A");
                compare(context.mode, "draws");
                verify(context.box[2] > 0 && context.box[0] >= 0);
                gone("ASKED");
                compare(tile("IMG_1.jpg").fresh, "");
                verify(!tile("notes.txt").pale);
                // where there is no Ask, the bar says so, and not with a tick
                main.pickFile(home + "/A/report.pdf", Qt.NoModifier);
                mouseClick(findChild(main, "askButton"));
                tryCompare(main, "notice", "Ask is not here");
                verify(main.noticeIsError && main.job === null);
                // the longest of these is read to its end in a narrow window
                const wide = main.Window.window.width, said = findChild(main, "noticeWords");
                main.Window.window.width = 640;
                main.setNotice("Ask needs Ryoni, and Ryoni is not available for Void Linux yet.", true);
                tryVerify(() => main.width === 640 && said.visible && said.width < 330);
                wait(600);
                verify(!said.truncated && said.height <= 34, said.width + " wide, " + said.height + " high");
                main.Window.window.width = wide;
                tryVerify(() => main.width === wide);
                main.setNotice("", false);
                main.clearSelection();

                // 2. Every kind of plan, in tiles, list and days.
                for (const layout of [Config.tilesLayout, Config.listLayout, Config.daysLayout]) {
                    view(layout);
                    const plain = here();
                    plan("RENAME");
                    compare(here(), plain);
                    compare(tile("IMG_2.jpg").fresh, "2026-05-02 harbour.jpg");
                    gone("RENAME");

                    plan("SORT");
                    compare(heads(), ["2026-05", "Old", I18n.tr("Stays here")].join());
                    verify(at("IMG_1.jpg") === 0 && at("notes.txt") === 3 && main.shownFiles.length === 8, here());
                    verify(tile("Old").pale);
                    // the keys walk the order of the sheet
                    main.selectedPaths = [];
                    main.moveCursor("home", false);
                    compare(main.selectedPaths[0], home + "/A/IMG_1.jpg");
                    main.selectedPaths = [];
                    gone("SORT");
                    compare(here(), plain);

                    plan("TRASH");
                    compare(heads(), [I18n.tr("To the Trash"), I18n.tr("Stays here")].join());
                    verify(tile("notes.txt").goes && tile("notes.txt").mark === "trash");
                    compare(tile("copy.pdf").said, "the same as report.pdf");
                    // what stays is told by where it stands
                    verify(!tile("report.pdf").goes && !tile("report.pdf").pale && tile("report.pdf").said === "");
                    compare(at("report.pdf"), 2);
                    gone("TRASH");
                    compare(tile("notes.txt").mark, "");

                    plan("SMALL");
                    compare(tile("film.mp4").said, "+ film smaller.mp4");
                    compare(tile("film.mp4").limit, "at most 10 MB");
                    verify(tile("film.mp4").made && tile("notes.txt").pale);
                    gone("SMALL");
                }
                view(Config.tilesLayout);
                // the old name lies under the new one, also where a script sits low
                plan("RENAME");
                const named = tile("IMG_1.jpg"), name = findChild(named, "tileName"), old = findChild(named, "tileSaid");
                const words = old.mapToItem(named, 0, 0).y;
                verify(words >= name.y + name.baselineOffset + 1, words + " over " + (name.y + name.baselineOffset));
                gone("RENAME");
                // right to left begins at the right
                verify(I18n.rtl ? tile("IMG_1.jpg").x > tile("IMG_2.jpg").x : tile("IMG_1.jpg").x < tile("IMG_2.jpg").x);

                // 3. Escape says no to the bubble.
                plan("SORT");
                keyClick(Qt.Key_Escape);
                tryVerify(() => main.job === null);
                wait(300);

                // 4. Elsewhere the drawing is not there, and it is when the reader
                // comes back. A plan for another folder takes the window there.
                plan("RENAME");
                main.navigate(home + "/B");
                tryVerify(() => main.currentPath === home + "/B" && main.job === null);
                main.navigate(home + "/A");
                tryVerify(() => main.job !== null);
                gone("RENAME");
                plan("THERE");
                compare(main.currentPath, home + "/B");
                gone("THERE");
                main.navigate(home + "/A");
                tryVerify(() => here() === start);
                // a plan that the bubble lists is not drawn as well, and moves nothing
                Backend.jobChanged("LISTED", "planned");
                wait(400);
                verify(main.planView === null && main.currentPath === home + "/A");
                // a file further down is shown, with where it lies
                plan("DEEP");
                compare(main.shownFiles.length, 9);
                compare(tile("Old/deep.pdf").said, I18n.tr("in %1").arg("Old") + ", the same as report.pdf");
                gone("DEEP");
                compare(here(), start);
                wait(600);

                // 5. Done: the same tiles glide to the new names, chosen, and one
                // Undo takes it back. Redo does it again.
                plan("RENAME");
                const kept = tile("IMG_1.jpg");
                Quickshell.execDetached([backend, "apply", "RENAME"]);
                Backend.jobChanged("RENAME", "running");
                wait(400);
                Backend.jobChanged("RENAME", "done");
                tryVerify(() => main.job === null && here().includes("2026-05-01 harbour.jpg"), 5000, here());
                wait(450);
                verify(tile("2026-05-01 harbour.jpg") === kept, "the tile was made anew");
                compare(main.selectedPaths.length, 2);
                verify(main.notice !== "" && main.noticeUndo, main.notice);
                compare(main.undoLabel, I18n.tr("Undo Rename"));
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => here() === start, 5000, here());
                wait(450);
                compare(main.redoLabel, I18n.tr("Redo Rename"));
                // the event that follows one's own undo counts once
                Backend.jobChanged("RENAME", "back");
                wait(300);
                compare(main.operationHistory.redo.length, 1);
                compare(main.operationHistory.undo.length, 0);
                keyClick(Qt.Key_Z, Qt.ControlModifier | Qt.ShiftModifier);
                tryVerify(() => here().includes("2026-05-02 harbour.jpg"), 5000, here());
                wait(450);
                Backend.jobChanged("RENAME2", "done");
                wait(300);
                compare(main.planView, null, "Redo is still drawn");
                compare(main.operationHistory.undo.length, 1);
                // put back from the bubble
                Quickshell.execDetached(["sh", "-c", 'cd "$0" && mv "2026-05-01 harbour.jpg" IMG_1.jpg && mv "2026-05-02 harbour.jpg" IMG_2.jpg', home + "/A"]);
                wait(100);
                verify(main.notice !== "");
                Backend.jobChanged("RENAME2", "back");
                tryVerify(() => here() === start, 5000, here());
                compare(main.notice, "", "it still says that the files have new names");
                compare(main.operationHistory.undo.length, 0);
                compare(main.operationHistory.redo.length, 1);
                wait(600);

                // 6. A sort that is done leaves its folders chosen.
                plan("SORT");
                Quickshell.execDetached([backend, "apply", "SORT"]);
                wait(200);
                Backend.jobChanged("SORT", "done");
                tryVerify(() => main.job === null && main.shownFiles.length === 5, 5000, here());
                tryVerify(() => main.selectedPaths.length === 2, 5000, main.selectedPaths.join());
                compare(main.undoLabel, I18n.tr("Undo Move"));
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => here() === start, 5000, here());
                wait(600);

                // Redo is a new plan: it is drawn and it goes again, in every view.
                // New files are seen after it.
                for (const [layout, id, name] of [[Config.tilesLayout, "RENAME", "2026-05-01 harbour.jpg"], [Config.listLayout, "RENAME", "2026-05-01 harbour.jpg"],
                                                  [Config.daysLayout, "RENAME", "2026-05-01 harbour.jpg"], [Config.tilesLayout, "SORT", "2026-05"]]) {
                    const what = "Redo of " + id + " in " + layout;
                    view(layout);
                    plan(id);
                    Quickshell.execDetached([backend, "apply", id]);
                    wait(200);
                    Backend.jobChanged(id, "done");
                    tryVerify(() => main.job === null && here().includes(name), 5000, what);
                    keyClick(Qt.Key_Z, Qt.ControlModifier);
                    tryVerify(() => here().split(",").sort().join() === start.split(",").sort().join() && !main.undoBusy, 5000, here());
                    wait(400);
                    keyClick(Qt.Key_Z, Qt.ControlModifier | Qt.ShiftModifier);
                    tryVerify(() => main.planView && main.planView.id === id + "2" && main.job !== null, 5000, what + " is not drawn");
                    tryVerify(() => here().includes(name) && !main.undoBusy, 5000, what + ": " + here());
                    wait(1200);
                    compare(main.planView, null, what + " is still drawn");
                    compare(main.shownFiles.length, id === "SORT" ? 5 : 8, what + ": " + here());
                    Quickshell.execDetached(["touch", home + "/A/outside.txt"]);
                    tryVerify(() => here().includes("outside.txt"), 3000, what + ": the folder is not followed");
                    Quickshell.execDetached(["rm", home + "/A/outside.txt"]);
                    tryVerify(() => !here().includes("outside.txt"), 3000);
                    keyClick(Qt.Key_Z, Qt.ControlModifier);
                    tryVerify(() => here().split(",").sort().join() === start.split(",").sort().join() && !main.undoBusy, 5000, here());
                    main.operationHistory = { undo: [], redo: [] };
                    wait(400);
                }
                view(Config.tilesLayout);
                tryVerify(() => here() === start);

                // Another one that is done before the folder is read again takes the
                // drawing of the first along.
                plan("RENAME");
                Backend.jobChanged("RENAME", "done");
                Backend.jobChanged("TRASH", "done");
                tryVerify(() => main.operationHistory.undo.length === 2);
                tryVerify(() => main.planView === null, 2000, "the plan is still drawn");
                Backend.jobChanged("TRASH", "back");
                Backend.jobChanged("RENAME", "back");
                tryVerify(() => main.operationHistory.undo.length === 0);
                main.operationHistory = { undo: [], redo: [] };
                wait(600);

                // The count, the kinds and what changed last are true as soon as the
                // job says it is over, also in a folder that nobody watches, and
                // again when it is put back.
                verify(main.previewPaneVisible);
                Backend.unwatchDir();
                main.selectedPaths = [];
                wait(400);
                truth(8, "IMG_1.jpg", "before");
                for (const [id, count, latest] of [["TRASH", 6, "report.pdf"], ["RENAME", 8, "2026-05-01 harbour.jpg"], ["SMALL", 9, "film smaller.mp4"], ["SORT", 5, "2026-05"]]) {
                    plan(id);
                    Quickshell.execDetached([backend, "apply", id]);
                    wait(300);
                    compare(main.statusText, I18n.tr("%1 items").arg(8), "the folder is watched");
                    Backend.jobChanged(id, "done");
                    truth(count, latest, id);
                    Quickshell.execDetached([backend, "back", id]);
                    wait(300);
                    Backend.jobChanged(id, "back");
                    truth(8, "IMG_1.jpg", id + " back");
                    compare(here(), start);
                }
                // and the same for a plain Move to Trash
                main.pickFile(home + "/A/notes.txt", Qt.NoModifier);
                keyClick(Qt.Key_Delete);
                tryCompare(findChild(main, "operationDialog"), "opened", true);
                keyClick(Qt.Key_Return);
                tryVerify(() => !here().includes("notes.txt"));
                truth(7, "IMG_1.jpg", "Move to Trash");
                main.undo();
                tryVerify(() => here() === start, 5000, here());
                truth(8, "IMG_1.jpg", "Undo");
                tryCompare(findChild(main, "operationDialog"), "visible", false);
                wait(600);

                // 7. What the bubble finishes while the window takes something else
                // back is in the list too, after it.
                plan("SLOW");
                Quickshell.execDetached([backend, "apply", "SLOW"]);
                wait(200);
                Backend.jobChanged("SLOW", "done");
                tryVerify(() => main.job === null && here().includes("slow.jpg"), 5000, here());
                tryCompare(main, "undoLabel", I18n.tr("Undo Rename"));
                const had = main.operationHistory.undo.length;
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => main._jobMine === "SLOW");
                Quickshell.execDetached([backend, "apply", "RENAME"]);
                wait(200);
                Backend.jobChanged("RENAME", "done");
                tryVerify(() => main._jobMine === "" && main.operationHistory.undo.length === had);
                compare(main.undoLabel, I18n.tr("Undo Rename"));
                tryVerify(() => here().includes("2026-05-01 harbour.jpg,") && here().includes("IMG_3.jpg"), 5000, here());
                wait(400);
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => here() === start, 5000, here());
                wait(600);

                // 8. Only what was made is told, not what was planned.
                plan("PART");
                Quickshell.execDetached(["sh", "-c", 'cd "$0" && mv PARTDONE.json PART.json', Quickshell.shellDir + "/../backend/views"]);
                wait(200);
                Backend.jobChanged("PART", "done");
                tryCompare(main, "notice", I18n.tr("Made 1 smaller copy"));
                tryVerify(() => main.job === null);
                // stopped while it is done again: no red row, and what was made can go back
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryCompare(main, "redoLabel", I18n.tr("Redo Smaller copies"));
                wait(300);
                keyClick(Qt.Key_Z, Qt.ControlModifier | Qt.ShiftModifier);
                tryVerify(() => main.tasks.length === 1 && main.notice === "");
                main.dismissTask(main.tasks[0].id);
                tryCompare(main, "notice", "Stopped. 1 smaller copy made");
                wait(600);
                verify(main.notice !== "" && !main.noticeIsError && main.tasks.length === 0);
                compare(main.operationHistory.undo.slice(-1)[0].id, "PART2");

                // a plan that waits stays drawn while the work before it is taken back
                plan("SORT");
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => main.operationHistory.undo.length === 0 && main._landing === null && !main.undoBusy);
                wait(600);
                verify(main.planView && main.planView.id === "SORT" && main.job !== null, "the other plan is gone");
                gone("SORT");
                // a job that was killed is not drawn for ever, and can be taken back
                plan("KILLED");
                Backend.jobChanged("KILLED", "running");
                tryCompare(main, "undoLabel", I18n.tr("Undo Move"), 5000);
                tryVerify(() => main.job === null && main.planView === null);
                // a yes in the moment the backend had to be started again
                plan("CRASH");
                Backend.operation("jobCrash", { name: "CRASH" }, () => {});
                tryVerify(() => main.planView === null && here().includes("crash.jpg"), 5000, here());
                tryVerify(() => main.operationHistory.undo.slice(-1)[0].id === "CRASH");
                wait(400);
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => here().includes("IMG_3.jpg"), 5000, here());
                wait(400);
                // it dies with the reading of the folder after a job
                Backend.unwatchDir();
                plan("LOST");
                Quickshell.execDetached([backend, "apply", "LOST"]);
                Backend.jobChanged("LOST", "running");
                wait(300);
                Backend.jobChanged("LOST", "done");
                tryVerify(() => main.planView === null && here().includes("lost.jpg"), 5000, "the old names stay: " + here());
                tryVerify(() => main.operationHistory.undo.slice(-1)[0].id === "LOST");
                wait(400);
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => here().includes("IMG_3.jpg"), 5000, here());
                wait(400);
                // and the reader opens another folder in that moment
                Backend.unwatchDir();
                plan("AWAY");
                Quickshell.execDetached([backend, "apply", "AWAY"]);
                Backend.jobChanged("AWAY", "running");
                wait(300);
                Backend.jobChanged("AWAY", "done");
                tryVerify(() => !Backend.ready, 3000, "it did not die");
                main.navigate(home + "/B");
                tryCompare(main, "currentPath", home + "/B");
                wait(600);
                compare(main.currentPath, home + "/B", "the click was lost");
                compare(here(), "x.txt");
                main.navigate(home + "/A");
                tryVerify(() => main.planView === null && here().includes("away.jpg"), 5000, here());
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => here().includes("IMG_3.jpg"), 5000, here());
                wait(400);
                // with the keys in the second folder Ask is about that one
                main.openBeside(home + "/B");
                tryCompare(main, "drawer", "beside");
                wait(400);
                main.besideLeads = true;
                compare([main.askContext().path, main.askContext().name, main.askContext().mode].join(), home + "/B,B,");
                main.besideLeads = false;
                compare(main.askContext().path, home + "/A");
                main._draw("");
                wait(400);

                // 9. The bubble left the files to this window, which went to the
                // table meanwhile: it cannot draw, so it goes back to a list.
                view(Config.detailsLayout);
                plan("RENAME");
                compare(Config.currentLayout, Config.listLayout);
                gone("RENAME");
                view(Config.tilesLayout);

                // 10. 1500 files, without the window standing still.
                main.navigate(home + "/Big");
                tryVerify(() => main.shownFiles.length === 1500, 10000);
                wait(1500);
                for (const id of ["BIG", "BIGSORT"]) {
                    frames.stood = 0;
                    frames.counting = true;
                    plan(id);
                    frames.counting = false;
                    console.log(id + " stood still at most " + Math.round(frames.stood * 1000) + " ms");
                    verify(frames.stood < 0.5, "the window stood still for " + frames.stood + " s");
                    gone(id);
                }
                console.log("Job passed, right to left " + I18n.rtl);
            }
        }
    }
}
