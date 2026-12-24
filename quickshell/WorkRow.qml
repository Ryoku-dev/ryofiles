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

    CutRect {
        anchors.fill: parent
        cut: Tone.rowCut
        fill: Tone.card
        strokeWidth: 1
        strokeColor: Tone.cardStroke
    }

    CutRect {
        anchors.fill: parent
        cut: Tone.rowCut
        fill: Tone.hover
        opacity: rowHover.containsMouse ? 1 : 0
        Behavior on opacity { NumberAnimation { duration: Tone.quick } }
    }

    Row {
        id: tools
        anchors.right: parent.right
        anchors.rightMargin: 4
        anchors.top: parent.top
        anchors.topMargin: 3
        spacing: 2

        PaneTool {
            id: pauseButton
            objectName: "pauseTool"
            width: 26
            height: 26
            visible: row.canPause && Progress.pausable(row.task)
            glyph: row.held ? "play_arrow" : "pause"
            accessibleName: row.held ? I18n.tr("Go on") : I18n.tr("Pause")
            onClicked: row.pauseWanted(row.task.id, !row.held)
        }

        PaneTool {
            id: stopButton
            objectName: "stopTool"
            width: 26
            height: 26
            glyph: "close"
            tint: row.task.failed ? Lithic.jasper : "transparent"
            accessibleName: row.task.finished ? I18n.tr("Close work item") : I18n.tr("Stop")
            onClicked: row.dismiss(row.task.id)
        }
    }

    Label {
        id: name
        anchors.left: parent.left
        anchors.leftMargin: Tone.navInset
        anchors.right: tools.left
        anchors.rightMargin: 6
        anchors.top: parent.top
        anchors.topMargin: 4
        height: 18
        verticalAlignment: Text.AlignVCenter
        elide: Text.ElideRight
        text: row.task.label
        typeRole: "detail"
        inkRole: row.task.failed ? "jasper" : "fg"
    }

    Label {
        id: detail
        objectName: "workStatus"
        anchors.left: parent.left
        anchors.leftMargin: Tone.navInset
        anchors.right: parent.right
        anchors.rightMargin: Tone.navInset
        anchors.top: name.bottom
        height: 16
        verticalAlignment: Text.AlignVCenter
        text: row.status
        typeRole: "caption"
        inkRole: "fg3"
        numeric: true
    }

    // The meter: it rests in a calmer colour when held, and goes on with a small push.
    Item {
        id: track
        objectName: "workMeter"
        anchors.left: parent.left
        anchors.leftMargin: Tone.navInset
        anchors.right: parent.right
        anchors.rightMargin: Tone.navInset
        anchors.bottom: parent.bottom
        anchors.bottomMargin: 2
        height: 7

        Rectangle {
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            height: 3
            color: Tone.line
        }
        Rectangle {
            anchors.left: parent.left
            anchors.verticalCenter: parent.verticalCenter
            width: parent.width * (row.fillRatio < 0 ? 0.35 : row.fillRatio)
            height: 3 + 3 * Math.max(0, row.lift)
            color: row.task.failed ? Lithic.jasper : Lithic.mix(Tone.accent, Lithic.fg3, 0.7 * Math.max(0, row.quiet))
        }
    }
}
