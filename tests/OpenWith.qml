// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by open-with.sh.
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

        Case {
            id: tc
            when: main.usingBackend && main.files.length > 0
            property bool shotDone: false

            function test_open_with() {
                Lithic.reduceMotion = true;
                const at = Quickshell.env("HOME"), menu = findChild(main, "fileMenu"),
                    panel = findChild(main, "openWithMenu");
                const shown = path => {
                    main.showContextMenu(path, main, 300, 200);
                    return menu.items.findIndex(item => item.action === "openWith");
                };
                const row = () => menu.items.findIndex(item => item.action === "openWith");

                // a folder, Trash and several files offer nothing
                compare(shown(at + "/A/keep"), -1, "a folder");
                shown(at + "/A/note.txt");
                menu.atTrash = true;
                compare(row(), -1, "in Trash");
                menu.atTrash = false;
                main.selectedPaths = [at + "/A/note.txt", at + "/A/alone.txt"];
                compare(shown(at + "/A/note.txt"), -1, "two files");
                main.selectedPaths = [];

                // one file: the row stands under Open, with a panel of its own
                const note = shown(at + "/A/note.txt");
                verify(note > 0);
                compare(menu.items[note - 1].action, "open", "under Open");
                compare(menu.items[note].label, "Open With");
                verify(menu.items[note].submenu, "it has a chevron");
                compare(menu.panel(note), panel);
                tryVerify(() => panel.rows.length === 3, 5000, JSON.stringify(panel.rows));
                compare(panel.items.map(item => item.label).join(","), "First App,Second App,Bad App");
                compare(panel.items[0].icon, at + "/paint.png", "the usual one first, with its picture");
                compare(panel.items[1].icon, "");
                compare(panel.items[1].fallback, "open_in_new", "no picture, so a symbol");

                // the keyboard opens it to the right and closes it back
                menu.focusRow(note);
                keyClick(Qt.Key_Right);
                tryCompare(panel, "visible", true);
                compare(panel.focusedIndex, 0, "the first row has the keyboard");
                // OPEN_WITH_SHOT asks for the frame a person would see, which the
                // checks do not need
                const shot = Quickshell.env("OPEN_WITH_SHOT");
                if (shot !== "") {
                    tc.shotDone = false;
                    main.grabToImage(result => {
                        tc.shotDone = result.saveToFile(shot);
                    });
                    tryVerify(() => tc.shotDone, 5000, "the picture was written");
                }
                keyClick(Qt.Key_Left);
                tryCompare(panel, "visible", false);
                verify(menu.visible, "the menu it came from stays");
                menu.focusRow(note);
                keyClick(Qt.Key_Right);
                tryCompare(panel, "visible", true);
                keyClick(Qt.Key_Escape);
                tryCompare(panel, "visible", false);
                verify(menu.visible);

                // a click opens the file once, and the usual one is left alone
                panel.trigger(2);
                tryCompare(main, "notice", "This app could not be opened", 5000, main.notice);
                verify(main.noticeIsError);
                verify(!menu.visible && !panel.visible);
                compare(shown(at + "/A/note.txt"), note, "the menu came back for another try");
                tryVerify(() => panel.rows.length === 3);
                panel.focusRow(0);
                keyClick(Qt.Key_Return);
                tryVerify(() => !menu.visible && !panel.visible, 5000, menu.visible + " " + panel.visible);
                tryCompare(main, "notice", "", 5000, main.notice);

                // a file no app takes: the row is there, and no empty menu
                const alone = shown(at + "/A/alone.txt");
                verify(alone > 0);
                tryVerify(() => menu.items[alone].disabled && panel.rows.length === 0,
                    5000, JSON.stringify(panel.rows));
                menu.trigger(alone);
                verify(!panel.visible, "an empty panel is never shown");

                // a desktop entry is refused exactly as Open refuses it
                const desk = shown(at + "/A/entry.desktop");
                verify(desk > 0);
                tryVerify(() => menu.items[desk].disabled && panel.rows.length === 0);
                console.log("Open With passed");
                Qt.quit();
            }
        }
    }
}
