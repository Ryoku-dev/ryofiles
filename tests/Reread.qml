// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by reread.sh.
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
        FileView {
            id: asked
            path: Quickshell.shellDir + "/../backend/asked"
            blockLoading: true
        }

        Case {
            when: main.usingBackend && main.files.length === 2

            // the folders asked for since the last call
            property int seen: 0
            function reads() {
                asked.reload();
                asked.waitForJob();
                const all = asked.text().trim().split("\n");
                const news = all.slice(seen);
                seen = all.length;
                return news.map(path => path.slice(path.lastIndexOf("/") + 1)).join();
            }

            function closeBar() {
                main.openSearchBar(false);
                tryCompare(main, "searchBarOpen", true);
                wait(100);
                main.clearSearch();
            }

            function search() {
                main.openSearchBar(false);
                main.searchText = "one";
                main.commitSearch();
                tryCompare(main, "searchActive", true);
                tryCompare(main, "searchPending", false);
                wait(300);
            }

            // no watch: the folder may have changed, so the closed bar owes a read
            function unwatched() {
                tryVerify(() => main.watchedPath === main.currentPath);
                wait(300);
                main.watchedPath = "";
                Backend.unwatchDir();
            }

            function names() {
                return main.files.map(file => file.name).sort().join();
            }

            function test_reread() {
                const root = main.currentPath;
                tryVerify(() => main.watchedPath === root);
                wait(500);
                reads();

                search();
                main.setNotice("Search failed", true);
                main.clearSearch();
                wait(1500);
                compare(reads(), "", "nothing changed in a watched folder: nothing is read");
                compare(main.notice, "", "the error of a search goes with it");

                search();
                main.runOperation("createFile", { path: root, name: "made.txt" });
                tryVerify(() => reads() === "" && main.files.length === 2);
                wait(800);
                main.clearSearch();
                wait(1500);
                compare(names(), "held,made.txt,one.txt", "a file made during the search is there");

                // the watcher has spoken, its read not yet begun
                search();
                reads();
                main.runOperation("createFile", { path: root, name: "late.txt" });
                tryVerify(() => main.liveRefreshPending);
                main.clearSearch();
                wait(1500);
                compare(names(), "held,late.txt,made.txt,one.txt", "a change told just before the close is there");

                // rename, undo, delete and paste behind the search
                search();
                main.runOperation("rename", { path: root + "/made.txt", name: "renamed.txt" });
                wait(800);
                main.runOperation("rename", { path: root + "/late.txt", name: "gone.txt" });
                wait(800);
                main.undo();
                wait(800);
                main.runOperation("trash", { path: root + "/late.txt" });
                wait(800);
                main.runOperation("copy", { path: root + "/held/two.txt", target: root });
                wait(800);
                main.clearSearch();
                wait(1500);
                compare(names(), "held,one.txt,renamed.txt,two.txt", "what Ryofiles did during the search shows");

                unwatched();
                reads();
                closeBar();
                wait(1500);
                compare(reads(), "Documents", "an unwatched folder is read once");

                unwatched();
                reads();
                closeBar();
                main.navigate(root + "/held");
                tryCompare(main, "currentPath", root + "/held", 5000);
                wait(700);
                compare(reads(), "held", "a pressed folder is the only one read");

                const first = main.activeTabId;
                main.newTab(root);
                tryCompare(main, "currentPath", root);
                unwatched();
                reads();
                closeBar();
                main.selectTab(first);
                wait(2500);
                compare(main.currentPath, root + "/held");
                compare(reads(), "held", "a tab switch reads its own folder once");
                console.log("Reread passed");
                Qt.quit();
            }
        }
    }
}
