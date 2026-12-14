// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Only a left press in the gaps belongs to the box. Item presses pass
// through to FilePointer, which can still drag the whole selection.
import QtQuick
import Lithic
import "Singletons"
import "lib/selection.js" as Selection

MouseArea {
    id: box
    required property Flickable view
    required property var entries
    required property var selectedPaths
    signal finished(var paths)

    acceptedButtons: Qt.LeftButton
    cursorShape: undefined
    preventStealing: true
    clip: true

    property bool tracking: false
    property bool dragging: false
    property int modifiers: 0
    property point start
    readonly property real startY: start.y - view.contentY
    property point tip
    property var areas: new Map()
    property var preview: new Set()

    function cancel() {
        tracking = false;
        dragging = false;
        areas.clear();
        preview = new Set();
    }

    // Store content coordinates, never delegates. A scrolled-out tile may
    // be destroyed, but its exact caption height still matters on reversal.
    function measure() {
        const top = view.mapToItem(box, 0, 0).y;
        for (const item of view.contentItem.children) {
            const hit = item.hitArea;
            if (!hit || !item.modelData || hit.width <= 0 || hit.height <= 0) continue;
            const p = hit.mapToItem(box, 0, 0);
            if (p.y + hit.height <= top || p.y >= top + view.height) continue;
            areas.set(item.modelData.path, Qt.rect(p.x, p.y + view.contentY, hit.width, hit.height));
        }
    }

    function updatePreview() {
        const end = Qt.point(tip.x, tip.y + view.contentY);
        preview = Selection.inBox(areas, start, end, selectedPaths,
            modifiers & Qt.ControlModifier, modifiers & Qt.ShiftModifier);
    }

    function track(mouse) {
        tip = Qt.point(Math.max(0, Math.min(width, mouse.x)), Math.max(0, Math.min(height, mouse.y)));
        if (!dragging) {
            if (Math.abs(mouse.x - start.x) + Math.abs(mouse.y - startY) < Qt.styleHints.startDragDistance) return;
            measure();
            dragging = true;
        }
        updatePreview();
    }

    onPressed: mouse => {
        const p = mapToItem(view.contentItem, mouse.x, mouse.y);
        const item = view.contains(mapToItem(view, mouse.x, mouse.y)) ? view.itemAt(p.x, p.y) : null;
        if (item && item.hitArea.contains(item.hitArea.mapFromItem(box, mouse.x, mouse.y))) {
            mouse.accepted = false;
            return;
        }
        view.cancelFlick();
        start = Qt.point(mouse.x, mouse.y + view.contentY);
        modifiers = mouse.modifiers;
        tracking = true;
    }
    onPositionChanged: mouse => { if (tracking) track(mouse); }
    onReleased: mouse => {
        if (!tracking) return;
        track(mouse);
        // Commit once, in display order. Moving the rectangle over a single
        // folder must not start a recursive size request on every motion.
        const paths = dragging ? entries.filter(e => preview.has(e.path)).map(e => e.path) : [];
        cancel();
        finished(paths);
    }
    onCanceled: cancel()
    onWheel: event => event.accepted = tracking
    onViewChanged: if (tracking) cancel()
    onEntriesChanged: if (tracking) cancel()
    onSelectedPathsChanged: if (tracking) cancel()
    onWidthChanged: if (tracking) cancel()
    onHeightChanged: if (tracking) cancel()

    // Keep the press fixed to the listing while the pointer scrolls it.
    Timer {
        readonly property real edge: Math.min(box.height / 4, FrameMetrics.fieldHeight)
        readonly property real step: Math.max(0, box.tip.y - box.height + edge) - Math.max(0, edge - box.tip.y)
        interval: 16
        running: box.dragging && step !== 0
        repeat: true
        onTriggered: {
            const list = box.view;
            const bottom = list.originY + Math.max(0, list.contentHeight - list.height);
            const next = Math.max(list.originY, Math.min(bottom, list.contentY + step / 2));
            if (next === list.contentY) return;
            list.contentY = next;
            box.measure();
            box.updatePreview();
        }
    }

    CutRect {
        visible: box.dragging
        // The logical anchor can be thousands of rows away after scrolling.
        readonly property real clippedStart: Math.max(0, Math.min(box.height, box.startY))
        x: Math.min(box.start.x, box.tip.x)
        y: Math.min(clippedStart, box.tip.y)
        width: Math.max(strokeWidth, Math.abs(box.start.x - box.tip.x))
        height: Math.max(strokeWidth, Math.abs(clippedStart - box.tip.y))
        cut: Tone.rowCut
        strokeWidth: LithicTokens.size.hairline
        strokeColor: Tone.accent
        fill: Tone.boxWash
    }
}
