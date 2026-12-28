// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Sorting and moving use the heading. Only the grip resizes the column.
pragma ComponentBehavior: Bound
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/details.js" as Details

Item {
    id: headings
    required property var table
    property int dropIndex: -1

    readonly property var edges: {
        const positions = [0];
        for (const key of table.columnKeys)
            positions.push(positions[positions.length - 1] + table.sizes[key]);
        return positions;
    }

    function edge(index) {
        return I18n.rtl ? width - edges[index] : edges[index];
    }

    function destination(x) {
        const offset = I18n.rtl ? width - x : x;
        for (let i = 1; i < table.columnKeys.length; ++i)
            if (offset < edges[i + 1]) return i;
        return table.columnKeys.length - 1;
    }

    Repeater {
        model: headings.table.columnKeys
        Item {
            id: heading
            objectName: "columnHead-" + modelData
            required property string modelData
            required property int index
            readonly property bool active: headings.table.sortKey === modelData
            // a column that is leaving has no place any more
            x: headings.edge(I18n.rtl ? index + 1 : index) || 0
            width: headings.table.sizes[modelData]
            height: headings.height
            clip: true
            activeFocusOnTab: true
            Accessible.role: Accessible.Button
            Accessible.name: headings.table.titles[modelData]
            Accessible.onPressAction: headings.table.sortBy(modelData)
            Keys.onReturnPressed: headings.table.sortBy(modelData)
            Keys.onSpacePressed: headings.table.sortBy(modelData)

            StateWash {
                anchors.fill: parent
                hovered: face.containsMouse || heading.activeFocus
                selected: headings.dropIndex === heading.index
            }
            Glyph {
                id: arrow
                anchors.left: parent.left
                anchors.leftMargin: LithicTokens.space.s2
                anchors.verticalCenter: parent.verticalCenter
                visible: heading.active
                name: headings.table.sorting ? "hourglass_empty"
                    : headings.table.ascending ? "arrow_upward" : "arrow_downward"
                ink: Tone.accent
                size: LithicTokens.type.row.size
            }
            Label {
                anchors.fill: parent
                anchors.leftMargin: heading.active
                    ? arrow.anchors.leftMargin + arrow.width + LithicTokens.space.s1
                    : headings.table.inset
                anchors.rightMargin: LithicTokens.space.s2
                verticalAlignment: Text.AlignVCenter
                typeRole: "label"
                font.pixelSize: headings.table.metrics.detailSize
                text: headings.table.titles[heading.modelData]
                maximumLineCount: 1
            }

            MouseArea {
                id: face
                anchors.fill: parent
                hoverEnabled: true
                acceptedButtons: Qt.LeftButton | Qt.RightButton
                preventStealing: true
                cursorShape: headings.dropIndex >= 0 ? Qt.ClosedHandCursor : Qt.PointingHandCursor
                property real startX
                onPressed: mouse => startX = mouse.x
                onPositionChanged: mouse => {
                    if (!(pressedButtons & Qt.LeftButton) || heading.index === 0) return;
                    if (headings.dropIndex < 0 && Math.abs(mouse.x - startX) < Qt.styleHints.startDragDistance) return;
                    headings.dropIndex = headings.destination(mapToItem(headings, mouse.x, mouse.y).x);
                }
                onCanceled: headings.dropIndex = -1
                onReleased: mouse => {
                    const to = headings.dropIndex;
                    headings.dropIndex = -1;
                    if (mouse.button === Qt.RightButton) {
                        headings.table.chooseColumns();
                    } else if (to >= 0) {
                        // it takes the other one's place; those there is no room for keep theirs
                        const all = headings.table.chosenKeys;
                        Config.layout.detailColumns = Details.move(all, all.indexOf(heading.modelData), all.indexOf(headings.table.columnKeys[to])).join(",");
                    } else if (containsMouse) {
                        headings.table.sortBy(heading.modelData);
                    }
                }
            }
        }
    }

    // Center each hit area on a shared edge. There is no grip after the last column.
    Repeater {
        model: headings.table.columnKeys.length - 1
        MouseArea {
            id: grip
            objectName: "columnGrip" + index
            required property int index
            property real startX
            property var original
            x: headings.edge(index + 1) - width / 2
            width: LithicTokens.space.s2 * 2
            height: headings.height
            cursorShape: Qt.SizeHorCursor
            hoverEnabled: true
            preventStealing: true
            onPressed: mouse => {
                startX = mapToItem(headings, mouse.x, mouse.y).x;
                original = headings.table.sizes;
                headings.table.heldKeys = headings.table.columnKeys;
            }
            onPositionChanged: mouse => {
                if (!pressed) return;
                const dx = mapToItem(headings, mouse.x, mouse.y).x - startX;
                const table = headings.table;
                table.draftWidths = Details.resize(table.columnKeys, original, index,
                    I18n.rtl ? -dx : dx, table.availableWidth, table.iconSize);
            }
            onReleased: {
                const table = headings.table;
                if (table.draftWidths) {
                    const saved = Details.readWidths(Config.layout.detailWidths);
                    Config.layout.detailWidths = JSON.stringify(Object.assign(saved, table.sizes));
                }
                table.draftWidths = null;
                table.heldKeys = null;
            }
            onCanceled: {
                headings.table.draftWidths = null;
                headings.table.heldKeys = null;
            }
            Rectangle {
                anchors.centerIn: parent
                width: LithicTokens.size.hairline
                height: parent.height / 2
                color: grip.containsMouse || grip.pressed ? Tone.accent : Tone.guideLit
            }
        }
    }
}
