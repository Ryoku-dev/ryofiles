// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// One copy/move/trash job in the sidebar work panel. It only draws the state
// MainWindow already owns and asks the panel to dismiss it.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/progress.js" as Progress

Rectangle {
    id: row

    property var task: ({})
    property int nowMs: 0
    readonly property real fillRatio: Progress.ratio(task)

    signal dismiss(int id)

    width: parent.width
    height: Progress.rowHeight
    color: "transparent"
    Accessible.name: task.label + " " + Progress.count(task)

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
    }

    Label {
        anchors.left: parent.left
        anchors.leftMargin: Tone.navInset
        anchors.verticalCenter: parent.verticalCenter
        anchors.right: countLabel.left
        anchors.rightMargin: 6
        elide: Text.ElideRight
        text: task.label
        typeRole: "caption"
        inkRole: task.failed ? "jasper" : "fg2"
    }

    Label {
        id: countLabel
        anchors.right: dismissButton.left
        anchors.rightMargin: 4
        anchors.verticalCenter: parent.verticalCenter
        text: {
            const count = Progress.count(task);
            return (count ? count + " · " : "") + Progress.elapsed(task, row.nowMs) + "s";
        }
        typeRole: "caption"
        inkRole: "fg3"
    }

    Item {
        id: dismissButton
        width: 18
        height: 18
        anchors.right: parent.right
        anchors.rightMargin: Tone.navInset
        anchors.verticalCenter: parent.verticalCenter

        CutRect {
            anchors.fill: parent
            cut: Tone.rowCut
            fill: dismissHover.containsMouse ? Tone.hover : "transparent"
        }

        Glyph {
            anchors.centerIn: parent
            name: "close"
            size: 14
            ink: task.failed ? Lithic.jasper
                : (dismissHover.containsMouse ? Lithic.fg : Lithic.fg3)
        }

        MouseArea {
            id: dismissHover
            anchors.fill: parent
            hoverEnabled: true
            Accessible.name: task.finished ? I18n.tr("Close work item") : I18n.tr("Stop")
            onClicked: row.dismiss(task.id)
        }
    }

    Rectangle {
        id: track
        anchors.left: parent.left
        anchors.leftMargin: Tone.navInset
        anchors.right: parent.right
        anchors.rightMargin: Tone.navInset
        anchors.bottom: parent.bottom
        anchors.bottomMargin: 2
        height: 3
        color: Tone.line
        Rectangle {
            anchors.left: parent.left
            anchors.top: parent.top
            anchors.bottom: parent.bottom
            width: parent.width * (parent.parent.fillRatio < 0 ? 0.35 : parent.parent.fillRatio)
            color: task.failed ? Lithic.jasper : Tone.accent
        }
    }
}
