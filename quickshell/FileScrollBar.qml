// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Qt keeps the thumb linked to its Flickable, including wheel scrolling
// and programmatic jumps. The pane supplies a separate right-hand track.
import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

T.ScrollBar {
    id: bar
    required property Flickable view
    visible: view.visible
    anchors.fill: parent
    Accessible.name: I18n.tr("Scroll files")
    orientation: Qt.Vertical
    hoverEnabled: true
    padding: LithicTokens.space.s1
    minimumSize: Math.min(1, FrameMetrics.fieldHeight / Math.max(1, availableHeight))

    // The track sits beside the viewport, so wheel events here would
    // otherwise miss the view. Prefer the touchpad's exact pixel distance.
    WheelHandler {
        target: null
        acceptedDevices: PointerDevice.Mouse | PointerDevice.TouchPad
        onWheel: event => {
            const list = bar.view;
            const delta = event.pixelDelta.y || event.angleDelta.y / 120 * 2 * FrameMetrics.fieldHeight;
            if (!delta || bar.pressed) return;
            list.cancelFlick();
            const end = list.originY + Math.max(0, list.contentHeight - list.height);
            list.contentY = Math.max(list.originY, Math.min(end, list.contentY - delta));
        }
    }

    background: Rectangle {
        color: bar.hovered || bar.pressed ? Tone.hover : Tone.line
    }
    contentItem: CutRect {
        cut: Math.min(Tone.rowCut, width / 4)
        fill: bar.pressed ? Tone.accent : bar.hovered || bar.active ? Lithic.fg2 : Tone.guideLit
    }
}
