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
    // The engraved style draws a 3 px hairline; a round design centres the
    // style's own thumb in the same track.
    padding: Tone.engraved ? LithicTokens.space.s1 : Math.max(0, (width - Tone.scrollThumb) / 2)
    minimumSize: Math.min(1, FrameMetrics.fieldHeight / Math.max(1, availableHeight))

    // The track sits beside the viewport, so wheel events here would
    // otherwise miss the view. Prefer the touchpad's exact pixel distance.
    WheelHandler {
        target: null
        acceptedDevices: PointerDevice.Mouse | PointerDevice.TouchPad
        acceptedModifiers: Qt.NoModifier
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
        color: Tone.engraved
            ? (bar.hovered || bar.pressed ? Tone.hover : Tone.line)
            : "transparent"
    }
    contentItem: CutRect {
        // the style's corner, capped to the thumb's own width: a pill when round
        cut: Tone.engraved ? Math.min(Tone.rowCut, width / 4) : 99
        fill: Tone.engraved
            ? (bar.pressed ? Tone.accent : bar.hovered || bar.active ? Lithic.fg2 : Tone.guideLit)
            : (bar.pressed || bar.hovered || bar.active ? Tone.scrollThumbActive : Tone.scrollThumbColor)
    }
}
