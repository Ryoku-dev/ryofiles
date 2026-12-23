// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Horizontal strip of open folder tabs with a New Tab button. The window owns
// every tab's state; this strip only draws the titles and asks for changes.
import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

Item {
    id: root
    objectName: "tabBar"

    required property FileDrag transfer
    property var tabs: []
    // The ListView only rebuilds its delegates when the tab ids, order or
    // titles change. Window snapshots replace `tabs` on every listing or
    // selection change, and feeding that array straight to the view reset its
    // layout under a click.
    property var tabModel: []
    property int activeTabId: 0
    property int draggedId: 0
    property int dragFrom: -1
    property int dropIndex: -1
    property real dragDeltaX: 0
    readonly property bool dragging: draggedId !== 0

    signal tabSelected(int id)
    signal tabClosed(int id)
    signal newTabRequested()
    signal tabMoved(int id, int toIndex)

    implicitHeight: Tone.tabsHeight

    Component.onCompleted: root._syncTabModel()
    onTabsChanged: root._syncTabModel()

    function _syncTabModel() {
        const next = [];
        for (let i = 0; i < root.tabs.length; ++i) {
            next.push({ id: root.tabs[i].id, title: root.tabs[i].title, path: root.tabs[i].path });
        }
        if (next.length === root.tabModel.length) {
            let same = true;
            for (let i = 0; i < next.length; ++i) {
                if (next[i].id !== root.tabModel[i].id
                    || next[i].path !== root.tabModel[i].path
                    || next[i].title !== root.tabModel[i].title) {
                    same = false;
                    break;
                }
            }
            if (same) return;
        }
        root.tabModel = next;
    }

    function _dropIndex(from, centre) {
        let to = from;
        for (let i = 0; i < root.tabs.length; ++i) {
            if (i === from) continue;
            const other = strip.itemAtIndex(i);
            if (!other) continue;
            const otherCentre = other.x + other.width / 2;
            if (i < from && centre < otherCentre) to = Math.min(to, i);
            else if (i > from && centre > otherCentre) to = Math.max(to, i);
        }
        return to;
    }

    function _beginDrag(id, index) {
        root.draggedId = id;
        root.dragFrom = index;
        root.dropIndex = index;
        root.dragDeltaX = 0;
    }

    function _updateDrag(id, centre) {
        if (root.draggedId !== id || root.dragFrom < 0) return;
        root.dropIndex = root._dropIndex(root.dragFrom, centre);
    }

    function _finishDrag(id) {
        if (root.draggedId !== id) return;
        const from = root.dragFrom;
        const to = root.dropIndex;
        root._clearDrag();
        if (from >= 0 && to >= 0 && to !== from) root.tabMoved(id, to);
    }

    function _cancelDrag(id) {
        if (root.draggedId !== id) return;
        root._clearDrag();
    }

    function _clearDrag() {
        root.draggedId = 0;
        root.dragFrom = -1;
        root.dropIndex = -1;
        root.dragDeltaX = 0;
    }

    function _markerX() {
        if (root.draggedId === 0 || root.dragFrom < 0 || root.dropIndex < 0
            || root.dropIndex === root.dragFrom)
            return -1;
        const target = strip.itemAtIndex(root.dropIndex);
        if (!target) return -1;
        const contentX = root.dropIndex < root.dragFrom
            ? target.x - strip.spacing / 2
            : target.x + target.width + strip.spacing / 2;
        return Math.max(0, Math.min(strip.width, contentX - strip.contentX));
    }

    Rectangle {
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        height: LithicTokens.size.hairline
        color: Lithic.paint("tabLine")
    }

    ListView {
        id: strip
        objectName: "tabStrip"
        anchors.left: parent.left
        anchors.right: addButton.left
        anchors.rightMargin: LithicTokens.space.s2
        anchors.top: parent.top
        anchors.bottom: parent.bottom
        orientation: ListView.Horizontal
        spacing: Tone.segmented ? 0 : LithicTokens.space.s1
        clip: true
        boundsBehavior: Flickable.StopAtBounds
        model: root.tabModel

        delegate: T.AbstractButton {
            id: tab
            required property var modelData
            required property int index
            readonly property bool active: modelData.id === root.activeTabId
            readonly property bool showClose: root.tabs.length > 1
            readonly property bool dragging: root.draggedId === modelData.id
            objectName: "tab-" + modelData.id

            width: Math.min(220, Math.max(showClose ? 116 : 76,
                label.implicitWidth + (showClose ? 60 : 28)))
            height: strip.height
            opacity: dragging ? 0.8 : 1
            z: dragging ? 1 : 0
            transform: Translate { x: tab.dragging ? root.dragDeltaX : 0 }
            hoverEnabled: true
            focusPolicy: Qt.TabFocus
            Accessible.role: Accessible.PageTab
            Accessible.name: modelData.title
            Accessible.selected: active
            onClicked: root.tabSelected(modelData.id)

            background: Item {
                CutRect {
                    id: plane
                    anchors.fill: parent
                    anchors.bottomMargin: 2
                    part: "nav"
                    fill: Lithic.stateFill("transparent", label.ink,
                        tab.hovered || tab.visualFocus, tab.down, tab.visualFocus)
                    pressSource: tab
                    pressInk: label.ink
                    ChiselColorBehavior on fill {
                        duration: tab.hovered ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut
                    }
                }
                FocusRing {
                    readonly property real out: Lithic.style.look.layer ? 0 : outset
                    x: -out
                    y: -out
                    width: parent.width + out * 2
                    height: parent.height - 2 + out * 2
                    keyboardFocusVisible: tab.visualFocus
                    part: "nav"
                }
                // the active tab's indicator: a plane, a short line or a label-wide line, from the style
                CutRect {
                    id: indicator
                    visible: tab.active
                    readonly property bool _plane: Tone.tabMark === "plane"
                    readonly property real _width: _plane
                        ? Math.max(0, parent.width - LithicTokens.space.s1 * 2)
                        : Tone.tabMark === "label"
                            ? Math.min(parent.width, Math.max(24, label.implicitWidth))
                        : Tone.tabMark === "short" ? LithicTokens.space.s4
                        : parent.width
                    part: "tabMark"
                    fill: Lithic.paint("tabMark")
                    x: _plane ? LithicTokens.space.s1
                        : Tone.tabMark === "label"
                            ? Math.max(0, Math.min(parent.width - _width,
                                label.x + (label.width - _width) / 2))
                        : (parent.width - _width) / 2
                    y: _plane ? LithicTokens.space.s1 : parent.height - height
                    width: _width
                    height: _plane ? Math.max(0, parent.height - LithicTokens.space.s1 * 2)
                        : Tone.tabsBlade
                    ChiselNumberBehavior on x { duration: Lithic.style.motion.spatial }
                    ChiselNumberBehavior on width { duration: Lithic.style.motion.spatial }
                }
            }

            contentItem: Item {
                Label {
                    id: label
                    anchors.left: parent.left
                    anchors.leftMargin: 12
                    anchors.right: closeButton.left
                    anchors.rightMargin: 4
                    anchors.verticalCenter: parent.verticalCenter
                    text: tab.modelData.title
                    typeRole: "label"
                    ink: tab.active ? Lithic.paint("tabOnInk")
                        : tab.hovered || tab.visualFocus ? Lithic.fg2 : Lithic.paint("tabInk")
                    elide: Text.ElideMiddle
                    maximumLineCount: 1
                    ChiselColorBehavior on ink {
                        duration: tab.hovered ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut
                    }
                }

                Item {
                    id: closeButton
                    visible: tab.showClose
                    width: 22
                    height: 22
                    anchors.right: parent.right
                    anchors.rightMargin: 6
                    anchors.verticalCenter: parent.verticalCenter

                    CutRect {
                        anchors.fill: parent
                        part: "iconButton"
                        fill: Lithic.stateFill("transparent",
                            tab.active ? Lithic.paint("tabOnInk") : Lithic.fg,
                            closeHover.containsMouse, closeHover.pressed, false)
                    }

                    Glyph {
                        anchors.centerIn: parent
                        name: "close"
                        size: 13
                        ink: tab.active ? Lithic.paint("tabOnInk") : Lithic.fg3
                    }

                    MouseArea {
                        id: closeHover
                        anchors.fill: parent
                        hoverEnabled: true
                        Accessible.name: I18n.tr("Close tab")
                        onClicked: root.tabClosed(tab.modelData.id)
                    }
                }
            }

            FileDropArea {
                anchors.fill: parent
                transfer: root.transfer
                folder: tab.modelData.path.startsWith("/") ? tab.modelData.path : ""
            }

            DragHandler {
                id: tabDrag
                target: null
                yAxis.enabled: false
                cursorShape: Qt.ClosedHandCursor
                onActiveChanged: {
                    if (active) {
                        root._beginDrag(tab.modelData.id, tab.index);
                    } else {
                        root._finishDrag(tab.modelData.id);
                    }
                }
                onCanceled: root._cancelDrag(tab.modelData.id)
                onCentroidChanged: {
                    if (!active) return;
                    root.dragDeltaX = centroid.scenePosition.x - centroid.scenePressPosition.x;
                    root._updateDrag(tab.modelData.id, tab.x + tab.width / 2 + root.dragDeltaX);
                }
            }
        }
    }

    Rectangle {
        id: dropMarker
        objectName: "tabDropMarker"
        visible: root._markerX() >= 0
        x: root._markerX()
        y: 4
        width: 2
        height: Math.max(0, root.height - 8)
        radius: 1
        color: Tone.accent
        z: 2
    }

    T.AbstractButton {
        id: addButton
        objectName: "newTabButton"
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        width: root.height
        height: root.height
        hoverEnabled: true
        focusPolicy: Qt.TabFocus
        Accessible.role: Accessible.Button
        Accessible.name: I18n.tr("New Tab")
        onClicked: root.newTabRequested()

        background: Item {
            CutRect {
                anchors.fill: parent
                part: "iconButton"
                fill: Lithic.stateFill("transparent", Lithic.fg,
                    addButton.hovered || addButton.visualFocus, addButton.down, addButton.visualFocus)
                pressSource: addButton
                pressInk: Lithic.fg
                ChiselColorBehavior on fill {
                    duration: addButton.hovered ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut
                }
            }
            FocusRing {
                readonly property real out: Lithic.style.look.layer ? 0 : outset
                x: -out
                y: -out
                width: parent.width + out * 2
                height: parent.height + out * 2
                keyboardFocusVisible: addButton.visualFocus
                part: "iconButton"
            }
        }

        contentItem: Item {
            Glyph {
                anchors.centerIn: parent
                name: "add"
                size: 18
                ink: addButton.hovered || addButton.visualFocus ? Lithic.fg : Lithic.fg2
            }
        }
    }
}
