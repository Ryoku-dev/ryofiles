// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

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
            when: main.files.length >= 5

            // TestCase.findChild cannot descend into a Popup's contentItem
            // (the dialog has no visual children), and the permission toggles
            // are created by nested Repeaters, so they can lag behind the
            // card becoming visible. Walk through contentItem explicitly.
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

            function test_editable_permissions_in_properties() {
                const here = main.currentPath;
                const dialog = findChild(main, "propertiesDialog");
                verify(dialog !== null);

                // 1. Single regular file (0644 -> 0744 -> 0344 -> 0744).
                main.openProperties([here + "/script.sh"]);
                tryVerify(() => dialog.visible && dialog.summary && dialog.summary.kind === "item");
                tryVerify(() => {
                    const editor = deepFind(dialog, "permissionsEditor");
                    return editor && editor.visible && deepFind(dialog, "perm_owner_exec");
                });
                const editor = deepFind(dialog, "permissionsEditor");
                const octal = deepFind(dialog, "permissionsOctal");
                const ownerExec = deepFind(dialog, "perm_owner_exec");
                const ownerRead = deepFind(dialog, "perm_owner_read");
                compare(octal.text, "0644");

                mouseClick(ownerExec, ownerExec.width / 2, ownerExec.height / 2, Qt.LeftButton);
                tryVerify(() => !dialog.permissionsBusy && octal.text === "0744");
                compare(dialog.permissionsError, "");

                // Remove Owner Read (0344) and restore it (0744).
                mouseClick(ownerRead, ownerRead.width / 2, ownerRead.height / 2, Qt.LeftButton);
                tryVerify(() => !dialog.permissionsBusy && octal.text === "0344");
                mouseClick(ownerRead, ownerRead.width / 2, ownerRead.height / 2, Qt.LeftButton);
                tryVerify(() => !dialog.permissionsBusy && octal.text === "0744");
                dialog.close();
                tryVerify(() => !dialog.visible);

                // 2. Folder permissions (0755 -> 0775).
                main.openProperties([here + "/folder"]);
                tryVerify(() => dialog.visible && dialog.summary && dialog.summary.kind === "folder");
                tryVerify(() => editor.visible);
                compare(octal.text, "0755");
                const groupWrite = deepFind(dialog, "perm_group_write");
                verify(groupWrite !== null, "group write toggle missing");
                mouseClick(groupWrite, groupWrite.width / 2, groupWrite.height / 2, Qt.LeftButton);
                tryVerify(() => !dialog.permissionsBusy && octal.text === "0775");
                dialog.close();
                tryVerify(() => !dialog.visible);

                // 3. Symlink stays read-only with a hint.
                main.openProperties([here + "/shortcut"]);
                tryVerify(() => dialog.visible && dialog.summary && dialog.summary.permissions);
                const rows = deepFind(dialog, "permissionsRows");
                verify(rows !== null, "permission rows missing");
                verify(!rows.visible);
                const hint = deepFind(dialog, "permissionsHint");
                verify(hint !== null, "permissions hint missing");
                verify(hint.visible);
                dialog.close();
                tryVerify(() => !dialog.visible);

                // 4. Uniform-mode group updates all items (0644 -> 0640).
                main.openProperties([here + "/group_a.txt", here + "/group_b.txt"]);
                tryVerify(() => dialog.visible && dialog.summary && dialog.summary.kind === "group");
                tryVerify(() => editor.visible);
                compare(octal.text, "0644");
                const otherRead = deepFind(dialog, "perm_other_read");
                verify(otherRead !== null, "other read toggle missing");
                mouseClick(otherRead, otherRead.width / 2, otherRead.height / 2, Qt.LeftButton);
                tryVerify(() => !dialog.permissionsBusy && octal.text === "0640");
                dialog.close();
                tryVerify(() => !dialog.visible);

                // 5. Mixed-mode group stays read-only with a hint.
                main.openProperties([here + "/group_a.txt", here + "/script.sh"]);
                tryVerify(() => dialog.visible && dialog.summary && dialog.summary.kind === "group");
                verify(!rows.visible);
                verify(hint.visible);
                dialog.close();
                tryVerify(() => !dialog.visible);

                console.log("PermissionsEdit passed");
                Qt.quit();
            }
        }
    }
}
