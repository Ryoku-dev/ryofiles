// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by places.sh.
import QtQuick
import QtTest
import Quickshell
import Lithic
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 1000
        implicitHeight: 660
        MainWindow {
            id: main
            anchors.fill: parent
        }

        TestCase {
            when: main.usingBackend && main.files.length > 0

            function test_places() {
                Lithic.reduceMotion = true;
                const root = Quickshell.env("HOME"), kind = Quickshell.env("CASE");
                const [downloads, pictures, documents, videos] = Quickshell.env("PLACES").split("\n");
                const real = { download: downloads, image: pictures, description: documents, movie: videos };
                const name = path => path.slice(path.lastIndexOf("/") + 1);
                const there = Object.values(real).filter(path => kind !== "gone" || path !== downloads);
                const home = findChild(main, "home"), sidebar = findChild(main, "ryofilesSidebar"), old = findChild(main, "home-old");

                // 1. Home tells of the folders that are there, and of downloads only
                // when it looked.
                tryVerify(() => main.overview && home.disk !== null && home.disk.total > 0);
                // asked anew: whichever answer comes first, no other disk is ever told of
                const told = [], tell = () => { if (home.disk) told.push(home.disk.total); };
                home.diskChanged.connect(tell);
                home.disk = home.old = null;
                home.unseen = false;
                home.refresh();
                tryVerify(() => home.disk !== null && (home.old !== null || home.unseen));
                home.diskChanged.disconnect(tell);
                compare([...new Set(told)], [Number(Quickshell.env("SIZE"))], "the space is that of the disk Home is on");
                tryVerify(() => there.every(path => home.kept.some(place => place.path === path)));
                compare(new Set(home.kept.map(place => place.path)).size, home.kept.length);
                if (kind === "gone") {
                    tryVerify(() => home.unseen);
                    verify(!old.visible && home.old === null, "nothing is said of a folder that is not there");
                } else {
                    tryVerify(() => home.old !== null && home.old.count === 1);
                    verify(old.visible);
                    compare(home.old.largest[0].path, downloads + "/old.txt");
                }
                tryVerify(() => home.last.path === pictures);
                const parts = there.filter(path => path.startsWith(root + "/"));
                tryVerify(() => home.parts.length === parts.length);
                compare(home.parts.map(part => part.name).sort(), parts.map(name).sort());

                // 2. The side bar opens them.
                for (const glyph in real) {
                    if (there.indexOf(real[glyph]) < 0) continue;
                    const place = sidebar.places.find(place => place.glyph === glyph);
                    mouseClick(findChild(sidebar, "place-" + place.path));
                    tryCompare(main, "currentPath", real[glyph]);
                    tryVerify(() => main.shownFiles.length === 2);
                    verify(sidebar.isOpen(place));
                    compare(main.notice, "");
                }
                if (kind === "plain") compare(sidebar.places.map(place => place.path), ["~", "", "~/Downloads", "~/Pictures", "~/Documents", "~/Videos"]);

                // one that was pinned while the side bar led elsewhere is there once
                if (kind !== "plain") Config.pinPlace(documents);
                compare(sidebar.pins.length, 0);

                // 3. The search bar knows them by their own names and the English ones.
                for (const [said, path] of [[name(videos), videos], ["videos", videos], [name(pictures), pictures], ["Pictures", pictures]]) {
                    main.searchText = "new in " + said;
                    compare(main.asked.root, path);
                }
                main.searchText = "";
                console.log("Places passed");
                Qt.quit();
            }
        }
    }
}
