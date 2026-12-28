// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by text-editor.sh.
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

        Case {
            when: main.usingBackend && main.files.length === 6

            property var text
            property var field
            property var editor

            readonly property string here: Quickshell.env("HOME") + "/Texts/"
            function type(words) { for (const letter of words) keyClick(letter); }
            function open(name) {
                main.pickFile(here + name, Qt.NoModifier);
                main.lookAt(here + name);
                tryVerify(() => text.shown && text.path === here + name, 5000, name);
                tryVerify(() => text.came === 1 && Math.abs(findChild(main, "sidePane").width - main.drawerWidth) < 1);
            }
            function answer(name) {
                tryCompare(findChild(text, "textQuestion"), "up", 1);
                mouseClick(findChild(text, "answer-" + name));
            }
            function saved() { tryVerify(() => !text.dirty && !text.saving && text.asking === "", 5000, "saved: " + text.asking + text.trouble); }
            // the coloured rows spell what the field holds, each at its height
            function rowsMatch() {
                const drawn = editor.rows.filter(row => row).sort((a, b) => a.y - b.y);
                verify(drawn.length > 0);
                const words = [];
                for (const row of drawn) {
                    const part = row.pieces.map(piece => piece.slice(1)).join("");
                    if (row.number) words.push(part);
                    else words[words.length - 1] += part;
                }
                const first = editor._first;
                compare(words.join("\n"), editor.words.split("\n").slice(first, first + words.length).join("\n"));
                for (const row of drawn) if (row.number) compare(row.y, field.positionToRectangle(editor._starts[row.number - 1]).y);
            }

            function test_text_editor() {
                text = findChild(main, "textPane");
                field = findChild(main, "editorText");
                editor = field.parent.parent.parent;
                main.Window.window.requestActivate();
                tryCompare(main.Window.window, "active", true);

                // 1. A look takes no keys: the arrows still go through the files.
                open("main.go");
                verify(!text.typing && editor.visible);
                rowsMatch();
                tryVerify(() => editor._paint[0] && editor._paint[0][0] === "kpackage ");
                compare(editor._step, "\t");

                // 2. A press on the words writes there, with the step of the line kept.
                const at = field.positionToRectangle(editor.words.indexOf("{") + 1);
                mouseClick(field, at.x + 2, at.y + 6);
                tryVerify(() => text.typing);
                keyClick(Qt.Key_Return);
                type("if true {");
                keyClick(Qt.Key_Return);
                type("x");
                rowsMatch();
                verify(text.dirty);
                // the file shortcuts stay out of it
                keyClick(Qt.Key_Backspace);
                type("xy");
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                verify(!main.noticeUndo && main.selectedPaths.length === 1);
                keyClick(Qt.Key_Z, Qt.ControlModifier | Qt.ShiftModifier);
                while (editor.words.includes("xy")) keyClick(Qt.Key_Backspace);
                if (!/\n\t\tx\n/.test(editor.words)) type("x");
                keyClick(Qt.Key_S, Qt.ControlModifier);
                saved();
                rowsMatch();
                // our own save is no news from somebody else
                wait(900);
                compare(text.asking, "");
                verify(!text.dirty && text.typing);
                // and the card of the file shows the new words
                const card = findChild(main.activeListing.itemAtIndex(main.shownFiles.findIndex(file => file.name === "main.go")), "firstWords");
                tryVerify(() => card.page && JSON.stringify(card.page).includes("if"), 3000, JSON.stringify(card.page));

                // 3. Words that are not saved are never lost: another file waits,
                // closing asks, and so does the window.
                type("zz");
                main.pickFile(here + "notes.md", Qt.NoModifier);
                wait(200);
                compare(text.path, here + "main.go");
                main.lookAt(here + "notes.md");
                compare(text.asking, "leave");
                answer("discard");
                tryVerify(() => text.path === here + "notes.md" && text.page !== null);
                compare(main.selectedPath, here + "notes.md");

                // 4. Markdown is a page first and its text second.
                verify(!text.writing && !text.dirty);
                keyClick(Qt.Key_Return);
                tryVerify(() => text.writing && text.typing);
                keyClick(Qt.Key_End, Qt.ControlModifier);
                type("More");
                keyClick(Qt.Key_Return);
                mouseClick(findChild(main, "closeWindow"));
                wait(100);
                compare(text.asking, "leave");
                answer("keep");
                tryVerify(() => text.asking === "" && text.typing);
                keyClick(Qt.Key_S, Qt.ControlModifier);
                saved();
                tryVerify(() => text.page.lines.length === 4);
                // The buttons say what is shown, also for the next file.
                const looks = findChild(text, "lookSource");
                const press = index => mouseClick(looks, looks.width * (index + 0.5) / 2, looks.height / 2);
                press(0);
                verify(!text.writing);
                press(1);
                verify(text.writing);
                open("main.go");
                open("notes.md");
                verify(!text.writing);
                compare(looks.currentIndex, 0);
                // Words typed on the page go into the note, behind what was pressed,
                // and never to the files beside it.
                const leaf = findChild(text, "textPage");
                mouseClick(leaf, 40, leaf.contentHeight - leaf.originY - 4 + leaf.topMargin);
                verify(text.typing && !text.writing);
                type("ab");
                compare(editor.words, "# Notes\n\nSome words.\nMoreab\n");
                compare(main.selectedPaths.join(), here + "notes.md");
                compare(main.typedName, "");
                verify(text.writing && text.typing);
                // the menu of the text
                mouseClick(field, 30, 8, Qt.RightButton);
                const menu = findChild(text, "textMenu");
                tryVerify(() => menu.opened);
                verify(text.typing);
                const items = findChild(menu.contentItem, "textMenuItems");
                items.triggered(items.items.findIndex(item => item.does === "selectAll"));
                tryVerify(() => !menu.visible && text.typing);
                compare(field.selectedText.length, editor.words.length);
                text.answer("discard");
                compare(text.dirty, false);
                keyClick(Qt.Key_Escape);
                verify(!text.typing);
                editor.focusText();

                // 5. Escape goes out a step at a time.
                keyClick(Qt.Key_F, Qt.ControlModifier);
                tryVerify(() => text.finding);
                type("words");
                compare(editor.hits, 1);
                compare(field.selectedText, "words");
                keyClick(Qt.Key_Escape);
                verify(!text.finding && text.typing);
                keyClick(Qt.Key_Escape);
                verify(!text.typing);
                compare(main.drawer, "read");
                keyClick(Qt.Key_Escape);
                tryCompare(main, "drawer", "");
                // opened and shut in one breath, it still ends as wide as the panel
                const side = findChild(main, "sidePane");
                tryVerify(() => Math.abs(side.width - main.drawerWidth) < 1);
                for (const pause of [0, 1, 20]) {
                    main.lookAt(here + "notes.md");
                    wait(pause);
                    main.closeDrawer();
                    wait(900);
                    compare(Math.round(side.width), Math.round(main.drawerWidth), "after " + pause + " ms");
                }

                // 6. Another program writes the file: untouched words are read again.
                open("ends.txt");
                compare(editor.words, "one\u00a0two\tthree\n\u732b \ud83d\udc69\u200d\ud83d\ude80 end\nlast");
                rowsMatch();
                Backend.saveText(text.path, "theirs\n", "", true, () => {}, () => {});
                tryVerify(() => editor.words === "theirs\n");
                verify(!text.dirty);
                Backend.saveText(text.path, "one\u00a0two\tthree\n\u732b \ud83d\udc69\u200d\ud83d\ude80 end\nlast", "", true, () => {}, () => {});
                tryVerify(() => editor.words.startsWith("one"));
                // changed ones are not, and the reader says whose words stay
                editor.focusText();
                field.cursorPosition = 3;
                type("X");
                Backend.saveText(text.path, "one\u00a0two\tthree\n\u732b \ud83d\udc69\u200d\ud83d\ude80 end\nlast", "", true, () => {}, () => {});
                tryCompare(text, "asking", "clash");
                verify(editor.words.startsWith("oneX"));
                answer("mine");
                saved();

                // 7. A secret stays covered, also here.
                open("app.env");
                verify(text.covered && !text.writing && editor.words.indexOf("API") < 0);
                mouseClick(findChild(text, "revealButton"));
                tryVerify(() => text.writing && editor.words.startsWith("API_TOKEN"));

                // 8. What would not come back whole can only be read.
                open("old.txt");
                verify(text.file === null && text.page !== null && !text.writing);

                // 9. A long file draws only what is on screen, and scrolls.
                open("zlong.txt");
                rowsMatch();
                verify(editor.rows.length < 120, "rows drawn: " + editor.rows.length);
                const view = findChild(main, "editorView");
                for (const y of [400, 9000, 90000, view.contentHeight - view.height, 0]) {
                    view.contentY = y;
                    rowsMatch();
                    const seen = editor.rows.filter(row => row);
                    verify(Math.min(...seen.map(row => row.y)) <= y && Math.max(...seen.map(row => row.y)) >= Math.min(y + view.height - 60, field.height - 40), "the rows cover the view at " + y);
                }
                console.log("Text editor passed");
                Qt.quit();
            }
        }
    }
}
