// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by disk.sh.
import QtQuick
import QtTest
import Quickshell
import Quickshell.Io
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 1000
        implicitHeight: 700
        MainWindow {
            id: main
            anchors.fill: parent
        }

        FileView {
            id: onDisk
            path: Quickshell.env("XDG_CONFIG_HOME") + "/ryofiles/kept.json"
            blockAllReads: true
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
                // forgotten and taken back while the disk is still at it: it stays
                const back = Kept.add("search", "Back", { query: "two", filters: {}, place: null });
                wait(700);
                Kept.forget(back.id);
                Kept.putBack();
                for (let i = 0; i < 24; i++) {
                    verify(Kept.find(back.id), "what was taken back is there after " + i * 50 + " ms");
                    wait(50);
                }
                // a window that closes waits for the second write too, begun or not
                for (const ms of [0, 450]) {
                    Kept.forget(back.id);
                    Kept.putBack();
                    wait(ms);
                    Kept.settle();
                    onDisk.reload();
                    verify(onDisk.text().includes('"name":"Back"'), "the second write is through, " + ms);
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
