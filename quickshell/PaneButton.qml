// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A word to press. The one that matters most is in the accent, the others lie
// quietly on the card.
import QtQuick
import QtQuick.Templates as T
import Lithic
import "Singletons"

T.AbstractButton {
    id: root
    property bool main: false
    property int tall: 32
    // a sign before the word, and whether it is filled in
    property string sign: ""
    property bool signFilled: false

    implicitHeight: tall
    implicitWidth: inside.implicitWidth + 26
    hoverEnabled: true
    focusPolicy: Qt.TabFocus
    Accessible.role: Accessible.Button
    Accessible.name: text
    Keys.onReturnPressed: click()
    Keys.onEnterPressed: click()
    HoverHandler { cursorShape: Qt.PointingHandCursor }
    scale: down && !Tone.engraved ? 0.95 : 1
    Behavior on scale { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutBack } }

    background: CutRect {
        id: plate
        readonly property color rest: root.main ? Tone.main : Tone.raised
        readonly property real corner: Lithic.partCorner("button", width, height)
        // a press deepens the cut
        property real held: root.down && Tone.engraved ? 2 : 0
        Behavior on held { NumberAnimation { duration: Tone.quick } }
        design: Lithic.style.shape === "round" ? "native" : ""
        cut: corner + held
        fill: root.hovered || root.down ? Lithic.mix(rest, root.main ? Lithic.white : Lithic.fg, 0.1) : rest
        Behavior on fill { ColorAnimation { duration: Tone.quick } }
        FocusRing {
            anchors.fill: parent
            anchors.margins: -outset
            keyboardFocusVisible: root.visualFocus
            part: "button"
        }
    }
    contentItem: Item {
        Row {
            id: inside
            anchors.centerIn: parent
            spacing: 7
            Sign {
                id: mark
                visible: root.sign !== ""
                anchors.verticalCenter: parent.verticalCenter
                name: root.sign
                size: 16
                filled: root.signFilled
                ink: root.signFilled ? Tone.accent : root.main ? Tone.accentInk : Lithic.fg2
                // it is filled in with a small pop
                SequentialAnimation on scale {
                    id: pop
                    running: false
                    NumberAnimation { to: 1.4; duration: Tone.quick; easing.type: Easing.OutCubic }
                    NumberAnimation { to: 1; duration: Tone.move; easing.type: Easing.OutBack; easing.overshoot: 2.5 }
                }
                Connections { target: root; function onSignFilledChanged() { if (root.signFilled) pop.restart(); } }
            }
            Label {
                id: word
                anchors.verticalCenter: parent.verticalCenter
                text: root.text
                typeRole: "detail"
                font.pixelSize: 13
                font.weight: root.main ? Font.DemiBold : Font.Normal
                ink: root.main ? Tone.accentInk : Lithic.fg
            }
        }
    }
}
