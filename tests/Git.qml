// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by git.sh.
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
            when: main.usingBackend && main.shownFiles.length === 3

            property var pane
            property var list
            readonly property string home: Quickshell.env("HOME")
            function names() { return pane.rows.map(row => row.name + ":" + row.state + ":" + row.picked).join(); }
            function settled() { tryVerify(() => pane.shown && pane.opacity === 1 && pane.came === 1 && Math.abs(findChild(main, "sidePane").width - main.drawerWidth) < 1); }
            function row(name) {
                const at = pane.rows.findIndex(row => row.name === name);
                verify(at >= 0, name);
                return list.itemAtIndex(at);
            }
            // the box stands at the start of its row
            function tick(name) { mouseClick(row(name), 29, 19); }
            function write(text) {
                const words = findChild(pane, "commitWords");
                mouseClick(words);
                tryCompare(words, "activeFocus", true);
                for (const letter of text) keyClick(letter);
            }

            function test_git() {
                pane = findChild(main, "changesPane");
                list = findChild(main, "changesList");
                const chip = findChild(main, "branchChip"), dialog = findChild(main, "operationDialog");
                main.Window.window.requestActivate();
                tryCompare(main.Window.window, "active", true);

                // 1. The folder says what changed, on its files and as a number.
                tryCompare(chip, "count", 4);
                tryCompare(chip, "shown", 1);
                const tile = name => main.activeListing.itemAtIndex(main.shownFiles.findIndex(file => file.name === name));
                const says = name => findChild(tile(name), "gitSign").state_;
                compare([says("README.md"), says("new.txt"), says("src")].join(), "changed,new,inside");

                // 2. The drawer lists them, and shows what is different in one.
                mouseClick(chip);
                settled();
                compare(names(), "README.md:changed:none,new.txt:new:none,old.txt:gone:none,src/deck.go:changed:none");
                mouseClick(row("src/deck.go"), 200, 19);
                tryVerify(() => pane.diff !== null);
                compare(pane.diff.added, 1);
                compare(pane.diff.lines.length, 5);
                // a tab keeps its room, and the marks know it
                compare(pane.diff.lines[4].pieces.map(piece => piece.slice(1)).join(""), "    func b() {}");
                compare(pane.edits[4].join(), "0,10");
                keyClick(Qt.Key_Escape);
                compare(pane.chosen, "");

                // 3. A part of it becomes a commit.
                verify(!findChild(pane, "commitButton").enabled);
                tick("README.md");
                tick("old.txt");
                compare(pane.pickedCount, 2);
                tryVerify(() => !pane.repo.busy && pane.pickedCount === 2);
                write("For three");
                keyClick(Qt.Key_Return, Qt.ControlModifier);
                tryVerify(() => pane.count === 2, 5000, main.notice);
                compare(names(), "new.txt:new:none,src/deck.go:changed:none");
                compare(findChild(pane, "commitWords").text, "");
                tryVerify(() => main.noticeUndo);
                findChild(pane, "commitWords").text = "Begun";
                tryVerify(() => says("README.md") === "");

                // 4. Undo takes it back and nothing in the files, Redo makes it again.
                main.undo();
                tryVerify(() => pane.count === 4 && pane.pickedCount === 2, 5000, main.notice);
                tryVerify(() => !main.undoBusy);
                main.redo();
                tryVerify(() => pane.count === 2, 5000, main.notice);
                tryVerify(() => !main.undoBusy);

                // 5. A repository with programs of its own asks first.
                main.navigate(home + "/strict");
                tryVerify(() => pane.repo.path === home + "/strict" && pane.count === 1);
                verify(pane.shown);
                settled();
                compare(findChild(pane, "commitWords").text, "");
                tick("a.txt");
                tryCompare(dialog, "opened", true);
                dialog.close();
                tryVerify(() => pane.pickedCount === 0 && !pane.repo.busy);
                tryCompare(dialog, "visible", false);
                compare(Config.trusted.length, 0);
                tick("a.txt");
                tryCompare(dialog, "opened", true);
                // the safe answer is the one that is chosen
                keyClick(Qt.Key_Tab);
                keyClick(Qt.Key_Return);
                tryVerify(() => pane.pickedCount === 1 && !pane.repo.busy);
                compare(Config.trusted.join(), home + "/strict");
                verify(!main.files.some(file => file.name === "ran"));

                // 6. What its check says is shown, and the words stay.
                write("Try");
                mouseClick(findChild(pane, "commitButton"));
                tryCompare(pane.repo, "said", "No tests, no commit");
                verify(!dialog.opened);
                compare(findChild(pane, "commitWords").text, "Try");
                tryVerify(() => findChild(pane, "refusal").height > 40);

                // 7. Another branch, or a new one, from the name at the top of the drawer.
                main.navigate(home + "/cards");
                tryVerify(() => pane.repo.path === home + "/cards" && pane.count === 2 && main.shownFiles.length === 3);
                const list_ = findChild(pane, "branchList"), field = findChild(pane, "branchName"), title = findChild(pane, "drawerTitle");
                mouseClick(title);
                tryCompare(field, "activeFocus", true);
                tryVerify(() => list_.opacity === 1 && list_.rows.map(row => row.name + row.here).join() === "maintrue,otherfalse");
                for (const letter of "try it") keyClick(letter);
                compare(list_.rows.map(row => row.name + row.begin).join(), "try-ittrue");
                keyClick(Qt.Key_Return);
                tryVerify(() => pane.repo.branch === "try-it" && !pane.branching, 5000, main.notice);
                compare(names(), "new.txt:new:none,src/deck.go:changed:none");
                verify(main.noticeUndo);
                main.undo();
                tryVerify(() => pane.repo.branch === "main" && !main.undoBusy, 5000, main.notice);
                main.redo();
                tryVerify(() => pane.repo.branch === "try-it" && !main.undoBusy, 5000, main.notice);
                // what would be lost keeps it here, in git's own words
                mouseClick(chip, 10, 10, Qt.RightButton);
                tryVerify(() => pane.branching && list_.rows.length === 3 && list_.came === 1 && list_.opacity === 1 && !pane.repo.busy);
                const other = list_.rows.findIndex(row => row.name === "other");
                mouseClick(findChild(list_, "branchRows").itemAtIndex(other), 60, 20);
                tryVerify(() => list_.said.includes("deck.go"));
                compare(pane.repo.branch, "try-it");
                keyClick(Qt.Key_Escape);
                tryCompare(pane, "branching", false);
                verify(pane.shown);

                // 8. What another program writes in the open folder shows by itself.
                Quickshell.execDetached(["sh", "-c", "echo more > \"$0\"", home + "/cards/late.txt"]);
                tryVerify(() => names().includes("late.txt:new:none"), 5000, names());
                Quickshell.execDetached(["rm", home + "/cards/late.txt"]);
                tryVerify(() => !names().includes("late.txt"), 5000, names());

                // 9. Words that were begun wait in their own repository.
                main.navigate(home + "/cards/src");
                tryCompare(findChild(pane, "commitWords"), "text", "Begun");
                verify(pane.shown && pane.repo.said === "");

                // 10. Outside of a repository there is no chip and no drawer.
                main.navigate(home);
                tryCompare(main, "drawer", "");
                tryCompare(chip, "visible", false);
                console.log("Git passed");
                Qt.quit();
            }
        }
    }
}
