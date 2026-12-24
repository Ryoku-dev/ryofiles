// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A box to tick, also half: for a file of which only a part is chosen.
import QtQuick
import QtQuick.Templates as T
import Lithic
import "Singletons"

T.AbstractButton {
    id: root
    // none, part or all
    property string ticked: "none"
    property color ink: Lithic.fg3
    implicitWidth: 30
    implicitHeight: 30
    hoverEnabled: true
    focusPolicy: Qt.TabFocus
    Accessible.role: Accessible.CheckBox
    Accessible.name: text
    Accessible.checked: ticked === "all"
    Keys.onReturnPressed: click()
    Keys.onEnterPressed: click()
    HoverHandler { cursorShape: Qt.PointingHandCursor }
    scale: down ? 0.9 : 1
    Behavior on scale { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutBack } }
    background: Item {
        CutRect {
            id: plate
            anchors.centerIn: parent
            width: 17
            height: 17
            // a small corner in the round designs, or it reads as a round button
            cut: Tone.engraved ? 5 : 2
            fill: root.ticked !== "none" ? Tone.main : root.hovered ? Lithic.alpha(root.ink, 0.16) : "transparent"
            strokeWidth: root.ticked === "none" ? 1.5 : 0
            strokeColor: root.ink
            Behavior on fill { ColorAnimation { duration: Tone.quick } }
        }
        FocusRing { anchors.fill: plate; anchors.margins: -outset; keyboardFocusVisible: root.visualFocus; part: "row" }
    }
    contentItem: Item {
        Glyph {
            anchors.centerIn: parent
            name: root.ticked === "part" ? "remove" : "check"
            size: 15
            font.weight: Font.Bold
            ink: Tone.accentInk
            scale: root.ticked === "none" ? 0 : 1
            Behavior on scale { NumberAnimation { duration: Tone.move; easing.type: Easing.OutBack; easing.overshoot: 2.2 } }
        }
    }
}
