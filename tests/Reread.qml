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

            function test_reread() {
                const root = main.currentPath;
                reads();
                closeBar();
                main.navigate(root + "/held");
                tryCompare(main, "currentPath", root + "/held", 5000);
                wait(700);
                compare(reads(), "held", "a pressed folder is the only one read");

                const first = main.activeTabId;
                main.newTab(root);
                tryCompare(main, "currentPath", root);
                wait(700);
                reads();
                closeBar();
                main.selectTab(first);
                wait(2500);
                compare(main.currentPath, root + "/held");
                compare(reads(), "held", "a tab switch reads its own folder once");

                closeBar();
                wait(1000);
                compare(reads(), "held", "left alone, the folder is read again");
                console.log("Reread passed");
                Qt.quit();
            }
        }
    }
}
