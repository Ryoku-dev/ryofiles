// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by kept.sh.
import QtQuick
import QtTest
import Quickshell
import Quickshell.Io
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 1200
        implicitHeight: 800
        MainWindow {
            id: main
            anchors.fill: parent
        }
        FileView {
            id: other
            path: (Quickshell.env("XDG_CONFIG_HOME")) + "/ryofiles/kept.json"
            blockLoading: true
            atomicWrites: true
            printErrors: false
        }

        FileView {
            id: old
            path: other.path + ".old"
            blockLoading: true
            printErrors: false
        }
        FileView {
            id: saved
            path: (Quickshell.env("XDG_CONFIG_HOME")) + "/ryofiles/session.json"
            blockLoading: true
            printErrors: false
        }

        TestCase {
            when: main.usingBackend && main.shownFiles.length === 2

            property var field
            property var answer
            readonly property string home: Quickshell.env("HOME")

            function ask() {
                field.forceActiveFocus();
                tryVerify(() => main.asking && answer.settled > 0.99);
            }
            function put(line) {
                ask();
                field.text = line;
            }
            function card(id) { return findChild(main, "kept-" + id); }
            function byName(name) { return Kept.list.find(item => item.name === name); }
            function results(count) {
                tryVerify(() => main.searchActive && !main.searchPending && main.searchResults.length === count, 5000, "results: " + count);
            }
            function names() { return main.searchResults.map(file => file.name).sort().join(); }
            function go(folder) {
                main.clearSearch();
                main.navigate(home + "/" + folder);
                tryVerify(() => main.currentPath === home + "/" + folder && !main.searchActive && main.files.length > 0, 5000, folder);
                wait(200);
            }
            function paths() { return main.tabs.map(tab => tab.path.slice(home.length + 1)).join(); }

            function test_kept() {
                field = findChild(main, "searchField");
                answer = findChild(main, "answer");
                const stage = findChild(main, "stage");
                main.Window.window.requestActivate();
                tryCompare(main.Window.window, "active", true);
                main.everywhereRoot = home;
                wait(300);

                // 0. A file with nonsense in it is read as far as it goes: the cards are there
                compare(Kept.list.map(item => item.name).join(), "Mixed,Lost,Broken,Away");

                // 1. A search is kept from the sheet, under its line, and a second press forgets it.
                put("photo");
                const keep = findChild(main, "keepSearch");
                verify(keep.visible);
                compare(keep.text, "Keep");
                tryVerify(() => main.searchActive && !main.searchPending && main.searchResults.length === 1, 5000, "photo here");
                wait(600);
                mouseClick(keep);
                wait(100);
                const kept = byName("Photo");
                verify(kept, "kept under its line, with a capital");
                compare(Kept.searches.length, 3);
                compare(kept.data.line, "photo");
                compare(kept.data.scope, "here");
                compare(kept.data.root, home + "/A");
                compare(Kept.card(kept).hint, "Search in A");
                compare(Kept.card(Object.assign({}, kept, { data: Object.assign({}, kept.data, { root: home }) })).hint, "Search in Home");
                compare(keep.text, "Kept");
                verify(keep.signFilled);
                mouseClick(keep);
                verify(!byName("Photo"));
                compare(keep.text, "Keep");
                main.undo();
                verify(byName("Photo"), "Undo brings it back");
                tryCompare(keep, "text", "Kept");

                // 2. It opens from another folder, with the other scope set, in its own place.
                main.clearSearch();
                go("B");
                Config.setSearchScope("everywhere");
                ask();
                wait(500);
                const photo = byName("Photo");
                tryVerify(() => card(photo.id) !== null);
                mouseClick(card(photo.id));
                results(1);
                compare(names(), "photo-one.png");
                verify(main.showsResults && !main.asking);
                compare(main.searchPlace.scope, "here");
                compare(main.searchPlace.root, home + "/A");
                compare(main.currentPath, home + "/B");
                compare(field.text, "photo");
                tryCompare(findChild(main, "folderName"), "text", "Photo");
                const scope = findChild(main, "searchScope");
                compare(scope.currentIndex, 0);
                // the lid says it is kept
                const lid = findChild(main, "keepResults");
                verify(lid.visible);
                compare(lid.text, "Kept");
                // the scope switch shows and changes the place of this search only
                main.searchBarOpen = true;
                ask();
                answer.scopeRequested("everywhere");
                results(2);
                compare(names(), "photo-one.png,photo-two.png");
                compare(Config.searchScope, "everywhere");
                compare(main.searchPlace.scope, "everywhere");
                answer.scopeRequested("here");
                results(1);
                // the place goes with the search
                main.clearSearch();
                compare(main.searchPlace, null);
                put("photo");
                results(2);
                compare(main.searchPlace, null);
                Config.setSearchScope("here");

                // 3. The tab keeps the place when the tab is left and come back to.
                main.clearSearch();
                main.openKept(photo.id);
                results(1);
                main.newTab(home + "/C");
                tryVerify(() => main.currentPath === home + "/C" && main.searchPlace === null);
                main.selectTab(main.tabs[0].id);
                tryVerify(() => main.searchPlace !== null && main.searchActive);
                results(1);
                compare(main.searchPlace.root, home + "/A");
                main.closeTab(main.tabs[1].id);
                tryCompare(main, "currentPath", home + "/B");

                // 4. A change in its folder shows after the files change, with what was chosen still chosen.
                main.pickFile(home + "/A/photo-one.png", Qt.NoModifier);
                tryVerify(() => main.selectedPaths.length === 1);
                // another program makes one: it shows when the window comes back, without a flicker
                Backend.operation("createFile", { path: home + "/A", name: "photo-three.png" }, () => {});
                tryVerify(() => Qt.platform.os !== "" && main.shownFiles.length >= 0);
                wait(300);
                let flickered = false;
                main.searchPendingChanged.connect(() => { if (main.searchPending) flickered = true; });
                main._askAgain();
                tryVerify(() => main.searchResults.length === 2, 5000, "the new file shows");
                compare(main.selectedPaths.length, 1);
                verify(!flickered && !main.searchPending, "no flicker");
                // and after an operation of this window
                main.runOperation("createFile", { path: home + "/A", name: "photo-four.png" }, "Created");
                tryVerify(() => main.searchResults.length === 3, 5000, "after an operation");
                verify(!flickered);

                // 5. Letters and Enter open a kept thing by name.
                main.clearSearch();
                go("C");
                field.forceActiveFocus();
                for (const letter of "pho") keyClick(letter);
                tryVerify(() => main.keptMeant === photo.id);
                keyClick(Qt.Key_Return);
                results(3);
                compare(main.searchPlace.root, home + "/A");
                main.clearSearch();

                // 6. F2 and Delete on a card, and Undo for what was forgotten.
                ask();
                field.text = "";
                tryVerify(() => card(photo.id) !== null);
                keyClick(Qt.Key_Down);
                tryVerify(() => answer.hasKeys);
                verify(card(Kept.list[0].id).activeFocus);
                // down to the one named Photo
                for (let i = 0; i < 5 && !card(photo.id).activeFocus; i++) keyClick(Qt.Key_Right);
                verify(card(photo.id).activeFocus);
                keyClick(Qt.Key_F2);
                tryVerify(() => card(photo.id).changing);
                verify(answer.typing);
                keyClick(Qt.Key_End);
                for (const letter of "ed") keyClick(letter);
                keyClick(Qt.Key_Return);
                tryVerify(() => byName("Photoed") !== undefined, 5000, Kept.list.map(item => item.name).join());
                verify(main.asking);
                const renamed = byName("Photoed");
                tryVerify(() => card(renamed.id) && card(renamed.id).activeFocus);
                keyClick(Qt.Key_Delete);
                tryVerify(() => !byName("Photoed"));
                verify(main.notice.indexOf("Photoed") >= 0 && main.noticeUndo === false || main._takeBack !== null);
                main.undo();
                verify(byName("Photoed"));
                keyClick(Qt.Key_Escape);
                keyClick(Qt.Key_Escape);

                // 7. A search that holds nonsense opens as an empty one, without a word of error.
                main.clearSearch();
                main.openKept(byName("Broken").id);
                wait(300);
                verify(!main.noticeIsError, main.notice);
                verify(!main.searchActive);
                main.clearSearch();

                // 8. A search whose folder is gone says so and leaves the window as it is.
                const here = main.currentPath;
                main.openKept(byName("Away").id);
                tryVerify(() => main.notice !== "");
                compare(main.notice, "The folder of this search is not there any more");
                verify(main.noticeIsError);
                verify(!main.searchActive);
                compare(main.currentPath, here);

                // 9. A workspace is kept from the offer, named after the open folder, ready to be renamed.
                go("A");
                main.newTab(home + "/B");
                tryCompare(main, "currentPath", home + "/B");
                main.newTab(home + "/C");
                tryCompare(main, "currentPath", home + "/C");
                main.selectTab(main.tabs[0].id);
                tryCompare(main, "currentPath", home + "/A");
                main.openBeside(home + "/D");
                tryCompare(main, "drawer", "beside");
                main.shelve([home + "/A/notes.txt"]);
                tryVerify(() => Config.shelf.length === 1);
                ask();
                field.text = "";
                tryVerify(() => findChild(main, "offer-workspace") !== null);
                compare(main.keptOffers[0].key, "workspace");
                mouseClick(findChild(main, "offer-workspace"));
                const web = Kept.workspaces.find(item => item.name === "A");
                verify(web, "named after the open folder");
                compare(web.data.session.tabs.length, 3);
                compare(web.data.beside, home + "/D");
                compare(web.data.shelf.join(), home + "/A/notes.txt");
                compare(main.workspaceId, web.id);
                verify(main.asking, "the sheet stays");
                tryVerify(() => card(web.id) && card(web.id).changing);
                for (const letter of "Web") keyClick(letter);
                keyClick(Qt.Key_Return);
                tryVerify(() => byName("Web") !== undefined);
                compare(Kept.card(byName("Web")).hint, "3 tabs");
                verify(card(web.id).isOpen);
                // nothing differs yet: there is no update to offer
                verify(!main.keptOffers.some(offer => offer.key === "update"));

                // 10. What differs is offered as an update, with the tabs it would hold.
                main.clearSearch();
                main.closeTab(main.tabs[2].id);
                tryCompare(main.tabs, "length", 2);
                ask();
                field.text = "";
                tryCompare(main.keptOffers[0], "key", "update");
                compare(main.keptOffers[0].name, "Update Web");
                compare(main.keptOffers[0].hint, "With these 2 tabs");
                main.clearSearch();

                // 11. It opens: the tabs, the second folder and the shelf are the kept ones, and Undo brings back what was open.
                main.closeDrawer();
                tryCompare(main, "drawer", "");
                Config.setShelf([]);
                main.navigate(home + "/C");
                tryCompare(main, "currentPath", home + "/C");
                main.openKept(byName("Web").id);
                tryVerify(() => main.tabs.length === 3 && main.workspaceId === web.id, 5000, paths());
                compare(paths(), "A,B,C");
                tryCompare(main, "currentPath", home + "/A");
                tryCompare(main, "drawer", "beside");
                compare(Config.shelf.join(), home + "/A/notes.txt");
                compare(main.notice, "Web is open");
                verify(main._takeBack !== null);
                main.undo();
                tryVerify(() => main.tabs.length === 2 && main.currentPath === home + "/C", 5000, paths());
                compare(paths(), "C,B");
                tryCompare(main, "drawer", "");
                compare(Config.shelf.length, 0);
                // it was open before, and is again
                compare(main.workspaceId, web.id);

                // 12. A folder that is gone is left out and counted; with none left the window stays.
                main.openKept(byName("Mixed").id);
                tryVerify(() => main.workspaceId === byName("Mixed").id, 5000, "the workspace with gone folders");
                compare(paths(), "A");
                compare(main.notice, "Mixed is open    2 folders are not there any more");
                const before = paths();
                main.openKept(byName("Lost").id);
                tryVerify(() => main.notice === "The folder of this workspace is not there any more", 5000, "the notice of a lost workspace");
                verify(main.noticeIsError);
                compare(paths(), before);
                compare(main.workspaceId, byName("Mixed").id);

                // 13. The window remembers which one is open, in the session file as well.
                main.saveSession();
                tryVerify(() => main.workspaceId === byName("Mixed").id);
                tryVerify(() => { saved.reload(); return JSON.parse(saved.text()).workspace === byName("Mixed").id; }, 5000, "the session file names the open workspace");

                // 14. Another window's changes show here, and a broken file is nothing, not an error.
                const count = Kept.list.length;
                other.setText(JSON.stringify({ version: 1, kept: Kept.list.concat([{ id: 99, kind: "search", name: "From elsewhere", at: 1, data: { line: "x" } }]) }));
                tryVerify(() => byName("From elsewhere") !== undefined, 5000, "the other window's file");
                wait(400);
                other.setText("{ nope");
                tryVerify(() => Kept.list.length === 0, 5000, "a broken file reads as nothing: " + Kept.list.length);
                verify(!main.noticeIsError || main.notice === "The folder of this workspace is not there any more");
                wait(400);
                other.setText(JSON.stringify({ version: 1, kept: [{ id: 1, kind: "search", name: "Photo", at: 1, data: { line: "photo", names: [], filters: {}, type: "image", scope: "here", root: home + "/A" } }] }));
                tryVerify(() => Kept.list.length === 1);
                compare(count > 4, true);
                // What could not be read is put aside before the first change, not written over.
                wait(400);
                const later = JSON.stringify({ version: 2, kept: [{ id: 7, kind: "later", name: "From a newer window", data: {} }] });
                other.setText(later);
                tryVerify(() => Kept.list.length === 0, 5000);
                verify(Kept.add("search", "Photo", { line: "photo", names: [], filters: {}, type: "image", scope: "here", root: home + "/A" }) !== null);
                tryVerify(() => { old.reload(); return old.text() === later; }, 5000, "the file from before");
                tryCompare(Kept.list, "length", 1);

                // 15. At Home the kept searches stand after the folders, and a click opens one.
                main.clearSearch();
                Config.setHomeOverview(true);
                main.navigate(main.homePath);
                tryCompare(main, "overview", true);
                const tile = () => findChild(main, "home-search");
                tryVerify(() => tile() !== null && tile().visible, 5000, "a tile of a kept search");
                compare(tile().text, "Photo");
                // nothing was searched by Home
                verify(!main.searchActive && !main.searchPending);
                wait(800);
                mouseClick(tile(), 20, 20, Qt.RightButton);
                const menu = findChild(main, "searchMenu"); 
                tryCompare(menu, "visible", true);
                menu.close();
                tryCompare(menu, "visible", false);
                tile().forceActiveFocus(Qt.TabFocusReason);
                keyClick(Qt.Key_F2);
                tryVerify(() => tile().changing);
                keyClick(Qt.Key_End);
                for (const letter of "s") keyClick(letter);
                keyClick(Qt.Key_Return);
                tryVerify(() => byName("Photos") !== undefined);
                tryVerify(() => tile() !== null && tile().text === "Photos");
                tile().forceActiveFocus(Qt.TabFocusReason);
                keyClick(Qt.Key_Delete);
                tryVerify(() => Kept.searches.length === 0);
                main.undo();
                tryVerify(() => Kept.searches.length === 1);
                tryVerify(() => tile() !== null);
                wait(800);
                mouseClick(tile(), 20, 20);
                wait(300);
                tryVerify(() => main.showsResults && main.searchPlace !== null, 5000, "opened from Home");
                results(3);
                verify(stage.visible);

                // 16. The keep buttons are reached and pressed by keys alone.
                go("A");
                put("notes");
                const key = findChild(main, "keepSearch");
                tryVerify(() => main.searchActive && !main.searchPending && key.visible);
                wait(600);
                keyClick(Qt.Key_Tab);
                tryVerify(() => key.activeFocus, 2000, "Tab from the field reaches Keep");
                keyClick(Qt.Key_Space);
                tryVerify(() => byName("Notes") !== undefined, 2000, "Space keeps");
                tryCompare(key, "text", "Kept");
                verify(key.activeFocus && main.asking, "the sheet stays and the key stays");
                keyClick(Qt.Key_Return);
                tryVerify(() => byName("Notes") === undefined, 2000, "Enter forgets");
                main.undo();
                tryVerify(() => byName("Notes") !== undefined);
                keyClick(Qt.Key_Backtab, Qt.ShiftModifier);
                tryVerify(() => field.activeFocus, 2000, "Shift+Tab goes back to the field");
                keyClick(Qt.Key_Tab);
                tryVerify(() => key.activeFocus);
                keyClick(Qt.Key_Escape);
                tryVerify(() => field.activeFocus && main.asking, 2000, "Escape goes back to the field");

                // the same in the lid of the results
                main.showAll();
                const lid2 = findChild(main, "keepResults");
                tryVerify(() => main.showsResults && lid2.visible && lid2.enabled);
                lid2.forceActiveFocus(Qt.TabFocusReason);
                tryVerify(() => lid2.activeFocus);
                const open = main.drawer;
                keyClick(Qt.Key_Space);
                tryVerify(() => byName("Notes") === undefined, 2000, "Space forgets from the lid");
                compare(main.drawer, open, "Space did not open a drawer");
                keyClick(Qt.Key_Space);
                tryVerify(() => byName("Notes") !== undefined);

                console.log("Kept passed");
                wait(400);
                Qt.quit();
            }
        }
    }
}
