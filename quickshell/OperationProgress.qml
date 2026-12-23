// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Sidebar work panel. It draws task state owned by MainWindow and never
// decides whether a path or operation is safe.
import QtQuick
import Lithic
import Ryoku.Ui as Ui
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/progress.js" as Progress

Item {
    id: root
    property var tasks: []
    property bool expanded: false
    property int nowMs: Date.now()

    signal dismiss(int id)
    signal clearCompleted()

    readonly property bool hasCompleted: root.tasks.some(task => task.finished)
    readonly property int rowHeight: Progress.rowHeight
    readonly property int rowSpacing: 2
    readonly property int bottomPadding: 2
    readonly property int toggleHeight: 20
    readonly property int collapsedLimit: Progress.collapsedLimit
    // OB-021: cap the viewport at six rows while the scroller keeps every job.
    readonly property int expandedLimit: 6
    readonly property var layout: Progress.partition(root.tasks, root.expanded, root.expandedLimit)
    readonly property var listRows: layout.rows
    readonly property var hidden: layout.hidden
    readonly property int visibleLimit: root.expanded ? root.expandedLimit : root.collapsedLimit
    readonly property int listHeight: Math.min(root.listRows.length, root.visibleLimit)
        * (root.rowHeight + root.rowSpacing)

    implicitHeight: !root.tasks.length ? 0 : root.listHeight
        + (root.tasks.length > root.collapsedLimit ? root.toggleHeight : 0)
        + root.bottomPadding

    Flickable {
        id: workList
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: parent.top
        height: root.listHeight
        contentWidth: width
        contentHeight: workColumn.implicitHeight
        clip: true
        boundsBehavior: Flickable.StopAtBounds
        interactive: root.listRows.length > root.visibleLimit

        Ui.WheelScroll { acceptedDevices: PointerDevice.Mouse }
        PadScroll {}

        Column {
            id: workColumn
            width: workList.width
            spacing: root.rowSpacing

            Repeater {
                model: root.listRows.length
                delegate: WorkRow {
                    // OB-022: an int model keeps rows alive when task data changes.
                    task: root.listRows[index]
                    nowMs: root.nowMs
                    onDismiss: id => root.dismiss(id)
                }
            }
        }
    }

    ScrollRail {
        flickable: workList
        anchors.top: workList.top
        anchors.bottom: workList.bottom
        anchors.right: workList.right
    }

    Item {
        anchors.top: workList.bottom
        width: parent.width
        height: root.toggleHeight
        visible: root.tasks.length > root.collapsedLimit
        Accessible.name: root.expanded ? I18n.tr("Collapse work list") : I18n.tr("Expand work list")

        CutRect {
            anchors.fill: parent
            cut: Tone.rowCut
            fill: toggleHover.containsMouse ? Tone.hover : "transparent"
        }

        MouseArea {
            id: toggleHover
            anchors.fill: parent
            hoverEnabled: true
            onClicked: root.expanded = !root.expanded
        }

        Item {
            id: clearButton
            anchors.left: parent.left
            anchors.leftMargin: Tone.navInset
            anchors.verticalCenter: parent.verticalCenter
            width: clearLabel.width + 12
            height: 18
            visible: root.hasCompleted
            Accessible.name: I18n.tr("Clear completed")

            Label {
                id: clearLabel
                anchors.centerIn: parent
                text: I18n.tr("Clear completed")
                typeRole: "caption"
                inkRole: clearHover.containsMouse ? "fg" : "fg3"
            }

            MouseArea {
                id: clearHover
                anchors.fill: parent
                hoverEnabled: true
                onClicked: root.clearCompleted()
            }
        }

        Label {
            anchors.right: chevron.left
            anchors.rightMargin: 6
            anchors.verticalCenter: parent.verticalCenter
            visible: root.hidden.length > 0
            text: "+" + root.hidden.length
            typeRole: "caption"
            inkRole: root.hidden.some(task => task.failed) ? "jasper" : "fg3"
        }

        Glyph {
            id: chevron
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            name: root.expanded ? "expand_less" : "expand_more"
            size: 16
            ink: toggleHover.containsMouse ? Lithic.fg : Lithic.fg3
        }
    }
}
