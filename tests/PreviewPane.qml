// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by preview-pane.sh.
import QtQuick
import QtTest
import Quickshell
import Quickshell.Io
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 1000
        implicitHeight: 700
        MainWindow {
            id: main
            anchors.fill: parent
        }

        FileView { id: desktop; path: Quickshell.env("XDG_CONFIG_HOME") + "/ryoku/shell.json" }

        TestCase {
            when: main.usingBackend && main.files.length === 5

            property var pane
            property var previewImage
            property var look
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
                look = findChild(main, "look");
                viewMenu = findChild(main, "viewMenu");
                viewMenuItems = findChild(main, "viewMenuItems");
                verify(pane !== null && previewImage !== null && look !== null && viewMenu !== null && viewMenuItems !== null);

                const here = main.currentPath;
                const photo = here + "/photo.png";
                const note = here + "/note.txt";
                const tone = here + "/tone.wav";
                const folder = here + "/folder";

                // 1. On by default, and there before a file is picked: it tells
                // about the open folder, so nothing moves on a click. The View
                // menu turns it off.
                verify(Config.showPreview);
                verify(pane.visible && pane.mapToItem(main, pane.width, 0).x <= main.width);
                const listing = findChild(main, "stage");
                const whole = listing.place.width;
                tryVerify(() => listing.front.pose.w < main.width - pane.width);
                select(note);
                compare(listing.place.width, whole);
                const listingWidth = listing.place.width;
                const toggle = () => {
                    mouseClick(findChild(main, "menuButton"));
                    tryCompare(viewMenu, "opened", true);
                    const menuIndex = viewMenuItems.items.findIndex(item => item.menuAction === "togglePreview");
                    verify(menuIndex >= 0, "missing Details panel menu item");
                    viewMenuItems.triggered(menuIndex);
                    tryCompare(viewMenu, "visible", false);
                };
                toggle();
                tryVerify(() => !Config.showPreview && !pane.visible);
                toggle();
                tryVerify(() => Config.showPreview && pane.visible);
                compare(listing.place.width, listingWidth);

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
                verify(!look.open, "a click shows the facts, never the large picture");
                compare(listing.place.width, listingWidth);

                // 2b. Space opens the drawer, the arrows go on, Space puts it back.
                main.Window.window.requestActivate();
                tryCompare(main.Window.window, "active", true);
                main.forceActiveFocus();
                keyClick(Qt.Key_Space);
                const text = findChild(main, "textPane"), side = findChild(main, "sidePane");
                tryCompare(main, "drawer", "read");
                tryVerify(() => side.width === main.drawerWidth && main.drawerWidth >= 400);
                verify(!look.open && pane.visible && !text.shown);
                tryVerify(() => previewImage.status === Image.Ready);
                keyClick(Qt.Key_Left);
                tryVerify(() => text.shown && text.path === here + "/page.md");
                tryVerify(() => text.page && text.page.form === "markdown");
                compare(text.page.blocks[0].kind, "h");
                compare(main.selectedPath, here + "/page.md");
                compare(rowValue("Type"), "Markdown");
                keyClick(Qt.Key_Right);
                tryVerify(() => !text.shown && pane.visible);
                // the button makes it as large as the window, and Escape goes back a step at a time
                // (its row closes up a frame after the button of the text has gone)
                wait(50);
                mouseClick(findChild(pane, "drawerExpand"));
                tryVerify(() => look.open && look.entry.path === photo);
                tryVerify(() => findChild(look, "lookImage").status === Image.Ready);
                keyClick(Qt.Key_Escape);
                tryVerify(() => !look.open);
                compare(main.drawer, "read");
                keyClick(Qt.Key_Space);
                tryCompare(main, "drawer", "");
                tryVerify(() => side.width === main.panelWidth);

                // 2c. Opening a page reads it here, or in its app when the reader says so.
                main.activateEntry(note);
                tryVerify(() => text.shown && text.file && text.file.form === "text");
                keyClick(Qt.Key_Escape);
                tryCompare(main, "drawer", "");
                Config.setOpenHere(false);
                main.lookAt(note);
                tryVerify(() => text.shown);
                keyClick(Qt.Key_Escape);
                Config.setOpenHere(true);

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
                compare(rowValue("Contains"), "1 file");

                // 6. Multiple selection shows the count instead of one item.
                main.selectedPaths = [photo, note];
                main.selectionAnchor = photo;
                tryVerify(() => !pane.single);
                compare(pane.placeholder, "2 chosen");
                compare(pane.rows.length, 0);

                // 7. Ctrl+I hides the pane and persists the preference.
                main.clearSelection();
                wait(400);
                verify(pane.visible, "it stays, and tells about the folder");
                compare(listing.place.width, listingWidth);
                select(photo);
                main.Window.window.requestActivate();
                tryCompare(main.Window.window, "active", true);
                keyClick(Qt.Key_I, Qt.ControlModifier);
                tryVerify(() => !Config.showPreview);
                tryVerify(() => !pane.visible);

                // 8. Settings has a matching search entry and toggle.
                keyClick(Qt.Key_Comma, Qt.ControlModifier);
                const settingsWin = main.settingsWindow;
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

                // 9. The time is told in 12 or 24 hours, as the desktop has it, and
                // follows when that changes (Ryoku issue 1302).
                select(note);
                const index = main.shownFiles.findIndex(file => file.path === note);
                const texts = item => [item.text].concat(...Array.from(item.children || []).map(texts));
                const cut = item => item.truncated === true && /\d:\d\d/.test(item.text) || Array.from(item.children || []).some(cut);
                for (const layout of [Config.listLayout, Config.detailsLayout]) {
                    main.chooseLayout(layout);
                    const told = () => { const tile = (main.activeListing.rows || main.activeListing).itemAtIndex(index); return tile ? texts(tile).join("|") : ""; };
                    for (const [day, time] of [[false, "5:14 PM"], [true, "17:14"], [false, "5:14 PM"]]) {
                        desktop.setText(JSON.stringify({ general: { clock_format_24_h: day } }));
                        tryVerify(() => rowValue("Modified") === "Today, " + time, 5000, rowValue("Modified"));
                        tryVerify(() => told().includes(layout === Config.listLayout ? "Today, " + time : " " + time), 5000, told());
                        tryVerify(() => !cut(main.activeListing), 5000, "the time is cut off");
                    }
                }

                console.log("Preview passed");
                Qt.quit();
            }
        }
    }
}
