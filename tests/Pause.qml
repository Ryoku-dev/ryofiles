// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by pause.sh.
import QtQuick
import QtTest
import Quickshell
import Quickshell.Io
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 1100
        implicitHeight: 760
        MainWindow {
            id: main
            anchors.fill: parent
        }

        Process {
            id: counter
            property string text: ""
            stdout: StdioCollector { onStreamFinished: counter.text = this.text }
        }

        TestCase {
            when: main.usingBackend && main.shownFiles.length === 1

            readonly property string home: Quickshell.env("HOME")
            property var bar

            function filesIn(path) {
                counter.text = "";
                counter.command = ["sh", "-c", "find \"$1\" -type f 2>/dev/null | wc -l", "sh", path];
                counter.running = true;
                tryVerify(() => counter.text !== "", 10000);
                return parseInt(counter.text);
            }
            // a copy of the big folder, which takes a second or two: the id of its task
            function copy(what, to) {
                main.runOperations("copy", [{ path: home + "/src/" + what, target: home + "/" + to }], "Copied");
                return main.nextTaskId - 1;
            }
            function task(id) { return main.tasks.find(one => one.id === id); }
            // work that is young is not drawn, so the clock is moved on
            function shown(id) {
                wait(650);
                main.nowMs = Date.now();
                tryVerify(() => findChild(main, "work-" + id) !== null, 3000, "its row");
                // the bar grows to make room for it
                wait(450);
                return findChild(main, "work-" + id);
            }
            function holds(id, folder) {
                tryVerify(() => task(id).paused);
                wait(300);
                const was = filesIn(home + "/" + folder);
                wait(600);
                compare(filesIn(home + "/" + folder), was, "it grew while paused");
                return was;
            }
            function done(id) { tryVerify(() => task(id) === undefined || task(id).finished, 30000, "it ends"); }

            function test_pause() {
                main.Window.window.requestActivate();
                tryCompare(main.Window.window, "active", true);
                bar = findChild(main, "searchBar");
                wait(400);
                const WHOLE = 102000;

                // 1. A big copy is paused by its button: it holds still and says so.
                const a = copy("big", "D1");
                let row = shown(a);
                tryVerify(() => filesIn(home + "/D1/big") > 0);
                const stopper = findChild(row, "pauseTool");
                verify(stopper.visible && stopper.accessibleName === "Pause");
                mouseClick(stopper);
                const held = holds(a, "D1/big");
                verify(held > 0 && held < WHOLE, "paused part way: " + held);
                compare(findChild(row, "workStatus").text.slice(0, 6), "Paused");
                compare(stopper.accessibleName, "Go on");
                verify(!task(a).finished);

                // 2. Another copy goes on meanwhile and ends.
                const b = copy("small", "D2");
                tryVerify(() => filesIn(home + "/D2/small") === 3);
                done(b);
                compare(filesIn(home + "/D1/big"), held);

                // 3. It goes on and ends right.
                mouseClick(findChild(findChild(main, "work-" + a), "pauseTool"));
                tryVerify(() => task(a) === undefined || !task(a).paused);
                done(a);
                compare(filesIn(home + "/D1/big"), WHOLE);
                verify(!main.noticeIsError, main.notice);

                // 4. A stop of a paused one leaves nothing behind.
                const c = copy("big", "D3");
                row = shown(c);
                mouseClick(findChild(row, "pauseTool"));
                holds(c, "D3");
                // the ones that are through have gone from the list by now
                mouseClick(findChild(shown(c), "stopTool"));
                tryVerify(() => task(c) === undefined, 10000);
                tryVerify(() => main.notice.indexOf("Stopped") === 0, 5000, main.notice);
                wait(600);
                compare(filesIn(home + "/D3"), 0);
                verify(!main.updateBusy);

                // 5. The keys reach the buttons, and Delete there is not for the chosen file.
                main.pickFile(home + "/K/keep.txt", Qt.NoModifier);
                tryCompare(main, "selectedPath", home + "/K/keep.txt");
                const d = copy("big", "D4");
                row = shown(d);
                findChild(main, "fileListPane").forceActiveFocus();
                for (let i = 0; i < 80 && !bar.workHasKeys; i++) keyClick(Qt.Key_Tab);
                verify(bar.workHasKeys, "Tab reaches the work buttons");
                const pauser = findChild(row, "pauseTool");
                pauser.forceActiveFocus(Qt.TabFocusReason);
                verify(bar.workHasKeys && pauser.visualFocus);
                keyClick(Qt.Key_Delete);
                wait(300);
                verify(!findChild(main, "operationDialog").opened, "Delete asks about nothing");
                keyClick(Qt.Key_Space);
                holds(d, "D4");
                verify(bar.workHasKeys, "the keys stay on the button");
                keyClick(Qt.Key_Return);
                tryVerify(() => task(d) === undefined || !task(d).paused);
                done(d);
                compare(filesIn(home + "/D4/big"), WHOLE);
                tryVerify(() => !bar.workHasKeys);
                tryVerify(() => findChild(main, "fileListPane").activeFocus, 5000, "the keys go back to the files");

                // 6. A name that is taken can be answered while another job is paused.
                const e = copy("big", "D5");
                main.pauseTask(e, true);
                tryVerify(() => task(e).paused);
                main.runOperations("copy", [{ path: home + "/src/small", target: home + "/D2" }], "Copied");
                const conflict = findChild(main, "conflictDialog");
                tryVerify(() => conflict.visible, 10000);
                conflict.choose("skip");
                tryVerify(() => !conflict.visible);
                verify(task(e).paused);
                main.pauseTask(e, false);
                done(e);
                compare(filesIn(home + "/D5/big"), WHOLE);

                // 7. Two running: one button for both.
                const f = copy("big", "D6");
                const g = copy("big", "D7");
                shown(g);
                const all = findChild(main, "pauseAll");
                tryVerify(() => all.visible && all.text === "Pause all", 3000);
                mouseClick(all);
                tryVerify(() => task(f).paused && task(g).paused);
                tryVerify(() => all.text === "Go on with all");
                wait(300);
                const sum = filesIn(home + "/D6") + filesIn(home + "/D7");
                wait(600);
                compare(filesIn(home + "/D6") + filesIn(home + "/D7"), sum);
                mouseClick(all);
                tryVerify(() => !task(f).paused && !task(g).paused);
                done(f);
                done(g);
                compare(filesIn(home + "/D6/big"), WHOLE);
                compare(filesIn(home + "/D7/big"), WHOLE);
                verify(!main.noticeIsError, main.notice);
                verify(!main.updateBusy);
                console.log("Pause passed");
                wait(300);
                Qt.quit();
            }
        }
    }
}
