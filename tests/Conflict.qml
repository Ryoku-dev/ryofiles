// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by conflict.sh.
import QtQuick
import QtTest
import Quickshell
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 900
        implicitHeight: 700
        MainWindow {
            id: main
            anchors.fill: parent
        }

        TestCase {
            when: main.files.length === 9

            property var conflict

            function deepFind(item, name) {
                if (!item) return null;
                if (item.objectName === name) return item;
                const kids = item.children || [];
                for (let i = 0; i < kids.length; i++) {
                    const found = deepFind(kids[i], name);
                    if (found) return found;
                }
                if (item.contentItem) {
                    const found = deepFind(item.contentItem, name);
                    if (found) return found;
                }
                return null;
            }

            function chooseConflict(action) {
                tryVerify(() => conflict.visible);
                conflict.choose(action);
                tryVerify(() => !conflict.visible);
            }

            function waitIdle() {
                tryVerify(() => !main.updateBusy);
            }

            function navigateTo(path) {
                main.navigate(path);
                tryCompare(main, "currentPath", path);
                tryVerify(() => !main.updateBusy);
            }

            function test_conflicts() {
                conflict = findChild(main, "conflictDialog");
                verify(conflict !== null);
                const here = main.currentPath;
                const target = here + "/target";

                // 1. Copy clash, Skip keeps the destination and reports the skip.
                main.transferFiles("copy", [here + "/copy.txt"], target);
                tryVerify(() => conflict.visible);
                compare(conflict.command, "copy");
                // the words that tell the two apart are all there, also behind "5:14 PM"
                const cut = item => item.truncated === true || Array.from(item.children || []).some(cut);
                tryVerify(() => conflict.sides[1] && findChild(conflict.contentItem, "conflictComing").marks.includes("newer"));
                for (const name of ["conflictThere", "conflictComing"]) tryVerify(() => !cut(findChild(conflict.contentItem, name)), 5000, name + " is cut off");
                conflict.choose("skip");
                tryVerify(() => !conflict.visible);
                waitIdle();
                verify(!main.noticeIsError, main.notice);
                verify(main.notice.indexOf("Skipped 1 item") >= 0, main.notice);

                // 2. Copy clash, Keep Both creates a numbered copy and records undo.
                main.transferFiles("copy", [here + "/copy.txt"], target);
                chooseConflict("keep-both");
                waitIdle();
                compare(main.undoLabel, "Undo Copy");
                navigateTo(target);
                tryVerify(() => main.files.some(f => f.name === "copy (1).txt"));

                // 3. Copy clash, Replace trashes the existing item and copies in.
                navigateTo(here);
                main.transferFiles("copy", [here + "/copy.txt"], target);
                chooseConflict("replace");
                waitIdle();
                navigateTo(target);
                tryVerify(() => main.files.some(f => f.name === "copy.txt"));
                verify(!main.files.some(f => f.name === "copy (2).txt"));

                // 4. Cut paste clash: Skip keeps the cut item in the clipboard.
                navigateTo(here);
                main.setClipboard("cut", [here + "/move1.txt"]);
                navigateTo(target);
                main.pasteLocal();
                chooseConflict("skip");
                waitIdle();
                verify(main.clipboard !== null && main.clipboard.paths.length === 1
                    && main.clipboard.paths[0] === here + "/move1.txt");
                verify(main.notice.indexOf("Skipped 1 item") >= 0, main.notice);

                // Pasting again and choosing Keep Both moves it and clears clipboard.
                main.pasteLocal();
                chooseConflict("keep-both");
                waitIdle();
                compare(main.clipboard, null);
                tryVerify(() => main.files.some(f => f.name === "move1 (1).txt"));

                // 5. Cut paste clash, Replace trashes the existing destination.
                navigateTo(here);
                main.setClipboard("cut", [here + "/move2.txt"]);
                navigateTo(target);
                main.pasteLocal();
                chooseConflict("replace");
                waitIdle();
                compare(main.clipboard, null);
                tryVerify(() => main.files.some(f => f.name === "move2.txt"));

                // 6. Two clashes in one copy: each waits for its own choice.
                navigateTo(here);
                main.transferFiles("copy", [here + "/multi-a.txt", here + "/multi-b.txt"], target);
                let lastConflict = "";
                for (let i = 0; i < 2; ++i) {
                    tryVerify(() => conflict.visible && conflict.itemPath !== lastConflict);
                    lastConflict = conflict.itemPath;
                    conflict.choose("keep-both");
                }
                waitIdle();
                verify(!main.noticeIsError, main.notice);
                navigateTo(target);
                tryVerify(() => main.files.some(f => f.name === "multi-a (1).txt"));
                tryVerify(() => main.files.some(f => f.name === "multi-b (1).txt"));

                // 7. Keep Both accepts a chosen name for the copy.
                navigateTo(here);
                main.transferFiles("copy", [here + "/copy.txt"], target);
                tryVerify(() => conflict.visible);
                conflict.choose("keep-both", "custom copy.txt");
                tryVerify(() => !conflict.visible);
                waitIdle();
                navigateTo(target);
                tryVerify(() => main.files.some(f => f.name === "custom copy.txt"));
                verify(main.files.some(f => f.name === "copy.txt"));

                // 8. Clearing the field lets the backend auto-number the copy.
                navigateTo(here);
                main.transferFiles("copy", [here + "/copy.txt"], target);
                tryVerify(() => conflict.visible);
                conflict.choose("keep-both", "");
                tryVerify(() => !conflict.visible);
                waitIdle();
                navigateTo(target);
                tryVerify(() => main.files.some(f => f.name === "copy (2).txt"));

                // 9. A chosen name that is taken reopens the dialog with the cause.
                navigateTo(here);
                main.transferFiles("copy", [here + "/copy.txt"], target);
                tryVerify(() => conflict.visible);
                conflict.choose("keep-both", "copy.txt");
                tryVerify(() => conflict.visible && conflict.failure.length > 0);
                verify(conflict.failure.indexOf("already there") >= 0, conflict.failure);
                conflict.choose("keep-both", "final copy.txt");
                tryVerify(() => !conflict.visible);
                waitIdle();
                navigateTo(target);
                tryVerify(() => main.files.some(f => f.name === "final copy.txt"));

                // 10. When the destination is the open folder the dialog suggests
                // the free numbered name and accepts it without editing.
                main.transferFiles("copy", [target + "/custom copy.txt"], target);
                tryVerify(() => conflict.visible);
                const nameField = deepFind(conflict, "conflictName");
                verify(nameField !== null);
                compare(nameField.text, "custom copy (1).txt");
                conflict.choose("keep-both");
                tryVerify(() => !conflict.visible);
                waitIdle();
                tryVerify(() => main.files.some(f => f.name === "custom copy (1).txt"));

                // 11. Cut paste with a chosen move name clears the clipboard.
                navigateTo(here);
                main.setClipboard("cut", [here + "/move3.txt"]);
                navigateTo(target);
                main.pasteLocal();
                tryVerify(() => conflict.visible);
                compare(conflict.command, "move");
                conflict.choose("keep-both", "moved custom.txt");
                tryVerify(() => !conflict.visible);
                waitIdle();
                compare(main.clipboard, null);
                tryVerify(() => main.files.some(f => f.name === "moved custom.txt"));

                // 12. Closing the dialog without choosing skips safely.
                navigateTo(here);
                main.transferFiles("copy", [here + "/copy.txt"], target);
                tryVerify(() => conflict.visible);
                conflict.close();
                tryVerify(() => !conflict.visible);
                waitIdle();
                verify(main.notice.indexOf("Skipped 1 item") >= 0, main.notice);

                // 13. Both files are shown with what tells them apart.
                navigateTo(here);
                main.transferFiles("copy", [here + "/multi-a.txt"], target);
                tryVerify(() => conflict.visible && conflict.sides.length === 2);
                compare(conflict.sides.map(side => side.size).join(), "10,7");
                compare(conflict.more, 0);
                verify(!deepFind(conflict, "conflictForAll").visible);
                wait(200);
                verify(!conflict.alike);
                conflict.choose("skip");
                waitIdle();
                // the same words under the same name
                main.transferFiles("copy", [here + "/copy.txt"], target);
                tryVerify(() => conflict.visible && conflict.alike);

                // 14. One answer for all of them, and closing is no answer.
                conflict.close();
                waitIdle();
                const all = ["copy", "multi-a", "multi-b", "more-a", "more-b"].map(name => here + "/" + name + ".txt");
                main.transferFiles("copy", all, target);
                tryVerify(() => conflict.visible && conflict.more === 4);
                mouseClick(deepFind(conflict, "conflictForAll"));
                verify(conflict.forAll);
                conflict.close();
                tryVerify(() => conflict.visible && conflict.more === 3);
                verify(!conflict.forAll);
                mouseClick(deepFind(conflict, "conflictForAll"));
                conflict.choose("skip");
                waitIdle();
                verify(!conflict.visible);
                verify(main.notice.indexOf("Skipped 5 items") >= 0, main.notice);
                main.transferFiles("copy", all.slice(3), target);
                tryVerify(() => conflict.visible && conflict.more === 1);
                conflict.forAll = true;
                conflict.choose("replace");
                waitIdle();
                verify(!conflict.visible);
                verify(!main.noticeIsError, main.notice);

                console.log("Conflict passed");
                Qt.quit();
            }
        }
    }
}
