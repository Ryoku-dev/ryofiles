// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by disk.sh.
import QtQuick
import QtTest
import Quickshell
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 1000
        implicitHeight: 700
        MainWindow {
            id: main
            anchors.fill: parent
        }

        TestCase {
            when: main.usingBackend
            function test_disk() {
                const home = Quickshell.env("HOME");
                // from the older file
                verify(!Config.homeOverview && Config.drawerShare === 0.62 && Config.sortKey === "size");
                compare(Config.layout.detailColumns, "name,size");
                compare(Config.pinnedPlaces.join(), home + "/B");

                for (const folder of ["/A", "/B", "/A", "/B"]) {
                    main.navigate(home + folder);
                    tryCompare(main, "currentPath", home + folder);
                    wait(700);
                }
                // faster than the disk, and the window closes at once
                const item = Kept.add("search", "First", { query: "one", filters: {}, place: null });
                verify(item !== null);
                for (const name of ["Second", "Third", "Last"]) Kept.change(item.id, { name: name });
                for (const key of ["type", "modified", "name", "owner"]) Config.layout.sortKey = key;
                console.log("Disk passed");
                main.appWindow.close();
                Qt.quit();
            }
        }
    }
}
