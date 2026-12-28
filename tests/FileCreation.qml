// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by file-creation.sh.
import QtQuick
import QtTest
import Quickshell
import Lithic
import "Singletons"
import "lib/protocol.js" as Protocol

ShellRoot {
    FloatingWindow {
        implicitWidth: 480
        implicitHeight: 560
        MainWindow {
            id: main
            anchors.fill: parent
        }

        Case {
            when: main.files.length === 3
            property var menu
            property var create
            property var types
            property var dialog
            property var field

            function rightClick(name) {
                const box = findChild(main, "selectionBox");
                if (name) {
                    const index = main.shownFiles.findIndex(item => item.name === name);
                    box.view.positionViewAtIndex(index, main.detailsView ? ListView.Center : GridView.Center);
                    wait(50);
                    const hit = box.view.itemAtIndex(index).hitArea;
                    mouseClick(hit, hit.width / 2, hit.height / 2, Qt.RightButton);
                } else {
                    mouseClick(box, 3, box.height - 5, Qt.RightButton);
                }
                tryCompare(menu, "visible", true);
                verify(menu.y + menu.height <= menu.parent.height, "menu must fit a compact pane");
            }

            function choose(action, target, extension = "") {
                rightClick(target);
                const index = menu.items.findIndex(item => item.action === "createNew");
                verify(!menu.items.some(item => ["createFolder", "createFile"].includes(item.action)));
                verify(index >= 0, action);
                keyClick(Qt.Key_Home);
                for (let i = 0; i < index; ++i)
                    if (!menu.items[i].divider) keyClick(Qt.Key_Down);
                compare(menu.focusedIndex, index);
                keyClick(Qt.Key_Return);
                tryCompare(create, "visible", true);
                if (action === "createFile") keyClick(Qt.Key_Down);
                compare(create.items[create.focusedIndex].action, action);
                keyClick(Qt.Key_Return);
                if (action === "createFile") {
                    tryCompare(types, "visible", true);
                    verify(menu.visible && !dialog.visible);
                    compare(types.focusedIndex, 0);
                    verify(!types.more);
                    const common = types.items.filter(item => item.action).map(item => item.extension);
                    compare(common, [".txt", "", ".docx", ".xlsx", ".md", ".csv"]);
                    if (!common.includes(extension)) {
                        keyClick(Qt.Key_End);
                        keyClick(Qt.Key_Return);
                        tryCompare(types, "more", true);
                        keyClick(Qt.Key_Home);
                    }
                    // A stationary pointer over the parent row must not
                    // close the keyboard menu when the hover delay ends.
                    if (target) wait(300);
                    checkPanel(types, create);
                    const option = types.items.findIndex(item => item.extension === extension);
                    verify(option >= 0);
                    for (let j = 0; j < option; ++j)
                        if (!types.items[j].divider) keyClick(Qt.Key_Down);
                    compare(types.focusedIndex, option);
                    keyClick(Qt.Key_Return);
                }
                tryCompare(dialog, "opened", true);
                verify(!menu.visible && !create.visible && !types.visible);
                compare(field.text, dialog.title + extension);
                compare(dialog.folder, action === "createFolder");
                compare(dialog.destination, target ? main.currentPath + "/" + target : main.currentPath);
            }

            function submit(name) {
                const before = main.lastListingId;
                field.text = name;
                keyClick(Qt.Key_Return);
                tryVerify(() => !dialog.visible && main.lastListingId > before);
                verify(!main.noticeIsError);
            }

            function checkPanel(panel, host) {
                tryCompare(panel, "visible", true);
                const origin = panel.mapToItem(menu.parent, 0, 0);
                verify(origin.x >= 0 && origin.x + panel.width <= menu.parent.width);
                verify(origin.y >= 0 && origin.y + panel.height <= menu.parent.height);
                // beside its host, or as far as the room goes, and then under the row it belongs to
                const left = host.mapToItem(menu.parent, 0, 0).x;
                const beside = panel.opensLeft ? -panel.width : host.width;
                compare(panel.x, Math.max(-left, Math.min(beside, menu.parent.width - panel.width - left)));
                if (panel.x !== beside && origin.y + panel.height < menu.parent.height)
                    verify(panel.y >= panel.rowTop + Tone.menuItem, "it hides its row");
                compare(menu.width, menu.implicitWidth, "the menu is squeezed");
            }

            function checkSideMenu() {
                const box = findChild(main, "selectionBox");
                const row = Tone.menuItem;
                const step = row + Tone.menuItemGap;
                const first = Tone.menuPad + row / 2;
                for (const x of [3, box.width - 3]) {
                    mouseClick(box, x, box.height - 4, Qt.RightButton);
                    tryCompare(menu, "visible", true);
                    const forward = create.opensLeft ? Qt.Key_Left : Qt.Key_Right;
                    const back = create.opensLeft ? Qt.Key_Right : Qt.Key_Left;
                    keyClick(Qt.Key_Home);
                    keyClick(forward);
                    checkPanel(create, menu);
                    keyClick(Qt.Key_Down);
                    keyClick(forward);
                    checkPanel(types, create);
                    grabImage(main).save("/tmp/cascade-" + (x === 3 ? "left" : "right") + ".png");
                    compare(types.opensLeft, create.opensLeft);
                    const commonHeight = types.height;
                    keyClick(Qt.Key_End);
                    keyClick(Qt.Key_Return);
                    tryCompare(types, "more", true);
                    checkPanel(types, create);
                    compare(types.height, commonHeight);
                    compare(types.items[types.focusedIndex].extension, ".json");
                    compare(types.items.filter(item => item.action).map(item => item.extension),
                            [".json", ".yaml", ".xml", ".ini", ".html", ".css",
                             ".js", ".ts", ".py", ".sh", ".sql"]);
                    keyClick(Qt.Key_End);
                    compare(types.items[types.focusedIndex].extension, ".sql");
                    const viewport = findChild(types, "menuViewport");
                    tryVerify(() => viewport.atYEnd);
                    keyClick(Qt.Key_Home);
                    tryVerify(() => viewport.atYBeginning);
                    keyClick(Qt.Key_Return);
                    tryCompare(types, "more", false);
                    compare(types.focusedIndex, types.items.length - 1);
                    keyClick(back);
                    tryCompare(types, "visible", false);
                    compare(create.items[create.focusedIndex].action, "createFile");
                    keyClick(Qt.Key_Return);
                    tryCompare(types, "visible", true);
                    keyClick(Qt.Key_Escape);
                    verify(!types.visible && create.visible && !dialog.visible);
                    keyClick(Qt.Key_Escape);
                    verify(!create.visible && menu.visible);
                    compare(menu.items[menu.focusedIndex].action, "createNew");
                    keyClick(Qt.Key_Escape);
                    verify(!menu.visible);
                }

                rightClick("");
                mouseClick(menu, menu.width / 2, first);
                tryCompare(create, "visible", true);
                mouseClick(create, create.width / 2, first);
                tryCompare(dialog, "opened", true);
                verify(dialog.folder && !menu.visible && !create.visible);
                keyClick(Qt.Key_Escape);
                tryCompare(dialog, "visible", false);

                rightClick("");
                mouseMove(menu, menu.width / 2, first);
                tryCompare(create, "visible", true);
                mouseMove(create, create.width / 2, first + step);
                tryCompare(types, "visible", true);
                mouseMove(types, types.width / 2, first);
                wait(260);
                mouseClick(types, types.width / 2, types.height - first);
                tryCompare(types, "more", true);
                const viewport = findChild(types, "menuViewport");
                tryCompare(viewport, "contentHeight", types.implicitHeight - 2 * Tone.menuPad);
                if (viewport.interactive) {
                    mouseWheel(types, types.width / 2, first, 0, -120);
                    tryVerify(() => !viewport.atYBeginning);
                    tryVerify(() => !viewport.moving);
                    keyClick(Qt.Key_Home);
                    tryVerify(() => viewport.atYBeginning);
                }
                mouseClick(types, types.width / 2, first);
                tryCompare(types, "more", false);
                tryCompare(viewport, "interactive", false);
                mouseClick(types, types.width / 2, first);
                tryCompare(dialog, "opened", true);
                verify(!menu.visible && !create.visible && !types.visible);
                keyClick(Qt.Key_T);
                compare(field.text, "t.txt");
                submit(field.text);
                compare(main.selectedPaths, [main.currentPath + "/t.txt"]);
            }

            function test_creation() {
                menu = findChild(main, "fileMenu");
                create = findChild(main, "createNewMenu");
                types = findChild(main, "newFileMenu");
                dialog = findChild(main, "createDialog");
                field = findChild(dialog, "createName");
                const here = main.currentPath;
                main.chooseLayout(0);
                wait(150);
                for (const name of ["taken", "link"]) {
                    rightClick(name);
                    verify(!menu.items.some(item => item.action?.startsWith("create")));
                    keyClick(Qt.Key_Escape);
                }
                main.selectAll();
                rightClick("target");
                verify(!menu.items.some(item => item.action?.startsWith("create")));
                keyClick(Qt.Key_Escape);

                // Selection and clipboard do not change a blank-space target.
                main.pickFile(here + "/target", Qt.NoModifier);
                main.setClipboard("copy", [here + "/taken"]);
                checkSideMenu();
                main.pickFile(here + "/target", Qt.NoModifier);
                choose("createFile", "");
                keyClick(Qt.Key_A);
                compare(field.text, "a");
                field.text = "   ";
                keyClick(Qt.Key_Return);
                verify(!dialog.canSubmit && dialog.visible);
                field.text = "../outside";
                keyClick(Qt.Key_Return);
                tryVerify(() => dialog.failure.length > 0);
                compare(field.text, "../outside");
                field.text = "taken";
                keyClick(Qt.Key_Return);
                tryCompare(dialog, "failure", "Something with that name is already there");
                compare(field.text, "taken");
                submit("note.txt");
                compare(main.selectedPaths, [here + "/note.txt"]);
                compare(main.clipboard.paths, [here + "/taken"]);

                main.chooseLayout(1);
                wait(100);
                choose("createFolder", "target");
                keyClick(Qt.Key_N, Qt.ControlModifier | Qt.ShiftModifier);
                compare(dialog.destination, here + "/target");
                submit("sub");
                compare(main.currentPath, here);
                main.chooseLayout(Config.detailsLayout);
                wait(100);
                choose("createFile", "target", ".md");
                keyClick(Qt.Key_N);
                compare(field.text, "n.md");
                submit(field.text);
                compare(main.currentPath, here);

                keyClick(Qt.Key_N, Qt.ControlModifier | Qt.ShiftModifier);
                tryCompare(dialog, "opened", true);
                compare(dialog.destination, here);
                verify(dialog.folder);
                keyClick(Qt.Key_Escape);
                tryCompare(dialog, "visible", false);
                keyClick(Qt.Key_N, Qt.ControlModifier | Qt.ShiftModifier);
                tryCompare(dialog, "opened", true);
                compare(dialog.destination, here);
                submit("projects");
                compare(main.selectedPaths, [here + "/projects"]);
                choose("createFile", "");
                submit("empty");
                choose("createFile", "", ".docx");
                field.text = "wrong.txt";
                keyClick(Qt.Key_Return);
                verify(dialog.failure.length > 0 && dialog.visible);
                submit("notes.docx");
                choose("createFile", "", ".xlsx");
                submit("budget.xlsx");
                choose("createFile", "", ".csv");
                submit("table.csv");
                choose("createFile", "", ".sql");
                submit("example.sql");
                choose("createFile", "");
                submit(".hidden");
                verify(!main.showHidden && main.notice.length > 0);
                compare(main.selectedPaths, []);

                main.navigate(Protocol.trashLocation);
                tryCompare(main, "atTrash", true);
                rightClick("");
                verify(!menu.items.some(item => item.action?.startsWith("create")));
                keyClick(Qt.Key_Escape);
                keyClick(Qt.Key_N, Qt.ControlModifier | Qt.ShiftModifier);
                verify(!dialog.visible);
                console.log("Creation passed");
            }
        }
    }
}
