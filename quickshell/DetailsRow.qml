// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// One file per row. The shared column widths also bound the text and wash.
pragma ComponentBehavior: Bound
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/files.js" as Files
import "lib/git.js" as Git
import "lib/viewport.js" as Viewport

Item {
    id: row
    readonly property alias hitArea: pointer

    required property var table
    required property var modelData
    required property var stat
    readonly property var view: ListView.view
    readonly property bool isSelected: row.table.highlighted.has(row.modelData.path)
    readonly property int sideGap: Config.viewMetrics.itemGap
    readonly property int previewInset: sideGap + table.metrics.inset
    // the table says when: the pointer and the height are there before the ink
    property bool drawn: false
    Component.onCompleted: row.table.enter(row)
    Component.onDestruction: row.table.leave(row)
    opacity: row.table.cutPaths.has(row.modelData.path) ? 0.5 : 1
    height: table.rowHeight
    width: view ? view.width : 0

    function value(key) {
        if (key === "name") return Files.rowName(modelData);
        if (key === "type") return I18n.tr(Files.fileType(modelData));
        if (!stat) return "…";
        if (stat.error) return I18n.tr("Unavailable");
        if (key === "modified") {
            const date = new Date(stat.modified * 1000);
            // in a column drawn too narrow the day stands alone: "12:05" without its half would be wrong
            return Qt.formatDate(date, "yyyy-MM-dd") + (table.sizes.modified < table.dateWidth ? "" : " " + TimeFormat.format(date));
        }
        if (key === "size") {
            if (stat.kind !== "dir") return Files.formatSize(stat.size);
            const count = stat.files + stat.folders;
            return count === 1 ? I18n.tr("1 item") : I18n.tr("%1 items").arg(count);
        }
        return stat[key] || I18n.tr("Unavailable");
    }

    Item {
        id: bounds
        anchors.fill: parent
        anchors.leftMargin: row.sideGap
        anchors.rightMargin: row.sideGap
        anchors.topMargin: Config.viewMetrics.itemGap / 2
        anchors.bottomMargin: anchors.topMargin
    }

    Loader {
        id: sheet
        anchors.fill: parent
        active: row.drawn
        sourceComponent: ink
    }

    Component {
        id: ink
        Item {
            property FilePreview art: filePreview

            StateWash {
                id: highlight
                // Keep cached highlights from painting over the header as we scroll.
                visible: Viewport.onScreen(row.view, row.y + y, height)
                anchors.fill: parent
                anchors.leftMargin: row.sideGap
                anchors.rightMargin: row.sideGap
                anchors.topMargin: Config.viewMetrics.itemGap / 2
                anchors.bottomMargin: anchors.topMargin
                selected: row.isSelected
                hovered: pointer.containsMouse
                pressSource: pointer
            }

            Row {
                anchors.left: parent.left
                height: parent.height
                opacity: Files.contentOpacity(row.modelData.hidden)
                Repeater {
                    model: row.table.columnKeys
                    Item {
                        required property string modelData
                        readonly property bool isName: modelData === "name"
                        width: row.table.sizes[modelData]
                        height: row.height
                        Label {
                            anchors.fill: parent
                            anchors.leftMargin: parent.isName
                                ? row.previewInset + row.table.iconSize + LithicTokens.space.s2
                                : row.table.inset
                            anchors.rightMargin: LithicTokens.space.s2
                            text: row.value(parent.modelData)
                            textFormat: Text.PlainText
                            typeRole: parent.isName ? "row" : "detail"
                            font.pixelSize: parent.isName
                                ? row.table.metrics.labelSize : row.table.metrics.detailSize
                            ink: row.isSelected && !Tone.engraved ? Tone.rowOnInk
                                : parent.isName ? Lithic.fg : Lithic.fg2
                            horizontalAlignment: Text.AlignLeft
                            verticalAlignment: Text.AlignVCenter
                            maximumLineCount: 1
                            elide: Text.ElideRight
                            clip: true
                        }
                    }
                }
            }

            FilePreview {
                id: filePreview
                anchors.left: parent.left
                anchors.leftMargin: row.previewInset
                anchors.verticalCenter: parent.verticalCenter
                modelData: row.modelData
                iconName: Files.iconName(row.modelData)
                imageSize: row.table.iconSize
                nearViewport: Viewport.nearViewport(row.view, row.y, row.height)
                priority: Viewport.onScreen(row.view, row.y, row.height) ? 0 : 1
                opacity: Files.contentOpacity(row.modelData.hidden)
            }

            GitSign {
                anchors.right: filePreview.right
                anchors.bottom: filePreview.bottom
                anchors.margins: -4
                state_: Git.markOf(row.table.signs, row.modelData.name)
                visible: scale > 0
                size: 13
                ringed: true
            }
        }
    }

    FilePointer {
        id: pointer
        anchors.fill: bounds
        artwork: sheet.item ? sheet.item.art : null
        entry: row.modelData
        transfer: row.table.transfer
        onPicked: modifiers => row.table.picked(entry.path, modifiers)
        onOpened: row.table.opened(entry.path)
        onContextRequested: (x, y) => row.table.contextRequested(entry.path, pointer, x, y)
    }
}
