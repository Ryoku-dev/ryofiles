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
            property var searchBar
            property var answer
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

            // the filters and the scope lie in the answer the bar grows into
            function ask() {
                if (!main.asking) mouseClick(searchField);
                tryVerify(() => main.asking && answer.settled > 0.99);
            }

            function openFilter() {
                ask();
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
                keyClick(Qt.Key_Down);
            }

            function test_search() {
                searchBar = findChild(main, "searchBar");
                searchField = findChild(main, "searchField");
                answer = findChild(main, "answer");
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
                verify(searchBar && answer && searchField && filterButton
                    && closeButton && filterPopup && contentField && minField && maxField
                    && typePicker && datePicker && sidebar && filePane && hereButton
                    && everywhereButton && viewMenu && viewMenuItems);
                const root = main.currentPath;

                // 1. The bar rests at the foot of the window, over the files.
                verify(!main.searchActive);
                verify(!main.searchBarOpen);
                verify(searchBar.visible);
                const slim = searchBar.height;
                verify(slim < 40, "the bar is slim at rest: " + slim);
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
                tryVerify(() => main.searchBarOpen);
                mouseClick(closeButton);
                tryVerify(() => !main.searchBarOpen);
                waitRestored();

                // 2. A click in the bar is all it takes; it grows into its answer.
                mouseClick(searchField);
                tryVerify(() => main.searchBarOpen);
                tryVerify(() => searchField.activeFocus);
                tryVerify(() => answer.visible && answer.height > 3 * slim && answer.width > 500);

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
                verify(!main.showsResults, "the sheet keeps its files while the reader types");
                tryCompare(main.shownFiles, "length", 4);
                tryVerify(() => findChild(answer, "hit-1") !== null);

                // 4. Down commits immediately, puts the results on the sheet and
                //    moves focus to them.
                commitQuery("notes");
                waitSearch(1);
                compare(names()[0], "notes.txt");
                tryVerify(() => filePane.activeFocus);
                verify(main.showsResults);
                compare(main.statusText, "1 result");

                // 5. Clearing the query and committing restores the folder.
                commitQuery("");
                waitRestored();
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
                ask();
                mouseClick(everywhereButton);
                tryCompare(main, "searchScope", "everywhere");
                compare(Config.searchScope, "everywhere");
                verify(main.asking && searchField.activeFocus, "the answer stays and the reader can type on");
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
                tryVerify(() => !main.searchBarOpen && !main.searchActive);
                compare(main.searchText, "");
                compare(main.searchFilters.type, "any");
                waitRestored();

                // 9. Escape clears the text first, then a second Escape closes the bar.
                mouseClick(searchField);
                tryVerify(() => searchField.activeFocus);
                searchField.forceActiveFocus();
                typeText(searchField, "report");
                waitSearch(2);
                keyClick(Qt.Key_Escape);
                waitRestored();
                verify(main.searchBarOpen);
                compare(main.searchText, "");
                keyClick(Qt.Key_Escape);
                tryVerify(() => !main.searchBarOpen);

                // 10. Search bar and results belong to their tab.
                mouseClick(searchField);
                tryVerify(() => searchField.activeFocus);
                commitQuery("report");
                waitSearch(2);
                const tabId = main.activeTabId;
                verify(main.searchBarOpen);
                compare(main.tabs.find(tab => tab.id === tabId).searchBarOpen, true);
                main.newTab();
                tryVerify(() => !main.searchActive && !main.searchBarOpen
                    && main.searchText === "");
                main.selectTab(tabId);
                tryVerify(() => main.searchActive && !main.searchPending
                    && main.searchResults.length === 2 && main.searchBarOpen);
                compare(main.searchText, "report");
                verify(names().includes("report.txt"));

                // 10b. Words that say what is meant are read as such, and Enter
                //      opens the first hit.
                ask();
                searchField.text = "all folders";
                waitSearch(1);
                compare(names()[0], "sub");
                compare(main.asked.chips.map(chip => chip.kind), ["type"]);
                searchField.text = "sub";
                keyClick(Qt.Key_Return);
                tryVerify(() => main.currentPath === root + "/sub" && !main.asking && !main.searchActive);
                main.goBack();
                tryVerify(() => main.currentPath === root);

                // 10c. "/" opens the bar. Words after it that lead nowhere are looked for.
                ask();
                searchField.text = "/repor";
                keyClick(Qt.Key_Return);
                tryVerify(() => main.searchActive && !main.searchPending && !main.asking && main.searchText === "repor", 5000, main.notice);
                verify(names().every(name => name.indexOf("repor") >= 0) && names().length > 0);
                compare(main.currentPath, root);
                main.clearSearch();
                tryVerify(() => !main.searchActive);

                // 10d. Nothing found in this folder: one press looks further up, for this
                // search alone.
                main.navigate(root + "/sub");
                tryCompare(main, "currentPath", root + "/sub");
                commitQuery("report-other");
                waitSearch(0);
                const further = () => findChild(main, "lookFurther");
                tryVerify(() => further().visible && further().text.includes("Home"));
                wait(400);
                mouseClick(further());
                tryVerify(() => main.searchActive && !main.searchPending && main.searchResults.length === 1, 5000,
                    main.searchRoot + " " + main.searchResults.map(file => file.path) + " " + main.notice);
                verify(!further().visible && main.searchScope === "here");
                main.clearSearch();
                compare(main.askedIn, root + "/sub");
                main.navigate(root);
                tryCompare(main, "currentPath", root);

                // 11. Opening a folder result leaves search and opens that folder.
                openFilter();
                filterPopup.clearFilters();
                closeFilter();
                commitQuery("sub");
                waitSearch(1);
                const subPath = main.searchResults[0].path;
                main.activateEntry(subPath);
                tryVerify(() => !main.searchActive && main.currentPath === subPath
                    && !main.searchBarOpen);
                verify(main.files.some(file => file.name === "report-deep.md"));

                // 12. Search is unavailable in Trash and says so.
                main.navigate("trash:");
                tryVerify(() => main.atTrash);
                main.openSearchBar();
                tryVerify(() => main.noticeIsError
                    && main.notice.indexOf("Search works in local folders") >= 0);
                verify(!main.searchBarOpen);

                console.log("Search passed");
                Qt.quit();
            }
        }
    }
}
