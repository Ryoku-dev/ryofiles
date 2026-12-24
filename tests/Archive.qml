// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by archive.sh.
import QtQuick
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

        TestCase {
            when: main.usingBackend && main.files.length === 4

            property var pane
            property var list
            property var dialog

            readonly property string here: Quickshell.env("HOME") + "/Box/"
            function has(name) { return main.files.some(file => file.name === name); }
            function open(name) {
                main.pickFile(here + name, Qt.NoModifier);
                main.activateEntry(here + name);
                tryVerify(() => pane.shown && pane.entry.name === name && (pane.list || pane.problem), 5000, name);
                tryVerify(() => pane.opacity === 1 && pane.came === 1 && Math.abs(findChild(main, "sidePane").width - main.drawerWidth) < 1);
            }
            function row(name) {
                const at = pane.rows.findIndex(row => row.name === name);
                verify(at >= 0, name);
                return list.itemAtIndex(at);
            }
            function field() {
                tryCompare(dialog, "opened", true);
                return main.Window.window.activeFocusItem;
            }

            function test_archive() {
                pane = findChild(main, "archivePane");
                list = findChild(main, "archiveList");
                dialog = findChild(main, "operationDialog");
                main.Window.window.requestActivate();
                tryCompare(main.Window.window, "active", true);

                // 1. It opens where there is something to choose from.
                open("site.zip");
                compare(pane.at, "site");
                compare(pane.rows.map(row => row.name).join(), "img,index.md");
                compare(pane.list.files, 3);
                mouseDoubleClickSequence(row("img"), 60, 10);
                tryCompare(pane, "at", "site/img");
                compare(pane.rows.map(row => row.name).join(), "a 1.txt,b.txt");

                // A file in it is read without a trace beside the archive.
                const reader = findChild(main, "textPane");
                tryCompare(pane, "came", 1);
                mouseDoubleClickSequence(row("b.txt"), 60, 10);
                tryVerify(() => reader.shown && reader.opacity === 1 && !pane.shown, 5000, main.notice);
                verify(reader.within.path === here + "site.zip" && !reader.path.startsWith(here) && !reader.file.writable);
                verify(!has("b.txt") && !main.canUndo);
                mouseClick(findChild(reader, "drawerBack"));
                tryVerify(() => pane.shown && pane.opacity === 1 && pane.at === "site/img");

                // 2. One thing comes out beside the archive, and Undo takes it back.
                tryCompare(pane, "came", 1);
                mouseClick(row("b.txt"), 60, 10);
                compare(pane.chosen, "site/img/b.txt");
                mouseClick(findChild(pane, "extractButton"));
                tryVerify(() => has("b.txt"), 5000, "b.txt" + main.notice);
                tryCompare(main, "selectedPath", here + "b.txt");
                verify(main.noticeUndo);
                main.undo();
                tryVerify(() => !has("b.txt"), 5000, "b.txt" + main.notice);
                main.redo();
                tryVerify(() => has("b.txt"), 5000, "b.txt" + main.notice);

                // 3. All of it, twice: the second gets a name of its own.
                open("site.zip");
                mouseClick(findChild(pane, "extractButton"));
                tryVerify(() => has("site"), 5000, "site" + main.notice);
                main.extract(here + "site.zip");
                tryVerify(() => has("site (2)"), 5000, "site (2)" + main.notice);
                main.undo();
                tryVerify(() => !has("site (2)") && has("site"));

                // 4. A lock asks for its password, also for a look, which takes nothing out.
                open("locked.zip");
                mouseDoubleClickSequence(row("secret.txt"), 60, 10);
                field();
                for (const letter of "sesame") keyClick(letter);
                keyClick(Qt.Key_Return);
                tryVerify(() => reader.shown, 5000, main.notice);
                verify(!has("secret.txt"));
                tryCompare(dialog, "visible", false);
                keyClick(Qt.Key_Escape);
                tryVerify(() => pane.shown && reader.within === null);
                // And again after a wrong one.
                main.extract(here + "locked.zip");
                let input = field();
                compare(input.echoMode, TextInput.Password);
                for (const letter of "wrong") keyClick(letter);
                keyClick(Qt.Key_Return);
                tryVerify(() => dialog.opened && field().errorText !== "");
                input = field();
                compare(input.text, "");
                for (const letter of "sesame") keyClick(letter);
                keyClick(Qt.Key_Return);
                tryVerify(() => has("secret.txt"), 5000, "secret.txt" + main.notice);
                verify(!JSON.stringify(main.operationHistory).includes("sesame"));

                // 5. What is no archive says so.
                open("odd.zip");
                verify(pane.problem !== "" && !findChild(pane, "extractButton").visible);
                main.closeDrawer();

                // 6. Packing asks for a name, and its end chooses the kind.
                main.pickFile(here + "site", Qt.NoModifier);
                main.pickFile(here + "words.txt", Qt.ControlModifier);
                compare(main.selectedPaths.length, 2);
                main.startOperation("compress", here + "words.txt");
                input = field();
                compare(input.text, "Box.zip");
                compare(input.selectedText, "Box");
                input.text = "pair.tar.gz";
                keyClick(Qt.Key_Return);
                tryVerify(() => has("pair.tar.gz"), 5000, "pair.tar.gz" + main.notice);
                tryCompare(main, "selectedPath", here + "pair.tar.gz");
                // and the drawer looks into what was made
                open("pair.tar.gz");
                compare(pane.rows.map(row => row.name).join(), "site,words.txt");
                tryVerify(() => !main.tasks.some(task => !task.finished));
                console.log("Archive passed");
                Backend.quit();
            }
        }
    }
}
