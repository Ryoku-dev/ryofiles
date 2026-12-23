// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// One tile in the file grid: preview over name over type, on the live design.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/files.js" as Files
import "lib/gridname.js" as GridName
import "lib/viewport.js" as Viewport

Item {
    id: tile

    readonly property alias hitArea: hover
    required property FileDrag transfer
    required property var modelData
    required property int tileWidth
    required property int nameLines
    property bool isSelected: false
    signal opened(string path)
    signal picked(string path, int modifiers)
    signal contextRequested(string path, var source, real x, real y)

    readonly property string fileName: Files.fileName(modelData)
    readonly property string fileType: Files.fileFolder(modelData) || Files.fileType(modelData)
    readonly property string iconName: Files.iconName(modelData)
    readonly property real contentOpacity: Files.contentOpacity(modelData.hidden)

    width: GridView.view ? GridView.view.cellWidth : 0
    height: GridView.view ? GridView.view.cellHeight : 0

    // Thumbnails are requested for the visible area plus one row, not the
    // whole cacheBuffer; scrolling pulls the rest.
    readonly property var attachedView: GridView.view
    readonly property bool nearViewport: Viewport.nearViewport(
        tile.attachedView, tile.y, tile.height)
    // On screen without the margin. The backend serves these before prefetch.
    readonly property bool onScreen: Viewport.onScreen(
        tile.attachedView, tile.y, tile.height)

    readonly property int inset: Config.viewMetrics.inset

    // Leave the flexible gap before the tile. Mirroring moves it to the
    // other side, and blank space stays available for the pane menu.
    StateWash {
        id: highlight
        visible: Viewport.onScreen(tile.attachedView, tile.y + y, height)
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.topMargin: Config.viewMetrics.itemGap / 2
        width: tile.tileWidth
        height: caption.y + caption.height + tile.inset - y
        part: "tile"
        selected: tile.isSelected
        hovered: hover.containsMouse
        pressSource: hover
    }

    FilePreview {
        id: preview
        anchors.horizontalCenter: highlight.horizontalCenter
        anchors.top: highlight.top
        anchors.topMargin: tile.inset
        modelData: tile.modelData
        iconName: tile.iconName
        imageSize: Config.viewMetrics.imageSize
        verticalAlignment: Image.AlignBottom
        nearViewport: tile.nearViewport
        priority: tile.onScreen ? 0 : 1
        opacity: tile.contentOpacity
    }

    FontMetrics {
        id: nameMetrics
        font: nameLabel.font

        // Let Qt choose a grapheme boundary. Allow room for its ellipsis
        // outside the line, then keep only the original filename prefix.
        function prefixLength(value, width) {
            const marked = value + "…";
            const fit = elidedText(marked, Qt.ElideRight, width + advanceWidth("…"));
            if (fit === marked) return value.length;
            let end = fit.lastIndexOf("…");
            while (end > 0 && fit[end - 1] !== value[end - 1]) --end;
            return end;
        }

        function lastLine(value, width) {
            return elidedText(value, Qt.ElideMiddle, width);
        }
    }

    Label {
        id: nameLabel
        anchors.horizontalCenter: highlight.horizontalCenter
        anchors.top: preview.bottom
        anchors.topMargin: Config.viewMetrics.gridNameGap
        width: Math.max(0, highlight.width - 2 * tile.inset)
        lineHeight: Config.viewMetrics.labelLine
        height: lineCount * lineHeight
        horizontalAlignment: Text.AlignHCenter
        verticalAlignment: Text.AlignVCenter
        maximumLineCount: tile.nameLines
        textFormat: Text.PlainText
        text: GridName.layout(tile.fileName, width, tile.nameLines, nameMetrics)
        typeRole: "row"
        // a round design's chosen tile reads in its own on-colour
        ink: tile.isSelected && !Tone.engraved ? Tone.rowOnInk : Lithic.fg
        font.pixelSize: Config.viewMetrics.labelSize
        elide: Text.ElideNone
        clip: true
        opacity: tile.contentOpacity
    }

    Label {
        id: caption
        anchors.horizontalCenter: highlight.horizontalCenter
        anchors.top: nameLabel.bottom
        width: nameLabel.width
        height: Config.viewMetrics.captionLine
        horizontalAlignment: Text.AlignHCenter
        verticalAlignment: Text.AlignVCenter
        maximumLineCount: 1
        text: I18n.tr(tile.fileType)
        typeRole: "caption"
        font.pixelSize: Config.viewMetrics.captionSize
        elide: Text.ElideRight
        opacity: tile.contentOpacity
    }

    FilePointer {
        id: hover
        anchors.fill: highlight
        artwork: preview
        entry: tile.modelData
        transfer: tile.transfer
        onPicked: modifiers => tile.picked(entry.path, modifiers)
        onOpened: tile.opened(entry.path)
        onContextRequested: (x, y) => tile.contextRequested(entry.path, hover, x, y)
    }
}
