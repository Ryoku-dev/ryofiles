// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by settings-and-menu.sh.
import QtQuick
import QtTest
import Quickshell
import Lithic
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 640
        implicitHeight: 600
        MainWindow {
            id: main
            anchors.fill: parent
        }

        Case {
            when: main.usingBackend && main.files.length >= 2
            property var viewMenu
            property var viewMenuItems
            property var sortSubmenu
            property var sortSubmenuItems
            property var settingsWin

            function openViewMenu() {
                const button = findChild(main, "menuButton");
                mouseClick(button);
                tryCompare(viewMenu, "opened", true);
            }

            function triggerViewMenu(actionName) {
                openViewMenu();
                const index = viewMenuItems.items.findIndex(item => item.menuAction === actionName);
                verify(index >= 0, "missing viewMenu action " + actionName);
                viewMenuItems.triggered(index);
                tryCompare(viewMenu, "visible", false);
            }

            function verifyUpdateFeedback() {
                settingsWin.currentTab = 2;
                const button = findChild(settingsWin, "updateActionButton");
                const offer = { ok: true, result: { update: true, current: Config.version, remote: "0.99.0" } };
                verify(!Updater.optedOut);
                tryCompare(Updater, "checking", false);

                Updater._handleCheck(offer);
                tryCompare(button, "text", "Update now");
                compare(settingsWin.updateStatusBadge(), "Ready");

                Updater._handleStatus({ ok: true, result: { state: "failed", code: "checksum" } });
                tryCompare(button, "text", "Retry update");
                compare(settingsWin.updateStatusBadge(), "Failed");
                verify(settingsWin.updateStatusText().includes("did not match its checksum"));
                verify(!Updater.updateAvailable);
                button.clicked();
                tryCompare(Updater, "applying", true);
                tryCompare(button, "text", "Updating...");

                Updater._handleStatus({ ok: true, result: { state: "failed", code: "system_install" } });
                tryCompare(button, "text", "Check for updates");
                verify(settingsWin.updateStatusText().includes("package manager"));

                Updater._handleCheck(offer);
                Updater._handleCheck({ ok: false, code: "network" });
                tryCompare(button, "text", "Check for updates");
                compare(settingsWin.updateStatusBadge(), "Failed");
                verify(settingsWin.updateStatusText().includes("Could not reach GitHub"));
            }

            function test_settings_and_menu() {
                const phase = Quickshell.env("SETTINGS_PHASE");
                viewMenu = findChild(main, "viewMenu");
                viewMenuItems = findChild(main, "viewMenuItems");
                sortSubmenu = findChild(main, "sortSubmenu");
                sortSubmenuItems = findChild(main, "sortSubmenuItems");
                verify(main.settingsWindow === null, "Settings waits until it is asked for");
                // The menu builds it in the background, where the page's row can
                // come after the highlight that belongs behind it.
                openViewMenu();
                tryVerify(() => main.settingsWindow !== null);
                keyClick(Qt.Key_Escape);
                tryCompare(viewMenu, "visible", false);
                main.openSettings(0);
                const pageMark = findChild(main.settingsWindow.contentItem, "settingsNavMark");
                tryVerify(() => pageMark.visible && pageMark.height > 0);
                settingsWin = main.settingsWindow;
                settingsWin.visible = false;
                main.Window.window.requestActivate();
                tryCompare(main.Window.window, "active", true);

                if (phase === "verify") {
                    compare(Config.sizeStep, 4);
                    compare(Config.sortAscending, false);
                    compare(Config.showHidden, true);
                    compare(Config.autoUpdate, false);
                    compare(Config.currentLayout, Config.detailsLayout);
                    compare(Config.sidebarIconColours, "category");
                    verify(main.shownFiles.some(f => f.name === ".secret"));
                    // Z to A order puts photo.png before alpha.txt.
                    const names = main.shownFiles.map(f => f.name);
                    verify(names.indexOf("photo.png") < names.indexOf("alpha.txt"));

                    // Open Settings via Ctrl+, and verify Shortcuts via Ctrl+/ + Escape close.
                    keyClick(Qt.Key_Comma, Qt.ControlModifier);
                    tryCompare(settingsWin, "visible", true);
                    compare(settingsWin.currentTab, 0);
                    verifyUpdateFeedback();
                    keyClick(Qt.Key_Escape);
                    tryCompare(settingsWin, "visible", false);

                    main.Window.window.requestActivate();
                    tryCompare(main.Window.window, "active", true);
                    keyClick(Qt.Key_Slash, Qt.ControlModifier);
                    tryCompare(settingsWin, "visible", true);
                    compare(settingsWin.currentTab, 3);
                    keyClick(Qt.Key_Escape);
                    tryCompare(settingsWin, "visible", false);
                    console.log("Settings verify passed");
                    Qt.quit();
                    return;
                }

                const here = main.currentPath;
                const photo = here + "/photo.png";

                // 1. Default state: hidden file is filtered out, sorted A to Z.
                verify(!main.showHidden);
                verify(main.sortAscending);
                verify(!main.shownFiles.some(f => f.name === ".secret"));

                // 2. Three-dot menu: Sort submenu, Show hidden files, Refresh, Shortcuts, Settings.
                openViewMenu();
                const sortIdx = viewMenuItems.items.findIndex(item => item.submenuIndex === 2);
                verify(sortIdx >= 0);
                viewMenuItems.triggered(sortIdx);
                tryCompare(sortSubmenu, "opened", true);
                sortSubmenuItems.triggered(sortSubmenuItems.items.findIndex(item => item.ascending === false));
                tryCompare(viewMenu, "visible", false);
                compare(main.sortAscending, false);

                triggerViewMenu("toggleHidden");
                compare(main.showHidden, true);
                verify(main.shownFiles.some(f => f.name === ".secret"));

                // Refresh via F5 and via menu picks up a newly created file.
                let created = false;
                Backend.operation("createFile", { path: here, name: "fresh.txt" }, ok => { created = ok; });
                tryVerify(() => created);
                let listing = main.lastListingId;
                keyClick(Qt.Key_F5);
                tryVerify(() => main.lastListingId > listing && main.files.some(f => f.name === "fresh.txt"));

                listing = main.lastListingId;
                triggerViewMenu("refresh");
                tryVerify(() => main.lastListingId > listing);

                // Keyboard shortcuts opens Settings on Shortcuts page; filter narrows groups.
                triggerViewMenu("shortcuts");
                tryCompare(settingsWin, "visible", true);
                compare(settingsWin.currentTab, 3);
                const shortcutFilter = findChild(settingsWin, "shortcutFilter");
                verify(shortcutFilter);
                shortcutFilter.text = "Undo";
                compare(settingsWin.filteredShortcutGroups.length, 1);
                shortcutFilter.clear();
                compare(settingsWin.filteredShortcutGroups.length, 3);

                // Sidebar search locates settings across pages and sidebar nav switches pages.
                const settingsSearch = findChild(settingsWin, "settingsSearch");
                verify(settingsSearch);
                settingsSearch.text = "hidden";
                tryVerify(() => settingsWin.searchEntries.length > 0);
                settingsWin.jumpToEntry(settingsWin.searchEntries.find(e => e.rowId === "view-hidden"));
                tryCompare(settingsWin, "currentTab", 0);
                settingsSearch.clear();

                const navView = findChild(settingsWin.contentItem, "nav_view");
                const navThumbnails = findChild(settingsWin.contentItem, "nav_thumbnails");
                const navUpdates = findChild(settingsWin.contentItem, "nav_updates");
                verify(navView && navThumbnails && navUpdates);

                navView.clicked();
                compare(settingsWin.currentTab, 0);
                Config.chooseLayout(Config.detailsLayout);
                Config.setSizeStep(4);
                compare(Config.sidebarIconColours, "wallpaper");
                const sidebarIcons = findChild(settingsWin, "settingsSidebarIcons");
                verify(sidebarIcons);
                Config.setSidebarIconColours("category");
                compare(Config.sidebarIconColours, "category");
                settingsWin.toggleDetailColumn("owner");
                verify(Config.layout.detailColumns.includes("owner"));
                settingsWin.toggleDetailColumn("");
                verify(!Config.layout.detailColumns.includes("owner"));

                // 3. Thumbnails page: render photo.png thumbnail at 288 px, then refresh with confirmation, then clear cache.
                let renderedFile = "";
                Backend.thumbnail(photo, 288, 0, file => { renderedFile = file; });
                tryVerify(() => renderedFile !== "" && Backend.thumbnailReady(photo, 288));

                navThumbnails.clicked();
                compare(settingsWin.currentTab, 1);
                const navMark = findChild(settingsWin.contentItem, "settingsNavMark");
                verify(navMark);
                tryVerify(() => navMark.visible && !navMark.moving
                    && Math.abs(navMark.y - (navThumbnails.parent.y + navThumbnails.y)) < 1);
                const refreshBtn = findChild(settingsWin, "refreshPreviewButton");
                const clearBtn = findChild(settingsWin, "clearCacheButton");
                const refreshConf = findChild(settingsWin, "refreshPreviewConfirm");
                const clearConf = findChild(settingsWin, "clearCacheConfirm");
                const thumbStatus = findChild(settingsWin, "thumbnailStatus");

                // No single selection -> refresh preview disabled.
                main.clearSelection();
                verify(!refreshBtn.enabled);

                main.pickFile(photo, Qt.NoModifier);
                tryCompare(refreshBtn, "enabled", true);
                refreshBtn.clicked();
                tryCompare(refreshConf, "opened", true);
                listing = main.lastListingId;
                refreshConf.confirmed();
                refreshConf.close();
                tryVerify(() => !settingsWin.thumbnailBusy && thumbStatus.text.includes("Preview refreshed"));
                verify(!Backend.thumbnailReady(photo, 288));
                tryVerify(() => main.lastListingId > listing);

                // Re-render photo.png, then navigate to an empty dir so FilePreview
                // does not immediately recreate thumbnails after Clear cache.
                renderedFile = "";
                Backend.thumbnail(photo, 288, 0, file => { renderedFile = file; });
                tryVerify(() => renderedFile !== "" && Backend.thumbnailReady(photo, 288));
                main.navigate(here + "/empty");
                tryCompare(main, "currentPath", here + "/empty");

                clearBtn.clicked();
                tryCompare(clearConf, "opened", true);
                listing = main.lastListingId;
                clearConf.confirmed();
                clearConf.close();
                tryVerify(() => !settingsWin.thumbnailBusy && thumbStatus.text === "Thumbnail cache cleared");
                verify(!Backend.thumbnailReady(photo, 288));
                tryVerify(() => main.lastListingId > listing);

                // Ask page: documents stay shut until the switch is set, and the
                // backend's file is what counts, not the window.
                settingsWin.openTab(4);
                const askToggle = findChild(settingsWin, "askDocumentsToggle");
                verify(askToggle);
                verify(!askToggle.checked);
                verify(askToggle.parent.width < 2 * askToggle.width, "the switch leaves its row room for the words");
                askToggle.toggle();
                askToggle.toggled();
                tryCompare(settingsWin, "documentsInside", true);
                verify(askToggle.checked);
                // The page asks how it stands when it opens, and a press may follow at once. The
                // backend answers the two in any order; the press has the last word.
                for (let i = 0; i < 60; i++) {
                    settingsWin.askDocuments("");
                    settingsWin.askDocuments(i % 2 ? "on" : "off");
                    wait(20);
                    tryCompare(settingsWin, "documentsInside", i % 2 === 1, 500, "press " + i);
                }
                // Two presses at once: what is written is the last one, as the switch says.
                for (let i = 0; i < 60; i++) {
                    if (i > 29) settingsWin.askDocuments(i % 2 ? "on" : "off"); // and three
                    settingsWin.askDocuments(i % 2 ? "off" : "on");
                    settingsWin.askDocuments(i % 2 ? "on" : "off");
                    wait(20);
                    tryCompare(settingsWin, "documentsInside", i % 2 === 1, 500, "two presses " + i);
                    let written = null;
                    Backend.operation("documents", { mode: "" }, (ok, code, message, result) => written = result.inside === true);
                    tryVerify(() => written !== null);
                    compare(written, i % 2 === 1, "what is written after two presses " + i);
                }
                Backend.operation("documents", { mode: "off" }, () => settingsWin.openTab(4));
                tryCompare(askToggle, "checked", false);
                tryCompare(settingsWin, "documentsTrouble", "");

                // 4. Updates page: toggle autoUpdate off and check Updater binding.
                navUpdates.clicked();
                compare(settingsWin.currentTab, 2);
                const autoToggle = findChild(settingsWin, "autoUpdateToggle");
                const updateBtn = findChild(settingsWin, "updateActionButton");
                verify(Updater.optedOut);
                verify(!autoToggle.enabled);
                verify(!updateBtn.enabled);
                Config.setAutoUpdate(false);
                tryCompare(Updater, "autoUpdateEnabled", false);

                settingsWin.visible = false;
                tryCompare(settingsWin, "visible", false);

                // Leave the session on Documents so the verify launch restores
                // the folder whose files it checks, not the empty folder.
                main.navigate(here);
                tryCompare(main, "currentPath", here);
                tryVerify(() => main.files.length >= 2);
                main.saveSession();

                console.log("Settings setup passed");
                Qt.quit();
            }
        }
    }
}
