// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The test runner installs this entry point only in its temporary checkout.
// The parts of the window that must follow the chosen style.
import QtQuick
import QtTest
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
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
            when: main.files.length > 0

            // every item under the window that is on screen
            function shown(item, out) {
                if (!item.visible) return out;
                out.push(item);
                for (const child of item.children) shown(child, out);
                return out;
            }

            function count(type) {
                return shown(main, []).filter(item => String(item).startsWith(type + "_QMLTYPE")).length;
            }

            function test_gate() {
                const design = Quickshell.env("LITHIC_DESIGN");
                compare(Tone.engraved, design === "lithic", "engraved flag");
                // the files lie on a tone of their own, never on the sidebar's
                const light = ink => 0.3 * ink.r + 0.6 * ink.g + 0.1 * ink.b;
                verify(Math.abs(light(Tone.pane) - light(Tone.side)) > 0.025, "files and sidebar share a tone in " + design + ": " + Tone.side + " " + Tone.pane);
                // the window itself carries none of the settings pages' ornaments, in any style
                for (const type of ["RegSheet", "HeadingTicks", "FolderBarcode"])
                    compare(count(type), 0, type + " shown in " + design);

                // a chosen file wears the list's selection role outside Lithic, not the accent tint
                main.chooseLayout(Config.listLayout);
                wait(100);
                main.pickFile(main.currentPath + "/a", Qt.NoModifier);
                const chosen = shown(main, []).filter(item => String(item).startsWith("StateWash_QMLTYPE") && item.selected);
                compare(chosen.length, 1, "one selected file in " + design);
                const expected = Tone.engraved ? Lithic.mix(Tone.pane, Tone.accent, 0.26) : Lithic.paint("rowOn", Lithic.style);
                tryVerify(() => Qt.colorEqual(chosen[0].children[0].fill, expected), 2000, "selection role in " + design);

                // outside Lithic a held file shows the style's press layer; Lithic keeps its own
                const pointer = chosen[0].pressSource;
                mousePress(pointer, 4, 4, Qt.LeftButton);
                compare(chosen[0].held, !Tone.engraved, "press layer in " + design);
                mouseRelease(pointer, 4, 4, Qt.LeftButton);
                compare(chosen[0].held, false, "press layer after release in " + design);

                // a long Location stays inside its row, and Close is the library's button
                main.openProperties([main.currentPath + "/folder/" + Quickshell.env("RYOFILES_DEEP") + "/report"]);
                const sheet = () => shown(main.Window.window.contentItem, []);
                const values = () => sheet().filter(item => item.objectName === "propertyValue");
                tryVerify(() => values().length > 0, 5000, "properties rows in " + design);
                for (const value of values())
                    verify(value.x >= 0 && value.x + value.width <= value.parent.width + 0.5, "property value inside its row in " + design);
                verify(values().some(value => value.truncated), "long location elided in " + design);
                const close = sheet().find(item => String(item).startsWith("Plaque") && item.text === "Close");
                verify(close && String(close).startsWith("Plaque"), "Close is a Plaque in " + design);
                mouseClick(close);
                tryVerify(() => values().length === 0, 3000, "properties closed in " + design);

                // read from right to left, nothing in the frame runs into its neighbour
                I18n.configLang = "ar";
                tryVerify(() => main.LayoutMirroring.enabled, 1000, "mirrored");
                const at = name => {
                    const item = shown(main, []).find(one => one.objectName === name);
                    verify(item, name + " shown in " + design);
                    return { start: item.mapToItem(main, 0, 0).x, end: item.mapToItem(main, item.width, 0).x };
                };
                tryVerify(() => at("viewTools").end <= at("folderCount").start && at("folderCount").end <= at("folderName").start,
                    2000, "folder name beside the tools in " + design);
                tryVerify(() => at("searchField").end - at("searchField").start > 150, 2000, "room to type in " + design);
                I18n.configLang = "en";
                console.log("Style gate passed " + design);
            }
        }
    }
}
