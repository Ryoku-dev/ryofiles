// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The new Ryotunes toggle glyph: a pane frame whose left column fills while the
// rail is open. Drawn as geometry so the fill can morph, like SidebarPlaque.
import QtQuick
import Lithic
import "Singletons"

Item {
    id: frame

    property real open: 0
    property color ink: Lithic.fg2

    readonly property real unit: Math.min(width, height) / 24
    readonly property real inset: unit * 2
    readonly property real span: width - inset * 2
    readonly property real column: span * 0.34

    Behavior on open { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutCubic } }
    Behavior on ink { ColorAnimation { duration: Tone.quick } }

    Rectangle {
        x: frame.inset
        y: frame.inset
        width: frame.span
        height: frame.span
        radius: frame.unit * 3
        color: "transparent"
        border.width: Math.max(1, frame.unit * 1.5)
        border.color: frame.ink
    }

    Rectangle {
        x: frame.inset
        y: frame.inset
        width: frame.column
        height: frame.span
        radius: frame.unit * 3
        color: frame.ink
        opacity: Math.max(0, Math.min(1, frame.open))
    }

    Rectangle {
        x: frame.inset + frame.column
        y: frame.unit * 4
        width: Math.max(1, frame.unit * 1.5)
        height: frame.span - frame.unit * 4
        color: frame.ink
    }
}
