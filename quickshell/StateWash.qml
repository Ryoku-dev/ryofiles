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

    CutRect {
        anchors.fill: parent
        part: wash.part
        fill: wash.selected
            ? (wash.hovered ? Tone.selectionHoverWash : Tone.selectionWash)
            : "transparent"
        opacity: wash.selected ? 1 : 0
        Behavior on opacity { NumberAnimation { duration: Tone.quick } }
    }

    CutRect {
        anchors.fill: parent
        part: wash.part
        fill: Tone.hoverWash
        opacity: !wash.selected && wash.hovered ? 1 : 0
        Behavior on opacity { NumberAnimation { duration: Tone.quick } }
    }
}
