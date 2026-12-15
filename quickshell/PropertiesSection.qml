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
        // Lithic draws the card by its hairline; the round styles have no stroke, so tone it
        fill: Tone.engraved ? "transparent" : Tone.card
        strokeWidth: 1
        strokeColor: Tone.cardStroke
    }

    Label {
        anchors.left: parent.left
        anchors.leftMargin: LithicTokens.space.s4
        anchors.top: parent.top
        anchors.topMargin: LithicTokens.space.s1
        text: card.section ? I18n.tr(card.section.title) : ""
        typeRole: Tone.engraved ? "proof" : "group"
        inkRole: Tone.engraved ? "fg3" : "fg2"
        font.family: Tone.engraved ? Lithic.font.mono : token.family
        font.letterSpacing: Tone.engraved ? 2 : 0
    }

    Label {
        visible: Tone.engraved
        anchors.right: parent.right
        anchors.rightMargin: LithicTokens.space.s4
        anchors.top: parent.top
        anchors.topMargin: 2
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
        visible: Tone.engraved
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
                id: key
                anchors.left: parent.left
                anchors.verticalCenter: parent.verticalCenter
                text: I18n.tr(entry.label)
                typeRole: "row"
                inkRole: "fg3"
            }

            // A row is one line tall, so a long path keeps both ends and loses its middle
            Label {
                objectName: "propertyValue"
                anchors.left: key.right
                anchors.leftMargin: LithicTokens.space.s3
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                horizontalAlignment: Text.AlignRight
                text: card.host ? card.host.display(entry) : ""
                typeRole: "row"
                inkRole: "fg2"
                font.family: entry.kind === "mono" ? Lithic.font.mono : Lithic.font.sans
                elide: Text.ElideMiddle
                maximumLineCount: 1
            }

            Rectangle {
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.bottom: parent.bottom
                visible: Tone.engraved
                height: 1
                color: Tone.line
                opacity: 0.5
            }
        }
    }
}
