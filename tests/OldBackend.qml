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
            when: main.usingBackend && main.files.length >= 3

            // It knows its number but not pause: the button goes after the first try, with no word about it.
            function test_cannot_pause() {
                if (Quickshell.env("STAYS_OLD") !== "pause") return;
                verify(Backend.canPause);
                let answered = false;
                const id = Backend.operation("copy", { path: main.currentPath + "/big.bin", target: main.currentPath + "/sub" }, () => answered = true);
                Backend.pause(id);
                tryVerify(() => !Backend.canPause, 8000, "it learns that nothing can be paused");
                tryVerify(() => answered, 8000);
                verify(!Backend.outdated);
                compare(main.notice, "");
                compare(main.noticeIsError, false);
                console.log("OldBackend passed");
                Qt.quit();
            }

            // The program on the disk is the old one, so starting it again changes nothing.
            function test_older_for_good() {
                if (Quickshell.env("STAYS_OLD") !== "1") return;
                verify(!Backend.canPause, "an older number has no pause");
                tryVerify(() => Backend.outdated, 8000, "the number tells it before anything fails");
                let words = "";
                Backend.readText(main.currentPath + "/alpha.txt", 0, () => {}, error => words = error);
                tryVerify(() => words !== "");
                compare(words, Backend.outdatedText, "a request it does not know says why");
                main.setNotice("", false);
                const bar = findChild(main, "searchBar");
                compare(bar.notice, Backend.outdatedText, "and the bar goes on saying it");
                verify(bar.noticeIsError);
                compare(main.shownFiles.length, 4, "the files still list");
                console.log("OldBackend passed");
                Qt.quit();
            }

            function test_old_backend() {
                if (Quickshell.env("STAYS_OLD") !== "") return;
                let answer = null;
                let sizes = null;
                Backend.peekFolder(main.currentPath + "/sub", result => answer = result);
                // asked while the old one goes, answered by the new one
                Backend.stat([main.currentPath + "/alpha.txt"], stats => sizes = stats);
                tryVerify(() => answer !== null && answer.count === 1, 8000, "the question is asked again");
                tryVerify(() => sizes !== null && sizes[0].size === 5);
                compare(main.notice, "");
                compare(main.shownFiles.length, 4);
                console.log("OldBackend passed");
                Qt.quit();
            }
        }
    }
}
