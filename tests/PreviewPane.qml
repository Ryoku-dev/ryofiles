// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by preview-pane.sh.
import QtQuick
import QtTest
import Quickshell
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 1000
        implicitHeight: 700
        MainWindow {
            id: main
            anchors.fill: parent
        }

        TestCase {
            when: main.usingBackend && main.files.length === 4

            property var pane
            property var previewImage
            property var viewMenu
            property var viewMenuItems

            function rowValue(label) {
                const rows = pane.rows || [];
                for (let i = 0; i < rows.length; i++)
                    if (rows[i].label === label) return rows[i].value;
                return "";
            }

            function select(path) {
                main.pickFile(path, Qt.NoModifier);
                tryCompare(main, "selectedPath", path);
                tryVerify(() => main.selectedStats && main.selectedStats.path === path);
            }

            function test_preview_pane() {
                pane = findChild(main, "previewPane");
                previewImage = findChild(main, "previewImage");
                viewMenu = findChild(main, "viewMenu");
                viewMenuItems = findChild(main, "viewMenuItems");
                verify(pane !== null && previewImage !== null && viewMenu !== null && viewMenuItems !== null);

                const here = main.currentPath;
                const photo = here + "/photo.png";
                const note = here + "/note.txt";
                const tone = here + "/tone.wav";
                const folder = here + "/folder";

                // 1. Off by default; the View menu toggles it on.
                verify(!Config.showPreview);
                verify(!pane.visible);
                mouseClick(findChild(main, "menuButton"));
                tryCompare(viewMenu, "opened", true);
                const menuIndex = viewMenuItems.items.findIndex(item => item.menuAction === "togglePreview");
                verify(menuIndex >= 0, "missing Preview pane menu item");
                viewMenuItems.triggered(menuIndex);
                tryCompare(viewMenu, "visible", false);
                tryVerify(() => Config.showPreview);
                tryVerify(() => pane.visible);
                verify(pane.width > 0);
                const listing = findChild(main, "selectionBox");
                verify(listing.width > 0 && listing.width < main.width);
                verify(!pane.single);
                compare(pane.placeholder, "Select a file to preview");

                // 2. PNG: dimensions from the backend probe and a rendered preview.
                select(photo);
                tryVerify(() => pane.single && pane.entry && pane.entry.name === "photo.png");
                tryVerify(() => pane.media && pane.media.width === 64 && pane.media.height === 48);
                compare(rowValue("Type"), "Image");
                compare(rowValue("Dimensions"), "64 × 48");
                verify(rowValue("Size") !== "");
                verify(rowValue("Modified") !== "");
                tryVerify(() => pane.previewFile !== "");
                tryVerify(() => previewImage.status === Image.Ready);

                // 3. Text file: no media fields are invented.
                select(note);
                tryVerify(() => pane.entry && pane.entry.name === "note.txt");
                tryVerify(() => pane.media !== null);
                compare(rowValue("Type"), "Text file");
                compare(rowValue("Dimensions"), "");
                compare(rowValue("Duration"), "");
                verify(pane.previewFile === "");

                // 4. Audio: duration from the sandboxed ffprobe.
                select(tone);
                tryVerify(() => pane.entry && pane.entry.name === "tone.wav");
                tryVerify(() => pane.media && pane.media.duration > 0.8 && pane.media.duration < 1.3);
                compare(rowValue("Type"), "Audio");
                compare(rowValue("Duration"), "0:01");

                // 5. Folder: type, recursive size and counts, no media probe.
                select(folder);
                tryVerify(() => pane.entry && pane.entry.name === "folder");
                tryVerify(() => main.selectedStats && main.selectedStats.kind === "dir");
                tryVerify(() => main.selectedFolderSize && !main.selectedFolderSize.error);
                compare(rowValue("Type"), "Folder");
                verify(rowValue("Contains").indexOf("1 files") >= 0, rowValue("Contains"));

                // 6. Multiple selection shows the count instead of one item.
                main.selectedPaths = [photo, note];
                main.selectionAnchor = photo;
                tryVerify(() => !pane.single);
                compare(pane.placeholder, "2 items selected");
                compare(pane.rows.length, 0);

                // 7. Ctrl+I hides the pane and persists the preference.
                main.clearSelection();
                main.Window.window.requestActivate();
                tryCompare(main.Window.window, "active", true);
                keyClick(Qt.Key_I, Qt.ControlModifier);
                tryVerify(() => !Config.showPreview);
                tryVerify(() => !pane.visible);

                // 8. Settings has a matching search entry and toggle.
                keyClick(Qt.Key_Comma, Qt.ControlModifier);
                const settingsWin = findChild(main, "settingsWindow");
                tryCompare(settingsWin, "visible", true);
                compare(settingsWin.currentTab, 0);
                const previewEntry = settingsWin.searchEntries.find(e => e.rowId === "view-preview");
                verify(previewEntry !== undefined);
                settingsWin.jumpToEntry(previewEntry);
                tryCompare(settingsWin, "highlightRowId", "view-preview");
                // Let the jump scroll the row into the visible part of the pane.
                wait(500);
                const previewToggle = findChild(settingsWin, "settingsPreviewToggle");
                verify(previewToggle !== null);
                mouseClick(previewToggle);
                tryVerify(() => Config.showPreview);
                tryVerify(() => pane.visible);
                keyClick(Qt.Key_Escape);
                tryCompare(settingsWin, "visible", false);

                console.log("Preview passed");
                Qt.quit();
            }
        }
    }
}
