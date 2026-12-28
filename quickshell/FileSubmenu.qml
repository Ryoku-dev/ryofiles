// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A side panel shares the host menu's rows and returns focus one level
// at a time. Clamp each level to the pane, not the preceding panel.
import QtQuick
import Lithic
import "Singletons"

FileContextMenu {
    id: panel
    required property FileContextMenu host
    required property bool opensLeft
    property real hostTop: host.y
    property real paneHeight: host.parent.height
    property real hostLeft: host.x
    property real paneWidth: host.parent.width
    // Without room beside the host it lies over it, under the row it belongs to.
    readonly property real beside: opensLeft ? -width : host.width
    readonly property bool laps: Math.abs(x - beside) > 1
    property int hostIndex: -1
    property real rowTop: 0
    property bool keyboardOpened: false

    parent: host
    visible: false
    z: 1
    x: Math.max(-hostLeft, Math.min(beside, paneWidth - width - hostLeft))
    y: Math.max(-hostTop, Math.min(rowTop + (laps ? Tone.menuItem : 0), paneHeight - height - hostTop))

    function openFor(row, keyboard) {
        leaveDelay.stop();
        keyboardOpened = keyboard;
        hostIndex = row.index;
        rowTop = row.mapToItem(host, 0, 0).y - Tone.menuPad;
        visible = true;
        if (keyboard) focusRow(0);
    }

    function hoverRow(row) {
        // Qt sends an initial position for a stationary pointer as the
        // menus appear. Wait for movement before dismissing keyboard focus.
        if (visible && keyboardOpened) {
            keyboardOpened = false;
            return;
        }
        if (row.modelData.submenu) openFor(row, false);
        else if (visible && !leaveDelay.running) leaveDelay.start();
    }

    // Allow a diagonal path across a neighbouring row into the side menu.
    Timer {
        id: leaveDelay
        interval: 220
        onTriggered: panel.visible = false
    }
    HoverHandler {
        onHoveredChanged: if (hovered) leaveDelay.stop()
    }

    function back() {
        visible = false;
        host.focusRow(hostIndex);
    }

    function horizontal(left) {
        if (left !== opensLeft) back();
        else if (items[focusedIndex]?.submenu) trigger(focusedIndex);
    }

    Keys.onEscapePressed: back()
    Keys.onLeftPressed: horizontal(true)
    Keys.onRightPressed: horizontal(false)
}
