// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// One List cell shows a preview and a single line for the name.

import QtQuick
import Lithic
import "Singletons"
import "lib/files.js" as Files
import "lib/viewport.js" as Viewport

Item {
    id: fileRow

    readonly property alias hitArea: rowHover
    required property FileDrag transfer
    required property var modelData
    required property int index
    // files that are cut wait half faded
    property bool carried: false
    property bool isSelected: false
    property int rowHeight: Config.viewMetrics.rowHeight
    property int imageSize: Config.viewMetrics.imageSize
    signal opened(string path)
    signal picked(string path, int modifiers)
    signal contextRequested(string path, var source, real x, real y)
    readonly property string fileName: Files.rowName(modelData)
    readonly property string iconName: Files.iconName(modelData)
    readonly property real contentOpacity: Files.contentOpacity(modelData.hidden)

    Arrival { id: arrival; tile: fileRow; view: fileRow.GridView.view; index: fileRow.index }
    transform: arrival.moves
    opacity: (carried ? 0.5 : 1) * (1 - arrival.away)

    width: GridView.view ? GridView.view.cellWidth : 0
    height: fileRow.rowHeight

    // Thumbnails are requested for the visible area plus one row, not the
    // whole cacheBuffer; scrolling pulls the rest.
    readonly property var attachedView: GridView.view
    readonly property bool nearViewport: Viewport.nearViewport(
        fileRow.attachedView, fileRow.y, fileRow.height)
    // On screen without the margin. The backend serves these before prefetch.
    readonly property bool onScreen: Viewport.onScreen(
        fileRow.attachedView, fileRow.y, fileRow.height)

    // The state wash spans the row edge to edge, the way Dolphin's details
    // view highlights a whole row.
    StateWash {
        id: highlight
        visible: Viewport.onScreen(fileRow.attachedView, fileRow.y + y, height)
        anchors.fill: parent
        anchors.margins: Config.viewMetrics.itemGap / 2
        selected: fileRow.isSelected
        hovered: rowHover.containsMouse
        pressSource: rowHover
    }

    FilePreview {
        id: filePreview
        anchors.left: highlight.left
        anchors.leftMargin: Config.viewMetrics.inset
        anchors.verticalCenter: parent.verticalCenter
        modelData: fileRow.modelData
        iconName: fileRow.iconName
        imageSize: fileRow.imageSize
        nearViewport: fileRow.nearViewport
        priority: fileRow.onScreen ? 0 : 1
        opacity: fileRow.contentOpacity
    }

    Label {
        anchors.left: filePreview.right
        anchors.leftMargin: Config.viewMetrics.gap
        anchors.right: highlight.right
        anchors.rightMargin: Config.viewMetrics.inset
        anchors.top: highlight.top
        anchors.bottom: highlight.bottom
        horizontalAlignment: Text.AlignLeft
        verticalAlignment: Text.AlignVCenter
        text: fileRow.fileName
        textFormat: Text.PlainText
        typeRole: "row"
        ink: fileRow.isSelected && !Tone.engraved ? Tone.rowOnInk : Lithic.fg
        font.pixelSize: Config.viewMetrics.labelSize
        maximumLineCount: 1
        elide: Text.ElideRight
        clip: true
        opacity: fileRow.contentOpacity
    }

    FilePointer {
        id: rowHover
        anchors.fill: highlight
        artwork: filePreview
        entry: fileRow.modelData
        transfer: fileRow.transfer
        onPicked: modifiers => fileRow.picked(entry.path, modifiers)
        onOpened: fileRow.opened(entry.path)
        onContextRequested: (x, y) => fileRow.contextRequested(entry.path, rowHover, x, y)
    }
}
