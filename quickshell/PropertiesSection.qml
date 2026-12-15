// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// One hairline card in the properties sheet: a labelled group of read-only
// rows with the value parked on the right.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

Item {
    id: card

    property var section: null
    property var host: null

    readonly property int rowH: 24
    implicitHeight: 30 + (card.section ? card.section.rows.length : 0) * rowH + 4

    CutRect {
        anchors.fill: parent
        cut: Tone.cardCut
        fill: "transparent"
        strokeWidth: 1
        strokeColor: Tone.cardStroke
    }

    Label {
        anchors.left: parent.left
        anchors.leftMargin: LithicTokens.space.s4
        anchors.top: parent.top
        anchors.topMargin: LithicTokens.space.s1
        text: card.section ? I18n.tr(card.section.title) : ""
        typeRole: Tone.engraved ? "proof" : "label"
        inkRole: "fg3"
        font.family: Tone.engraved ? Lithic.font.mono : Lithic.font.sans
        font.letterSpacing: Tone.engraved ? 2 : 0
    }

    Label {
        anchors.right: parent.right
        anchors.rightMargin: LithicTokens.space.s4
        anchors.top: parent.top
        anchors.topMargin: 2
        visible: Tone.engraved
        text: card.section ? card.section.gloss : ""
        typeRole: "body"
        inkRole: "fg3"
    }

    Rectangle {
        anchors.left: parent.left
        anchors.leftMargin: LithicTokens.space.s4
        anchors.right: parent.right
        anchors.rightMargin: LithicTokens.space.s4
        anchors.top: parent.top
        anchors.topMargin: 28
        height: 1
        color: Tone.line
    }

    Repeater {
        model: card.section ? card.section.rows : []

        Item {
            readonly property var entry: modelData
            anchors.left: parent.left
            anchors.leftMargin: LithicTokens.space.s4
            anchors.right: parent.right
            anchors.rightMargin: LithicTokens.space.s4
            height: card.rowH
            y: 30 + index * card.rowH

            Label {
                anchors.left: parent.left
                anchors.verticalCenter: parent.verticalCenter
                text: I18n.tr(entry.label)
                typeRole: "row"
                inkRole: "fg3"
            }

            Label {
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                text: card.host ? card.host.display(entry) : ""
                typeRole: "row"
                inkRole: "fg2"
                font.family: entry.kind === "mono" ? Lithic.font.mono : Lithic.font.sans
                elide: Text.ElideNone
                wrapMode: Text.Wrap
            }

            Rectangle {
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.bottom: parent.bottom
                height: 1
                color: Tone.line
                opacity: 0.5
            }
        }
    }
}
