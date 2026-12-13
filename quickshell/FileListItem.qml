// One List cell shows a preview and a single line for the name.

import QtQuick
import Lithic
import "Singletons"
import "lib/files.js" as Files
import "lib/viewport.js" as Viewport

Item {
    id: fileRow

    required property var modelData
    property bool isSelected: false
    property int rowHeight: Config.viewMetrics.rowHeight
    property int imageSize: Config.viewMetrics.imageSize
    signal opened(string path)
    signal picked(string path, int modifiers)
    signal contextRequested(string path, var source, real x, real y)
    readonly property string fileName: Files.fileName(modelData)
    readonly property string iconName: Files.iconName(modelData)
    readonly property real contentOpacity: Files.contentOpacity(modelData.hidden)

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
        anchors.left: fileRow.left
        anchors.right: fileRow.right
        anchors.leftMargin: Tone.treeInset
        anchors.rightMargin: Tone.treeInset
        anchors.verticalCenter: fileRow.verticalCenter
        height: fileRow.height - Config.viewBase.rowGap
        selected: fileRow.isSelected
        hovered: rowHover.containsMouse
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
        verticalAlignment: Text.AlignVCenter
        text: fileRow.fileName
        textFormat: Text.PlainText
        typeRole: "row"
        font.pixelSize: Config.viewMetrics.labelSize
        maximumLineCount: 1
        elide: Text.ElideRight
        clip: true
        opacity: fileRow.contentOpacity
    }

    MouseArea {
        id: rowHover
        anchors.fill: parent
        hoverEnabled: true
        acceptedButtons: Qt.LeftButton | Qt.RightButton
        cursorShape: Qt.PointingHandCursor
        onClicked: mouse => {
            if (mouse.button === Qt.RightButton)
                fileRow.contextRequested(fileRow.modelData.path, fileRow, mouse.x, mouse.y);
            else
                fileRow.picked(fileRow.modelData.path, mouse.modifiers);
        }
        onDoubleClicked: {
            if (Files.activates(fileRow.modelData.kind))
                fileRow.opened(fileRow.modelData.path);
        }
    }
}
