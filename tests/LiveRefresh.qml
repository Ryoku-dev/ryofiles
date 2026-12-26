// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by live-refresh.sh.
import QtQuick
import QtTest
import Quickshell
import Quickshell.Io
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 900
        implicitHeight: 650
        MainWindow {
            id: main
            anchors.fill: parent
        }

        Process {
            id: writer
            command: ["sh", "-c", "printf 'changed longer content' > \"$1\"", "sh", ""]
            property string target: ""
            property bool exited: false
            running: false
            onExited: writer.exited = true
        }

        TestCase {
            when: main.usingBackend && main.files.length >= 2
            property var viewMenu

            function names() {
                return main.files.map(file => file.name);
            }

            function runOperation(cmd, fields) {
                let ok = false;
                Backend.operation(cmd, fields, (success, code, message) => {
                    ok = success;
                    if (!success) console.warn("test operation failed", cmd, code, message);
                });
                tryVerify(() => ok);
            }

            function test_live_refresh() {
                const root = main.currentPath;
                const sub = root + "/sub";
                tryVerify(() => main.watchedPath === root);
                wait(250);

                // 1. A file created outside the app appears without Refresh.
                main.pickFile(root + "/alpha.txt", Qt.NoModifier);
                tryCompare(main, "selectedPath", root + "/alpha.txt");
                const beforeListing = main.lastListingId;
                runOperation("createFile", { path: root, name: "external.txt" });
                tryVerify(() => main.lastListingId > beforeListing && names().includes("external.txt"));
                compare(main.selectedPath, root + "/alpha.txt");

                // 2. A rename and a delete also arrive live.
                runOperation("rename", { path: root + "/beta.txt", name: "renamed.txt" });
                tryVerify(() => names().includes("renamed.txt") && !names().includes("beta.txt"));
                runOperation("trash", { path: root + "/external.txt" });
                tryVerify(() => !names().includes("external.txt"));

                // 3. Editing a selected file refreshes its metadata and preview.
                const beforeRefresh = main.previewRefresh;
                const beforeSize = main.selectedStats ? main.selectedStats.size : -1;
                writer.command = ["sh", "-c", "printf 'changed longer content' > \"$1\"", "sh",
                    root + "/alpha.txt"];
                writer.exited = false;
                writer.running = true;
                tryVerify(() => writer.exited);
                tryVerify(() => main.selectedStats && main.selectedStats.size > beforeSize);
                verify(main.previewRefresh > beforeRefresh);
                compare(main.selectedPath, root + "/alpha.txt");
                // and a picture that another program writes over gets its new face.
                const face = () => findChild(main.activeListing.itemAtIndex(main.shownFiles.findIndex(file => file.name === "picture.png")), "filePreview").previewFile;
                wait(900);
                tryVerify(() => face() !== "");
                const first = face();
                writer.command = ["cp", Quickshell.env("OTHER"), root + "/picture.png"];
                writer.exited = false;
                writer.running = true;
                tryVerify(() => writer.exited && face() !== "" && face() !== first);

                // 4. The watch follows navigation to a subfolder.
                main.navigate(sub);
                tryCompare(main, "currentPath", sub);
                tryVerify(() => main.watchedPath === sub);
                wait(250);
                const subListing = main.lastListingId;
                runOperation("createFile", { path: sub, name: "inside-new.txt" });
                tryVerify(() => main.lastListingId > subListing && names().includes("inside-new.txt"));
                // A change in the old folder no longer refreshes this view.
                const subAfter = main.lastListingId;
                runOperation("createFile", { path: root, name: "old-folder.txt" });
                wait(350);
                compare(main.lastListingId, subAfter);
                verify(!names().includes("old-folder.txt"));

                // What came in after the folder was read and before its watch was there
                // shows too, without another change.
                main.watchUnsupported = true;
                main.navigate(root);
                tryCompare(main, "currentPath", root);
                runOperation("createFile", { path: root, name: "between.txt" });
                verify(!names().includes("between.txt"));
                main.watchUnsupported = false;
                main.syncWatch();
                tryVerify(() => names().includes("between.txt"));
                main.navigate(sub);
                tryCompare(main, "currentPath", sub);

                // 5. Search results refresh when the watched folder changes.
                main.navigate(root);
                tryCompare(main, "currentPath", root);
                tryVerify(() => main.watchedPath === root);
                main.runSearch("alpha", main.searchFilters, false);
                tryVerify(() => main.searchActive && !main.searchPending
                    && main.searchResults.length === 1);
                runOperation("createFile", { path: root, name: "alpha-extra.txt" });
                tryVerify(() => main.searchActive && !main.searchPending
                    && main.searchResults.length === 2);
                verify(main.searchResults.some(file => file.name === "alpha-extra.txt"));

                // 6. Trash is not watched.
                main.clearSearch();
                main.navigate("trash:");
                tryCompare(main, "currentPath", "trash:");
                tryVerify(() => main.watchedPath === "");

                // 7. A folder that is taken away while it is open gives way to the
                // nearest one above it, and Back does not lead into it again.
                main.navigate(sub);
                tryCompare(main, "currentPath", sub);
                runOperation("createFolder", { path: sub, name: "deep" });
                main.navigate(sub + "/deep");
                tryVerify(() => main.currentPath === sub + "/deep" && main.watchedPath === main.currentPath);
                wait(250);
                runOperation("trash", { path: sub + "/deep" });
                tryCompare(main, "currentPath", sub, 5000);
                compare(main.history.slice(-2).join(), "trash:," + sub);
                // and with what it lies in
                runOperation("createFolder", { path: sub, name: "deep" });
                main.navigate(sub + "/deep");
                tryVerify(() => main.currentPath === sub + "/deep");
                runOperation("trash", { path: sub });
                main.refreshListing();
                tryCompare(main, "currentPath", root, 5000);
                tryVerify(() => names().includes("alpha.txt"));
                verify(main.notice.includes("deep") && !main.noticeIsError, main.notice);
                compare(main.pathSteps[main.pathSteps.length - 1].path, root);
                compare(main.history[main.historyIndex], root);
                // a place that was typed wrong leaves the open one alone
                main.navigate(root + "/nothing/here");
                tryVerify(() => main.noticeIsError);
                compare(main.currentPath, root);
                compare(main.history[main.historyIndex], root);

                console.log("LiveRefresh passed");
                Qt.quit();
            }
        }
    }
}
