// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The top line of a drawer: what it shows, what can be done with it, and the
// way out. Buttons of its own stand before the ones every drawer has.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

Item {
    id: root

    property string glyph: ""
    property string title: ""
    property string caption: ""
    // a mark after the name: these words are not on the disk yet
    property bool marked: false
    property bool expandable: false
    property bool expanded: false
    default property alias tools: extra.data
    signal expandWanted()
    signal closeWanted()

    implicitHeight: 54

    Sign {
        id: mark
        anchors.left: parent.left
        anchors.leftMargin: 16
        anchors.verticalCenter: parent.verticalCenter
        name: root.glyph
        size: 20
        ink: Lithic.fg2
    }
    Column {
        anchors.left: mark.right
        anchors.leftMargin: 12
        anchors.right: buttons.left
        anchors.rightMargin: 10
        anchors.verticalCenter: parent.verticalCenter
        Item {
            width: parent.width
            height: name.height
            Label {
                id: name
                anchors.left: parent.left
                width: Math.min(implicitWidth, parent.width - (root.marked ? 14 : 0))
                horizontalAlignment: Text.AlignLeft
                text: root.title
                typeRole: "row"
                font.weight: Font.DemiBold
                elide: Text.ElideMiddle
            }
            Rectangle {
                x: I18n.rtl ? name.x - 13 : name.x + name.width + 6
                anchors.verticalCenter: name.verticalCenter
                width: 7
                height: 7
                radius: 3.5
                color: Tone.accent
                scale: root.marked ? 1 : 0
                visible: scale > 0
                Behavior on scale { NumberAnimation { duration: Tone.move; easing.type: Easing.OutBack } }
            }
        }
        Label {
            width: parent.width
            horizontalAlignment: Text.AlignLeft
            visible: text !== ""
            text: root.caption
            typeRole: "caption"
            inkRole: "fg3"
            numeric: true
            elide: Text.ElideRight
        }
    }
    Row {
        id: buttons
        anchors.right: parent.right
        anchors.rightMargin: 9
        anchors.verticalCenter: parent.verticalCenter
        spacing: 2
        Row {
            id: extra
            spacing: 2
            anchors.verticalCenter: parent.verticalCenter
        }
        PaneTool {
            objectName: "drawerExpand"
            visible: root.expandable
            glyph: root.expanded ? "close_fullscreen" : "open_in_full"
            accessibleName: root.expanded ? I18n.tr("Beside the files") : I18n.tr("Full window")
            onClicked: root.expandWanted()
        }
        PaneTool {
            objectName: "drawerClose"
            glyph: "close"
            accessibleName: I18n.tr("Close")
            onClicked: root.closeWanted()
        }
    }
    Rectangle {
        x: 12
        width: parent.width - 24
        height: 1
        anchors.bottom: parent.bottom
        color: Tone.line
    }
}
