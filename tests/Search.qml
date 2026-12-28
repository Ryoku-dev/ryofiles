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

        Case {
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

            // the cards the answer has made, and the ones it shows now
            function hitCards() {
                const cards = [];
                for (let i = 0; i < answer.most; i++) {
                    const card = findChild(answer, "hit-" + i);
                    if (card) cards.push(card);
                }
                return cards;
            }

            function liveHits() {
                return hitCards().filter(card => card.visible).length;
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

            // the same without the Down that puts the files on the sheet
            function askFor(text) {
                searchField.forceActiveFocus();
                searchField.text = text;
                main.commitSearch();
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

                // 3b. The answer keeps its cards: a new answer changes what a card
                //     stands for, it does not throw the cards away and draw them anew.
                const grid = findChild(answer, "hitGrid");
                verify(grid !== null, "the hits stand in a grid");
                const seats = grid.children.length;
                const first = findChild(answer, "hit-0");
                const other = findChild(answer, "hit-1");
                verify(first !== null && first.visible, "the first hit has a card");
                compare(liveHits(), 2, "two answers show two cards");
                const art = findChild(answer, "hitArt-0");
                verify(art !== null, "a card holds a preview");
                const was = main.searchResults[0].name;
                compare(art.modelData.name, was);
                // a picture never stands for a file that is not its own
                let stale = 0;
                art.modelDataChanged.connect(() => {
                    const mine = Backend.thumbnails[Backend.thumbnailKey(
                        art.modelData.path, art.pictureSize)] || "";
                    if (art.previewFile !== "" && art.previewFile !== mine) stale++;
                });
                askFor("report-");
                waitSearch(1);
                tryVerify(() => answer.shown.length === 1);
                verify(findChild(answer, "hit-0") === first, "the first card was kept");
                compare(first.modelData.name, "report-deep.md", "the card took the new file");
                verify(first.modelData.name !== was, "the card did not keep the old file");
                compare(art.modelData.path, main.searchResults[0].path);
                compare(liveHits(), 1, "one answer leaves one card in its place");
                // the picture of one file is not the picture of the next one
                askFor("photo");
                waitSearch(1);
                tryVerify(() => art.previewFile !== "");
                const picture = art.previewFile;
                askFor("report");
                waitSearch(2);
                tryVerify(() => answer.shown.length === 2);
                verify(art.modelData.name !== "photo.png", "the card stands for another file");
                verify(art.previewFile !== picture,
                    "the card gave up the picture of the file it let go");
                compare(stale, 0, "no old picture stands for the new file");
                compare(liveHits(), 2, "two answers show two cards");
                askFor("hidden");
                waitSearch(0);
                tryVerify(() => answer.shown.length === 0);
                compare(liveHits(), 0, "no answer leaves no card to see");
                for (const word of ["report", "notes", "big", "photo", "report-", ".txt",
                                    "e", "p", "sub", "n"]) {
                    askFor(word);
                    tryVerify(() => !main.searchPending && answer.shown.length
                        === Math.min(answer.most, main.searchResults.length));
                }
                compare(grid.children.length, seats, "ten answers set no new card in the grid");
                verify(findChild(answer, "hit-0") === first && findChild(answer, "hit-1") === other,
                    "ten answers threw no card away");
                tryVerify(() => answer.made >= Math.min(answer.most, answer.shown.length));
                compare(liveHits(), answer.shown.length, "each hit of the answer stands on a card");
                askFor("report");
                waitSearch(2);

                // 3c. A press opens the file it went down on, or nothing: the folder can
                //     change under a held card, and the card stands for the next file.
                const opened = [];
                answer.chosen.connect(entry => opened.push(entry.name));
                const away = answer.shown[0].path, next = answer.shown[1].name;
                const at = first.mapToItem(main, 40, 40);
                mousePress(main, at.x, at.y);
                verify(first.pressed);
                main.searchResults = main.searchResults.filter(file => file.path !== away);
                tryVerify(() => first.modelData.name === next);
                verify(first.pressed && first.visible, "the card stayed under the press");
                mouseRelease(main, at.x, at.y);
                wait(50);
                compare(opened.join(), "", "the next file was not the one pressed");

                // 4. Down commits immediately, puts the results on the sheet and
                //    moves focus to them.
                commitQuery("notes");
                waitSearch(1);
                compare(names()[0], "notes.txt");
                tryVerify(() => filePane.activeFocus);
                verify(main.showsResults);
                compare(main.statusText, "1 result");

                // 4b. A search leaves behind only what the reader can still see.
                commitQuery("report");
                waitSearch(2);
                verify(main.showsResults);
                main.selectedPaths = [root + "/sub/report-deep.md", root + "/notes.txt"];
                main.selectionAnchor = root + "/sub/report-deep.md";
                commitQuery("");
                waitRestored();
                compare(main.selectedPaths.length, 1, "files the folder lacks leave the selection");
                compare(main.selectedPaths[0], root + "/notes.txt");
                compare(main.selectionAnchor, "", "an anchor the folder lacks is given up");

                // 5. Clearing the query and committing restores the folder.
                commitQuery("");
                waitRestored();
                compare(main.searchText, "");

                // 5b. The folder keeps its own order while a search shows.
                const orderBefore = main.shownFiles;
                commitQuery("report");
                waitSearch(2);
                commitQuery("");
                waitRestored();
                verify(main.shownFiles === orderBefore,
                    "closing the search brings back the very array");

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

                // 11b. What has been found shows while the search still runs, and the
                //      answer has the last word.
                main.navigate(root);
                tryCompare(main, "currentPath", root);
                const part = id => '{"id":0,"event":"found","request":' + id
                    + ',"result":{"path":"' + root + '","entries":[{"name":"notes.txt","path":"'
                    + root + '/notes.txt","kind":"file"}],"truncated":false,"contentSkipped":0}}';
                main.runSearch("report", main.emptySearchFilters(), false);
                const live = main._tabSearchPending[main.activeTabId];
                verify(live > 0, "the search is still waited for");
                Backend._dispatch(part(live));
                compare(main.searchResults.length, 1, "what was found shows at once");
                compare(names()[0], "notes.txt");
                verify(main.searchPending, "a part of the list does not end the search");
                compare(main.statusText, "Searching...");
                waitSearch(2);
                verify(names().includes("report.txt") && names().includes("report-deep.md"),
                    "the answer replaces the part");

                // 11c. Asked again in place of other results, a part does not stand
                //      over the whole list that is shown.
                main.runSearch("report", main.emptySearchFilters(), true);
                const again = main._tabSearchPending[main.activeTabId];
                verify(again > 0 && again !== live);
                Backend._dispatch(part(again));
                verify(names().indexOf("notes.txt") < 0, "the whole list was kept");
                compare(main.searchResults.length, 2);
                main.clearSearch();
                tryVerify(() => !main.searchActive && !main.searchPending);

                // 11d. A search nobody waits for shows nothing.
                main.runSearch("report", main.emptySearchFilters(), false);
                const dead = main._tabSearchPending[main.activeTabId];
                const said = main.notice;
                main._cancelSearchForTab(main.activeTabId);
                Backend._dispatch(part(dead));
                compare(main.searchResults.length, 0, "a cancelled search shows nothing");
                verify(main.searchActive, "and says nothing about it");
                compare(main.notice, said);

                // 11e. Another tab gets nothing until its own answer.
                const owner = main.activeTabId;
                main.runSearch("report", main.emptySearchFilters(), false);
                const elsewhere = main._tabSearchPending[owner];
                const beside = main.newTab();
                tryVerify(() => main.activeTabId === beside);
                compare(main._tabSearchPending[owner], elsewhere, "its search is still waited for");
                Backend._dispatch(part(elsewhere));
                compare(main.searchResults.length, 0, "the new tab shows nothing of it");
                tryVerify(() => main.tabs.find(tab => tab.id === owner).searchResults.length === 2, 5000,
                    "the answer goes to the tab that asked");
                main.selectTab(owner);
                tryVerify(() => main.searchActive && !main.searchPending && main.searchResults.length === 2);
                main.closeTab(beside);
                tryVerify(() => main.activeTabId === owner);
                main.clearSearch();
                tryVerify(() => !main.searchActive);

                // 11f. What is shown can be used at once. Down chooses the first file when it
                //      comes, and the end of the search leaves the reader's own choice alone.
                const both = id => '{"id":0,"event":"found","request":' + id + ',"result":{"path":"' + root
                    + '","entries":[{"name":"report.txt","path":"' + root + '/report.txt","kind":"file"},{"name":"report-deep.md","path":"'
                    + root + '/sub/report-deep.md","kind":"file"}],"truncated":false,"contentSkipped":0}}';
                main.runSearch("report", main.emptySearchFilters(), false);
                main.showAll();
                compare(main.selectedPaths.length, 0, "nothing to choose yet");
                Backend._dispatch(both(main._tabSearchPending[main.activeTabId]));
                compare(main.selectedPath, main.shownFiles[0].path, "Down chooses the first as soon as it is there");
                const own = main.shownFiles[1].path;
                main.selectedPaths = [own];
                verify(main.searchPending);
                waitSearch(2);
                compare(main.selectedPath, own, "the end of the search takes no choice away");
                main.clearSearch();
                tryVerify(() => !main.searchActive);

                // 11g. Enter opens the first file that is shown and does not wait for the end.
                searchField.forceActiveFocus();
                main.asking = true;
                main.runSearch("report", main.emptySearchFilters(), false);
                Backend._dispatch(both(main._tabSearchPending[main.activeTabId]));
                verify(main.searchPending);
                const head = main.searchResults[0].path;
                searchBar.firstWanted();
                verify(!main.searchActive, "Enter does not wait");
                tryCompare(main, "selectedPath", head);
                main.clearSelection();
                main.navigate(root);
                tryCompare(main, "currentPath", root);

                // 11h. The folder changes while a search runs, before the first file and after
                //      it. The search is asked again and is not called done.
                main.asking = false;
                main.runSearch("report", main.emptySearchFilters(), false);
                main.runSearch("report", main.emptySearchFilters(), true);
                Backend._dispatch(part(main._tabSearchPending[main.activeTabId]));
                compare(main.searchResults.length, 1, "it still shows what it finds");
                main.runSearch("report", main.emptySearchFilters(), true);
                verify(main.searchPending, "a part is not the answer");
                compare(main.statusText, "Searching...");
                waitSearch(2);

                // 11i. Enter before the first file, and again when it is there: one file opens,
                //      and the next search opens none.
                main.clearSearch();
                main.asking = true;
                main.runSearch("report", main.emptySearchFilters(), false);
                searchBar.firstWanted();
                Backend._dispatch(both(main._tabSearchPending[main.activeTabId]));
                verify(main.searchActive, "the first Enter waits for the end");
                searchBar.firstWanted();
                verify(!main.searchActive);
                main.navigate(root);
                tryCompare(main, "currentPath", root);
                wait(100);
                main.asking = true;
                main.runSearch("report", main.emptySearchFilters(), false);
                waitSearch(2);
                wait(100);
                verify(main.searchActive, "nobody pressed Enter for this one");

                // 11j. What comes while a frame is drawn over the files waits for the hand.
                main.asking = false;
                main.runSearch("report", main.emptySearchFilters(), false);
                const now = main._tabSearchPending[main.activeTabId];
                const box = findChild(main, "selectionBox");
                box.tracking = true;
                Backend._dispatch(both(now));
                compare(main.searchResults.length, 0, "a part waits");
                box.tracking = false;
                tryVerify(() => main.searchResults.length === 2);
                mousePress(box, box.width - 4, box.height - 4, Qt.LeftButton);
                mouseMove(box, 4, 4, 10, Qt.LeftButton);
                verify(box.dragging);
                wait(600);
                verify(box.dragging && main.highlighted.size === 2, "the frame stands, also when the search ends");
                mouseRelease(box, 4, 4, Qt.LeftButton);
                compare(main.selectedPaths.length, 2);
                waitSearch(2);
                compare(main.selectedPaths.length, 2, "and what it took stays chosen");
                main.clearSearch();
                tryVerify(() => !main.searchActive);

                // 11k. When nothing has the name, the sheet offers to ask with the words, and so
                //      does Enter. A search that found something never asks.
                main.asking = true;
                main.runSearch("report", main.emptySearchFilters(), false);
                waitSearch(2);
                const askOffer = findChild(main, "searchAsk");
                verify(!askOffer.visible);
                searchField.text = "what fills this disk";
                waitSearch(0);
                tryVerify(() => askOffer.visible);
                searchBar.firstWanted();
                wait(400);
                mouseClick(askOffer);
                wait(400);
                main.clearSearch();
                // filters alone are no question, also with Enter
                const films = main.emptySearchFilters();
                films.type = "video";
                main.runSearch("", films, false);
                waitSearch(0);
                verify(!askOffer.visible);
                searchBar.firstWanted();
                wait(400);
                main.clearSearch();
                tryVerify(() => !main.searchActive);

                // 11l. Without Oni Helper the button leads to where it is installed from, Enter to nothing
                Quickshell.execDetached(["rm", Quickshell.env("HOME") + "/../bin/oni-helper"]);
                wait(300);
                main.asking = true;
                searchField.text = "nobody has this name";
                waitSearch(0);
                searchBar.firstWanted();
                wait(500);
                compare(main.notice, "");
                Quickshell.execDetached(["sh", "-c", "echo button >> \"$HOME/../opened\""]);
                wait(200);
                mouseClick(askOffer);
                wait(500);
                main.clearSearch();
                tryVerify(() => !main.searchActive);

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
