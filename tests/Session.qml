// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by session.sh.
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

            function test_session() {
                const phase = Quickshell.env("SESSION_PHASE");
                const home = Quickshell.env("HOME");
                const docs = home + "/Documents";
                const projects = home + "/Projects";

                if (phase === "closed") {
                    // The restore launch closed its window on tab 2 after
                    // going back, so the close-time save is what this reads.
                    compare(main.tabs.length, 2);
                    compare(main.activeTabId, 2);
                    tryCompare(main, "currentPath", docs);
                    main.goForward();
                    tryCompare(main, "currentPath", projects);
                    console.log("Session closed passed");
                    Qt.quit();
                    return;
                }

                if (phase === "restore") {
                    // 1. Both tabs come back in the saved order, tab 1 active.
                    compare(main.tabs.length, 2);
                    compare(main.tabs.map(tab => tab.id).join(","), "2,1");
                    compare(main.activeTabId, 1);
                    tryCompare(main, "currentPath", docs);
                    // 2. The active tab keeps its history, search and selection.
                    compare(main.history.join(","), [home, docs].join(","));
                    compare(main.historyIndex, 1);
                    verify(main.searchBarOpen);
                    compare(main.searchText, "needle");
                    tryVerify(() => main.searchActive && !main.searchPending
                        && main.searchResults.length === 1
                        && main.searchResults[0].name === "needle.txt");
                    tryCompare(main, "selectedPath", docs + "/needle.txt");
                    // 3. The other tab keeps its folder, selection and history.
                    main.selectTab(2);
                    tryCompare(main, "currentPath", projects);
                    tryCompare(main, "selectedPath", projects + "/alpha.txt");
                    compare(main.history.join(","), [docs, projects].join(","));
                    compare(main.historyIndex, 1);
                    main.goBack();
                    tryCompare(main, "currentPath", docs);
                    compare(main.historyIndex, 0);
                    console.log("Session restore passed");
                    // Closing the window is the save path real sessions use.
                    main.Window.window.close();
                    wait(100);
                    Qt.quit();
                    return;
                }

                // Cold boot: no saved session, so the app opens home.
                compare(main.currentPath, home);
                compare(main.tabs.length, 1);
                compare(main.activeTabId, 1);
                // Build the state the restore phase checks: a searched and
                // selected tab 1 on Documents, tab 2 on Projects, reordered.
                main.navigate(docs);
                tryCompare(main, "currentPath", docs);
                main.openSearchBar();
                main.searchText = "needle";
                main.commitSearch();
                tryVerify(() => main.searchActive && !main.searchPending
                    && main.searchResults.length === 1
                    && main.searchResults[0].name === "needle.txt");
                main.pickFile(docs + "/needle.txt", Qt.NoModifier);
                tryCompare(main, "selectedPath", docs + "/needle.txt");
                main.newTab(docs);
                tryCompare(main, "activeTabId", 2);
                main.navigate(projects);
                tryCompare(main, "currentPath", projects);
                main.pickFile(projects + "/alpha.txt", Qt.NoModifier);
                tryCompare(main, "selectedPath", projects + "/alpha.txt");
                main.moveTab(2, 0);
                compare(main.tabs.map(tab => tab.id).join(","), "2,1");
                main.selectTab(1);
                tryCompare(main, "currentPath", docs);
                main.saveSession();
                console.log("Session cold passed");
                Qt.quit();
            }
        }
    }
}
