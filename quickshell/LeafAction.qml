// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// One of the equal actions at the foot of the details panel: a sign over a word.
import QtQuick
import QtQuick.Templates as T
import Lithic
import "Singletons"

T.AbstractButton {
    id: root
    property string glyph: ""
    property bool danger: false
    // where it stands in the joined group; its outer corners are the full ones
    property bool first: true
    property bool last: true
    readonly property color ink: !hovered && !down && !visualFocus ? Lithic.fg2 : danger ? Lithic.jasper : Lithic.fg

    implicitHeight: 52
    hoverEnabled: true
    focusPolicy: Qt.TabFocus
    opacity: enabled ? 1 : Lithic.style.alpha.disabled
    Accessible.role: Accessible.Button
    Accessible.name: text
    Keys.onReturnPressed: click()
    Keys.onEnterPressed: click()
    HoverHandler { cursorShape: Qt.PointingHandCursor }

    property real held: down ? 1 : 0
    Behavior on held { NumberAnimation { duration: Lithic.duration(Lithic.style.motion.press) } }

    background: Item {
        FocusRing {
            x: -outset
            y: -outset
            width: parent.width + outset * 2
            height: parent.height + outset * 2
            keyboardFocusVisible: root.visualFocus
            part: "card"
        }
        CutRect {
            id: plate
            readonly property real full: Lithic.partCorner("card", width, height)
            readonly property real inner: Math.min(full, Lithic.partCorner("swatch", width, height))
            anchors.fill: parent
            part: "card"
            cutTopLeft: root.first ? full : inner + (full - inner) * root.held
            cutBottomLeft: cutTopLeft
            cutTopRight: root.last ? full : inner + (full - inner) * root.held
            cutBottomRight: cutTopRight
            fill: Lithic.mix(Tone.card, Lithic.fg, root.down ? 0.16 : root.hovered ? 0.11 : 0.055)
            pressSource: root
            pressInk: root.ink
            Behavior on fill { ColorAnimation { duration: Tone.quick } }
        }
    }
    contentItem: Item {
        Column {
            anchors.centerIn: parent
            spacing: 3
            Glyph {
                anchors.horizontalCenter: parent.horizontalCenter
                name: root.glyph
                size: 19
                ink: root.ink
                y: root.hovered ? -1 : 0
                scale: root.down ? 0.88 : 1
                Behavior on scale { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutBack } }
            }
            Label {
                anchors.horizontalCenter: parent.horizontalCenter
                text: root.text
                typeRole: "caption"
                ink: root.ink
            }
        }
    }
}
