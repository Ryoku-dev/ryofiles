// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by tabs.sh.
import QtQuick
import QtTest
import Quickshell
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 900
        implicitHeight: 650
        MainWindow {
            id: main
            anchors.fill: parent
        }

        TestCase {
            when: main.usingBackend && main.files.length >= 2
            property var tabBar
            property var viewMenu
            property var viewMenuItems

            function names() {
                return main.files.map(file => file.name);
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
                // 1. One tab by default, no strip.
                compare(main.tabs.length, 1);
                verify(!tabBar.visible);
                compare(main.panesTop, main.fieldHeight + main.toolbarGap);
                // 2. The three-dot menu opens a New Tab in the current folder.
                openMenu();
                const newIndex = viewMenuItems.items.findIndex(item => item.menuAction === "newTab");
                verify(newIndex >= 0, "missing New Tab menu item");
                viewMenuItems.triggered(newIndex);
                tryCompare(viewMenu, "visible", false);
                tryCompare(main, "activeTabId", 2);
                compare(main.tabs.length, 2);
                verify(tabBar.visible);
                verify(tabBar.height > 0);
                const filePane = findChild(main, "fileListPane");
                verify(filePane !== null);
                compare(tabBar.mapToItem(main, 0, 0).x, filePane.mapToItem(main, 0, 0).x);
                compare(tabBar.width, filePane.width);
                const rail = findChild(main, "ryofilesSidebar");
                verify(rail !== null);
                compare(rail.mapToItem(main, 0, 0).y, main.windowPadding + main.tabBarTop);
                verify(main.panesTop > main.fieldHeight + main.toolbarGap);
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
                // 8. Dragging a tab reorders the strip and keeps the active tab.
                const firstTab = findChild(tabBar, "tab-1");
                const lastTab = findChild(tabBar, "tab-" + thirdId);
                verify(firstTab !== null && lastTab !== null);
                const start = firstTab.mapToItem(tabBar, firstTab.width / 2, firstTab.height / 2);
                const end = lastTab.mapToItem(tabBar, lastTab.width * 0.8, lastTab.height / 2);
                mousePress(tabBar, start.x, start.y, Qt.LeftButton);
                mouseMove(tabBar, start.x + 12, start.y, 10, Qt.LeftButton);
                mouseMove(tabBar, end.x, end.y, 10, Qt.LeftButton);
                tryCompare(findChild(tabBar, "tabDropMarker"), "visible", true);
                mouseRelease(tabBar, end.x, end.y, Qt.LeftButton);
                tryVerify(() => main.tabs.map(tab => tab.id).join(",") === "2," + thirdId + ",1");
                compare(main.activeTabId, thirdId);
                compare(main.currentPath, beta);
                mouseClick(findChild(tabBar, "tab-1"));
                tryCompare(main, "activeTabId", 1);
                tryCompare(main, "currentPath", root);
                mouseClick(findChild(tabBar, "tab-" + thirdId));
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
                verify(!tabBar.visible);
                compare(main.panesTop, main.fieldHeight + main.toolbarGap);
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
                tryVerify(() => sidebar.rows.some(row => row.path === "~/Documents"));
                const docsRow = sidebar.rows.find(row => row.path === "~/Documents").row;
                const picturesRow = sidebar.rows.find(row => row.path === "~/Pictures").row;
                mouseClick(docsRow, docsRow.width / 2, docsRow.height / 2, Qt.RightButton);
                tryCompare(placeMenu, "visible", true);
                const docsPoint = docsRow.mapToItem(sidebar, docsRow.width / 2, docsRow.height / 2);
                verify(Math.abs(placeMenu.x - docsPoint.x) < 2,
                       "sidebar menu must open at the click");
                verify(placeMenu.y > docsPoint.y && placeMenu.y < docsPoint.y + 16,
                       "sidebar menu must open at the click");
                compare(placeMenuItems.items.map(item => item.action).join(","), "openInNewTab");
                // A right-click on another row outside the open menu switches
                // the menu in one click.
                mouseClick(picturesRow, 10, picturesRow.height / 2, Qt.RightButton);
                tryVerify(() => sidebar.menuPath === "~/Pictures");
                verify(placeMenu.visible);
                compare(placeMenuItems.items.map(item => item.action).join(","), "openInNewTab");
                mouseClick(docsRow, docsRow.width / 2, docsRow.height / 2, Qt.RightButton);
                tryVerify(() => sidebar.menuPath === "~/Documents");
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
                tryVerify(() => sidebar.rows.some(row => row.path === alpha));
                wait(100);
                const pinnedRow = sidebar.rows.find(row => row.path === alpha).row;
                mouseClick(pinnedRow, pinnedRow.width / 2, pinnedRow.height / 2, Qt.RightButton);
                tryCompare(placeMenu, "visible", true);
                compare(placeMenuItems.items.map(item => item.action).join(","), "openInNewTab,removePlace");
                placeMenuItems.triggered(placeMenuItems.items.findIndex(item => item.action === "removePlace"));
                tryCompare(placeMenu, "visible", false);
                tryVerify(() => !Config.pinnedPlaces.includes(alpha));
                console.log("Tabs passed");
                Qt.quit();
            }
        }
    }
}
