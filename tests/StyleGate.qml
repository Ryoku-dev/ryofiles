// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The test runner installs this entry point only in its temporary checkout.
// Lithic's sheet ornaments must show in Lithic and nowhere else.
import QtQuick
import QtTest
import Quickshell
import Lithic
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
                const ornaments = ["RegSheet", "HeadingTicks", "FileColophon", "FolderBarcode"];
                for (const type of ornaments) {
                    if (Tone.engraved)
                        verify(count(type) > 0, type + " missing in " + design);
                    else
                        compare(count(type), 0, type + " shown in " + design);
                }
                const section = shown(main, []).filter(item => typeof item.text === "string" && item.text.startsWith("§ "));
                compare(section.length > 0, Tone.engraved, "section number in " + design);

                // the sidebar's kanji, mono numerals and spaced capitals; the 力 seal is the brand
                const words = shown(main, []).filter(item => typeof item.text === "string" && item.text !== "" && item.font);
                const kanji = words.filter(item => item.text !== "力" && /[぀-ヿ㐀-鿿]/.test(item.text));
                compare(kanji.length > 0, Tone.engraved, "kanji in " + design);
                const numerals = words.filter(item => /^\d\d$/.test(item.text));
                compare(numerals.length > 0, Tone.engraved, "index numerals in " + design);
                const stamped = words.filter(item => item.font.letterSpacing > 0 || item.font.capitalization === Font.AllUppercase);
                compare(stamped.length > 0, Tone.engraved, "spaced capitals in " + design);

                // a chosen file wears the list's selection role outside Lithic, not the accent tint
                main.pickFile(main.currentPath + "/a", Qt.NoModifier);
                const chosen = shown(main, []).filter(item => String(item).startsWith("StateWash_QMLTYPE") && item.selected);
                compare(chosen.length, 1, "one selected file in " + design);
                const expected = Tone.engraved ? Lithic.alpha(Lithic.sel, 0.32) : Lithic.paint("rowOn", Lithic.style);
                verify(Qt.colorEqual(chosen[0].children[0].fill, expected), "selection role in " + design);

                // outside Lithic a held file shows the style's press layer; Lithic keeps its own
                const pointer = chosen[0].pressSource;
                mousePress(pointer, 4, 4, Qt.LeftButton);
                compare(chosen[0].held, !Tone.engraved, "press layer in " + design);
                mouseRelease(pointer, 4, 4, Qt.LeftButton);
                compare(chosen[0].held, false, "press layer after release in " + design);
                console.log("Style gate passed " + design);
            }
        }
    }
}
