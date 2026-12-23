// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by names.sh.
import QtQuick
import QtTest
import Quickshell
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 1280
        implicitHeight: 800
        MainWindow {
            id: main
            anchors.fill: parent
        }

        TestCase {
            when: main.usingBackend && main.shownFiles.length === 5

            property var pane
            readonly property string home: Quickshell.env("HOME")
            function here() { return main.shownFiles.map(file => file.name).join(); }
            function chosen() { return main.selectedPaths.map(path => path.split("/").pop()).join(); }
            function next() { return pane.rows.map(row => row.next).join(); }
            function part(name) { return findChild(pane, name); }
            function write(text) { for (const sign of text) keyClick(sign); }
            function choose(names) { main.selectedPaths = main.shownFiles.filter(file => names.includes(file.name)).map(file => file.path); wait(60); }
            function settle(names) { tryVerify(() => here() === names, 5000, names + " is " + here() + " " + main.notice); wait(300); }

            function test_names() {
                pane = findChild(main, "renamePane");
                const asks = findChild(main, "operationDialog"), menu = findChild(main, "fileMenu"), says = part("nameSays"), go = part("renameButton");
                main.Window.window.requestActivate();
                tryCompare(main.Window.window, "active", true);
                wait(400);
                compare(here(), "IMG_1.jpg,IMG_2.jpg,IMG_10.jpg,Trip.old,notes.txt");

                // 1. One file asks for its name as ever, several open the drawer.
                choose(["IMG_1.jpg"]);
                keyClick(Qt.Key_F2);
                tryVerify(() => asks.visible);
                keyClick(Qt.Key_Escape);
                tryVerify(() => !asks.visible);
                choose(["IMG_1.jpg", "IMG_2.jpg", "IMG_10.jpg"]);
                keyClick(Qt.Key_F2);
                tryVerify(() => pane.shown && pane.opacity === 1 && pane.typing);
                compare(next(), "IMG_1.jpg,IMG_2.jpg,IMG_10.jpg");
                verify(!go.enabled && !part("nameStart").visible);

                // 2. The first word typed takes the place of the old names, and is
                // counted in the order the files are shown.
                write("Lisbon");
                compare(next(), "Lisbon 1.jpg,Lisbon 2.jpg,Lisbon 3.jpg");
                verify(go.enabled && part("nameStart").visible);
                part("nameStart").value = 9;
                compare(next(), "Lisbon 09.jpg,Lisbon 10.jpg,Lisbon 11.jpg");
                part("nameStart").value = 1;
                compare(here(), "IMG_1.jpg,IMG_2.jpg,IMG_10.jpg,Trip.old,notes.txt");

                // 3. What cannot be is said, and the button waits.
                part("namePattern").text = "{name}";
                part("nameFind").text = "img_1";
                part("nameInto").text = "notes";
                compare(next(), "notes.jpg,IMG_2.jpg,notes0.jpg");
                choose(["IMG_1.jpg", "notes.txt"]);
                part("nameExact").click();
                part("nameFind").text = "^(IMG_1|notes)$";
                part("nameInto").text = "IMG_2";
                compare(next(), "IMG_2.jpg,IMG_2.txt");
                verify(!go.enabled && says.text !== "");
                keyClick(Qt.Key_Return);
                compare(main.drawer, "names");
                part("nameFind").text = "(";
                verify(part("nameFind").errorText !== "" && !go.enabled);

                // 4. The day a file was changed, and a folder keeps its dot.
                choose(["Trip.old", "IMG_1.jpg"]);
                part("nameFind").text = "";
                part("namePattern").text = "{name}";
                part("namePattern").forceActiveFocus();
                part("namePattern").cursorPosition = 0;
                mouseClick(part("namePart-{date}"));
                compare(part("namePattern").text, "{date}{name}");
                tryVerify(() => pane.rows[0].next === "2026-05-01IMG_1.jpg", 5000, next());
                part("namePattern").text = "{name}";
                part("nameLetters").currentIndex = 2;
                compare(next(), "IMG_1.jpg,TRIP.OLD");

                // 5. Enter does it. A name one of them gives up is free for the
                // next, what lies on the shelf keeps up, and the new ones are chosen.
                Config.setShelf([home + "/A/IMG_1.jpg", home + "/A/IMG_2.jpg"]);
                choose(["IMG_1.jpg", "IMG_2.jpg", "IMG_10.jpg"]);
                part("nameLetters").currentIndex = 0;
                part("namePattern").text = "IMG_{n}";
                part("nameStart").value = 2;
                compare(next(), "IMG_2.jpg,IMG_3.jpg,IMG_4.jpg");
                part("namePattern").forceActiveFocus();
                keyClick(Qt.Key_Return);
                settle("IMG_2.jpg,IMG_3.jpg,IMG_4.jpg,Trip.old,notes.txt");
                compare(main.drawer, "");
                compare(chosen(), "IMG_2.jpg,IMG_3.jpg,IMG_4.jpg");
                compare(Config.shelf.map(path => path.split("/").pop()).join(), "IMG_2.jpg,IMG_3.jpg");
                verify(main.notice !== "" && main.noticeUndo);

                // 6. One Undo takes all of them back, and Redo does it again.
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                settle("IMG_1.jpg,IMG_2.jpg,IMG_10.jpg,Trip.old,notes.txt");
                compare(Config.shelf.map(path => path.split("/").pop()).join(), "IMG_1.jpg,IMG_2.jpg");
                compare(chosen(), "IMG_1.jpg,IMG_2.jpg,IMG_10.jpg");
                keyClick(Qt.Key_Z, Qt.ControlModifier | Qt.ShiftModifier);
                settle("IMG_2.jpg,IMG_3.jpg,IMG_4.jpg,Trip.old,notes.txt");

                // 7. Escape leaves without a change, and so does another folder.
                keyClick(Qt.Key_F2);
                tryVerify(() => pane.typing);
                write("Never");
                keyClick(Qt.Key_Escape);
                tryVerify(() => main.drawer === "" && !pane.visible);
                verify(!asks.visible && main.selectedPaths.length === 3);
                keyClick(Qt.Key_F2);
                tryVerify(() => pane.typing);
                compare(part("namePattern").text, "{name}");
                main.navigate(home + "/A/Trip.old");
                tryVerify(() => main.drawer === "" && !pane.visible);
                main.navigate(home + "/A");
                settle("IMG_2.jpg,IMG_3.jpg,IMG_4.jpg,Trip.old,notes.txt");

                // 8. From the second folder: it gives its place, gets it back, and
                // has the new names chosen.
                const beside = findChild(main, "besidePane");
                keyClick(Qt.Key_F3);
                beside.go(home + "/B");
                tryVerify(() => beside.opacity === 1 && beside.rows.length === 2);
                beside.forceActiveFocus();
                beside.chooseAll();
                wait(60);
                main.showContextMenu(beside.chosen[0], beside, 60, 200, true);
                tryVerify(() => menu.visible);
                main.startOperation("rename", beside.chosen[0]);
                tryVerify(() => pane.typing);
                compare(next(), "x.txt,y.txt");
                part("nameFind").text = "x";
                part("nameInto").text = "z";
                compare(go.text, "Rename 1 item");
                mouseClick(go);
                tryVerify(() => main.drawer === "beside" && beside.rows.map(file => file.name).join() === "y.txt,z.txt", 5000, main.notice);
                tryVerify(() => beside.chosen.join() === home + "/B/z.txt");
                verify(main.atBeside);

                console.info("Names passed");
                Qt.quit();
            }
        }
    }
}
