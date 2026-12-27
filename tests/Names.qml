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

        Case {
            when: main.usingBackend && main.shownFiles.length === 5

            property var pane
            readonly property string home: Quickshell.env("HOME")
            function here() { return main.shownFiles.map(file => file.name).join(); }
            function chosen() { return main.selectedPaths.map(path => path.split("/").pop()).join(); }
            function shelf() { return Config.shelf.map(path => path.split("/").pop()).join(); }
            function next() { return pane.rows.map(row => row.next).join(); }
            function part(name) { return findChild(pane, name); }
            function write(text) { for (const sign of text) keyClick(sign); }
            function choose(names) { main.selectedPaths = main.shownFiles.filter(file => names.includes(file.name)).map(file => file.path); wait(60); }
            // It waits for the thing itself: a busy computer may take longer than any few seconds.
            function until(check, what) { tryVerify(check, 60000, what); }
            function settle(names) { until(() => here() === names, names + " is " + here() + " " + main.notice); wait(300); }
            function step(name) { console.info("Names: " + name); }

            function test_names() {
                pane = findChild(main, "renamePane");
                const asks = findChild(main, "operationDialog"), menu = findChild(main, "fileMenu"), says = part("nameSays"), go = part("renameButton");
                main.Window.window.requestActivate();
                until(() => main.Window.window.active, "the window is not active");
                wait(400);
                compare(here(), "IMG_1.jpg,IMG_2.jpg,IMG_10.jpg,Trip.old,notes.txt");

                step("1");
                // 1. One file asks for its name as ever, several open the drawer.
                choose(["IMG_1.jpg"]);
                keyClick(Qt.Key_F2);
                until(() => asks.visible);
                keyClick(Qt.Key_Escape);
                until(() => !asks.visible);
                choose(["IMG_1.jpg", "IMG_2.jpg", "IMG_10.jpg"]);
                keyClick(Qt.Key_F2);
                until(() => pane.shown && pane.opacity === 1 && pane.typing && next());
                compare(next(), "IMG_1.jpg,IMG_2.jpg,IMG_10.jpg");
                verify(!go.enabled && !part("nameStart").visible);

                step("2");
                // 2. The first word typed takes the place of the old names, and is
                // counted in the order the files are shown.
                write("Lisbon");
                compare(next(), "Lisbon 1.jpg,Lisbon 2.jpg,Lisbon 3.jpg");
                verify(go.enabled && part("nameStart").visible);
                part("nameStart").value = 9;
                compare(next(), "Lisbon 09.jpg,Lisbon 10.jpg,Lisbon 11.jpg");
                part("nameStart").value = 1;
                compare(here(), "IMG_1.jpg,IMG_2.jpg,IMG_10.jpg,Trip.old,notes.txt");

                step("3");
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

                step("4");
                // 4. The day a file was changed, and a folder keeps its dot.
                choose(["Trip.old", "IMG_1.jpg"]);
                part("nameFind").text = "";
                part("namePattern").text = "{name}";
                part("namePattern").forceActiveFocus();
                part("namePattern").cursorPosition = 0;
                mouseClick(part("namePart-{date}"));
                compare(part("namePattern").text, "{date}{name}");
                until(() => pane.rows[0].next === "2026-05-01IMG_1.jpg", next());
                part("namePattern").text = "{name}";
                part("nameLetters").currentIndex = 2;
                compare(next(), "IMG_1.jpg,TRIP.OLD");

                step("5");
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
                until(() => main.drawer === "", "the drawer stays");
                until(() => chosen() === "IMG_2.jpg,IMG_3.jpg,IMG_4.jpg", "chosen: " + chosen());
                until(() => shelf() === "IMG_2.jpg,IMG_3.jpg", "shelf: " + shelf());
                until(() => main.notice !== "" && main.noticeUndo, "no Undo: " + main.notice);

                step("6");
                // 6. One Undo takes all of them back, and Redo does it again.
                keyClick(Qt.Key_Z, Qt.ControlModifier);
                settle("IMG_1.jpg,IMG_2.jpg,IMG_10.jpg,Trip.old,notes.txt");
                until(() => shelf() === "IMG_1.jpg,IMG_2.jpg", "shelf: " + shelf());
                until(() => chosen() === "IMG_1.jpg,IMG_2.jpg,IMG_10.jpg", "chosen: " + chosen());
                keyClick(Qt.Key_Z, Qt.ControlModifier | Qt.ShiftModifier);
                settle("IMG_2.jpg,IMG_3.jpg,IMG_4.jpg,Trip.old,notes.txt");

                step("7");
                // 7. Escape leaves without a change, and so does another folder.
                keyClick(Qt.Key_F2);
                until(() => pane.typing);
                write("Never");
                keyClick(Qt.Key_Escape);
                until(() => main.drawer === "" && !pane.visible);
                verify(!asks.visible && main.selectedPaths.length === 3);
                keyClick(Qt.Key_F2);
                until(() => pane.typing);
                compare(part("namePattern").text, "{name}");
                main.navigate(home + "/A/Trip.old");
                until(() => main.drawer === "" && !pane.visible);
                main.navigate(home + "/A");
                settle("IMG_2.jpg,IMG_3.jpg,IMG_4.jpg,Trip.old,notes.txt");

                step("8");
                // 8. From the second folder: it gives its place, gets it back, and
                // has the new names chosen.
                const beside = findChild(main, "besidePane");
                keyClick(Qt.Key_F3);
                beside.go(home + "/B");
                until(() => beside.opacity === 1 && beside.rows.length === 2);
                beside.forceActiveFocus();
                beside.chooseAll();
                wait(60);
                main.showContextMenu(beside.chosen[0], beside, 60, 200, true);
                until(() => menu.visible);
                main.startOperation("rename", beside.chosen[0]);
                until(() => pane.typing && next()); // the rows are laid out a moment later
                compare(next(), "x.txt,y.txt");
                part("nameFind").text = "x";
                part("nameInto").text = "z";
                compare(go.text, "Rename 1 item");
                mouseClick(go);
                until(() => main.drawer === "beside" && beside.rows.map(file => file.name).join() === "y.txt,z.txt", main.notice);
                until(() => beside.chosen.join() === home + "/B/z.txt");
                verify(main.atBeside);

                console.info("Names passed");
                Qt.quit();
            }
        }
    }
}
