// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by big-folder.sh.
import QtQuick
import QtTest
import Quickshell
import "Singletons"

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
                const whole = least(() => main.selectedPaths = many.slice());
                verify(main.highlighted.has(many[15999]) && main.highlighted.size === 16000);
verify(whole < 2 * parts + 20, "16,000 chosen at once took " + whole + " ms, in 16 parts " + parts);
                main.clearSelection();

                console.log("BigFolder passed");
                Qt.quit();
            }
        }
    }
}
