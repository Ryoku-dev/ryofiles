// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// One tile in the file grid: its art over its name. The chosen one wears a ring
// round the art, and the one under the pointer lifts.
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
    required property int index
    // files that are cut wait half faded
    property bool carried: false
    required property int tileWidth
    required property int nameLines
    required property int artWidth
    required property int pictureSize
    property bool isSelected: false
    signal opened(string path)
    signal picked(string path, int modifiers)
    signal contextRequested(string path, var source, real x, real y)

    readonly property string fileName: Files.fileName(modelData)
    // where a search result lies
    readonly property string fileFolder: Files.fileFolder(modelData)
    readonly property string iconName: Files.iconName(modelData)
    readonly property real contentOpacity: Files.contentOpacity(modelData.hidden)

    Arrival { id: arrival; tile: tile; view: tile.GridView.view; index: tile.index }
    transform: arrival.moves
    opacity: (carried ? 0.5 : 1) * (1 - arrival.away)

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
    Item {
        id: highlight
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.topMargin: Config.viewMetrics.itemGap / 2
        width: tile.tileWidth
        height: (caption.visible ? caption.y + caption.height : nameLabel.y + nameLabel.height) + tile.inset - y
    }

    property real lifted: hover.containsMouse || hover.dropping ? 1 : 0
    Behavior on lifted { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }

    FilePreview {
        id: preview
        anchors.horizontalCenter: highlight.horizontalCenter
        anchors.top: highlight.top
        anchors.topMargin: tile.inset - 4 * tile.lifted
        modelData: tile.modelData
        iconName: tile.iconName
        rich: true
        imageSize: Config.viewMetrics.imageSize
        artWidth: tile.artWidth
        pictureSize: tile.pictureSize
        lifted: tile.lifted
        chosen: tile.isSelected
        verticalAlignment: Image.AlignBottom
        nearViewport: tile.nearViewport
        priority: tile.onScreen ? 0 : 1
        opacity: tile.contentOpacity
        // a half faded folder must not show its pictures through the flap
        layer.enabled: preview.isFolder && tile.opacity * opacity < 1
    }

    CutRect {
        readonly property Item art: preview.art
        property real grow: tile.isSelected ? 4 : 0
        visible: opacity > 0 && art !== null
        width: art ? art.width + 2 * grow : 0
        height: art ? art.height + 2 * grow : 0
        anchors.horizontalCenter: preview.horizontalCenter
        anchors.bottom: preview.bottom
        anchors.bottomMargin: -grow
        design: Lithic.style.shape === "round" ? "native" : ""
        cut: preview.corner + (preview.corner > 0 ? grow * (design ? 1 : 0.6) : 0)
        strokeColor: Tone.accent
        strokeWidth: 2
        opacity: tile.isSelected && !preview.isFolder ? 1 : 0
        Behavior on opacity { NumberAnimation { duration: Tone.quick } }
        Behavior on grow { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutCubic } }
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
        y: highlight.y + tile.inset + preview.height + Config.viewMetrics.gridNameGap
        width: Math.max(0, highlight.width - 2 * tile.inset)
        lineHeight: Config.viewMetrics.labelLine
        height: lineCount * lineHeight
        horizontalAlignment: Text.AlignHCenter
        verticalAlignment: Text.AlignVCenter
        maximumLineCount: tile.nameLines
        textFormat: Text.PlainText
        text: GridName.layout(tile.fileName, width, tile.nameLines, nameMetrics)
        typeRole: "row"
        ink: tile.isSelected ? Lithic.goldInk : Lithic.fg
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
        visible: tile.fileFolder !== ""
        text: tile.fileFolder
        typeRole: "caption"
        font.pixelSize: Config.viewMetrics.captionSize
        elide: Text.ElideMiddle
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
