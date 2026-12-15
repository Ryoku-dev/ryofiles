// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Keycap chord renderer matching Ryoku's ChordField and keys-hint cap vocabulary.
// Supports single chords ("Ctrl+Shift+Z") and alternatives ("F5 / Ctrl+R").
import QtQuick
import Lithic
import "../Singletons"

Row {
    id: root

    property string keys: ""
    readonly property var combos: {
        const raw = String(root.keys || "").trim();
        if (!raw) return [];
        return raw.split(/\s+\/\s+/).map(part =>
            part.split("+").map(k => k.trim()).filter(k => k.length > 0)
        ).filter(parts => parts.length > 0);
    }

    spacing: 6
    layoutDirection: Qt.LeftToRight

    Repeater {
        model: root.combos
        delegate: Row {
            id: comboRow
            required property var modelData
            required property int index
            spacing: 4
            anchors.verticalCenter: parent ? parent.verticalCenter : undefined

            Label {
                visible: comboRow.index > 0
                anchors.verticalCenter: parent.verticalCenter
                text: "/"
                typeRole: "monoSm"
                inkRole: "fg3"
                leftPadding: 2
                rightPadding: 2
            }

            Repeater {
                model: comboRow.modelData
                delegate: Row {
                    id: capPair
                    required property string modelData
                    required property int index
                    spacing: 4
                    anchors.verticalCenter: parent.verticalCenter

                    Label {
                        visible: capPair.index > 0
                        anchors.verticalCenter: parent.verticalCenter
                        text: "+"
                        typeRole: "caption"
                        inkRole: "fg3"
                    }

                    CutRect {
                        id: cap
                        anchors.verticalCenter: parent.verticalCenter
                        implicitHeight: 24
                        implicitWidth: Math.max(24, capText.implicitWidth + 14)
                        width: implicitWidth
                        height: implicitHeight
                        cut: Tone.engraved ? 2 : LithicTokens.cut.small
                        fill: Tone.engraved ? "transparent" : Lithic.stone1
                        strokeWidth: 1
                        strokeColor: Tone.guide

                        Label {
                            id: capText
                            anchors.centerIn: parent
                            text: capPair.modelData
                            typeRole: "monoSm"
                            inkRole: "fg"
                        }
                    }
                }
            }
        }
    }
}
