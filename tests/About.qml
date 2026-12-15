// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import QtQuick
import QtTest
import Quickshell
import Lithic
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 480
        implicitHeight: 560
        MainWindow {
            id: main
            anchors.fill: parent
        }
        TestCase {
            when: main.files.length === 2
            function test_about() {
                const state = Quickshell.env("LICENSE_STATE");
                const button = findChild(main, "menuButton");
                const popup = findChild(main, "viewMenu");
                const menu = findChild(main, "viewMenuItems");
                const about = findChild(main, "aboutDialog");
                const toggle = findChild(about, "viewLicense");
                const view = findChild(about, "licenseViewport");
                const body = findChild(about, "licenseText");
                Lithic.reduceMotion = state === "missing";
                main.chooseLayout(0);
                main.pickFile(main.currentPath + "/one", Qt.NoModifier);
                const selected = main.selectedPaths;
                mouseClick(button);
                tryCompare(popup, "opened", true);
                keyClick(Qt.Key_End);
                verify(menu.items[menu.focusedIndex].about);
                keyClick(Qt.Key_Return);
                tryCompare(about, "opened", true);
                compare(about.repository, "https://github.com/clem612/ryofiles");
                verify(main.actionsBlocked);
                verify(findChild(about, "aboutVersion").text.includes(Config.version));
                verify(findChild(about, "sourceCode").visible);
                verify(about.y + about.height <= main.height);
                keyClick(Qt.Key_N, Qt.ControlModifier | Qt.ShiftModifier);
                verify(!findChild(main, "createDialog").visible);

                mouseClick(toggle);
                tryCompare(view, "visible", true);
                verify(about.y + about.height <= main.height);
                compare(body.textFormat, Text.PlainText);
                if (state === "present") {
                    tryVerify(() => body.text.includes("GNU GENERAL PUBLIC LICENSE"));
                    verify(body.text.includes("why-not-lgpl.html"));
                    keyClick(Qt.Key_End);
                    tryVerify(() => view.atYEnd && view.contentY > 0);
                    keyClick(Qt.Key_Home);
                    tryVerify(() => view.atYBeginning);
                    keyClick(Qt.Key_PageDown);
                    tryVerify(() => view.contentY > 0);
                } else {
                    tryCompare(body, "text", "The local license file could not be read.");
                }
                mouseClick(toggle);
                tryCompare(about, "reading", false);
                keyClick(Qt.Key_Escape);
                tryCompare(about, "visible", false);
                tryCompare(button, "activeFocus", true);
                // Reopen with a pointer and check that closing in the reader
                // resets the next visit, including the scroll position.
                mouseClick(button);
                tryCompare(popup, "opened", true);
                // The menu scrolls when it has more rows than fit; bring About into view.
                menu.focusItem(menu.items.length - 1, false);
                mouseClick(menu, menu.width / 2, menu.height - menu.bottomPadding - Tone.menuItem / 2);
                tryCompare(about, "opened", true);
                verify(!about.reading);
                mouseClick(toggle);
                tryVerify(() => view.visible && view.atYBeginning);
                mouseClick(findChild(about, "closeAbout"));
                tryCompare(about, "visible", false);
                verify(!about.reading);
                verify(!main.actionsBlocked);
                compare(main.selectedPaths, selected);
                console.log("About passed", state);
            }
        }
    }
}
