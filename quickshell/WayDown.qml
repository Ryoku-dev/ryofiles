// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The folders that lead to where a drawer is, the last one being that place.
// They share the width when they are long, and take files that are dropped.
import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

Row {
    id: way
    // { title, path }
    property var steps: []
    property FileDrag transfer: null
    signal went(string path)

    readonly property bool tight: steps.reduce((sum, step) => sum + Math.min(170, names.advanceWidth(step.title)) + 28, 0) > width
    readonly property real most: tight ? Math.max(24, width / steps.length - 28) : 170
    FontMetrics { id: names; font.family: Lithic.font.sans; font.pixelSize: 13; font.weight: Font.DemiBold }

    layoutDirection: I18n.rtl ? Qt.RightToLeft : Qt.LeftToRight
    visible: height > 0
    clip: true
    Behavior on height { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutCubic } }

    Repeater {
        model: way.steps
        Row {
            id: step
            required property var modelData
            required property int index
            readonly property bool last: index === way.steps.length - 1
            height: way.height
            layoutDirection: way.layoutDirection
            Glyph { visible: step.index > 0; anchors.verticalCenter: parent.verticalCenter; name: I18n.rtl ? "chevron_left" : "chevron_right"; size: 14; ink: Lithic.fg3 }
            T.AbstractButton {
                id: button
                objectName: "way-" + step.modelData.title
                enabled: !step.last
                anchors.verticalCenter: parent.verticalCenter
                implicitWidth: name.width + 14
                implicitHeight: 26
                hoverEnabled: true
                focusPolicy: Qt.TabFocus
                Accessible.name: step.modelData.title
                Keys.onReturnPressed: click()
                onClicked: way.went(step.modelData.path)
                HoverHandler { cursorShape: button.enabled ? Qt.PointingHandCursor : Qt.ArrowCursor }
                background: CutRect {
                    cut: 5
                    fill: button.hovered && button.enabled ? Tone.warmed : "transparent"
                    FocusRing { anchors.fill: parent; anchors.margins: -outset; keyboardFocusVisible: button.visualFocus; part: "row" }
                }
                contentItem: Item {
                    Label {
                        id: name
                        anchors.verticalCenter: parent.verticalCenter
                        x: 7
                        width: Math.min(implicitWidth, way.most)
                        text: step.modelData.title
                        textFormat: Text.PlainText
                        typeRole: "detail"
                        font.pixelSize: 13
                        font.weight: step.last ? Font.DemiBold : Font.Normal
                        inkRole: step.last ? "fg" : "fg2"
                        elide: Text.ElideMiddle
                    }
                }
                Loader {
                    anchors.fill: parent
                    active: way.transfer !== null && !step.last
                    sourceComponent: FileDropArea { transfer: way.transfer; folder: step.modelData.path }
                }
            }
        }
    }
}
