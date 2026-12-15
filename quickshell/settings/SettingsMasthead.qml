// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The sheet masthead in Lithic's engraved style (number, place, gloss, facts
// and tick ruler with reading-progress bar), and the Hub TopBar outside it.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../Singletons"
import ".."

Item {
    id: root

    property string number: "01"
    property string category: I18n.tr("Settings")
    property string title: ""
    property string gloss: ""
    property string pageGloss: ""
    property var facts: []
    property real progress: -1
    property bool scrolled: false
    property real endRoom: 48
    property real leadInset: 28

    implicitHeight: Tone.engraved ? 34 : Tone.topBarHeight

    Item {
        visible: Tone.engraved
        anchors.left: parent.left
        anchors.leftMargin: root.leadInset
        anchors.right: parent.right
        anchors.rightMargin: 10
        height: parent.height

        Item {
            id: words
            y: 8
            width: parent.width
            height: 14
        }

        Row {
            anchors.left: parent.left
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
                text: root.category + "  /  " + root.title
                typeRole: "monoSm"
                inkRole: "fg2"
                font.capitalization: Font.AllUppercase
                font.letterSpacing: 1.4
            }
            Label {
                visible: UiPreferences.showJapaneseGloss && root.pageGloss !== ""
                anchors.verticalCenter: parent.verticalCenter
                text: root.gloss ? root.gloss + "・" + root.pageGloss : root.pageGloss
                typeRole: "caption"
                font.pixelSize: 11
                font.letterSpacing: 1
                inkRole: "fg3"
            }
        }

        Row {
            anchors.right: parent.right
            anchors.rightMargin: root.endRoom
            anchors.verticalCenter: words.verticalCenter
            spacing: 12
            layoutDirection: Qt.LeftToRight

            Repeater {
                model: root.facts
                delegate: Row {
                    required property string modelData
                    required property int index
                    spacing: 12

                    Rectangle {
                        visible: index > 0
                        anchors.verticalCenter: parent.verticalCenter
                        width: 3
                        height: 3
                        color: Lithic.fg3
                    }
                    Label {
                        text: modelData
                        typeRole: "monoSm"
                        inkRole: index === root.facts.length - 1 ? "fg2" : "fg3"
                        font.letterSpacing: 1.2
                    }
                }
            }
        }

        HeadingTicks {
            id: ruler
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.rightMargin: root.endRoom
            anchors.bottom: parent.bottom
            anchors.bottomMargin: 2
            height: implicitHeight
        }

        Rectangle {
            visible: root.progress >= 0
            anchors.bottom: ruler.bottom
            x: ruler.x + Math.max(0, Math.min(1, root.progress)) * Math.max(0, ruler.width - width)
            width: 24
            height: 3
            color: Tone.accent
            Behavior on x {
                NumberAnimation { duration: Tone.quick; easing.type: Easing.OutCubic }
            }
        }
    }

    // Plain TopBar outside the engraved style: page title rises in once scrolled past PageHeader.
    Label {
        visible: !Tone.engraved && opacity > 0
        x: root.leadInset
        width: Math.max(0, root.width - x - root.endRoom - 10)
        anchors.verticalCenter: parent.verticalCenter
        anchors.verticalCenterOffset: root.scrolled ? 0 : 6
        opacity: root.scrolled ? 1 : 0
        text: root.title
        typeRole: "section"
        maximumLineCount: 1
        elide: Text.ElideRight
        ChiselNumberBehavior on opacity { duration: Lithic.style.motion.effects }
        ChiselNumberBehavior on anchors.verticalCenterOffset { duration: Lithic.style.motion.select }
    }
}
