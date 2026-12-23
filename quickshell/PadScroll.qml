// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Two fingers on a touchpad move what this lies in, and it coasts on when they
// leave the pad. Qt follows them at the pointer's slow pace and stops dead. A
// wheel is left to Qt. Whatever else moves the view, or a press, ends it.
import QtQuick
import "Singletons"
import "lib/coast.js" as Coast

WheelHandler {
    id: pad
    objectName: "padScroll"

    // inside a Flickable the parent is its content
    property Flickable view: {
        let item = pad.parent;
        while (item && item.contentY === undefined) item = item.parent;
        return item;
    }
    readonly property bool coasting: coast.running
    property var _last: []
    property real _speed: 0
    property real _carried: 0
    property real _at: 0

    target: null
    acceptedDevices: PointerDevice.TouchPad
    acceptedModifiers: Qt.NoModifier

    function stop() {
        coast.stop();
        pad._speed = 0;
    }
    // to a place inside the view; false at its end
    function _go(y) {
        const view = pad.view, low = view.originY;
        const to = Math.max(low, Math.min(low + Math.max(0, view.contentHeight - view.height), y));
        view.contentY = to;
        pad._at = view.contentY;
        return to === y;
    }

    onWheel: event => pad.take(event.phase, event.pixelDelta.y, event.angleDelta.y, Date.now())
    function take(phase, pixels, angle, now) {
        if (!pad.view) return;
        if (phase === Qt.ScrollEnd) {
            if (Clock.still) return;
            pad._speed = Coast.add(Coast.speed(pad._last, now), pad._carried);
            pad._last = [];
            pad._carried = 0;
            if (Math.abs(pad._speed) > Coast.least * 4) coast.start();
            return;
        }
        if (coast.running) {
            // fingers on the pad hold it
            pad._carried = pad._speed;
            pad._last = [];
            pad.stop();
        } else if (pad._last.length && now - pad._last[pad._last.length - 1].at > 200) {
            pad._last = [];
            pad._carried = 0;
        }
        const by = Coast.distance(pixels, angle);
        pad.view.cancelFlick();
        pad._last = pad._last.slice(-24).concat({ at: now, by: by });
        if (by) pad._go(pad.view.contentY + by);
    }

    readonly property FrameAnimation _coast: FrameAnimation {
        id: coast
        onTriggered: {
            const passed = Math.min(0.05, frameTime), view = pad.view;
            // an arrow key, a jump or another folder has moved it
            if (!view || !view.visible || Math.abs(view.contentY - pad._at) > 0.6) return pad.stop();
            if (!pad._go(view.contentY + Coast.way(pad._speed, passed))) return pad.stop();
            pad._speed = Coast.slower(pad._speed, passed);
            if (Math.abs(pad._speed) < Coast.least) pad.stop();
        }
    }
    readonly property Connections _hand: Connections {
        target: Clock
        enabled: coast.running
        function onHeld() { pad.stop(); }
    }
}
