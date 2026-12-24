// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by keyboard.sh.
import QtQuick
import QtTest
import Quickshell
import "Singletons"
import "lib/details.js" as Details

ShellRoot {
    FloatingWindow {
        implicitWidth: 900
        implicitHeight: 650
        MainWindow {
            id: main
            anchors.fill: parent
        }

        TestCase {
            when: main.usingBackend && main.files.length >= 6

            function chosen(names) {
                tryVerify(() => main.selectedPaths.map(path => path.slice(path.lastIndexOf("/") + 1)).join() === names,
                    5000, main.selectedPaths.join());
            }

            // the ring round what the keys are on
            function ring(item) {
                if (item.keyboardFocusVisible !== undefined && item.outset !== undefined) return item;
                for (let i = 0; i < item.children.length; i++) {
                    const found = ring(item.children[i]);
                    if (found) return found;
                }
                return null;
            }

            // Qt's own engine: a Map here took seconds, where Node took none.
            function test_sort_speed() {
                const many = Array.from({ length: 8000 }, (_, i) => ({ name: "file-" + i * 7919 % 8000 + ".md", path: "/" + i, detail: "" }));
                const start = Date.now();
                const sorted = Details.sort(many, "name", true, null);
                verify(Date.now() - start < 1000, "sorted in " + (Date.now() - start) + " ms");
                compare(sorted[10].name, "file-10.md");
                // files of a few dates, some not known yet: Qt's own sort needed
                // twenty times as long for them as for any others
                const time = known => {
                    const stats = {}, rows = Array.from({ length: 6000 }, (_, i) => ({ name: String(i).padStart(5, "0"), path: "/some/where/" + i, detail: "" }));
                    rows.slice(0, known).forEach((row, i) => stats[row.path] = { modified: 1700000000 + Math.floor(i / 2500), kind: "text", size: i });
                    const from = Date.now();
                    Details.sort(rows, "modified", false, stats);
                    return Date.now() - from;
                };
                const usual = time(6000), odd = time(5000);
                verify(odd < 6 * usual + 60, odd + " ms, and " + usual + " ms for others");
                console.log("Sort speed passed");
            }

            function test_keyboard() {
                const root = main.currentPath;
                compare(main.shownFiles.map(file => file.name).join(), "alpha,beta,item 1,item 2,item 10,notes.txt");
                findChild(main, "fileListPane").forceActiveFocus();
                for (const layout of [1, 0, Config.detailsLayout]) {
                    main.chooseLayout(layout);
                    wait(100);
                    main.clearSelection();
                    main.cursorPath = "";
                    keyClick(Qt.Key_Down);
                    chosen("alpha");
                    keyClick(Qt.Key_End);
                    chosen("notes.txt");
                    keyClick(Qt.Key_Home, Qt.ShiftModifier);
                    compare(main.selectedPaths.length, 6);
                    keyClick(Qt.Key_Home);
                    chosen("alpha");
                }
                // Tab goes round the window and stops at the files
                // (the table's own header has stops of its own)
                main.chooseLayout(0);
                main.clearSelection();
                findChild(main, "menuButton").forceActiveFocus(Qt.TabFocusReason);
                for (let i = 0; i < 30 && !findChild(main, "fileListPane").activeFocus; i++) keyClick(Qt.Key_Tab);
                chosen("alpha");
                keyClick(Qt.Key_Tab);
                verify(!findChild(main, "fileListPane").activeFocus, "Tab leaves the files");
                findChild(main, "fileListPane").forceActiveFocus();
                // typing a name, and the same letter again
                keyClick(Qt.Key_I);
                chosen("item 1");
                keyClick(Qt.Key_I);
                chosen("item 2");
                const bar = findChild(main, "searchBar"), words = findChild(main, "searchField");
                compare(bar.typing, "ii");
                // a name that is not here says so, and Enter opens nothing
                keyClick(Qt.Key_Q);
                verify(bar.typing.endsWith("iiq") && bar.typing !== "iiq");
                keyClick(Qt.Key_Return);
                wait(100);
                compare(main.currentPath, root);
                tryCompare(bar, "typing", "", 2000);
                // a path begins from anywhere
                for (const start of ["/", "~"]) {
                    keyClick(start);
                    tryVerify(() => words.activeFocus && words.text === start);
                    keyClick(Qt.Key_Escape);
                    // and the keys are the files' again
                    tryVerify(() => findChild(main, "fileListPane").activeFocus && words.text === "");
                }
                // with "~" after it that is still the home folder
                keyClick("/");
                tryVerify(() => words.activeFocus);
                keyClick("~");
                keyClick(Qt.Key_Return);
                tryCompare(main, "currentPath", main.homePath);
                main.navigate(root);
                tryCompare(main, "currentPath", root);
                // a path without a beginning starts here, and a file is shown
                // where it lies
                for (const [typed, folder] of [["/alpha", root + "/alpha"], ["/alpha/inside.txt", root + "/alpha"], ["/notes.txt", root]]) {
                    keyClick("/");
                    tryVerify(() => words.activeFocus);
                    words.text = typed;
                    keyClick(Qt.Key_Return);
                    tryCompare(main, "currentPath", folder);
                    if (typed.endsWith(".txt")) chosen(typed.split("/").pop());
                    main.navigate(root);
                    tryCompare(main, "currentPath", root);
                }
                // Where the keys are has a ring, and Enter is for that and not
                // for the chosen file.
                keyClick(Qt.Key_End);
                chosen("notes.txt");
                for (const name of ["menuButton", "layout-days", "step-" + main.homePath, "trashPlace"]) {
                    const button = findChild(main, name);
                    button.forceActiveFocus(Qt.TabFocusReason);
                    const line = ring(button);
                    verify(line !== null, name + " has a ring");
                    tryVerify(() => line.visible && line.width > 12 && line.height > 12, 1000, name + " shows the keys are on it");
                    findChild(main, "fileListPane").forceActiveFocus();
                    tryVerify(() => !line.visible, 1000, name + " lets go");
                }
                findChild(main, "step-" + main.homePath).forceActiveFocus(Qt.TabFocusReason);
                keyClick(Qt.Key_Return);
                tryCompare(main, "currentPath", main.homePath);
                verify(!findChild(main, "look").open);
                main.navigate(root);
                tryCompare(main, "currentPath", root);
                // the switch keeps the keys, and the views have keys of their own
                findChild(main, "layout-list").forceActiveFocus(Qt.TabFocusReason);
                keyClick(Qt.Key_Return);
                tryCompare(Config, "currentLayout", Config.listLayout);
                verify(findChild(main, "layout-list").activeFocus);
                keyClick(Qt.Key_4, Qt.ControlModifier);
                tryCompare(Config, "currentLayout", Config.detailsLayout);
                keyClick(Qt.Key_1, Qt.ControlModifier);
                tryCompare(Config, "currentLayout", Config.tilesLayout);
                // an arrow key takes them back to the files
                findChild(main, "menuButton").forceActiveFocus(Qt.TabFocusReason);
                keyClick(Qt.Key_Home);
                chosen("alpha");
                verify(findChild(main, "fileListPane").activeFocus);
                // into a folder and out of it, which stays selected
                keyClick(Qt.Key_Home);
                keyClick(Qt.Key_Return);
                tryCompare(main, "currentPath", root + "/alpha");
                keyClick(Qt.Key_Backspace);
                tryCompare(main, "currentPath", root);
                chosen("alpha");
                keyClick(Qt.Key_Return);
                tryCompare(main, "currentPath", root + "/alpha");
                main.goBack();
                tryCompare(main, "currentPath", root);
                chosen("alpha");
                keyClick(Qt.Key_Up, Qt.AltModifier);
                tryCompare(main, "currentPath", main.homePath);
                chosen("Documents");
                // Escape puts away what was chosen, then goes back as far as Home
                main.navigate(root);
                tryCompare(main, "currentPath", root);
                main.navigate(root + "/alpha");
                tryVerify(() => main.currentPath === root + "/alpha" && main.shownFiles.length === 1);
                findChild(main, "fileListPane").forceActiveFocus();
                keyClick(Qt.Key_End);
                chosen("inside.txt");
                keyClick(Qt.Key_Escape);
                compare(main.selectedPaths, []);
                compare(main.currentPath, root + "/alpha");
                keyClick(Qt.Key_Escape);
                tryCompare(main, "currentPath", root);
                chosen("alpha");
                keyClick(Qt.Key_End);
                chosen("notes.txt");
                keyClick(Qt.Key_Escape);
                compare(main.selectedPaths, []);
                compare(main.currentPath, root);
                // the folder it came out of was not chosen by the reader
                main.navigate(root + "/alpha");
                tryCompare(main, "currentPath", root + "/alpha");
                keyClick(Qt.Key_Escape);
                tryCompare(main, "currentPath", root);
                chosen("alpha");
                keyClick(Qt.Key_Escape);
                tryCompare(main, "currentPath", main.homePath);
                keyClick(Qt.Key_Escape);
                keyClick(Qt.Key_Escape);
                wait(150);
                compare(main.currentPath, main.homePath);
                main.navigate(root);
                tryCompare(main, "currentPath", root);
                keyClick(Qt.Key_Up, Qt.AltModifier);
                tryCompare(main, "currentPath", main.homePath);
                chosen("Documents");
                // keys typed into the location field stay there
                const field = findChild(main, "searchField");
                field.forceActiveFocus();
                keyClick(Qt.Key_Backspace);
                keyClick(Qt.Key_F2);
                wait(100);
                compare(main.currentPath, main.homePath);
                verify(!findChild(main, "operationDialog").visible);
                findChild(main, "fileListPane").forceActiveFocus();
                // a click beside the files keeps the selection
                chosen("Documents");
                mouseClick(findChild(main, "ryofilesSidebar"), 2, findChild(main, "trashPlace").parent.y - 30);
                chosen("Documents");
                // a folder that does not open leaves no entry behind
                const before = main.history.join();
                main.navigate(root + "/missing");
                tryVerify(() => main.noticeIsError);
                compare(main.history.join(), before);
                verify(!main.unread, "the sheet keeps the folder it has");
                compare(main.history[main.historyIndex], main.currentPath);
                // a name already in the folder keeps the rename open
                main.navigate(root);
                tryCompare(main, "currentPath", root);
                keyClick(Qt.Key_N);
                chosen("notes.txt");
                keyClick(Qt.Key_F2);
                const dialog = findChild(main, "operationDialog");
                tryCompare(dialog, "opened", true);
                const name = dialog.contentItem.Window.activeFocusItem;
                compare(name.selectedText, "notes");
                name.text = "item 1";
                keyClick(Qt.Key_Return);
                wait(100);
                verify(dialog.visible);
                keyClick(Qt.Key_Escape);
                tryCompare(dialog, "visible", false);
                // date order in every layout, newest first
                Config.setSortAscending(false);
                for (const layout of [0, 1, Config.detailsLayout]) {
                    main.chooseLayout(layout);
                    Config.layout.sortKey = "modified";
                    tryVerify(() => main.shownFiles.map(file => file.name).slice(-2).join() === "item 2,item 1");
                    Config.layout.sortKey = "name";
                    compare(main.shownFiles[0].name, "notes.txt");
                }
                Config.setSortAscending(true);
                // a folder outside the tree lights no row of it
                main.navigate(root + "/alpha");
                tryVerify(() => !findChild(main, "ryofilesSidebar").anyOpen);
                main.goBack();
                tryVerify(() => findChild(main, "ryofilesSidebar").anyOpen);
                // Back from a search hit returns to the results
                main.runSearch("inside", main.emptySearchFilters(), false);
                tryVerify(() => main.searchActive && !main.searchPending && main.shownFiles.length === 1);
                main.navigate(root + "/alpha");
                tryVerify(() => !main.searchActive && main.currentPath === root + "/alpha");
                main.goBack();
                tryVerify(() => main.searchActive && !main.searchPending && main.shownFiles.length === 1);
                main.clearSearch();
                // Recent lists what changed in Home, one row for each period
                main.showRecent("today");
                tryVerify(() => main.searchActive && !main.searchPending);
                const names = main.shownFiles.map(file => file.path.slice(file.path.lastIndexOf("/") + 1));
                verify(names.includes("notes.txt") && !names.includes("item 2"), names.join());
                main.showRecent("7d");
                tryVerify(() => main.shownFiles.some(file => file.path.endsWith("/item 2")));
                verify(!main.shownFiles.some(file => file.path.endsWith("/item 1")));
                compare(main.recentDate, "7d");
                main.clearSearch();
                tryVerify(() => !main.searchActive);
                // closing the menu gives the keyboard back to the files
                main.navigate(root);
                tryVerify(() => main.currentPath === root && main.shownFiles.length === 6);
                const menu = findChild(main, "fileMenu");
                findChild(main, "fileListPane").forceActiveFocus();
                main.showContextMenu(main.shownFiles[0].path, findChild(main, "fileListPane"), 200, 200);
                tryCompare(menu, "activeFocus", true);
                keyClick(Qt.Key_Escape);
                tryCompare(menu, "visible", false);
                keyClick(Qt.Key_End);
                chosen("notes.txt");
                // Shift+F10 and the menu key open the menu on the item
                keyClick(Qt.Key_F10, Qt.ShiftModifier);
                tryCompare(menu, "visible", true);
                compare(menu.filePath, root + "/notes.txt");
                keyClick(Qt.Key_Escape);
                tryCompare(menu, "visible", false);
                chosen("notes.txt");
                keyClick(Qt.Key_Menu);
                tryCompare(menu, "visible", true);
                keyClick(Qt.Key_Escape);
                tryCompare(menu, "visible", false);
                // Enter reads text here, or opens it in its app when the
                // setting says so; keyboard.sh looks for that
                keyClick(Qt.Key_Return);
                const text = findChild(main, "textPane");
                tryVerify(() => text.shown && text.file);
                keyClick(Qt.Key_Escape);
                tryCompare(main, "drawer", "");
                chosen("notes.txt");
                Config.setOpenHere(false);
                keyClick(Qt.Key_Return);
                wait(500);
                verify(!main.noticeIsError, main.notice);
                verify(!main.drawer);
                chosen("notes.txt");
                Config.setOpenHere(true);
                // Enter in the Trash question answers yes, and undo brings it back
                keyClick(Qt.Key_Delete);
                tryCompare(dialog, "opened", true);
                verify(dialog.contentItem.Window.activeFocusItem.visualFocus);
                keyClick(Qt.Key_Return);
                tryVerify(() => main.shownFiles.every(file => file.name !== "notes.txt"));
                main.undo();
                chosen("notes.txt");
                // a dialog gives the keys back when it has faded away
                tryCompare(dialog, "visible", false);
                // Down in the search field takes the first result, and the
                // menu shows a result in its folder
                main.openSearchBar(true);
                const query = findChild(main, "searchField");
                tryCompare(query, "activeFocus", true);
                query.text = "inside";
                keyClick(Qt.Key_Down);
                tryVerify(() => !main.searchPending && main.selectedPaths.length === 1);
                const hit = main.selectedPaths[0];
                main.startOperation("reveal", hit);
                tryCompare(main, "currentPath", root + "/alpha");
                tryVerify(() => main.selectedPaths[0] === hit);
                // a new name stays selected
                main.goUp();
                tryCompare(main, "currentPath", root);
                keyClick(Qt.Key_End);
                chosen("notes.txt");
                keyClick(Qt.Key_F2);
                tryCompare(dialog, "opened", true);
                dialog.contentItem.Window.activeFocusItem.text = "zebra.txt";
                keyClick(Qt.Key_Return);
                chosen("zebra.txt");
                console.log("Keyboard passed");
            }
        }
    }
}
