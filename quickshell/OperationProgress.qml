// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Sidebar work panel. It draws task state owned by MainWindow and never
// decides whether a path or operation is safe.
import QtQuick
import QtQuick.Window
import Lithic
import Ryoku.Ui as Ui
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/progress.js" as Progress

Item {
    id: root
    property var tasks: []
    property bool expanded: false
    // an int cannot hold it
    property real nowMs: Date.now()

    // false against a backend that cannot pause
    property bool canPause: true

    signal dismiss(int id)
    signal clearCompleted()
    signal pauseWanted(int id, bool on)
    signal pauseAll(bool on)

    readonly property bool hasCompleted: root.tasks.some(task => task.finished)
    readonly property int rowHeight: Progress.rowHeight
    readonly property int rowSpacing: 4
    readonly property int bottomPadding: 2
    readonly property int toggleHeight: 30
    readonly property var pauses: Progress.pauses(root.tasks)
    // one press for all of them, once two can be held
    readonly property bool pauseAllShown: root.canPause && root.pauses.count >= 2
    readonly property bool stripShown: root.tasks.length > root.collapsedLimit || root.pauseAllShown
    // a tool of a row has the keys: Delete is not meant for the files then
    readonly property bool hasKeys: {
        const item = Window.window ? Window.window.activeFocusItem : null;
        for (let up = item; up; up = up.parent)
            if (up === workColumn) return true;
        return false;
    }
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
        + (root.stripShown ? root.toggleHeight : 0)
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
                    canPause: root.canPause
                    onDismiss: id => root.dismiss(id)
                    onPauseWanted: (id, on) => root.pauseWanted(id, on)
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
        visible: root.stripShown
        Accessible.name: root.expanded ? I18n.tr("Collapse work list") : I18n.tr("Expand work list")

        CutRect {
            anchors.fill: parent
            cut: Tone.rowCut
            fill: toggleHover.containsMouse ? Tone.hover : "transparent"
        }

        MouseArea {
            id: toggleHover
            anchors.fill: parent
            enabled: root.tasks.length > root.collapsedLimit
            hoverEnabled: true
            onClicked: root.expanded = !root.expanded
        }

        PaneButton {
            id: pauseAllButton
            objectName: "pauseAll"
            anchors.left: parent.left
            anchors.leftMargin: 0
            anchors.verticalCenter: parent.verticalCenter
            tall: 24
            visible: root.pauseAllShown
            text: root.pauses.paused < root.pauses.count ? I18n.tr("Pause all") : I18n.tr("Go on with all")
            onClicked: root.pauseAll(root.pauses.paused < root.pauses.count)
        }

        Item {
            id: clearButton
            anchors.left: pauseAllButton.visible ? pauseAllButton.right : parent.left
            anchors.leftMargin: pauseAllButton.visible ? 4 : Tone.navInset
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
            visible: root.tasks.length > root.collapsedLimit && root.hidden.length > 0
            text: "+" + root.hidden.length
            typeRole: "caption"
            inkRole: root.hidden.some(task => task.failed) ? "jasper" : "fg3"
        }

        Glyph {
            id: chevron
            visible: root.tasks.length > root.collapsedLimit
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            name: root.expanded ? "expand_less" : "expand_more"
            size: 16
            ink: toggleHover.containsMouse ? Lithic.fg : Lithic.fg3
        }
    }
}
