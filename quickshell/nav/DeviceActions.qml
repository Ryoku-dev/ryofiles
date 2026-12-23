// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The mount, unmount and eject icons at the end of a device row, with their
// tooltips. TreeRow.qml loads this for device rows only.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../Singletons"

Item {
    id: actions

    required property var row

    implicitWidth: eject.visible
        ? eject.width + ((mount.visible || unmount.visible) ? 2 + (mount.visible ? mount.width : unmount.width) : 0)
        : (mount.visible ? mount.width : unmount.visible ? unmount.width : 0)
    implicitHeight: 18

    Item {
        id: eject
        objectName: row.ejectable ? "deviceEject" : ""
        visible: row.ejectable
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        width: 18
        height: 18

        CutRect {
            anchors.fill: parent
            cut: Tone.rowCut
            fill: ejectPress.pressed ? Tone.press : Tone.hover
            opacity: ejectPress.pressed || ejectPress.containsMouse ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: Tone.quick } }
        }
        Glyph {
            anchors.centerIn: parent
            name: "eject"
            size: 14
            ink: ejectPress.containsMouse ? Lithic.fg : Lithic.fg3
        }
        MouseArea {
            id: ejectPress
            anchors.fill: parent
            hoverEnabled: true
            cursorShape: Qt.PointingHandCursor
            Accessible.name: I18n.tr("Eject")
            onClicked: row.ejectClicked()
        }
    }
    Item {
        id: unmount
        objectName: row.unmountable ? "deviceUnmount" : ""
        visible: row.unmountable
        anchors.right: eject.visible ? eject.left : parent.right
        anchors.rightMargin: eject.visible ? 2 : 0
        anchors.verticalCenter: parent.verticalCenter
        width: 18
        height: 18

        CutRect {
            anchors.fill: parent
            cut: Tone.rowCut
            fill: unmountPress.pressed ? Tone.press : Tone.hover
            opacity: unmountPress.pressed || unmountPress.containsMouse ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: Tone.quick } }
        }
        Glyph {
            anchors.centerIn: parent
            name: "logout"
            size: 14
            ink: unmountPress.containsMouse ? Lithic.fg : Lithic.fg3
        }
        MouseArea {
            id: unmountPress
            anchors.fill: parent
            hoverEnabled: true
            cursorShape: Qt.PointingHandCursor
            Accessible.name: I18n.tr("Unmount")
            onClicked: row.unmountClicked()
        }
    }
    Item {
        id: mount
        objectName: row.mountable ? "deviceMount" : ""
        visible: row.mountable
        anchors.right: eject.visible ? eject.left : parent.right
        anchors.rightMargin: eject.visible ? 2 : 0
        anchors.verticalCenter: parent.verticalCenter
        width: 18
        height: 18

        CutRect {
            anchors.fill: parent
            cut: Tone.rowCut
            fill: mountPress.pressed ? Tone.press : Tone.hover
            opacity: mountPress.pressed || mountPress.containsMouse ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: Tone.quick } }
        }
        Glyph {
            anchors.centerIn: parent
            name: "login"
            size: 14
            ink: mountPress.containsMouse ? Lithic.fg : Lithic.fg3
        }
        MouseArea {
            id: mountPress
            anchors.fill: parent
            hoverEnabled: true
            cursorShape: Qt.PointingHandCursor
            Accessible.name: I18n.tr("Mount")
            onClicked: row.mountClicked()
        }
    }

    RowTooltip {
        objectName: row.ejectable ? "deviceEjectTip" : ""
        holder: row.tooltipParent
        anchorItem: eject
        text: I18n.tr("Eject")
    }
    RowTooltip {
        objectName: row.unmountable ? "deviceUnmountTip" : ""
        holder: row.tooltipParent
        anchorItem: unmount
        text: I18n.tr("Unmount")
    }
    RowTooltip {
        objectName: row.mountable ? "deviceMountTip" : ""
        holder: row.tooltipParent
        anchorItem: mount
        text: I18n.tr("Mount")
    }
}
