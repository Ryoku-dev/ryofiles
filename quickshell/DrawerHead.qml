// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The top line of a drawer: what it shows, what can be done with it, and the
// way out. Buttons of its own stand before the ones every drawer has.
import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

Item {
    id: root

    property string glyph: ""
    // it leads back to what the drawer showed before
    property bool returns: false
    // its name can be pressed for more
    property bool opens: false
    property bool opened: false
    property string title: ""
    property string caption: ""
    // a mark after the name: these words are not on the disk yet
    property bool marked: false
    property bool expandable: false
    property bool expanded: false
    default property alias tools: extra.data
    signal backWanted()
    signal titleWanted()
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
        visible: !root.returns
    }
    PaneTool {
        objectName: "drawerBack"
        visible: root.returns
        anchors.centerIn: mark
        glyph: I18n.rtl ? "arrow_forward" : "arrow_back"
        accessibleName: I18n.tr("Back")
        onClicked: root.backWanted()
    }
    T.AbstractButton {
        id: press
        objectName: "drawerTitle"
        visible: root.opens
        x: I18n.rtl ? words.x + words.width - width + 8 : words.x - 8
        anchors.verticalCenter: parent.verticalCenter
        width: name.width + 38
        height: 42
        hoverEnabled: true
        focusPolicy: Qt.TabFocus
        Accessible.name: root.title
        Keys.onReturnPressed: click()
        onClicked: root.titleWanted()
        HoverHandler { cursorShape: Qt.PointingHandCursor }
        background: CutRect {
            part: "row"
            fill: press.hovered || root.opened ? Tone.warmed : "transparent"
            Behavior on fill { ColorAnimation { duration: Tone.quick } }
            FocusRing { anchors.fill: parent; anchors.margins: -outset; keyboardFocusVisible: press.visualFocus; part: "row" }
        }
    }
    Column {
        id: words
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
                width: Math.min(implicitWidth, parent.width - (root.marked ? 14 : 0) - (root.opens ? 20 : 0))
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
            Glyph {
                visible: root.opens
                x: I18n.rtl ? name.x - width - 2 : name.x + name.width + 2
                anchors.verticalCenter: name.verticalCenter
                name: "expand_more"
                size: 18
                ink: press.hovered || root.opened ? Lithic.fg : Lithic.fg3
                rotation: root.opened ? 180 : 0
                Behavior on rotation { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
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
