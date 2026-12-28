// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A press stays a click until the pointer crosses the desktop drag threshold.
// In particular, pressing an already selected item must not collapse the group.
import QtQuick

MouseArea {
    id: pointer
    required property var entry
    required property FilePreview artwork
    required property FileDrag transfer
    // dragged alone, whatever is chosen in the folder
    property bool alone: false
    signal picked(int modifiers)
    signal opened()
    signal contextRequested(real x, real y)

    hoverEnabled: true
    acceptedButtons: Qt.LeftButton | Qt.RightButton
    preventStealing: true
    cursorShape: dragged && pressed ? Qt.ClosedHandCursor : Qt.PointingHandCursor
    property point origin
    property bool dragged: false
    // a row can be given another file under a press: that one was not pressed
    property string aim: ""
    // what a pressable part tells the style's ripple: held, and where
    readonly property bool down: pressed && pressedButtons & Qt.LeftButton
    readonly property real pressX: origin.x
    readonly property real pressY: origin.y

    onPressed: mouse => {
        origin = Qt.point(mouse.x, mouse.y);
        dragged = false;
        aim = entry.path;
    }
    onPositionChanged: mouse => {
        if (!(pressedButtons & Qt.LeftButton)) return;
        if (!dragged) {
            if (entry.path !== aim) return;
            const distance = Math.abs(mouse.x - origin.x) + Math.abs(mouse.y - origin.y);
            if (distance < Qt.styleHints.startDragDistance) return;
            dragged = true;
            transfer.begin(pointer, entry, alone ? [entry.path] : null);
        }
        transfer.track(pointer, mouse);
    }
    onReleased: mouse => {
        if (dragged && mouse.button === Qt.LeftButton)
            transfer.finish(pointer, mouse);
    }
    onCanceled: if (transfer && transfer.owner === pointer) transfer.cancel()
    onClicked: mouse => {
        if (dragged || entry.path !== aim) return;
        if (mouse.button === Qt.RightButton) contextRequested(mouse.x, mouse.y);
        else picked(mouse.modifiers);
    }
    onDoubleClicked: mouse => {
        if (mouse.button !== Qt.LeftButton || (mouse.modifiers & (Qt.ControlModifier | Qt.ShiftModifier)))
            mouse.accepted = false;
        else if (!dragged)
            opened();
    }

    readonly property bool dropping: drop.containsDrag
    FileDropArea {
        id: drop
        anchors.fill: parent
        transfer: pointer.transfer
        folder: pointer.entry.kind === "dir" && !pointer.alone ? pointer.entry.path : ""
    }
}
