// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by held.sh. Rows that stay while their list
// changes: a press means what stood there when it went down, or nothing.
import QtQuick
import QtTest
import Quickshell
import "Singletons"
import "lib/progress.js" as Progress

ShellRoot {
    FloatingWindow {
        implicitWidth: 1280
        implicitHeight: 800
        MainWindow {
            id: main
            anchors.fill: parent
        }

        Case {
            when: main.usingBackend && main.shownFiles.length > 0
            readonly property string home: Quickshell.env("HOME")
            property var told: []
            // every row is tried before the test says what went wrong
            property var bad: []
            function same(is, should, what) { if (is !== should) bad.push(what + ": " + (is || "nothing")); }

            // what is told when a press on that item is let go after the change
            function held(item, change, name) {
                const at = item.mapToItem(main, item.width / 2, item.height / 2);
                told = [];
                mousePress(main, at.x, at.y);
                wait(20);
                change();
                wait(80);
                mouseRelease(main, at.x, at.y);
                wait(80);
                return told.join();
            }
            function job(id, more) {
                return Object.assign(Progress.start([], id, "copy", "Job " + id, 10, Date.now() - 60000)[0], { done: 2, known: true }, more);
            }

            function test_held() {
                main.Window.window.requestActivate();
                tryCompare(main.Window.window, "active", true);
                wait(300);

                // 1. Running work: the first one ends while the button of a row is held.
                const stops = {};
                for (const id of [901, 902, 903]) stops[id] = () => told.push("stop " + id);
                main._taskStops = stops;
                const work = (id, name) => findChild(findChild(main, "work-" + id), name);
                const set = list => { main.setTasks(list); tryVerify(() => work(list[0].id, "stopTool") !== null); wait(500); };
                // two rows are shown and stay, whatever ends
                const both = () => [job(901), job(902), job(903)];
                set(both());
                same(held(work(901, "stopTool"), () => main.setTasks([job(901, { done: 3 }), job(902), job(903)])), "stop 901", "a number changes nothing");
                set(both());
                same(held(work(901, "stopTool"), () => main.setTasks([job(902), job(903)])), "", "Stop does not pass to the next job");
                set(both());
                same(held(work(901, "stopTool"), () => main.setTasks([job(903, { failed: true, finished: true }), job(901), job(902)])), "", "nor to one that comes above it");
                const row = () => findChild(main, "work-902") || findChild(main, "work-901");
                set(both());
                row().parent.children[0].pauseWanted.connect((id, on) => told.push((on ? "pause " : "go on ") + id));
                const pause = work(901, "pauseTool");
                verify(pause.visible);
                same(held(pause, () => main.setTasks([job(902), job(903)])), "", "Pause does not pass to the next job");
                set(both());
                same(held(work(901, "pauseTool"), () => main.setTasks([job(901, { paused: true }), job(902), job(903)])), "", "Pause does not become Go on");
                main.setTasks([]);

                // 2. The path line: the open folder changes under a held step.
                main.navigate(home + "/One/Two/Three");
                tryVerify(() => main.currentPath === home + "/One/Two/Three" && main.shownFiles.length === 1);
                wait(600);
                const strip = (function find(item) {
                    if (item.climbed && item.steps) return item;
                    for (const child of item.children) { const hit = find(child); if (hit) return hit; }
                    return null;
                })(main);
                verify(strip !== null);
                strip.climbed.connect(path => told.push(path.slice(home.length + 1)));
                same(held(findChild(strip, "step-" + home + "/One/Two"), () => {
                    main.navigate(home + "/One/Six/Three");
                    tryCompare(main, "currentPath", home + "/One/Six/Three");
                }), "", "the step now leads elsewhere");

                // 3. The shelf: the file above goes while a button is held.
                Config.setShelf([home + "/a.txt", home + "/b.txt", home + "/c.txt"]);
                main.openDrawer("shelf");
                const list = findChild(main, "shelfList");
                tryVerify(() => list.count === 3 && list.itemAtIndex(0) && list.itemAtIndex(0).opacity === 1);
                wait(500);
                const pane = findChild(main, "shelfPane");
                const named = () => Config.shelf.map(path => path.slice(home.length + 1)).join();
                const press = list.itemAtIndex(0);
                mouseMove(press, press.width / 2, press.height / 2);
                const take = findChild(press, "shelfTake");
                tryVerify(() => take.visible);
                held(take, () => Config.setShelf([home + "/b.txt", home + "/c.txt"]));
                same(named(), "b.txt,c.txt", "nothing else left the shelf");
                Config.setShelf([home + "/a.txt", home + "/b.txt", home + "/c.txt"]);
                wait(500);
                pane.pointed.connect(path => told.push(path.slice(home.length + 1)));
                // a row that goes or moves still means its own file, never another one
                const abc = ["a.txt", "b.txt", "c.txt"], shelve = names => Config.setShelf(names.map(name => home + "/" + name));
                for (const [had, at, has] of [[abc, 0, ["b.txt", "c.txt"]], [["b.txt", "c.txt"], 0, abc], [["a.txt", "c.txt"], 1, abc], [abc, 1, ["a.txt", "c.txt"]]]) {
                    shelve(had);
                    wait(500);
                    const own = held(list.itemAtIndex(at), () => shelve(has));
                    if (own !== "") same(own, had[at], had[at] + " pressed, then " + has);
                    shelve(had);
                    wait(500);
                    const row = list.itemAtIndex(at);
                    mouseMove(row, row.width / 2, row.height / 2);
                    const off = findChild(row, "shelfTake");
                    tryVerify(() => off.visible);
                    held(off, () => shelve(has));
                    const left = named();
                    if (left !== has.join()) same(left, has.filter(name => name !== had[at]).join(), had[at] + " taken off, then " + has);
                }
                shelve(["b.txt", "c.txt"]);
                wait(500);
                same(held(list.itemAtIndex(0), () => {}), "b.txt", "a plain press still works");

                // a drag that begins after the row got another file takes nothing along
                const drag = pane.transfer;
                for (const [has, carried] of [[["a.txt", "c.txt"], "c.txt"], [abc, ""]]) {
                    shelve(["a.txt", "c.txt"]);
                    wait(500);
                    const from = list.itemAtIndex(1).mapToItem(main, 40, 25);
                    mousePress(main, from.x, from.y);
                    wait(20);
                    shelve(has);
                    wait(300);
                    for (let step = 1; step <= 4; step++) mouseMove(main, from.x - 15 * step, from.y, 20);
                    if (carried) same(String(drag.active), "true", "a plain drag still works");
                    else if (drag.active) same(drag.paths.map(path => path.slice(home.length + 1)).join(), "c.txt", "dragged");
                    drag.cancel();
                    mouseRelease(main, from.x - 60, from.y);
                    wait(100);
                }
                // 4. The steps of a recipe: another one comes above or goes.
                main.pickFile(main.shownFiles[0].path, Qt.NoModifier);
                main.openDrawer("recipe");
                const chain = findChild(main, "recipePane");
                const steps = main._recipeWithIds([{ do: "trash" }, { do: "trash" }, { do: "trash" }]);
                main.recipeSteps = steps;
                tryVerify(() => chain.stepAt(1) && chain.stepAt(1).handle.visible);
                wait(400);
                held(chain.stepAt(1).handle, () => {});
                same(String(chain.openId), String(steps[1].id), "a plain press opens a step");
                for (const [had, at, has] of [[[0, 1], 0, [2, 0, 1]], [[0, 1, 2], 0, [1, 2]], [[0, 2], 1, [0, 1, 2]], [[0, 1, 2], 1, [0, 2]]]) {
                    chain.openId = null;
                    main.recipeSteps = had.map(i => steps[i]);
                    tryVerify(() => chain.stepAt(at) && chain.stepAt(at).handle.visible);
                    wait(400);
                    held(chain.stepAt(at).handle, () => main.recipeSteps = has.map(i => steps[i]));
                    if (chain.openId !== null) same(String(chain.openId), String(steps[had[at]].id), "step " + had + " then " + has);
                }
                // 5. The button above the files: the open disk becomes another one.
                const disk = more => Object.assign({ name: "Stick", label: "Stick", device: "/dev/mk1", id: "A", path: main.currentPath, mounted: true,
                    removable: true, unmountable: true, size: "8G", free: "1G", kind: "partition" }, more);
                const letGo = findChild(main, "letGoDisk");
                for (const [more, asked] of [[{ id: "B" }, null], [{ free: "2G" }, "A"]]) {
                    main.devicesBusy = true; // the window leaves the made-up disk alone
                    main.devices = [disk()];
                    tryVerify(() => letGo.visible);
                    wait(200);
                    held(letGo, () => main.devices = [disk(more)]);
                    same(String(main.ejectTarget && main.ejectTarget.id), String(asked), "the open disk with " + JSON.stringify(more));
                    findChild(main, "ejectConfirm").close();
                    main.ejectTarget = null;
                    wait(300);
                }
                compare(bad.join("; "), "");
                console.log("Held passed");
                Qt.quit();
            }
        }
    }
}
