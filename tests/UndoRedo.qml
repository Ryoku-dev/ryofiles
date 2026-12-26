// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by undo-redo.sh.
import QtQuick
import QtTest
import Quickshell
import Lithic
import "Singletons"
import "lib/protocol.js" as Protocol

ShellRoot {
    FloatingWindow {
        implicitWidth: 640
        implicitHeight: 600
        MainWindow {
            id: main
            anchors.fill: parent
        }

        TestCase {
            when: main.files.length === 4
            property var menu
            property var viewMenu
            property var viewMenuItems
            property var opDialog

            function rightClick(name) {
                const box = findChild(main, "selectionBox");
                if (name) {
                    const index = main.shownFiles.findIndex(item => item.name === name);
                    verify(index >= 0, "missing item " + name);
                    box.view.positionViewAtIndex(index, main.detailsView ? ListView.Center : GridView.Center);
                    tryVerify(() => !!box.view.itemAtIndex(index));
                    wait(50);
                    const hit = box.view.itemAtIndex(index).hitArea;
                    mouseClick(hit, hit.width / 2, hit.height / 2, Qt.RightButton);
                } else {
                    mouseClick(box, 3, box.height - 5, Qt.RightButton);
                }
                tryCompare(menu, "visible", true);
            }

            function findAction(items, actionName) {
                for (let i = 0; i < items.length; ++i) {
                    if (items[i].action === actionName) return items[i];
                }
                return null;
            }

            function findHistory(items, kind) {
                for (let i = 0; i < items.length; ++i) {
                    if (items[i].historyAction === kind) return items[i];
                }
                return null;
            }

            function triggerContextAction(name, actionName) {
                rightClick(name);
                const index = menu.items.findIndex(item => item.action === actionName);
                verify(index >= 0, "missing context action " + actionName);
                verify(!menu.items[index].disabled, actionName + " should be enabled");
                menu.trigger(index);
                tryCompare(menu, "visible", false);
            }

            function triggerViewHistory(kind) {
                const button = findChild(main, "menuButton");
                mouseClick(button);
                tryCompare(viewMenu, "opened", true);
                const index = viewMenuItems.items.findIndex(item => item.historyAction === kind);
                verify(index >= 0, "missing viewMenu action " + kind);
                verify(!viewMenuItems.items[index].disabled, "viewMenu " + kind + " should be enabled");
                viewMenuItems.triggered(index);
                tryCompare(viewMenu, "visible", false);
            }

            function test_undo_redo() {
                menu = findChild(main, "fileMenu");
                viewMenu = findChild(main, "viewMenu");
                viewMenuItems = findChild(main, "viewMenuItems");
                opDialog = findChild(main, "operationDialog");
                const here = main.currentPath;

                main.chooseLayout(0);
                wait(100);

                // 1. Initial empty history: Undo & Redo are disabled in all menus.
                verify(!main.canUndo && !main.canRedo);
                compare(main.undoLabel, "Undo");
                compare(main.redoLabel, "Redo");

                const button = findChild(main, "menuButton");
                mouseClick(button);
                tryCompare(viewMenu, "opened", true);
                verify(findHistory(viewMenuItems.items, "undo").disabled);
                verify(findHistory(viewMenuItems.items, "redo").disabled);
                keyClick(Qt.Key_Escape);
                tryCompare(viewMenu, "visible", false);

                rightClick("");
                verify(findAction(menu.items, "undo").disabled);
                verify(findAction(menu.items, "redo").disabled);
                keyClick(Qt.Key_Escape);

                rightClick("alpha.txt");
                verify(findAction(menu.items, "undo").disabled);
                verify(findAction(menu.items, "redo").disabled);
                keyClick(Qt.Key_Escape);

                main.selectAll();
                rightClick("alpha.txt");
                verify(findAction(menu.items, "undo").disabled);
                verify(findAction(menu.items, "redo").disabled);
                keyClick(Qt.Key_Escape);

                // 2. Rename -> Ctrl+Z (with text-field protection) -> Ctrl+Shift+Z -> ViewMenu Undo -> ContextMenu Redo.
                let listing = main.lastListingId;
                main.pickFile(here + "/alpha.txt", Qt.NoModifier);
                keyClick(Qt.Key_F2);
                tryCompare(opDialog, "opened", true);
                opDialog.confirmed("beta.txt");
                opDialog.close();
                tryVerify(() => !opDialog.visible && main.lastListingId > listing);
                tryVerify(() => main.files.some(f => f.name === "beta.txt"));
                verify(!main.files.some(f => f.name === "alpha.txt"));
                tryVerify(() => main.canUndo && !main.canRedo);
                compare(main.undoLabel, "Undo Rename");
                compare(main.redoLabel, "Redo");

                // Ctrl+Z while typing a path must NOT trigger file undo.
                keyClick(Qt.Key_L, Qt.ControlModifier);
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                wait(100);
                verify(main.files.some(f => f.name === "beta.txt"));
                verify(main.canUndo);
                keyClick(Qt.Key_Escape);
                main.clearSelection();

                // Ctrl+Z triggers Undo Rename.
                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => main.lastListingId > listing);
                tryVerify(() => main.files.some(f => f.name === "alpha.txt"));
                verify(!main.files.some(f => f.name === "beta.txt"));
                verify(!main.canUndo && main.canRedo);
                compare(main.undoLabel, "Undo");
                compare(main.redoLabel, "Redo Rename");

                // Ctrl+Shift+Z triggers Redo Rename.
                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier | Qt.ShiftModifier);
                tryVerify(() => main.lastListingId > listing);
                tryVerify(() => main.files.some(f => f.name === "beta.txt"));
                tryVerify(() => main.canUndo && !main.canRedo);

                // Three-dot menu shows "Undo Rename", and running it undoes the rename.
                listing = main.lastListingId;
                triggerViewHistory("undo");
                tryVerify(() => main.lastListingId > listing);
                tryVerify(() => main.files.some(f => f.name === "alpha.txt"));
                verify(!main.canUndo && main.canRedo);

                // Right-click blank-space menu shows "Redo Rename", and running it redoes the rename.
                listing = main.lastListingId;
                triggerContextAction("", "redo");
                tryVerify(() => main.lastListingId > listing);
                tryVerify(() => main.files.some(f => f.name === "beta.txt"));
                tryVerify(() => main.canUndo && !main.canRedo);

                // 3. Same-filesystem multi-item move via Cut + Paste, Undo Move, Redo Move.
                main.pickFile(here + "/beta.txt", Qt.NoModifier);
                main.pickFile(here + "/gamma.txt", Qt.ControlModifier);
                main.setClipboard("cut", [here + "/beta.txt", here + "/gamma.txt"]);

                main.navigate(here + "/target");
                tryCompare(main, "currentPath", here + "/target");
                listing = main.lastListingId;
                main.paste();
                tryVerify(() => main.lastListingId > listing && main.files.length === 2);
                tryVerify(() => main.canUndo && !main.canRedo);
                compare(main.undoLabel, "Undo Move");

                // Navigate back to Documents, undo move via item context menu on multi-selection or blank space.
                main.navigate(here);
                tryCompare(main, "currentPath", here);
                listing = main.lastListingId;
                triggerContextAction("", "undo");
                tryVerify(() => main.lastListingId > listing && main.files.some(f => f.name === "beta.txt") && main.files.some(f => f.name === "gamma.txt"));
                tryCompare(main, "redoLabel", "Redo Move");

                // Redo move via ViewMenu.
                listing = main.lastListingId;
                triggerViewHistory("redo");
                tryVerify(() => main.lastListingId > listing && !main.files.some(f => f.name === "beta.txt") && !main.files.some(f => f.name === "gamma.txt"));
                tryVerify(() => main.canUndo && !main.canRedo);

                // 4. Partial conflict on Undo Move: create conflicting beta.txt in Documents.
                let created = false;
                Backend.operation("createFile", { path: here, name: "beta.txt" }, ok => { created = ok; });
                tryVerify(() => created);

                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => main.lastListingId > listing);
                tryVerify(() => main.noticeIsError);
                // gamma.txt returned to Documents, beta.txt stayed in target and was not overwritten.
                verify(main.files.some(f => f.name === "gamma.txt"));
                verify(main.files.some(f => f.name === "beta.txt"));
                verify(main.canRedo);
                compare(main.redoLabel, "Redo Move");

                // Redo only moves gamma.txt back to target (not beta.txt).
                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier | Qt.ShiftModifier);
                tryVerify(() => main.lastListingId > listing);
                tryVerify(() => !main.files.some(f => f.name === "gamma.txt"));
                tryVerify(() => main.files.some(f => f.name === "beta.txt"));

                // 5. Trash is undoable; restore is undoable; permanent delete and Empty Trash are never undoable.
                listing = main.lastListingId;
                main.pickFile(here + "/trashme.txt", Qt.NoModifier);
                keyClick(Qt.Key_Delete);
                tryCompare(opDialog, "opened", true);
                opDialog.submit();
                tryVerify(() => !opDialog.visible && main.lastListingId > listing);
                tryVerify(() => !main.files.some(f => f.name === "trashme.txt"));
                tryVerify(() => main.canUndo);
                compare(main.undoLabel, "Undo Trash");

                // Ctrl+Z restores the trashed item.
                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => main.lastListingId > listing);
                tryVerify(() => main.files.some(f => f.name === "trashme.txt"));
                tryVerify(() => main.canRedo);
                compare(main.redoLabel, "Redo Trash");

                // Ctrl+Shift+Z moves it back to Trash.
                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier | Qt.ShiftModifier);
                tryVerify(() => main.lastListingId > listing);
                tryVerify(() => !main.files.some(f => f.name === "trashme.txt"));
                tryCompare(main, "undoLabel", "Undo Trash");
                tryCompare(main, "redoLabel", "Redo");

                main.navigate(Protocol.trashLocation);
                tryCompare(main, "atTrash", true);
                tryVerify(() => main.files.some(f => f.name.includes("trashme")));
                let trashed = main.files.find(f => f.name.includes("trashme"));
                let from = "";
                Backend.stat([trashed.path], stats => from = stats[0].originalPath);
                tryVerify(() => from === here + "/trashme.txt");

                rightClick(trashed.name);
                const restoreItem = findAction(menu.items, "restore");
                verify(!!restoreItem && !restoreItem.disabled, "Restore should be available in Trash");
                keyClick(Qt.Key_Escape);
                tryCompare(menu, "visible", false);

                listing = main.lastListingId;
                triggerContextAction(trashed.name, "restore");
                tryVerify(() => main.lastListingId > listing);
                tryVerify(() => !main.files.some(f => f.name.includes("trashme")));
                tryCompare(main, "undoLabel", "Undo Restore");

                main.navigate(here);
                tryCompare(main, "currentPath", here);
                tryVerify(() => main.files.some(f => f.name === "trashme.txt"));

                // Undo Restore moves the item back to Trash; Redo Restore restores it again.
                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => main.lastListingId > listing);
                tryVerify(() => !main.files.some(f => f.name === "trashme.txt"));
                tryCompare(main, "redoLabel", "Redo Restore");

                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier | Qt.ShiftModifier);
                tryVerify(() => main.lastListingId > listing);
                tryVerify(() => main.files.some(f => f.name === "trashme.txt"));
                compare(main.undoLabel, "Undo Restore");

                // Trash again and add a second item for permanent delete and Empty Trash.
                listing = main.lastListingId;
                main.pickFile(here + "/trashme.txt", Qt.NoModifier);
                keyClick(Qt.Key_Delete);
                tryCompare(opDialog, "opened", true);
                opDialog.submit();
                tryVerify(() => !opDialog.visible && main.lastListingId > listing);
                tryCompare(main, "undoLabel", "Undo Trash");

                created = false;
                Backend.operation("createFile", { path: here, name: "extra.txt" }, ok => { created = ok; });
                tryVerify(() => created);
                listing = main.lastListingId;
                main.refreshListing();
                tryVerify(() => main.lastListingId > listing && main.files.some(f => f.name === "extra.txt"));
                listing = main.lastListingId;
                main.pickFile(here + "/extra.txt", Qt.NoModifier);
                keyClick(Qt.Key_Delete);
                tryCompare(opDialog, "opened", true);
                opDialog.submit();
                tryVerify(() => !opDialog.visible && main.lastListingId > listing);
                tryCompare(main, "undoLabel", "Undo Trash");

                main.navigate(Protocol.trashLocation);
                tryCompare(main, "atTrash", true);
                tryVerify(() => main.files.some(f => f.name.includes("trashme"))
                    && main.files.some(f => f.name === "extra.txt"));
                trashed = main.files.find(f => f.name.includes("trashme"));
                listing = main.lastListingId;
                main.pickFile(trashed.path, Qt.NoModifier);
                triggerContextAction(trashed.name, "deleteTrashItem");
                tryCompare(opDialog, "opened", true);
                opDialog.submit();
                tryVerify(() => !opDialog.visible && main.lastListingId > listing);
                tryVerify(() => !main.files.some(f => f.name.includes("trashme")));
                tryVerify(() => main.files.some(f => f.name === "extra.txt"));
                compare(main.undoLabel, "Undo Trash");
                verify(!main.canRedo);

                // Delete in Trash permanently deletes the selected item.
                listing = main.lastListingId;
                main.pickFile(main.files.find(f => f.name === "extra.txt").path, Qt.NoModifier);
                keyClick(Qt.Key_Delete);
                tryCompare(opDialog, "opened", true);
                compare(main.operationKind, "deleteTrashItem");
                opDialog.submit();
                tryVerify(() => !opDialog.visible && main.lastListingId > listing);
                tryVerify(() => !main.files.some(f => f.name === "extra.txt"));
                tryCompare(main, "undoLabel", "Undo Trash");
                tryVerify(() => !main.canRedo);

                // Delete in Trash with nothing selected opens Empty Trash.
                created = false;
                Backend.operation("createFile", { path: here, name: "last.txt" }, ok => { created = ok; });
                tryVerify(() => created);
                let trashedLast = false;
                Backend.operation("trash", { path: here + "/last.txt" }, ok => { trashedLast = ok; });
                tryVerify(() => trashedLast);
                listing = main.lastListingId;
                main.refreshListing();
                tryVerify(() => main.lastListingId > listing
                    && main.files.some(f => f.name === "last.txt"));
                main.clearSelection();
                rightClick("");
                verify(!!findAction(menu.items, "emptyTrash"));
                keyClick(Qt.Key_Escape);
                tryCompare(menu, "visible", false);

                listing = main.lastListingId;
                keyClick(Qt.Key_Delete);
                tryCompare(opDialog, "opened", true);
                compare(main.operationKind, "emptyTrash");
                opDialog.submit();
                tryVerify(() => !opDialog.visible && (main.lastListingId > listing || main.notice.length > 0));
                tryCompare(main, "undoLabel", "Undo Trash");
                tryVerify(() => !main.canRedo);

                // 6. Create New is undoable by trashing the created item; redo recreates it.
                main.navigate(here);
                tryCompare(main, "currentPath", here);
                tryVerify(() => main.files.some(f => f.name === "beta.txt"));
                const createDialog = findChild(main, "createDialog");
                const createName = findChild(createDialog, "createName");
                main.startOperation("createFile", "");
                tryCompare(createDialog, "opened", true);
                createName.text = "created.txt";
                listing = main.lastListingId;
                createDialog.submit();
                tryVerify(() => !createDialog.visible && main.lastListingId > listing);
                tryVerify(() => main.files.some(f => f.name === "created.txt"));
                tryCompare(main, "undoLabel", "Undo Create");

                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => main.lastListingId > listing);
                tryVerify(() => !main.files.some(f => f.name === "created.txt"));
                tryCompare(main, "redoLabel", "Redo Create");

                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier | Qt.ShiftModifier);
                tryVerify(() => main.lastListingId > listing);
                tryVerify(() => main.files.some(f => f.name === "created.txt"));
                tryCompare(main, "undoLabel", "Undo Create");

                // Folder creation keeps its createFolder command on redo.
                main.startOperation("createFolder", "");
                tryCompare(createDialog, "opened", true);
                createName.text = "made";
                listing = main.lastListingId;
                createDialog.submit();
                tryVerify(() => !createDialog.visible && main.lastListingId > listing);
                tryVerify(() => main.files.some(f => f.name === "made"));
                tryCompare(main, "undoLabel", "Undo Create");

                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => main.lastListingId > listing);
                tryVerify(() => !main.files.some(f => f.name === "made"));
                tryCompare(main, "redoLabel", "Redo Create");

                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier | Qt.ShiftModifier);
                tryVerify(() => main.lastListingId > listing);
                tryVerify(() => main.files.some(f => f.name === "made"));
                tryCompare(main, "undoLabel", "Undo Create");

                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => main.lastListingId > listing);
                tryVerify(() => !main.files.some(f => f.name === "made"));

                // 7. Copy is undoable by trashing the copy; redo copies again.
                main.navigate(here + "/target");
                tryCompare(main, "currentPath", here + "/target");
                main.setClipboard("copy", [here + "/target/gamma.txt"]);
                main.navigate(here);
                tryCompare(main, "currentPath", here);
                listing = main.lastListingId;
                main.paste();
                tryVerify(() => main.lastListingId > listing
                    && main.files.some(f => f.name === "gamma.txt"));
                tryCompare(main, "undoLabel", "Undo Copy");

                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => main.lastListingId > listing);
                tryVerify(() => !main.files.some(f => f.name === "gamma.txt"));
                tryCompare(main, "redoLabel", "Redo Copy");
                verify(main.hasClipboard(), "undoing a copy must keep the source on the clipboard");

                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier | Qt.ShiftModifier);
                tryVerify(() => main.lastListingId > listing
                    && main.files.some(f => f.name === "gamma.txt"));
                tryCompare(main, "undoLabel", "Undo Copy");

                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => main.lastListingId > listing);
                tryVerify(() => !main.files.some(f => f.name === "gamma.txt"));
                tryCompare(main, "redoLabel", "Redo Copy");

                // 8. Link is undoable by trashing the created link; redo creates it again.
                main.transferFiles("link", [here + "/created.txt"], here + "/target");
                tryCompare(main, "undoLabel", "Undo Link");
                main.navigate(here + "/target");
                tryCompare(main, "currentPath", here + "/target");
                tryVerify(() => main.files.some(f => f.name === "created.txt"));

                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => main.lastListingId > listing);
                tryVerify(() => !main.files.some(f => f.name === "created.txt"));
                tryCompare(main, "redoLabel", "Redo Link");

                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier | Qt.ShiftModifier);
                tryVerify(() => main.lastListingId > listing
                    && main.files.some(f => f.name === "created.txt"));
                tryCompare(main, "undoLabel", "Undo Link");

                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => main.lastListingId > listing);
                tryVerify(() => !main.files.some(f => f.name === "created.txt"));
                tryCompare(main, "redoLabel", "Redo Link");

                // 9. Permission edits restore the previous mode on undo and reapply on redo.
                main.navigate(here);
                tryCompare(main, "currentPath", here);
                const propertiesDialog = findChild(main, "propertiesDialog");
                let mode = -1;
                const readMode = path => {
                    mode = -1;
                    Backend.stat([path], stats => {
                        mode = stats && stats[0] && !stats[0].error ? stats[0].mode : -1;
                    });
                };

                main.openProperties([here + "/created.txt"]);
                tryVerify(() => propertiesDialog.visible && propertiesDialog.summary
                    && propertiesDialog.summary.permissions
                    && propertiesDialog.summary.permissions.mode === 0o600);
                main.setPermissions([here + "/created.txt"], 0o700);
                tryVerify(() => !propertiesDialog.permissionsBusy
                    && propertiesDialog.summary.permissions.mode === 0o700);
                tryCompare(main, "undoLabel", "Undo Permissions");
                propertiesDialog.close();
                tryVerify(() => !propertiesDialog.visible);

                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => main.lastListingId > listing);
                tryCompare(main, "redoLabel", "Redo Permissions");
                readMode(here + "/created.txt");
                tryVerify(() => mode === 0o600);

                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier | Qt.ShiftModifier);
                tryVerify(() => main.lastListingId > listing);
                tryCompare(main, "undoLabel", "Undo Permissions");
                readMode(here + "/created.txt");
                tryVerify(() => mode === 0o700);

                // Back to 0600, then edit a uniform group together.
                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => main.lastListingId > listing);
                readMode(here + "/created.txt");
                tryVerify(() => mode === 0o600);

                main.openProperties([here + "/created.txt", here + "/beta.txt"]);
                tryVerify(() => propertiesDialog.visible && propertiesDialog.summary
                    && propertiesDialog.summary.permissions
                    && propertiesDialog.summary.permissions.mode === 0o600);
                main.setPermissions([here + "/created.txt", here + "/beta.txt"], 0o640);
                tryVerify(() => !propertiesDialog.permissionsBusy
                    && propertiesDialog.summary.permissions.mode === 0o640);
                tryCompare(main, "undoLabel", "Undo Permissions");
                propertiesDialog.close();
                tryVerify(() => !propertiesDialog.visible);

                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                tryVerify(() => main.lastListingId > listing);
                tryCompare(main, "redoLabel", "Redo Permissions");
                readMode(here + "/created.txt");
                tryVerify(() => mode === 0o600);
                readMode(here + "/beta.txt");
                tryVerify(() => mode === 0o600);

                listing = main.lastListingId;
                keyClick(Qt.Key_Z, Qt.ControlModifier | Qt.ShiftModifier);
                tryVerify(() => main.lastListingId > listing);
                tryCompare(main, "undoLabel", "Undo Permissions");
                readMode(here + "/created.txt");
                tryVerify(() => mode === 0o640);
                readMode(here + "/beta.txt");
                tryVerify(() => mode === 0o640);

                // Work that finishes while an undo runs keeps its own entry.
                main.applyHistory("undo");
                verify(main.undoBusy);
                main.record({ kind: "create", items: [{ path: here + "/late.txt", command: "createFile" }] });
                tryVerify(() => !main.undoBusy);
                tryCompare(main, "undoLabel", "Undo Create");
                compare(main.operationHistory.undo.filter(entry => entry.kind === "permissions").length, 0);

                console.log("UndoRedo passed");
                Qt.quit();
            }
        }
    }
}
