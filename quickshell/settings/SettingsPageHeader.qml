// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Page head matching Hub's PageHeader: large sentence title, optional actions,
// lead, live stateLine, note, spec strip (facts) and vertical kanji gloss.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../Singletons"

Item {
    id: root

    property string title: ""
    property string lead: ""
    property string stateLine: ""
    property string note: ""
    property string gloss: ""
    property string categoryGloss: "設"
    property var facts: []
    default property alias actions: actionRow.data

    readonly property bool glossed: Tone.engraved && UiPreferences.showJapaneseGloss
        && root.gloss !== "" && root.width >= 600
    readonly property real sideWidth: root.glossed ? 36 : 0

    implicitHeight: Math.max(words.implicitHeight, root.glossed ? tategaki.y + tategaki.implicitHeight : 0) + 26
    height: implicitHeight

    Column {
        id: words
        anchors.left: parent.left
        width: root.sideWidth > 0 ? Math.max(0, root.width - root.sideWidth - 28) : root.width

        Item {
            width: words.width
            height: Math.max(titleLabel.implicitHeight, actionRow.height)

            Label {
                id: titleLabel
                width: Math.min(implicitWidth, Math.max(0, parent.width - actionRow.width - 12))
                anchors.verticalCenter: parent.verticalCenter
                text: root.title
                typeRole: "sentence"
                font.pixelSize: Tone.engraved ? 32 : Lithic.typeStyle("sentence").pixelSize
                lineHeight: Tone.engraved ? 40 : Lithic.typeStyle("sentence").lineHeight
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }

            Row {
                id: actionRow
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                spacing: 6
            }
        }

        Label {
            width: root.sideWidth > 0 ? parent.width : Math.min(parent.width, 720)
            visible: root.lead.length > 0
            topPadding: 4
            text: root.lead
            typeRole: "body"
            inkRole: "fg2"
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }

        Label {
            width: root.sideWidth > 0 ? parent.width : Math.min(parent.width, 720)
            visible: root.stateLine.length > 0
            topPadding: 6
            text: root.stateLine
            typeRole: "detail"
            inkRole: "fg"
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }

        Row {
            visible: root.note.length > 0
            topPadding: 8
            spacing: 6

            Glyph {
                name: "info"
                size: 14
                ink: Lithic.fg3
                y: 2
            }
            Label {
                width: Math.min(implicitWidth, Math.max(0, words.width - 20))
                text: root.note
                typeRole: "caption"
                inkRole: "fg3"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
        }

        Flow {
            visible: root.facts.length > 0 && Tone.engraved
            width: parent.width
            topPadding: 16
            spacing: 18

            Repeater {
                model: root.facts
                delegate: Row {
                    required property var modelData
                    spacing: 6
                    Label {
                        text: modelData.label
                        typeRole: "monoSm"
                        inkRole: "fg3"
                        font.capitalization: Font.AllUppercase
                        font.letterSpacing: 1.2
                    }
                    Label {
                        text: modelData.value
                        typeRole: "monoSm"
                        ink: modelData.lit ? Tone.accent : Lithic.fg
                    }
                }
            }
        }
    }

    Column {
        id: tategaki
        visible: root.glossed
        x: root.width - root.sideWidth + 2
        y: 4
        width: 22
        spacing: 4

        Rectangle {
            anchors.horizontalCenter: parent.horizontalCenter
            width: 1
            height: 18
            color: Tone.accent
        }
        Repeater {
            model: Array.from(root.gloss)
            delegate: Label {
                required property string modelData
                anchors.horizontalCenter: parent.horizontalCenter
                text: modelData
                typeRole: "title"
                font.pixelSize: 20
                lineHeight: 22
                inkRole: "fg2"
            }
        }
        Rectangle {
            visible: root.categoryGloss !== "" && root.categoryGloss !== root.gloss
            anchors.horizontalCenter: parent.horizontalCenter
            width: 3
            height: 3
            color: Lithic.fg3
        }
        Repeater {
            model: root.categoryGloss !== root.gloss ? Array.from(root.categoryGloss) : []
            delegate: Label {
                required property string modelData
                anchors.horizontalCenter: parent.horizontalCenter
                text: modelData
                typeRole: "caption"
                font.pixelSize: 11
                inkRole: "fg3"
            }
        }
    }
}
