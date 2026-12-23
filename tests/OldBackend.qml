// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by old-backend.sh.
import QtQuick
import QtTest
import Quickshell
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 900
        implicitHeight: 650
        MainWindow {
            id: main
            anchors.fill: parent
        }

        TestCase {
            when: main.usingBackend && main.files.length === 3

            // The program on the disk is the old one, so starting it again changes nothing.
            function test_older_for_good() {
                if (!Quickshell.env("STAYS_OLD")) return;
                tryVerify(() => Backend.outdated, 8000, "the number tells it before anything fails");
                let words = "";
                Backend.readText(main.currentPath + "/alpha.txt", 0, () => {}, error => words = error);
                tryVerify(() => words !== "");
                compare(words, Backend.outdatedText, "a request it does not know says why");
                main.setNotice("", false);
                const bar = findChild(main, "searchBar");
                compare(bar.notice, Backend.outdatedText, "and the bar goes on saying it");
                verify(bar.noticeIsError);
                compare(main.shownFiles.length, 3, "the files still list");
                console.log("OldBackend passed");
                Qt.quit();
            }

            function test_old_backend() {
                if (Quickshell.env("STAYS_OLD")) return;
                let answer = null;
                let sizes = null;
                Backend.peekFolder(main.currentPath + "/sub", result => answer = result);
                // asked while the old one goes, answered by the new one
                Backend.stat([main.currentPath + "/alpha.txt"], stats => sizes = stats);
                tryVerify(() => answer !== null && answer.count === 1, 8000, "the question is asked again");
                tryVerify(() => sizes !== null && sizes[0].size === 5);
                compare(main.notice, "");
                compare(main.shownFiles.length, 3);
                console.log("OldBackend passed");
                Qt.quit();
            }
        }
    }
}
