// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The two faint layers that show selection and hover on a file item. QML only
// needs to give it geometry and the two states; the colours live here so both
// views draw the same wash.
import QtQuick
import Lithic
import "Singletons"

Item {
    id: wash

    property bool selected: false
    property bool hovered: false
    // the part whose corner the wash takes: a list row or a grid tile
    property string part: "row"
    // the pointer that presses the item: outside Lithic a press shows a layer, and a ripple
    // where the style has one
    property Item pressSource: null
    readonly property bool held: !Tone.engraved && pressSource !== null && pressSource.down

    CutRect {
        anchors.fill: parent
        part: wash.part
        fill: wash.selected
            ? (wash.hovered && !wash.held ? Tone.selectionHoverWash : Tone.selectionWash)
            : "transparent"
        strokeColor: accentRing ? Tone.accent : "transparent"
        strokeWidth: accentRing ? 2 : 0
        readonly property bool accentRing: wash.part === "tile" && Tone.ringedTiles
        opacity: wash.selected ? 1 : 0
        Behavior on opacity { NumberAnimation { duration: Tone.quick } }
    }

    CutRect {
        anchors.fill: parent
        part: wash.part
        fill: !wash.held ? Tone.hoverWash
            : Lithic.alpha(wash.selected ? Tone.rowOnInk : Tone.rowInk, Lithic.style.alpha.pressRow)
        opacity: (!wash.selected && wash.hovered) || wash.held ? 1 : 0
        pressSource: wash.pressSource
        pressInk: wash.selected ? Tone.rowOnInk : Tone.rowInk
        Behavior on opacity { NumberAnimation { duration: Tone.quick } }
    }
}
