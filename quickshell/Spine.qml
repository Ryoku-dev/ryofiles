// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The long line beside the open sheet. The folders above it come first, one
// under the other, then the other tabs, which can be dragged into another
// order. It always fills its height: opening a folder puts the one before it
// here, and everything else makes room.
import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/folio.js" as Folio
import "lib/urls.js" as Urls

Item {
    id: root
    objectName: "tabBar"

    required property FileDrag transfer
    required property Item stage
    // the folders above the open one, from the root of its place: { path, title }
    property var ups: []
    // every open tab, and which one the sheet shows
    property var tabs: []
    property int activeTabId: 0
    property var counts: ({})

    signal climbed(string path)
    signal tabSelected(int id)
    signal tabClosed(int id)
    signal tabMoved(int id, int toIndex)
    signal opened(string path)

    readonly property int gap: 5
    readonly property var others: root.tabs.filter(tab => tab.id !== root.activeTabId)
    readonly property bool filled: root.ups.length + root.others.length > 0
    readonly property var plan: Folio.line(root.ups.length, root.others.length, root.height, root.gap)

    // What stands in the line, by key, so a part that stays moves and only a
    // new one is built.
    readonly property var wanted: root.ups.slice(root.plan.hidden).map((up, i) => ({
        key: "up:" + up.path, tab: 0, path: up.path, cover: "", folded: i === 0 && root.plan.hidden > 0,
        title: i === 0 && root.plan.hidden > 0 ? "…" : up.title, tip: up.path
    })).concat(root.others.map(tab => ({
        key: "tab:" + tab.id, tab: tab.id, path: String(tab.path), folded: false, title: tab.title,
        tip: tab.path, cover: root._cover(tab)
    })))
    onWantedChanged: root._sync()
    Component.onCompleted: root._sync()

    // a tab shows the first picture of its folder that is already made
    function _cover(tab) {
        const files = tab.files || [];
        for (let i = 0; i < files.length && i < 40; i++) {
            if (files[i].kind !== "image") continue;
            const made = Backend.thumbnails[Backend.thumbnailKey(files[i].path, Math.round(Config.viewMetrics.imageSize * 1.6))];
            if (made) return made;
        }
        return "";
    }

    ListModel { id: parts }
    function _sync() {
        const list = root.wanted;
        for (let i = 0; i < list.length; i++) {
            let at = -1;
            for (let j = i; j < parts.count; j++) if (parts.get(j).key === list[i].key) { at = j; break; }
            if (at < 0) parts.insert(i, list[i]);
            else {
                if (at !== i) parts.move(at, i, 1);
                parts.set(i, list[i]);
            }
        }
        if (parts.count > list.length) parts.remove(list.length, parts.count - list.length);
    }

    // ── a tab being dragged to another place ──
    property int draggedId: 0
    property real dragDelta: 0
    property int dropIndex: -1
    readonly property bool dragging: draggedId !== 0
    readonly property int firstTab: root.plan.slots.length - root.others.length
    function _dropAt(from, centre) {
        let to = from;
        for (let i = 0; i < root.others.length; i++) {
            const slot = root.plan.slots[root.firstTab + i];
            const middle = slot.y + slot.height / 2;
            if (i < from && centre < middle) { to = i; break; }
            if (i > from && centre > middle) to = i;
        }
        return to;
    }
    function _finish(id) {
        const from = root.others.findIndex(tab => tab.id === id);
        const to = root.dropIndex;
        root.draggedId = 0;
        root.dragDelta = 0;
        root.dropIndex = -1;
        if (from < 0 || to < 0 || from === to) return;
        // the order of all tabs, with the open one keeping its place
        root.tabMoved(id, root.tabs.findIndex(tab => tab.id === root.others[to].id));
    }

    Repeater {
        id: repeater
        model: parts
        T.AbstractButton {
            id: leaf
            required property var model
            required property int index
            readonly property int tab: model.tab
            readonly property var slot: root.plan.slots[index] || ({ y: 0, height: 0 })
            readonly property bool held: root.dragging && root.draggedId === tab
            // the others make room while one is carried past them
            readonly property real nudge: {
                if (!root.dragging || held || !tab || root.dropIndex < 0) return 0;
                const from = root.others.findIndex(other => other.id === root.draggedId);
                const me = index - root.firstTab;
                const room = slot.height + root.gap;
                return me > from && me <= root.dropIndex ? -room : me < from && me >= root.dropIndex ? room : 0;
            }
            objectName: tab ? "tab-" + tab : "up-" + model.path
            width: root.width
            y: held ? slot.y + root.dragDelta : top.value + nudgeMove.value
            height: tall.value
            z: held ? 2 : 0
            hoverEnabled: true
            focusPolicy: Qt.TabFocus
            Accessible.role: tab ? Accessible.PageTab : Accessible.Button
            Accessible.name: model.title
            onClicked: tab ? root.tabSelected(tab) : root.climbed(model.path)
            Keys.onDeletePressed: if (tab) root.tabClosed(tab)

            Spring { id: top; kind: "move"; target: leaf.slot.y; epsilon: 0.3; duration: 240 }
            Spring { id: tall; kind: "move"; target: leaf.slot.height; epsilon: 0.3; duration: 240 }
            Spring { id: nudgeMove; kind: "move"; target: leaf.nudge; epsilon: 0.3; duration: 180 }

            // it comes from the sheet it used to be
            property real seen: 0
            NumberAnimation on seen { from: 0; to: 1; duration: Tone.move; easing.type: Easing.OutCubic }
            opacity: seen
            transform: Translate { x: (1 - leaf.seen) * 22 * (I18n.rtl ? -1 : 1) }

            readonly property color ink: hovered || visualFocus || held ? Lithic.fg : Lithic.fg2
            background: Item {
                CutRect {
                    anchors.fill: parent
                    // parts of one line are joined: the full corner only at its ends
                    readonly property real full: Lithic.partCorner("card", width, height)
                    readonly property real joined: Math.min(full, 4)
                    readonly property bool upBefore: !leaf.tab && leaf.index > 0
                    readonly property bool upAfter: !leaf.tab && leaf.index < root.firstTab - 1
                    cutTopLeft: upBefore ? joined : full
                    cutTopRight: cutTopLeft
                    cutBottomLeft: upAfter ? joined : full
                    cutBottomRight: cutBottomLeft
                    fill: Lithic.stateFill(leaf.held ? Tone.card : Lithic.mix(Tone.side, Tone.pane, 0.55), Lithic.fg,
                        leaf.hovered || leaf.visualFocus, leaf.down, leaf.visualFocus)
                    strokeWidth: 1
                    strokeColor: Tone.paneStroke
                    ChiselColorBehavior on fill { duration: leaf.hovered ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut }
                }
                FocusRing { keyboardFocusVisible: leaf.visualFocus; part: "card" }
            }

            contentItem: Item {
                clip: true
                Item {
                    id: face
                    visible: leaf.tab > 0
                    width: 20
                    height: 20
                    anchors.horizontalCenter: parent.horizontalCenter
                    y: Math.min(9, (parent.height - height) / 2)
                    CutClip {
                        anchors.fill: parent
                        visible: leaf.model.cover !== ""
                        cut: 3
                        Image {
                            anchors.fill: parent
                            source: leaf.model.cover ? Urls.fileUrl(leaf.model.cover) : ""
                            fillMode: Image.PreserveAspectCrop
                            sourceSize.width: 40
                        }
                    }
                    Glyph {
                        anchors.centerIn: parent
                        visible: leaf.model.cover === ""
                        name: "folder"
                        size: 18
                        ink: leaf.ink
                    }
                }
                // the name reads upwards and ends at the top
                Item {
                    id: words
                    readonly property real from: leaf.tab ? 36 : 14
                    readonly property real room: Math.max(0, parent.height - from - (leaf.tab ? 32 : 10))
                    visible: room > 24
                    width: room
                    height: parent.width
                    x: (parent.width - width) / 2
                    y: from + (room - height) / 2
                    rotation: -90
                    Label {
                        id: name
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.min(implicitWidth, words.width)
                        LayoutMirroring.enabled: false
                        text: leaf.model.title
                        typeRole: "row"
                        font.weight: Font.DemiBold
                        ink: leaf.ink
                        elide: Text.ElideRight
                    }
                    Label {
                        anchors.right: name.left
                        anchors.rightMargin: 10
                        anchors.verticalCenter: parent.verticalCenter
                        LayoutMirroring.enabled: false
                        visible: text !== "" && words.width - name.width > implicitWidth + 12
                        text: !leaf.tab && !leaf.model.folded && root.counts[leaf.model.path] !== undefined ? root.counts[leaf.model.path] : ""
                        typeRole: "monoSm"
                        numeric: true
                        inkRole: "fg3"
                    }
                }
                Plaque {
                    id: shut
                    objectName: "close-" + leaf.tab
                    visible: leaf.tab > 0 && parent.height > 58
                    anchors.horizontalCenter: parent.horizontalCenter
                    anchors.bottom: parent.bottom
                    anchors.bottomMargin: 6
                    part: "iconButton"
                    kind: "quiet"
                    width: 24
                    height: 24
                    glyph: "close"
                    focusPolicy: Qt.NoFocus
                    accessibleName: I18n.tr("Close tab")
                    opacity: leaf.hovered ? 1 : 0.55
                    onClicked: root.tabClosed(leaf.tab)
                }
            }

            Tooltip {
                parent: root.stage
                anchorItem: leaf
                text: leaf.model.tip
                visible: leaf.hovered && !root.dragging && !root.transfer.active
                function calculatePlacement() {
                    const at = leaf.mapToItem(parent, 0, 0);
                    return { x: I18n.rtl ? at.x - width - 8 : at.x + leaf.width + 8, y: at.y + 8, above: false };
                }
            }
            FileDropArea {
                anchors.fill: parent
                transfer: root.transfer
                folder: leaf.model.path.startsWith("/") ? leaf.model.path : ""
            }
            TapHandler {
                acceptedButtons: Qt.MiddleButton
                onTapped: leaf.tab ? root.tabClosed(leaf.tab) : root.opened(leaf.model.path)
            }
            DragHandler {
                target: null
                enabled: leaf.tab > 0 && root.others.length > 1
                xAxis.enabled: false
                cursorShape: Qt.ClosedHandCursor
                onActiveChanged: {
                    if (active) {
                        root.dropIndex = leaf.index - root.firstTab;
                        root.draggedId = leaf.tab;
                    } else if (root.draggedId === leaf.tab) {
                        root._finish(leaf.tab);
                    }
                }
                onCanceled: { root.dropIndex = -1; root._finish(leaf.tab); }
                onCentroidChanged: {
                    if (!active || root.draggedId !== leaf.tab) return;
                    root.dragDelta = centroid.scenePosition.y - centroid.scenePressPosition.y;
                    root.dropIndex = root._dropAt(leaf.index - root.firstTab, leaf.slot.y + leaf.slot.height / 2 + root.dragDelta);
                }
            }
        }
    }
}
