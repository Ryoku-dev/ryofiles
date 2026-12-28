// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by recipe.sh.
import QtQuick
import QtTest
import Quickshell
import "Singletons"
import "lib/protocol.js" as Protocol

ShellRoot {
    FloatingWindow {
        implicitWidth: 1280
        implicitHeight: 800
        MainWindow {
            id: main
            anchors.fill: parent
        }

        Case {
            when: main.usingBackend && main.shownFiles.length === 4

            property var pane
            readonly property string home: Quickshell.env("HOME")
            readonly property string all: "a.jpg,b.jpg,c.png,notes.txt"
            function part(name) { return findChild(pane, name); }
            function write(text) { for (const sign of text) keyClick(sign); }
            function choose() { main.selectedPaths = main.shownFiles.map(file => file.path); wait(60); }
            function steps() { return main.recipeSteps.map(step => step.do).join(); }
            // what a folder holds, sorted
            function list(folder) {
                let got = null;
                Backend.listDir(folder, (path, entries) => got = entries.map(entry => entry.name).sort().join(), () => got = "missing");
                tryVerify(() => got !== null, 5000, folder);
                return got;
            }
            function opened() { tryVerify(() => { pane = findChild(main, "recipePane"); return !!pane && pane.shown && pane.opacity === 1; }, 5000); }
            function said(text) { tryVerify(() => main.notice.indexOf(text) >= 0, 20000, text + " / " + main.notice); }
            // a key on the button, as a hand without a mouse would
            function press(item) { item.forceActiveFocus(Qt.TabFocusReason); keyClick(Qt.Key_Return); }
            function add(kind) {
                press(part("recipeAddButton"));
                tryVerify(() => part("recipeKind-" + kind).height > 0 && part("recipeAdd").height > 80);
                wait(300);
                press(part("recipeKind-" + kind));
            }

            function test_recipe() {
                main.Window.window.requestActivate();
                tryCompare(main.Window.window, "active", true);
                wait(400);
                compare(list(home + "/P"), all);
                choose();

                // 1. The menu of the files offers it, and it opens at the right with three
                // to begin from, after the ones that are kept. Nowhere does it ask for a click on the left.
                const menu = findChild(main, "fileMenu");
                main.showContextMenu(home + "/P/a.jpg", main.activeListing, 60, 200);
                tryVerify(() => menu.visible);
                verify(menu.items.some(item => item.action === "recipes"));
                menu.visible = false;
                main.startOperation("recipes", home + "/P/a.jpg");
                opened();
                compare(main.drawer, "recipe");
                verify(part("recipeStarter-small") && part("recipeStarter-pack") && part("recipeStarter-month"));
                tryVerify(() => part("recipeKept-1").activeFocus);
                compare(pane.files.length, 4);
                compare(part("recipeRun").text, "Add a step to run it");
                verify(!part("recipeRun").enabled);

                // 2. Built by the keyboard alone: a smaller picture beside each, then
                // everything into a folder that is not there yet.
                add("shrink");
                compare(steps(), "shrink");
                tryVerify(() => !part("recipeStarters").visible);
                verify(part("recipeSizes").visible);
                add("move");
                compare(steps(), "shrink,move");
                const path = part("recipePath");
                tryVerify(() => path.visible);
                path.forceActiveFocus();
                path.selectAll();
                // a folder that cannot be is not run with the one before it
                tryVerify(() => part("recipeRun").enabled);
                write("../nowhere/a");
                verify(!part("recipeRun").enabled && !part("recipeKeep").enabled);
                path.selectAll();
                write(home + "/P/Small");
                keyClick(Qt.Key_Return);
                compare(main.recipeSteps[1].to, home + "/P/Small");
                compare(part("recipeRun").text, "Run on 4 files");
                tryVerify(() => part("recipeRun").enabled);

                // 3. It says what will happen before it happens.
                tryVerify(() => !pane.looking && pane.planned.notes.some(note => note.code === "made"));
                const rows = pane.planned.rows;
                compare(rows.map(row => row.after).sort().join(), "a 1920.jpg,b 1920.jpg,c 1920.jpg,notes.txt");
                verify(rows.every(row => row.folder === home + "/P/Small"));
                compare(list(home + "/P"), all);

                // 4. It takes a name, and is kept as it stands.
                const head = part("recipeHead");
                head.rename();
                write("Small ones");
                keyClick(Qt.Key_Return);
                compare(main.recipeName, "Small ones");
                compare(part("recipeKeep").text, "Keep");
                press(part("recipeKeep"));
                compare(Kept.recipes.filter(item => item.name === "Small ones").length, 1);
                tryCompare(part("recipeKeep"), "text", "Kept");
                verify(main.recipeKept);

                // 5. Enter on the button runs it, one step after the other, and the
                // bar says so. Nothing that was there is touched.
                pane.enter();
                verify(part("recipeRun").activeFocus);
                keyClick(Qt.Key_Return);
                verify(pane.running || main.notice !== "");
                said("Small ones: 4 files done");
                verify(!main.noticeIsError && main.noticeUndo);
                compare(list(home + "/P"), "Small,a.jpg,b.jpg,c.png");
                compare(list(home + "/P/Small"), "a 1920.jpg,b 1920.jpg,c 1920.jpg,notes.txt");
                compare(main.operationHistory.undo.length, 1);
                compare(main.operationHistory.undo[0].kind, "recipe");
                // what it made is chosen, and a second Enter does not run it on that
                tryVerify(() => main.selectedPaths.length > 0 || main.arrival === null, 5000);
                wait(300);
                compare(pane.files.length, 0);
                verify(!part("recipeRun").enabled);
                keyClick(Qt.Key_Return);
                wait(100);
                verify(!pane.running);
                compare(main.operationHistory.undo.length, 1);

                // 6. One Undo takes all of it back: the folder it made too.
                main.activeListing.forceActiveFocus();
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => list(home + "/P") === all, 15000, list(home + "/P") + " / " + main.notice);
                verify(!main.noticeIsError);
                compare(main.operationHistory.undo.length, 0);
                compare(main.operationHistory.redo.length, 1);
                // and Redo does it again
                keyClick(Qt.Key_Z, Qt.ControlModifier | Qt.ShiftModifier);
                tryVerify(() => list(home + "/P") === "Small,a.jpg,b.jpg,c.png", 15000, main.notice);
                compare(list(home + "/P/Small"), "a 1920.jpg,b 1920.jpg,c 1920.jpg,notes.txt");
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => list(home + "/P") === all, 15000, main.notice);

                // a stop on the way leaves the rest to be done again, and says so
                main.redo();
                main.dismissTask(main.tasks.find(one => one.kind === "recipe" && !one.finished).id);
                tryVerify(() => !main.undoBusy, 15000);
                compare(main.notice, "Stopped");
                verify(!main.noticeIsError);
                verify(main.operationHistory.redo.length === 1, "Stop does nothing");
                main.redo();
                tryVerify(() => list(home + "/P") === "Small,a.jpg,b.jpg,c.png" && !main.undoBusy, 15000, main.notice);
                compare(list(home + "/P/Small"), "a 1920.jpg,b 1920.jpg,c 1920.jpg,notes.txt");
                while (main.operationHistory.undo.length) {
                    main.undo();
                    tryVerify(() => !main.undoBusy, 15000, main.notice);
                }
                compare(list(home + "/P"), all);

                // 7. Steps move by Alt and the arrows, and go by Delete. A recipe that
                // is not as it was kept can be kept again.
                main.recipePane.openId = null;
                const plates = main.recipeSteps.map((step, at) => pane.stepAt(at).handle);
                plates[0].forceActiveFocus(Qt.TabFocusReason);
                keyClick(Qt.Key_Down, Qt.AltModifier);
                tryCompare(main, "recipeSteps", main.recipeSteps);
                compare(steps(), "move,shrink");
                verify(!main.recipeKept);
                tryVerify(() => part("recipeKeep").enabled);
                keyClick(Qt.Key_Up, Qt.AltModifier);
                compare(steps(), "shrink,move");
                verify(main.recipeKept);
                // by the hand: the plate is taken by its sign and let go lower down
                // (once both have slid to their places: half way the other one lies on top)
                tryVerify(() => pane.stepAt(0).y === 0 && pane.stepAt(1).y >= 52);
                const grip = pane.stepAt(0).handle;
                mousePress(grip, 120, 26);
                mouseMove(grip, 120, 40, 20);
                mouseMove(grip, 120, 80, 20);
                mouseMove(grip, 120, 110, 20);
                mouseRelease(grip, 120, 110);
                tryVerify(() => steps() === "move,shrink");
                pane.stepAt(0).handle.forceActiveFocus(Qt.TabFocusReason);
                keyClick(Qt.Key_Down, Qt.AltModifier);
                tryVerify(() => steps() === "shrink,move");
                pane.stepAt(1).handle.forceActiveFocus(Qt.TabFocusReason);
                keyClick(Qt.Key_Delete);
                tryVerify(() => steps() === "shrink");
                tryVerify(() => pane.stepAt(0).handle.activeFocus);

                // 8. A step that fails ends the run and says which and why; what was
                // done stays done and one Undo takes it back.
                main.recipeChange(0, Object.assign({}, main.recipeSteps[0], { longest: 1280 }));
                choose();
                tryVerify(() => pane.files.length === 4);
                // the files stay what they were while the picture is taken from under them
                main._recipeFor = main.recipeFiles;
                Backend.operation("trash", { path: home + "/P/c.png" }, () => {});
                tryVerify(() => list(home + "/P") === "a.jpg,b.jpg,notes.txt", 5000);
                tryVerify(() => main.files.length === 3, 5000); // read again before it has to keep still
                pane.enter();
                tryVerify(() => part("recipeRun").enabled);
                // the folder keeps still while it runs, and the bar counts the files
                const moved = [], shares = [];
                const still = () => { if (pane.running) moved.push(main.files.map(file => file.name).join()); };
                const counts = () => { const task = main.tasks.find(task => task.id === main._recipeTask); if (task && pane.running) shares.push(task.part || 0); };
                main.filesChanged.connect(still);
                main.tasksChanged.connect(counts);
                keyClick(Qt.Key_Return);
                said("Step 1 stopped");
                main.filesChanged.disconnect(still);
                main.tasksChanged.disconnect(counts);
                compare(moved, []);
                verify(shares.some(share => share > 0 && share < 1) && shares.every((share, i) => i === 0 || share >= shares[i - 1]), shares.join());
                verify(main.noticeIsError && main.noticeUndo);
                compare(list(home + "/P"), "a 1280.jpg,a.jpg,b 1280.jpg,b.jpg,notes.txt");
                main.activeListing.forceActiveFocus();
                main.undo();
                tryVerify(() => list(home + "/P") === "a.jpg,b.jpg,notes.txt", 15000, main.notice);
                verify(!main.noticeIsError);

                // A stop ends it where it is, whatever was done can still be taken back.
                choose();
                tryVerify(() => pane.files.length === 3);
                pane.enter();
                tryVerify(() => part("recipeRun").enabled);
                keyClick(Qt.Key_Return);
                part("recipeRun").clicked();
                tryVerify(() => !pane.running, 20000);
                verify(!main.noticeIsError);
                main.undo();
                tryVerify(() => list(home + "/P") === "a.jpg,b.jpg,notes.txt", 15000, main.notice);

                // A name that is taken keeps both, and Undo gives the file its own name back.
                main.editRecipe(null);
                main.recipeAdd("move");
                main.recipeChange(0, Object.assign({}, main.recipeSteps[0], { to: home + "/Q" }));
                main.selectedPaths = [home + "/P/notes.txt"];
                tryVerify(() => part("recipeRun").enabled);
                main.runRecipe();
                said("1 file done");
                compare(list(home + "/Q"), "notes (1).txt,notes.txt");
                main.undo();
                tryVerify(() => list(home + "/P") === "a.jpg,b.jpg,notes.txt", 15000, list(home + "/P") + " / " + main.notice);
                compare(list(home + "/Q"), "notes.txt");
                main.redo();
                tryVerify(() => list(home + "/Q") === "notes (1).txt,notes.txt", 15000, main.notice);
                main.undo();
                tryVerify(() => list(home + "/Q") === "notes.txt", 15000, main.notice);
                // a step that does not say enough is not kept without it
                main.recipeAdd("rename");
                main.recipeChange(1, Object.assign({}, main.recipeSteps[1], { pattern: "" }));
                tryVerify(() => !part("recipeKeep").enabled && !part("recipeRun").enabled);
                // the way back leads to the first page, and Undo to the steps
                part("drawerBack").clicked();
                tryCompare(main.recipeSteps, "length", 0);
                tryVerify(() => part("recipeKept-1").visible);
                main.undo();
                compare(steps(), "move,rename");

                // 9. A kept recipe that holds a step nobody understands says so, and
                // opens at its button without running.
                const odd = Kept.recipes.find(item => item.name === "Odd");
                choose();
                main.openRecipe(odd);
                tryVerify(() => part("recipeDropped").visible);
                compare(main.recipeDropped, 1);
                compare(steps(), "shrink,trash");
                tryVerify(() => part("recipeRun").activeFocus);
                compare(list(home + "/P"), "a.jpg,b.jpg,notes.txt");
                // Escape puts away what is open, then the drawer
                keyClick(Qt.Key_Escape);
                tryCompare(main, "drawer", "");
                tryVerify(() => !main.recipePane);

                // 10. It does not run in the Trash.
                main.navigate(Protocol.trashLocation);
                tryCompare(main, "atTrash", true);
                main.openRecipes();
                wait(200);
                compare(main.drawer, "");
                verify(main.noticeIsError && main.notice.indexOf("Trash") >= 0);

                console.info("Recipe passed");
                Qt.quit();
            }
        }
    }
}
