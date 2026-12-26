// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by backend-restart.sh.
import QtQuick
import QtTest
import Quickshell
import Quickshell.Io
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 1280
        implicitHeight: 800
        MainWindow {
            id: main
            anchors.fill: parent
        }
        Process {
            id: tool
            readonly property string backend: Quickshell.shellDir + "/../backend/ryofiles-backend"
            function run(command) {
                tool.command = command;
                tool.environment = { RYOKU_ASK_CONTEXT: JSON.stringify({ data: { folder: main.currentPath, window: Backend.windowToken, draws: true } }) };
                tool.running = true;
            }
        }
        Connections {
            id: heard
            property var told: []
            target: Backend
            function onJobChanged(id, state) { heard.told.push(state); }
        }
        TestCase {
            when: main.usingBackend && main.shownFiles.length === 6 && Backend.windowToken !== ""

            function first() { return main.shownFiles.length ? main.shownFiles[0].name[0] : ""; }
            function run(command) {
                tool.run(command);
                tryVerify(() => !tool.running, 5000, command.join(" "));
            }
            function plan(letter) {
                run([tool.backend, "ask", "call", "files_rename", '{"pattern":"' + letter + ' {n}"}']);
                tryVerify(() => main.planView !== null && main.planView.state === "planned", 5000, "no plan for " + letter);
                return main.planView.id;
            }
            // the window's own one, not the `ask` of a bubble
            function kill() { run(["pkill", "-KILL", "-fx", "--", tool.backend]); }
            function undo(want) {
                main.undo();
                tryVerify(() => !main.undoBusy && first() === want, 5000, "not back to " + want + ": " + main.notice);
                wait(400);
            }

            function test_restart() {
                // 1. Three jobs, and the backend dies.
                for (const letter of "ABC") {
                    run([tool.backend, "ask", "apply", plan(letter)]);
                    tryVerify(() => first() === letter && main.planView === null);
                }
                heard.told = [];
                kill();
                wait(1500);
                compare(heard.told.join(), "", "told again of old jobs");
                for (const want of "BAf") undo(want);
                compare(main.operationHistory.undo.length, 0);

                // 2. A yes at any moment of the restart, with jobs from before.
                for (let i = 0; i < 12; i++) {
                    const id = plan("T");
                    kill();
                    wait(i * 30);
                    run([tool.backend, "ask", "apply", id]);
                    tryVerify(() => main.canUndo, 5000, "no Undo in round " + i);
                    tryVerify(() => main.planView === null, 3000, "still drawn in round " + i);
                    compare(first(), "T");
                    undo("f");
                }
                // 3. One that is put back while nobody listens is no Undo any more.
                const id = plan("U");
                run([tool.backend, "ask", "apply", id]);
                tryVerify(() => first() === "U" && main.canUndo);
                kill();
                run([tool.backend, "ask", "undo", id]);
                tryVerify(() => !main.canUndo && first() === "f", 5000, "Undo of a job that was put back");
                wait(400);

                // 4. A plan, or a plan and its yes, while there is no backend.
                for (const yes of ["", " yes"]) {
                    let seen = 0;
                    for (let i = 0; i < 12 && seen < 3; i++) {
                        tool.run(["sh", "-c", 'pkill -KILL -fx -- "$0"; id=$("$0" ask call files_rename \'{"pattern":"V {n}"}\' | sed -n "s/^Plan \\([A-Z0-9]*\\):.*/\\1/p"); [ -z "$1" ] || "$0" ask apply "$id"', tool.backend, yes]);
                        tryVerify(() => !Backend.ready);
                        while (tool.running && !Backend.ready) wait(5);
                        const alone = !tool.running;
                        tryVerify(() => !tool.running && Backend.ready);
                        if (alone) seen++;
                        if (yes) {
                            tryVerify(() => first() === "V" && main.canUndo && main.planView === null, 5000, "a job of the gap: " + first() + " Undo " + main.canUndo);
                            undo("f");
                        } else {
                            tryVerify(() => main.planView !== null && main.job !== null, 5000, "a plan of the gap is not drawn");
                            run([tool.backend, "ask", "drop", main.planView.id]);
                            tryVerify(() => main.planView === null);
                        }
                    }
                    compare(seen, 3, "never all in the gap");
                }
                console.log("BackendRestart passed");
            }
        }
    }
}
