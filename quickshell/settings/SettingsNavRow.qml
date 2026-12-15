// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Navigation line for Ryofiles Settings, matching Hub's NavRow language:
// numeral + leader + Japanese gloss in Lithic's engraved mode, and the
// design's own icon + label + accent bar in Material, Adwaita and Fluent.
import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "../Singletons"

T.AbstractButton {
    id: root

    property string glyph: ""
    property string numeral: ""
    property string gloss: ""
    property bool selected: false
    property bool wash: false
    property bool notch: false
    property string trailing: ""

    readonly property bool _engraved: Tone.engraved
    readonly property bool _lit: root.hovered || root.visualFocus
    readonly property color ink: root.selected ? Tone.selectInk
        : root._lit ? Lithic.fg
        : root._engraved ? Lithic.fg2 : Tone.navInk

    signal stepped(int direction)

    implicitHeight: root._engraved ? 34 : Tone.navRow
    hoverEnabled: true
    focusPolicy: Qt.TabFocus
    Accessible.role: Accessible.Button
    Accessible.name: root.text

    Keys.onUpPressed: root.stepped(-1)
    Keys.onDownPressed: root.stepped(1)
    Keys.onReturnPressed: root.clicked()
    Keys.onEnterPressed: root.clicked()

    background: Item {
        CutRect {
            anchors.fill: parent
            anchors.leftMargin: Tone.navEdge
            anchors.rightMargin: Tone.navEdge
            part: "nav"
            fill: Tone.select
            opacity: root.wash ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: Tone.quick } }
        }
        CutRect {
            anchors.fill: parent
            anchors.leftMargin: Tone.navEdge
            anchors.rightMargin: Tone.navEdge
            part: "nav"
            pressSource: root
            pressInk: root.selected ? Tone.selectInk : Lithic.fg
            fill: root.down ? Tone.press : Tone.hover
            opacity: root._lit || root.down ? 1 : 0
            Behavior on opacity {
                NumberAnimation {
                    duration: root._lit ? Tone.quick : Tone.quick * 2
                    easing.type: Easing.OutCubic
                }
            }
        }
        FocusRing {
            anchors.fill: parent
            anchors.leftMargin: Tone.navEdge
            anchors.rightMargin: Tone.navEdge
            keyboardFocusVisible: root.visualFocus
            part: "nav"
        }
        Rectangle {
            visible: Tone.navBar > 0
            anchors.left: parent.left
            anchors.leftMargin: Tone.navEdge
            anchors.verticalCenter: parent.verticalCenter
            width: Tone.navBar
            height: root.selected ? (root.down ? 10 : 16) : 0
            radius: width / 2
            color: Tone.accent
            Behavior on height { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
        }
    }

    contentItem: Item {
        id: body
        property real lean: root._engraved && root._lit && !root.selected ? 2 : 0
        Behavior on lean {
            NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic }
        }

        Glyph {
            id: mark
            visible: root.glyph !== "" && (!root._engraved || root.numeral === "")
            anchors.left: parent.left
            anchors.leftMargin: Tone.navEdge + Tone.navInset + (root._engraved ? body.lean : 0)
            anchors.verticalCenter: parent.verticalCenter
            name: root.glyph
            size: Tone.navGlyph
            ink: root._engraved ? (root.selected ? Tone.accent : root._lit ? Lithic.fg : Lithic.fg2) : root.ink
            font.variableAxes: ({ "FILL": root.selected ? 1 : 0 })
            Behavior on ink { ColorAnimation { duration: Tone.quick } }
            scale: root._engraved && root.down ? 0.86 : 1
            Behavior on scale { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutCubic } }
        }

        Label {
            id: number
            visible: root.numeral !== "" && root._engraved
            anchors.left: parent.left
            anchors.leftMargin: Tone.navEdge + Tone.navInset + body.lean
            anchors.baseline: name.baseline
            text: root.numeral
            typeRole: "monoSm"
            ink: root.selected ? Tone.accent : root._lit ? Lithic.fg : Lithic.fg3
            Behavior on ink { ColorAnimation { duration: Tone.quick } }
        }

        Label {
            id: name
            anchors.left: number.visible ? number.right : mark.visible ? mark.right : parent.left
            anchors.leftMargin: !root._engraved ? (mark.visible ? Tone.navGap : Tone.navText)
                : number.visible || mark.visible ? 10 : Tone.navEdge + Tone.navInset + body.lean
            anchors.right: glossLabel.visible ? glossLabel.left : tail.left
            anchors.rightMargin: 6
            anchors.verticalCenter: parent.verticalCenter
            text: root.text
            typeRole: !root._engraved ? (Lithic.typeStyle("label").weight > Font.Medium ? "row" : "label")
                : root.numeral !== "" ? "group" : "label"
            ink: root.ink
            font.weight: !root._engraved ? token.weight : root.selected ? Font.DemiBold : Font.Normal
            font.capitalization: root._engraved && root.numeral !== "" ? Font.AllUppercase : Font.MixedCase
            font.letterSpacing: root._engraved && root.numeral !== "" ? 1.4 : 0
            elide: Text.ElideRight
        }

        Rectangle {
            visible: root._engraved && root.numeral !== "" && width > 6
            anchors.verticalCenter: parent.verticalCenter
            readonly property real start: I18n.rtl
                ? (glossLabel.visible ? glossLabel.x + glossLabel.width + 8 : tail.x + tail.width + 8)
                : name.x + name.contentWidth + 10
            readonly property real end: I18n.rtl
                ? name.x - 10
                : (glossLabel.visible ? glossLabel.x : tail.x) - 8
            x: start
            width: Math.max(0, end - start)
            height: 1
            color: root._lit || root.selected ? Tone.guideLit : Tone.guide
            Behavior on color { ColorAnimation { duration: Tone.quick } }
        }

        Label {
            id: glossLabel
            visible: root._engraved && root.gloss !== "" && UiPreferences.showJapaneseGloss
            anchors.right: tail.left
            anchors.rightMargin: tail.width > 0 ? 8 : 0
            anchors.verticalCenter: parent.verticalCenter
            text: root.gloss
            typeRole: "caption"
            font.pixelSize: 12
            font.letterSpacing: 1
            ink: root.selected ? Tone.accent : root._lit ? Lithic.fg2 : Lithic.fg3
            Behavior on ink { ColorAnimation { duration: Tone.quick } }
        }

        Item {
            id: tail
            anchors.right: parent.right
            anchors.rightMargin: root._engraved ? 10 : Tone.navEdge + 12
            anchors.verticalCenter: parent.verticalCenter
            width: dot.visible ? dot.width : trailLabel.visible ? trailLabel.implicitWidth : 0
            height: parent.height

            Label {
                id: trailLabel
                visible: root.trailing.length > 0 && !root.notch
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                text: root.trailing
                typeRole: root._engraved ? "monoSm" : "detail"
                inkRole: "fg3"
            }

            Rectangle {
                id: dot
                visible: root.notch
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                width: 6
                height: 6
                radius: 3
                color: Tone.accent
            }
        }
    }
}
