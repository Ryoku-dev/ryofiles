// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Git or a check of the repository said no: in its own words, until it is closed.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

Item {
    id: root
    objectName: "refusal"
    property string title: ""
    property string words: ""
    signal closed()

    height: up * (page.height + 26)
    property real up: words !== "" ? 1 : 0
    Behavior on up { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
    visible: up > 0
    clip: true
    CutRect {
        x: 12
        y: 12
        width: parent.width - 24
        height: page.height + 14
        part: "card"
        fill: Lithic.mix(Tone.pane, Lithic.jasper, 0.14)
        Flickable {
            id: page
            x: 12
            y: 7
            width: parent.width - 48
            height: Math.min(150, text.height)
            contentHeight: text.height
            clip: true
            boundsBehavior: Flickable.StopAtBounds
            PadScroll {}
            Column {
                id: text
                // it keeps its words while it goes
                property string last: ""
                readonly property string now: root.words
                onNowChanged: if (now !== "") last = now
                width: parent.width
                spacing: 4
                Label { width: parent.width; horizontalAlignment: Text.AlignLeft; text: root.title; typeRole: "detail"; font.weight: Font.DemiBold; wrapMode: Text.Wrap }
                Text {
                    width: parent.width
                    text: text.last
                    textFormat: Text.PlainText
                    color: Lithic.fg2
                    font.family: Lithic.font.mono
                    font.pixelSize: 11
                    wrapMode: Text.Wrap
                    renderType: Text.NativeRendering
                }
            }
        }
        PaneTool { width: 28; height: 28; x: I18n.rtl ? 5 : parent.width - 33; y: 5; glyph: "close"; accessibleName: I18n.tr("Close"); onClicked: root.closed() }
    }
}
