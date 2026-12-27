// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by wallpaper.sh.
import QtQuick
import QtTest
import Quickshell
import Lithic
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 1100
        implicitHeight: 700
        MainWindow {
            id: main
            anchors.fill: parent
        }

        TestCase {
            when: main.usingBackend && main.files.length > 0

            function test_wallpaper() {
                Lithic.reduceMotion = true;
                const at = Quickshell.env("HOME"), menu = findChild(main, "fileMenu"), beside = findChild(main, "besidePane");
                const offered = (path, there) => {
                    main.showContextMenu(path, main, 300, 200, there);
                    return menu.items.findIndex(item => item.action === "wallpaper");
                };
                tryVerify(() => Backend.setsWallpaper);

                // only what the desktop shows, and only one of it
                for (const name of ["notes.txt", "drawing.svg", "folder.jpg"]) compare(offered(at + "/A/" + name), -1, name);
                compare(offered(""), -1);
                main.selectedPaths = [at + "/A/sea.jpg", at + "/A/refused  one.PNG"];
                compare(offered(at + "/A/sea.jpg"), -1, "two pictures");
                main.selectedPaths = [];
                Backend.setsWallpaper = false;
                compare(offered(at + "/A/sea.jpg"), -1, "a desktop without it");
                Backend.setsWallpaper = true;

                // it is told, and so is what went wrong; there is nothing to undo
                menu.trigger(offered(at + "/A/sea.jpg"));
                tryCompare(main, "notice", "sea.jpg is the wallpaper now");
                verify(!main.noticeIsError && !main.noticeUndo && !main.canUndo && !menu.visible);
                menu.trigger(offered(at + "/A/refused  one.PNG"));
                tryCompare(main, "notice", "Could not set the wallpaper");
                verify(main.noticeIsError);

                menu.trigger(offered(at + "/A/words.png"));
                tryCompare(main, "notice", "This picture is damaged, so the wallpaper stays");

                // from the second folder
                main.openBeside(at + "/B");
                tryVerify(() => beside.find(at + "/B/hill.webp"));
                menu.trigger(offered(at + "/B/hill.webp", true));
                tryCompare(main, "notice", "hill.webp is the wallpaper now");
                console.log("Wallpaper passed");
                Qt.quit();
            }
        }
    }
}
