// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by home.sh.
import QtQuick
import QtTest
import Quickshell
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

            function at(path) {
                main.navigate(path);
                tryCompare(main, "currentPath", path);
                tryVerify(() => !findChild(main, "stage").turning && main.shownFiles.length > 0);
            }

            function test_home() {
                const root = Quickshell.env("HOME");
                const home = findChild(main, "home");
                const stage = findChild(main, "stage");
                const look = findChild(main, "look");
                const pane = findChild(main, "previewPane");

                // 1. Home opens on the overview: the folders that are there, and no
                // word about those that are not.
                verify(main.overview && home.visible);
                tryVerify(() => home.kept.length === 2);
                compare(home.kept.map(place => place.name), ["Pictures", "Documents"]);
                tryVerify(() => home.disk !== null && home.disk.total > 0);
                compare(main.notice, "");

                // The outlines beside the pointer light up on Home too, in Lithic alone.
                const lights = item => (item.lit === true && item.points ? 1 : 0) + Array.from(item.children).reduce((sum, child) => sum + lights(child), 0);
                mouseMove(main, main.width / 2, main.height / 2);
                if (Tone.engraved) tryVerify(() => lights(home) > 1);
                else compare(lights(home), 0);

                // 2. The view switch goes from the overview to the files and back.
                tryVerify(() => findChild(main, "viewTools").opacity === 1 && home.risen === 1);
                mouseClick(findChild(main, "layout-grid"));
                tryVerify(() => !main.overview && !home.visible && stage.front.opacity === 1);
                tryVerify(() => findChild(main, "layout-overview") !== null);
                mouseClick(findChild(main, "layout-overview"));
                tryVerify(() => main.overview && home.visible && home.opacity === 1);
                verify(stage.front.opacity === 0, "no sheet lies under the overview");

                // 3. A folder opens out of its drawing, which keeps its place until then.
                tryVerify(() => home.folder(root + "/Pictures") !== null);
                const art = home.folder(root + "/Pictures");
                const before = home.x;
                mouseClick(art, art.width / 2, art.height * 0.8);
                compare(home.x, before);
                tryCompare(main, "currentPath", root + "/Pictures");
                tryVerify(() => !stage.turning && !home.visible && stage.front.opacity === 1);
                compare(stage.front.pose.w, stage.place.width);

                // 4. One click tells about a file and opens nothing. The panel comes in
                // and the files move, but a second click at the same place still means
                // the file of the first.
                const tile = stage.board.itemAtIndex(main.shownFiles.findIndex(file => file.name === "c.txt"));
                const spot = tile.mapToItem(main, tile.width / 2, tile.height / 2);
                mouseClick(main, spot.x, spot.y);
                tryVerify(() => pane.visible);
                verify(!look.open);
                wait(130);
                mouseClick(main, spot.x, spot.y);
                tryVerify(() => look.open);
                compare(look.entry.path, root + "/Pictures/c.txt");
                compare(main.selectedPaths, [root + "/Pictures/c.txt"]);
                keyClick(Qt.Key_Escape);
                tryVerify(() => !look.open);

                // 5. Home remembers where the reader was.
                main.navigate(root);
                tryVerify(() => main.overview && !stage.turning);
                tryCompare(home, "opacity", 1);
                tryVerify(() => home.last.path === root + "/Pictures" && home.last.file === root + "/Pictures/c.txt");

                // 6. In and out quickly, and nothing is left halfway.
                for (const path of [root + "/Pictures", root + "/Pictures/deep", root, root + "/Documents"]) {
                    main.navigate(path);
                    tryCompare(main, "currentPath", path);
                    wait(40);
                }
                tryVerify(() => !stage.turning && stage.front.opacity === 1 && !home.visible);
                compare(stage.front.pose.w, stage.place.width);
                compare(stage.back.opacity, 0);
                console.log("Home passed");
                Qt.quit();
            }
        }
    }
}
