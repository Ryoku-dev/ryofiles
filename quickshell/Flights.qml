// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Pictures on their way from one part of the window to another: from a tile to
// the panel, into the bar, or home from the large look. What waits for one
// stays hidden until it has landed.
import QtQuick
import Lithic
import "Singletons"

Item {
    id: layer
    Component { id: maker; Print { asynchronous: false } }

    function rectOf(item) {
        const r = item.mapToItem(layer, 0, 0, item.width, item.height);
        return { x: r.x, y: r.y, w: r.width, h: r.height };
    }
    // from and to: { x, y, w, h, turn }. how: { arc, delay, fade, landed }
    function fly(source, from, to, how) {
        const way = how || {};
        const land = () => { if (way.landed) way.landed(); };
        if (Clock.still || !source || String(source) === "") return land();
        const print = maker.createObject(layer, { source: source, corner: 8 });
        const mix = (a, b, v) => a + (b - a) * v;
        const big = Clock.big;
        const step = v => {
            const q = Math.max(0, Math.min(1, v));
            print.width = Math.max(3, mix(from.w, to.w, v));
            print.height = Math.max(3, mix(from.h, to.h, v));
            print.x = mix(from.x, to.x, v);
            print.y = mix(from.y, to.y, v) - Math.sin(Math.PI * q) * (way.arc || 0);
            print.rotation = mix(from.turn || 0, to.turn || 0, v);
            if (way.fade) print.opacity = Math.max(0, Math.min(1, 3.4 - 3.6 * q));
        };
        step(0);
        Clock.run(Clock.name(), way.arc ? [Math.max(0.84, big[0]), big[1] * 0.86] : big, step, () => { print.destroy(); land(); }, way.delay);
    }
}
