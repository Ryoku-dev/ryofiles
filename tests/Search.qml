// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by search.sh.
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
            when: main.usingBackend && main.files.length >= 4
            property var searchButton
            property var searchBar
            property var searchField
            property var filterButton
            property var closeButton
            property var filterPopup
            property var contentField
            property var minField
            property var maxField
            property var typePicker
            property var datePicker
            property var sidebar
            property var filePane
            property var hereButton
            property var everywhereButton
            property var viewMenu
            property var viewMenuItems

            function names() {
                return main.searchResults.map(file => file.name);
            }

            function relativeNames() {
                return main.searchResults.map(file => file.relative || file.name);
            }

            function waitSearch(count) {
                tryVerify(() => main.searchActive && !main.searchPending
                    && main.searchResults.length === count);
            }

            function waitRestored() {
                tryVerify(() => !main.searchActive && !main.searchPending
                    && main.filteredFiles.length === 4);
            }

            function openFilter() {
                mouseClick(filterButton);
                tryCompare(filterPopup, "opened", true);
            }

            function closeFilter() {
                if (filterPopup.visible) filterPopup.close();
                tryVerify(() => !filterPopup.visible);
            }

            function typeText(field, text) {
                for (let i = 0; i < text.length; i++) keyClick(text.charAt(i));
            }

            function commitQuery(text) {
                searchField.forceActiveFocus();
                searchField.text = text;
                keyClick(Qt.Key_Return);
            }

            function test_search() {
                searchButton = findChild(main, "searchButton");
                searchBar = findChild(main, "searchBar");
                searchField = findChild(main, "searchField");
                filterButton = findChild(main, "searchFilterButton");
                closeButton = findChild(main, "searchCloseButton");
                filterPopup = findChild(main, "searchFilterPopup");
                contentField = findChild(filterPopup, "searchContent");
                minField = findChild(filterPopup, "searchMinSize");
                maxField = findChild(filterPopup, "searchMaxSize");
                typePicker = findChild(filterPopup, "searchType");
                datePicker = findChild(filterPopup, "searchDate");
                sidebar = findChild(main, "ryofilesSidebar");
                filePane = findChild(main, "fileListPane");
                const scope = findChild(main, "searchScope");
                hereButton = scope ? scope.contentItem.children.find(child => child.text === "Here") : null;
                everywhereButton = scope ? scope.contentItem.children.find(child => child.text === "Everywhere") : null;
                viewMenu = findChild(main, "viewMenu");
                viewMenuItems = findChild(main, "viewMenuItems");
                verify(searchButton && searchBar && searchField && filterButton
                    && closeButton && filterPopup && contentField && minField && maxField
                    && typePicker && datePicker && sidebar && filePane && hereButton
                    && everywhereButton && viewMenu && viewMenuItems);
                const root = main.currentPath;

                // 1. The search button replaced the sort button, the sidebar
                //    has no search field, and its rows start at the top.
                verify(!main.searchActive);
                verify(!main.searchBarOpen);
                verify(!searchBar.visible);
                compare(filePane.y, 0);
                verify(sidebar.searchField === undefined);
                verify(sidebar.searchText === undefined);
                tryVerify(() => sidebar.rows.some(row => row.path === "~/Documents"));
                const firstGroup = sidebar.rows.find(row => row.depth === 0);
                verify(firstGroup.row.mapToItem(sidebar, 0, 0).y < 12,
                       "sidebar tree should start at the top without a head");
                const docsRow = sidebar.rows.find(row => row.path === "~/Documents").row;
                verify(docsRow.mapToItem(sidebar, 0, 0).y < 100,
                       "sidebar rows should fill the old head space");
                compare(main.everywhereRoot, "/");
                compare(main.searchRootFor("everywhere"), "/");
                compare(main.searchRootFor("here"), root);
                main.everywhereRoot = Quickshell.env("HOME");

                // The three-dot Search files item opens the bar, not a dialog.
                mouseClick(findChild(main, "menuButton"));
                tryCompare(viewMenu, "opened", true);
                const searchIndex = viewMenuItems.items.findIndex(item => item.menuAction === "search");
                verify(searchIndex >= 0, "missing Search files menu item");
                viewMenuItems.triggered(searchIndex);
                tryCompare(viewMenu, "visible", false);
                tryVerify(() => main.searchBarOpen && searchBar.visible);
                mouseClick(closeButton);
                tryVerify(() => !main.searchBarOpen && !searchBar.visible);
                waitRestored();

                // 2. The toolbar button opens the bar above the file list pane.
                mouseClick(searchButton);
                tryVerify(() => main.searchBarOpen && searchBar.visible);
                tryVerify(() => searchField.activeFocus);
                verify(filePane.y > 0);
                compare(searchBar.mapToItem(main, 0, 0).x, filePane.mapToItem(main, 0, 0).x);
                compare(searchBar.width, filePane.width);
                verify(searchBar.implicitHeight > searchField.height,
                       "scope row should sit under the search field");

                // 3. Live search waits for the debounce, then finds matches
                //    recursively with relative names and updates the status.
                searchField.forceActiveFocus();
                typeText(searchField, "report");
                verify(!main.searchActive, "live search should wait for debounce");
                waitSearch(2);
                verify(names().includes("report.txt"));
                verify(names().includes("report-deep.md"));
                verify(relativeNames().includes("sub/report-deep.md"));
                compare(main.searchRoot, root);
                compare(main.statusText, "2 results");

                // 4. Enter commits immediately and moves focus to the listing.
                commitQuery("notes");
                waitSearch(1);
                compare(names()[0], "notes.txt");
                tryVerify(() => filePane.activeFocus);

                // 5. Clearing the query and committing restores the folder
                //    listing while the bar stays open.
                commitQuery("");
                waitRestored();
                verify(main.searchBarOpen && searchBar.visible);
                compare(main.searchText, "");

                // 6. Filter popup: type, content, size validation and hidden files.
                openFilter();
                typePicker.currentIndex = 5;
                filterPopup.applyNow();
                waitSearch(1);
                compare(names()[0], "photo.png");
                compare(searchBar.activeFilterCount, 1);
                compare(searchBar.chips[0].key, "type");
                verify(findChild(main, "searchChip-type") !== null);

                filterPopup.clearFilters();
                waitRestored();
                contentField.text = "needle";
                filterPopup.applyNow();
                waitSearch(2);
                verify(names().includes("report.txt"));
                verify(names().includes("report-deep.md"));
                compare(searchBar.chips[0].key, "content");
                verify(searchBar.chips[0].label.indexOf("needle") >= 0);

                filterPopup.clearFilters();
                waitRestored();
                closeFilter();
                commitQuery("big");
                waitSearch(1);
                compare(names()[0], "big.txt");
                openFilter();
                minField.text = "1";
                filterPopup.applyNow();
                waitSearch(1);
                maxField.text = "1";
                filterPopup.applyNow();
                waitSearch(0);
                minField.text = "abc";
                filterPopup.applyNow();
                verify(filterPopup.failure.length > 0);
                compare(main.searchFilters.minSize, "1");
                filterPopup.clearFilters();
                compare(filterPopup.failure, "");
                waitSearch(1);
                closeFilter();

                commitQuery("report-hidden");
                waitSearch(0);
                main.toggleHiddenFiles();
                tryVerify(() => main.showHidden);
                waitSearch(1);
                verify(relativeNames().includes(".hidden/report-hidden.txt"));
                main.toggleHiddenFiles();
                tryVerify(() => !main.showHidden);
                waitSearch(0);
                openFilter();
                filterPopup.clearFilters();
                closeFilter();
                commitQuery("");
                waitRestored();

                // 7. Here and Everywhere scope switches rerun the live search.
                commitQuery("report");
                waitSearch(2);
                verify(!names().includes("report-other.txt"));
                mouseClick(everywhereButton);
                tryCompare(main, "searchScope", "everywhere");
                compare(Config.searchScope, "everywhere");
                waitSearch(3);
                verify(names().includes("report-other.txt"));
                verify(relativeNames().includes("Other/report-other.txt"));
                compare(main.searchRoot, Quickshell.env("HOME"));
                mouseClick(hereButton);
                tryCompare(main, "searchScope", "here");
                compare(Config.searchScope, "here");
                waitSearch(2);
                verify(!names().includes("report-other.txt"));
                compare(main.searchRoot, root);

                // 8. The close button hides the bar and restores the folder.
                mouseClick(closeButton);
                tryVerify(() => !main.searchBarOpen && !searchBar.visible && !main.searchActive);
                compare(main.searchText, "");
                compare(main.searchFilters.type, "any");
                waitRestored();
                compare(filePane.y, 0);

                // 9. Escape clears the text first, then a second Escape closes the bar.
                mouseClick(searchButton);
                tryVerify(() => searchField.activeFocus);
                searchField.forceActiveFocus();
                typeText(searchField, "report");
                waitSearch(2);
                keyClick(Qt.Key_Escape);
                waitRestored();
                verify(main.searchBarOpen && searchBar.visible);
                compare(main.searchText, "");
                keyClick(Qt.Key_Escape);
                tryVerify(() => !main.searchBarOpen && !searchBar.visible);

                // 10. Search bar and results belong to their tab.
                mouseClick(searchButton);
                tryVerify(() => searchField.activeFocus);
                commitQuery("report");
                waitSearch(2);
                const tabId = main.activeTabId;
                verify(main.searchBarOpen);
                compare(main.tabs.find(tab => tab.id === tabId).searchBarOpen, true);
                main.newTab();
                tryVerify(() => !main.searchActive && !main.searchBarOpen
                    && main.searchText === "" && !searchBar.visible);
                main.selectTab(tabId);
                tryVerify(() => main.searchActive && !main.searchPending
                    && main.searchResults.length === 2 && main.searchBarOpen
                    && searchBar.visible);
                compare(main.searchText, "report");
                verify(names().includes("report.txt"));

                // 11. Opening a folder result leaves search and opens that folder.
                openFilter();
                filterPopup.clearFilters();
                closeFilter();
                commitQuery("sub");
                waitSearch(1);
                const subPath = main.searchResults[0].path;
                main.activateEntry(subPath);
                tryVerify(() => !main.searchActive && main.currentPath === subPath
                    && !main.searchBarOpen && !searchBar.visible);
                verify(main.files.some(file => file.name === "report-deep.md"));

                // 12. Search is unavailable in Trash and says so.
                main.navigate("trash:");
                tryVerify(() => main.atTrash);
                mouseClick(searchButton);
                tryVerify(() => main.noticeIsError
                    && main.notice.indexOf("Search works in local folders") >= 0);
                verify(!main.searchBarOpen && !searchBar.visible);

                console.log("Search passed");
                Qt.quit();
            }
        }
    }
}
