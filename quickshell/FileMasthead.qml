// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The Hub masthead binds to its page registry, so this one keeps only the
// sheet drawing and takes its number and place from the file pane.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

Item {
    id: root

    property string number: "00"
    property string place: I18n.tr("Files")
    property string gloss: "一覧"
    property string fact: ""
    property int endRoom: FrameMetrics.mastheadEndRoom

    implicitHeight: 34

    Item {
        id: words
        y: 8
        width: root.width
        height: 14
    }

    Row {
        anchors.left: parent.left
        anchors.leftMargin: I18n.rtl ? root.endRoom : 0
        anchors.verticalCenter: words.verticalCenter
        spacing: 10

        Label {
            anchors.verticalCenter: parent.verticalCenter
            text: "§ " + root.number
            typeRole: "monoSm"
            ink: Tone.accent
            font.letterSpacing: 0.8
        }
        Label {
            anchors.verticalCenter: parent.verticalCenter
            text: root.place
            typeRole: "monoSm"
            inkRole: "fg2"
            font.capitalization: Font.AllUppercase
            font.letterSpacing: 1.4
        }
        Label {
            visible: UiPreferences.showJapaneseGloss && root.gloss !== ""
            anchors.verticalCenter: parent.verticalCenter
            text: root.gloss
            typeRole: "caption"
            font.pixelSize: 11
            font.letterSpacing: 1
            inkRole: "fg3"
        }
    }

    Label {
        anchors.right: parent.right
        anchors.rightMargin: root.endRoom
        anchors.verticalCenter: words.verticalCenter
        text: root.fact
        typeRole: "monoSm"
        inkRole: "fg2"
        font.letterSpacing: 1.2
        visible: root.fact !== ""
    }

    // The ruler stops at endRoom so the fact label keeps room at the
    // reading end.
    HeadingTicks {
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.rightMargin: root.endRoom
        anchors.bottom: parent.bottom
        anchors.bottomMargin: 2
        height: implicitHeight
    }
}
