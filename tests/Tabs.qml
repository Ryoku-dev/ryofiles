// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by tabs.sh.
import QtQuick
import QtTest
import Quickshell
import Quickshell.Io
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 900
        implicitHeight: 650
        MainWindow {
            id: main
            anchors.fill: parent
        }

        Process { id: writer }

        Case {
            when: main.usingBackend && main.files.length >= 2
            property var tabBar
            property var viewMenu
            property var viewMenuItems

            function names() {
                return main.files.map(file => file.name);
            }

            // the tabs in the line, from top to bottom
            function tabParts() {
                return tabBar.children.filter(part => String(part.objectName).startsWith("tab-"))
                    .sort((a, b) => a.y - b.y).map(part => part.objectName).join();
            }

            function openMenu() {
                mouseClick(findChild(main, "menuButton"));
                tryCompare(viewMenu, "opened", true);
            }

            function waitFolder(path) {
                tryCompare(main, "currentPath", path);
                tryVerify(() => main.usingBackend);
            }

            function test_tabs() {
                tabBar = findChild(main, "tabBar");
                viewMenu = findChild(main, "viewMenu");
                viewMenuItems = findChild(main, "viewMenuItems");
                verify(tabBar !== null && viewMenu !== null && viewMenuItems !== null);
                const root = main.currentPath;
                const alpha = root + "/alpha";
                const beta = root + "/beta";
                // 1. One tab by default, and it is the sheet: nothing of it in the line.
                compare(main.tabs.length, 1);
                compare(tabParts(), "");
                // 2. The three-dot menu opens a New Tab in the current folder.
                openMenu();
                const newIndex = viewMenuItems.items.findIndex(item => item.menuAction === "newTab");
                verify(newIndex >= 0, "missing New Tab menu item");
                viewMenuItems.triggered(newIndex);
                tryCompare(viewMenu, "visible", false);
                tryCompare(main, "activeTabId", 2);
                compare(main.tabs.length, 2);
                // the open tab is the sheet, the other stands in the line beside it
                compare(tabParts(), "tab-1");
                compare(main.currentPath, root);
                verify(names().includes("alpha.txt"));
                // 3. Navigating the second tab leaves the first tab's folder.
                main.navigate(alpha);
                waitFolder(alpha);
                tryVerify(() => names().includes("inside.txt"));
                compare(main.tabs.find(tab => tab.id === 1).path, root);
                compare(main.tabs.find(tab => tab.id === 2).title, "alpha");
                // 4. Switching back restores the first tab's listing and title.
                main.selectTab(1);
                waitFolder(root);
                verify(names().includes("alpha.txt"));
                compare(main.tabs.find(tab => tab.id === 1).title, "Documents");
                compare(main.tabs.find(tab => tab.id === 2).path, alpha);
                // 5. Per-tab search and selection survive a switch.
                main.openSearchBar();
                main.searchText = "alpha.txt";
                main.commitSearch();
                tryVerify(() => main.searchActive && !main.searchPending
                    && main.searchResults.length === 1 && main.searchResults[0].name === "alpha.txt");
                main.pickFile(root + "/alpha.txt", Qt.NoModifier);
                tryCompare(main, "selectedPath", root + "/alpha.txt");
                main.selectTab(2);
                waitFolder(alpha);
                compare(main.searchText, "");
                compare(main.searchActive, false);
                compare(main.searchBarOpen, false);
                compare(main.selectedPaths.length, 0);
                main.selectTab(1);
                waitFolder(root);
                compare(main.searchText, "alpha.txt");
                compare(main.searchActive, true);
                compare(main.searchBarOpen, true);
                compare(main.selectedPath, root + "/alpha.txt");
                main.clearSearch();
                tryVerify(() => !main.searchActive && main.filteredFiles.length >= 2);
                // 6. History is per tab: alpha tab goes back to the root.
                main.selectTab(2);
                waitFolder(alpha);
                main.goBack();
                waitFolder(root);
                verify(names().includes("beta"));
                main.selectTab(1);
                waitFolder(root);
                main.goForward();
                verify(main.historyIndex === 0);
                // 7. Ctrl+T opens a tab in the current folder; Ctrl+W closes it.
                main.Window.window.requestActivate();
                tryCompare(main.Window.window, "active", true);
                keyClick(Qt.Key_T, Qt.ControlModifier);
                tryVerify(() => main.tabs.length === 3);
                const thirdId = main.activeTabId;
                verify(thirdId !== 1 && thirdId !== 2);
                compare(main.currentPath, root);
                main.navigate(beta);
                waitFolder(beta);
                tryVerify(() => names().includes("beta.txt"));
                // 8. Dragging a tab along the line reorders it and keeps the active tab.
                tryVerify(() => tabParts() === "tab-1,tab-2");
                wait(500);
                const firstTab = findChild(tabBar, "tab-1");
                const lastTab = findChild(tabBar, "tab-2");
                const x = firstTab.width / 2;
                const from = firstTab.y + firstTab.height / 2;
                const to = lastTab.y + lastTab.height * 0.8;
                mousePress(tabBar, x, from, Qt.LeftButton);
                for (let step = 1; step <= 10; step++) mouseMove(tabBar, x, from + (to - from) * step / 10, 10, Qt.LeftButton);
                verify(tabBar.dragging);
                mouseRelease(tabBar, x, to, Qt.LeftButton);
                tryVerify(() => main.tabs.map(tab => tab.id).join(",") === "2,1," + thirdId);
                tryVerify(() => tabParts() === "tab-2,tab-1");
                compare(main.activeTabId, thirdId);
                compare(main.currentPath, beta);
                wait(400);
                mouseClick(findChild(tabBar, "tab-1"), 10, 20);
                tryCompare(main, "activeTabId", 1);
                tryCompare(main, "currentPath", root);
                wait(400);
                mouseClick(findChild(tabBar, "tab-" + thirdId), 10, 20);
                tryCompare(main, "activeTabId", thirdId);
                tryCompare(main, "currentPath", beta);
                keyClick(Qt.Key_W, Qt.ControlModifier);
                tryVerify(() => main.tabs.length === 2);
                verify(main.activeTabId !== thirdId);
                tryCompare(main, "currentPath", root);
                // 9. Closing an inactive tab keeps the active one; the last tab
                // cannot be closed.
                const activeBefore = main.activeTabId;
                const inactive = main.tabs.find(tab => tab.id !== activeBefore);
                main.closeTab(inactive.id);
                compare(main.tabs.length, 1);
                compare(main.activeTabId, activeBefore);
                main.closeTab(activeBefore);
                compare(main.tabs.length, 1);
                compare(tabParts(), "");
                // 10. Right-clicking a folder opens it in a new tab; files do
                // not offer the action.
                const fileMenu = findChild(main, "fileMenu");
                verify(fileMenu !== null);
                main.chooseLayout(0);
                wait(150);
                const box = findChild(main, "selectionBox");
                function rightClickItem(name) {
                    const index = main.shownFiles.findIndex(item => item.name === name);
                    box.view.positionViewAtIndex(index, GridView.Center);
                    wait(50);
                    const hit = box.view.itemAtIndex(index).hitArea;
                    mouseClick(hit, hit.width / 2, hit.height / 2, Qt.RightButton);
                    tryCompare(fileMenu, "visible", true);
                }
                rightClickItem("alpha.txt");
                verify(!fileMenu.items.some(item => item.action === "openInNewTab"),
                       "files must not offer Open in New Tab");
                keyClick(Qt.Key_Escape);
                tryCompare(fileMenu, "visible", false);
                rightClickItem("alpha");
                const folderIndex = fileMenu.items.findIndex(item => item.action === "openInNewTab");
                verify(folderIndex >= 0, "folder context menu missing Open in New Tab");
                fileMenu.trigger(folderIndex);
                tryCompare(fileMenu, "visible", false);
                tryVerify(() => main.tabs.length === 2);
                const folderTabId = main.activeTabId;
                verify(folderTabId !== 1);
                tryCompare(main, "currentPath", alpha);
                tryVerify(() => names().includes("inside.txt"));
                tryVerify(() => main.tabs.find(tab => tab.id === folderTabId).title === "alpha");
                compare(main.tabs.find(tab => tab.id === 1).path, root);
                // 11. Sidebar places and pinned folders open in a new tab from
                // their right-click menu.
                const sidebar = findChild(main, "ryofilesSidebar");
                const placeMenu = findChild(sidebar, "placeMenu");
                const placeMenuItems = findChild(sidebar, "placeMenuItems");
                verify(sidebar !== null && placeMenu !== null && placeMenuItems !== null);
                const docsRow = findChild(sidebar, "place-~/Documents");
                const picturesRow = findChild(sidebar, "place-~/Pictures");
                mouseClick(docsRow, docsRow.width / 2, docsRow.height / 2, Qt.RightButton);
                tryCompare(placeMenu, "visible", true);
                const docsPoint = docsRow.mapToItem(sidebar, docsRow.width / 2, docsRow.height / 2);
                verify(Math.abs(placeMenu.x - docsPoint.x) < 2,
                       "sidebar menu must open at the click");
                verify(placeMenu.y > docsPoint.y && placeMenu.y < docsPoint.y + 16,
                       "sidebar menu must open at the click");
                compare(placeMenuItems.items.map(item => item.action).join(","), "openInNewTab");
                // The drives are asked for every two seconds: news from one leaves the places standing.
                main.devices = main.devices.concat([{ device: "/dev/stick", name: "Stick", path: "/nowhere", removable: true }]);
                wait(50);
                verify(findChild(sidebar, "place-~/Documents") === docsRow, "a changed drive built the places anew");
                // A right-click on another row outside the open menu switches
                // the menu in one click.
                mouseClick(picturesRow, 10, picturesRow.height / 2, Qt.RightButton);
                tryVerify(() => sidebar.menuPath === "~/Pictures");
                verify(placeMenu.visible);
                compare(placeMenuItems.items.map(item => item.action).join(","), "openInNewTab");
                placeMenu.close();
                tryCompare(placeMenu, "visible", false);
                mouseClick(docsRow, docsRow.width / 2, docsRow.height / 2, Qt.RightButton);
                tryVerify(() => sidebar.menuPath === "~/Documents" && placeMenu.opened);
                placeMenuItems.triggered(placeMenuItems.items.findIndex(item => item.action === "openInNewTab"));
                tryCompare(placeMenu, "visible", false);
                tryVerify(() => main.tabs.length === 3);
                const placeTabId = main.activeTabId;
                verify(placeTabId !== folderTabId);
                tryCompare(main, "currentPath", root);
                tryVerify(() => names().includes("alpha.txt"));
                tryVerify(() => main.tabs.find(tab => tab.id === placeTabId).title === "Documents");
                // Opening a file menu closes a sidebar menu and opening a
                // sidebar menu closes the file menu.
                mouseClick(docsRow, docsRow.width / 2, docsRow.height / 2, Qt.RightButton);
                tryCompare(placeMenu, "visible", true);
                main.showContextMenu(alpha, main.activeListing, 20, 20);
                tryCompare(fileMenu, "visible", true);
                tryCompare(placeMenu, "visible", false);
                mouseClick(docsRow, docsRow.width / 2, docsRow.height / 2, Qt.RightButton);
                tryCompare(fileMenu, "visible", false);
                tryCompare(placeMenu, "visible", true);
                placeMenu.close();
                tryCompare(placeMenu, "visible", false);
                sidebar.pin(alpha);
                tryVerify(() => findChild(sidebar, "place-" + alpha) !== null);
                wait(100);
                const pinnedRow = findChild(sidebar, "place-" + alpha);
                mouseClick(pinnedRow, pinnedRow.width / 2, pinnedRow.height / 2, Qt.RightButton);
                tryCompare(placeMenu, "visible", true);
                compare(placeMenuItems.items.map(item => item.action).join(","), "openInNewTab,removePlace");
                placeMenuItems.triggered(placeMenuItems.items.findIndex(item => item.action === "removePlace"));
                tryCompare(placeMenu, "visible", false);
                tryVerify(() => !Config.pinnedPlaces.includes(alpha));
                // 12. A listing that says what the tab shows changes nothing, and
                // the pictures come without a second layout.
                console.log("Tabs same");
                const pics = root.slice(0, root.lastIndexOf("/")) + "/pics";
                const other = main.activeTabId;
                const picTab = main.newTab(pics);
                waitFolder(pics);
                tryVerify(() => main.files.length === 6);
                const pictured = () => {
                    for (let i = 0; i < 6; i++) {
                        const tile = box.view.itemAtIndex(i);
                        if (!tile || tile.preview.previewFile === "") return false;
                    }
                    return true;
                };
                const back = () => {
                    main.selectTab(other);
                    wait(400);
                    const asked = main.lastListingId;
                    main.selectTab(picTab);
                    const held = main.files, plan = box.view.plan;
                    tryVerify(() => main.lastListingId > asked && main.currentPath === pics, 5000);
                    verify(box.view.plan === plan, "and the sheet is not laid out a second time");
                    return held;
                };
                tryVerify(pictured, 8000, "the pictures of a new tab");
                const held = back();
                wait(100);
                verify(main.files === held, "the tab's files are not replaced by a listing that says the same");
                const order = main.shownFiles;
                back();
                verify(main.shownFiles === order, "away and back, the tab keeps its order");
                tryVerify(pictured, 8000, "away and back, every picture is there");
                main.selectTab(other);
                wait(400);
                let made = false;
                Backend.operation("createFile", { path: pics, name: "new.txt" }, () => made = true);
                tryVerify(() => made);
                main.selectTab(picTab);
                tryVerify(() => main.files.length === 7, 5000, "a file that came while the tab was away shows");
                // 13. A file grows, and the other tab on this folder says so too.
                console.log("Tabs twin");
                main.chooseLayout(Config.detailsLayout);
                main.newTab(pics);
                const size = () => (main.activeListing.lookup(pics + "/new.txt") || {}).size;
                tryVerify(() => size() === 0, 5000, "the details of the second tab");
                writer.command = ["sh", "-c", "printf grown > \"$1\"", "sh", pics + "/new.txt"];
                writer.running = true;
                tryVerify(() => !writer.running);
                main.selectTab(picTab);
                tryVerify(() => size() === 5, 5000, "a file that grew has its new size in the other tab");
                console.log("Tabs passed");
                Qt.quit();
            }
        }
    }
}
