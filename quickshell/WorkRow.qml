// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// One job in the work panel. It only draws the state MainWindow already owns and
// asks to pause it, go on, or stop it. The first line is the name and the two
// buttons, the second the count, the speed and the time left.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/files.js" as Files
import "lib/progress.js" as Progress

Rectangle {
    id: row

    property var task: ({})
    property real nowMs: 0
    // false against a backend that cannot pause
    property bool canPause: true
    readonly property real fillRatio: Progress.ratio(task)
    readonly property bool held: task.paused === true
    // 0 when it runs, 1 when it rests
    property real quiet: 0
    // a push the meter gets when it goes on
    property real lift: 0
    readonly property string _go: Clock.name()

    signal dismiss(int id)
    signal pauseWanted(int id, bool on)

    // The rows stay when the list changes. A press is for the job, and the state of it, that
    // stood here when it went down.
    readonly property string mine: row.task.id + " " + row.held + " " + row.task.finished
    property string aim: ""

    objectName: "work-" + row.task.id
    width: parent.width
    height: Progress.rowHeight
    color: "transparent"
    Accessible.name: task.label + " " + row.status

    // what the second line says
    readonly property string status: {
        const count = Progress.count(task);
        if (task.finished) {
            const spent = I18n.tr("%1 s").arg(Progress.elapsed(task, row.nowMs));
            return count ? count + "  ·  " + spent : spent;
        }
        if (row.held) return count ? I18n.tr("Paused") + "  ·  " + count : I18n.tr("Paused");
        const parts = [];
        if (count) parts.push(count);
        const speed = Progress.rate(task, row.nowMs);
        if (speed > 0) parts.push(I18n.tr("%1/s").arg(Files.formatSize(Math.round(speed))));
        const left = Progress.left(task, row.nowMs);
        if (left) parts.push(left.unit === "s" ? I18n.tr("about %1 s left").arg(left.n)
            : left.unit === "min" ? I18n.tr("about %1 min left").arg(left.n) : I18n.tr("about %1 h left").arg(left.n));
        return parts.join("  ·  ");
    }

    NumberAnimation { id: hush; target: row; property: "quiet"; to: 1; duration: Tone.move; easing.type: Easing.OutCubic }
    onHeldChanged: {
        if (row.held) {
            Clock.stop(row._go);
            hush.restart();
            return;
        }
        hush.stop();
        const from = row.quiet;
        Clock.run(row._go, Clock.small, v => {
            row.quiet = Math.max(0, from * (1 - v));
            row.lift = from * (1 - v);
        });
    }
    Component.onCompleted: if (row.held) row.quiet = 1

    MouseArea {
        id: rowHover
        anchors.fill: parent
        hoverEnabled: true
        acceptedButtons: Qt.NoButton
    }

    // The row is its own meter: it fills from the side the words begin at, goes
    // grey while it is held, and lights up for a moment when it goes on.
    readonly property color plane: Lithic.mix(Tone.side, Lithic.fg, Lithic.dark ? 0.19 : 0.13)
    readonly property real corner: Lithic.partCorner("card", width, height)
    CutRect {
        anchors.fill: parent
        part: "card"
        fill: rowHover.containsMouse ? Lithic.mix(row.plane, Lithic.fg, 0.04) : row.plane
        Behavior on fill { ColorAnimation { duration: Tone.quick } }
    }
    CutRect {
        id: filled
        objectName: "workMeter"
        readonly property real free: row.width - width
        // its far corners come when it gets to those of the row
        readonly property real far: Math.max(0, row.corner - free)
        anchors.left: parent.left
        height: parent.height
        width: Math.max(row.fillRatio === 0 ? 0 : row.corner * 2, row.width * (row.fillRatio < 0 ? 0.35 : Math.min(1, row.fillRatio)))
        Behavior on width { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
        visible: width > 0
        design: Lithic.style.shape === "round" ? "native" : ""
        cutTopLeft: I18n.rtl ? far : row.corner
        cutBottomLeft: I18n.rtl ? far : row.corner
        cutTopRight: I18n.rtl ? row.corner : far
        cutBottomRight: I18n.rtl ? row.corner : far
        readonly property color busy: Lithic.mix(Tone.chosenFill, row.task.failed ? Lithic.jasper : Tone.accent, row.task.failed ? 0.4 : 0.08 + 0.4 * Math.max(0, row.lift))
        fill: Lithic.mix(busy, Lithic.mix(row.plane, Lithic.fg, 0.14), Math.max(0, Math.min(1, row.quiet)))
    }

    Row {
        id: tools
        anchors.right: parent.right
        anchors.rightMargin: 6
        anchors.verticalCenter: parent.verticalCenter
        spacing: 2

        PaneTool {
            id: pauseButton
            objectName: "pauseTool"
            width: 28
            height: 28
            visible: row.canPause && Progress.pausable(row.task)
            glyph: row.held ? "play_arrow" : "pause"
            accessibleName: row.held ? I18n.tr("Go on") : I18n.tr("Pause")
            onPressed: row.aim = row.mine
            onClicked: if (row.aim === row.mine) row.pauseWanted(row.task.id, !row.held)
        }

        PaneTool {
            id: stopButton
            objectName: "stopTool"
            width: 28
            height: 28
            glyph: "close"
            tint: row.task.failed ? Lithic.jasper : "transparent"
            accessibleName: row.task.finished ? I18n.tr("Close work item") : I18n.tr("Stop")
            onPressed: row.aim = row.mine
            onClicked: if (row.aim === row.mine) row.dismiss(row.task.id)
        }
    }

    Label {
        id: name
        anchors.left: parent.left
        anchors.leftMargin: 12
        anchors.right: tools.left
        anchors.rightMargin: 6
        anchors.bottom: parent.verticalCenter
        height: 18
        verticalAlignment: Text.AlignVCenter
        elide: Text.ElideRight
        text: row.task.label
        typeRole: "detail"
        font.pixelSize: 13
        font.weight: Font.Medium
        inkRole: row.task.failed ? "jasper" : "fg"
    }

    Label {
        id: detail
        objectName: "workStatus"
        anchors.left: parent.left
        anchors.leftMargin: 12
        anchors.right: tools.left
        anchors.rightMargin: 6
        anchors.top: parent.verticalCenter
        height: 16
        verticalAlignment: Text.AlignVCenter
        text: row.status
        typeRole: "caption"
        font.pixelSize: 11
        inkRole: "fg2"
        elide: Text.ElideRight
        numeric: true
    }
}
