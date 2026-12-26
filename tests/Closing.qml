// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by closing.sh. No TestCase: it
// waits in a loop of its own, and the window is closed from outside of one.
import QtQuick
import Quickshell
import Quickshell.Io
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 1280
        implicitHeight: 800
        MainWindow {
            id: main
            anchors.fill: parent
        }
        Process {
            id: tool
            function run(args) {
                tool.command = [Quickshell.shellDir + "/../backend/ryofiles-backend", "ask"].concat(args);
                tool.environment = { RYOKU_ASK_CONTEXT: JSON.stringify({ data: { folder: main.currentPath, window: Backend.windowToken, draws: true } }) };
                tool.running = true;
            }
        }
        Timer {
            property int step: 0
            readonly property string first: main.shownFiles.length === 3000 ? main.shownFiles[0].name[0] : ""
            // until, and then
            readonly property var steps: [
                [() => first === "f" && main.usingBackend, () => main.ask()],
                [() => main.notice.startsWith("Oni Helper is too old for this."), () => tool.run(["call", "files_rename", '{"pattern":"n {nnnn}"}'])],
                [() => main.planView && !tool.running, () => tool.run(["apply", main.planView.id])],
                [() => main.canUndo && first === "n" && !tool.running, () => main.undo()],
                [() => main.canRedo && first === "f", () => {
                    main.redo();
                    console.log("Closing passed");
                    Backend.quit();
                }]
            ]
            interval: 100; repeat: true; running: step < steps.length
            onTriggered: if (steps[step][0]()) steps[step++][1]()
        }
    }
}
