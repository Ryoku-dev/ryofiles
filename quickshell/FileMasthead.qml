// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The Hub masthead binds to its page registry, so this one keeps only the
// sheet drawing and takes its number and place from the file pane. Outside
// the engraved style the sheet is gone and a plain title bar stands here.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

Item {
    id: root

    property string number: "00"
    property string place: I18n.tr("Files")
    property string title: ""
    property string gloss: "一覧"
    property string fact: ""
    property int endRoom: FrameMetrics.mastheadEndRoom

    implicitHeight: Tone.engraved ? 34 : Tone.topBarHeight

    Item {
        id: words
        visible: Tone.engraved
        y: 8
        width: root.width
        height: 14
    }

    Row {
        visible: Tone.engraved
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
        visible: Tone.engraved && root.fact !== ""
        anchors.right: parent.right
        anchors.rightMargin: root.endRoom
        anchors.verticalCenter: words.verticalCenter
        text: root.fact
        typeRole: "monoSm"
        inkRole: "fg2"
        font.letterSpacing: 1.2
    }

    // the plain bar over the page, as the Hub's TopBar draws it
    Label {
        visible: !Tone.engraved
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.rightMargin: root.endRoom
        anchors.verticalCenter: parent.verticalCenter
        text: root.title
        typeRole: "section"
        maximumLineCount: 1
        elide: Text.ElideRight
        clip: true
    }

    // The ruler stops at endRoom so the fact label keeps room at the
    // reading end.
    HeadingTicks {
        visible: Tone.engraved
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.rightMargin: root.endRoom
        anchors.bottom: parent.bottom
        anchors.bottomMargin: 2
        height: implicitHeight
    }
}
