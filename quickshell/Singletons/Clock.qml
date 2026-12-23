// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// One clock for everything that travels: sheets, files, the bar, the panel.
// Each move is a spring let go at 0 on its way to 1, solved by its formula, so
// it lands on the same place at any frame rate. The clock stops with the last.
pragma Singleton
import QtQuick
import Lithic
import "../lib/board.js" as Board

QtObject {
    id: root

    // the style's two springs, as damping and speed; a style without one of
    // its own gets a calm one
    readonly property var big: root._of(Lithic.style.spring.move, 20)
    readonly property var small: root._of(Lithic.style.spring.mark, 26)
    readonly property bool still: Lithic.reduceMotion
    function _of(spring, speed) { return spring && spring[1] > 0 ? [Math.max(0.5, spring[0]), Math.sqrt(spring[1])] : [1, speed]; }

    // a press anywhere in the window: what coasts stops under it
    signal held()

    property var _runs: new Map()
    // inside an object, so that asking for a name binds nobody to it
    readonly property var _names: ({ last: 0 })
    function name() { return "run" + (++root._names.last); }
    function busy(id) { return root._runs.has(id); }
    function stop(id) { root._runs.delete(id); }

    // step(v) every frame, with v from 0 to 1, then done(). A new run under
    // the same name takes over from the old one.
    function run(id, spring, step, done, delay) {
        root._runs.delete(id);
        if (root.still) {
            step(1);
            if (done) done();
            return;
        }
        root._runs.set(id, { at: -(delay || 0), spring: spring, lasts: Board.seconds(spring[0], spring[1]), step: step, done: done || null });
        if (!(delay > 0)) step(0);
        ticker.start();
    }

    function finish(id) {
        const run = root._runs.get(id);
        if (!run) return;
        root._runs.delete(id);
        run.step(1);
        if (run.done) run.done();
    }

    onStillChanged: { if (still) for (const id of Array.from(root._runs.keys())) root.finish(id); }

    readonly property FrameAnimation _ticker: FrameAnimation {
        id: ticker
        onTriggered: {
            const passed = Math.min(0.05, frameTime) / Math.max(0.01, Lithic.motionScale);
            for (const [id, run] of Array.from(root._runs)) {
                if (root._runs.get(id) !== run) continue;
                run.at += passed;
                if (run.at < 0) continue;
                try {
                    if (run.at >= run.lasts) root.finish(id);
                    else run.step(Board.spring(run.spring[0], run.spring[1], run.at));
                } catch (error) {
                    // what it moved is gone
                    root._runs.delete(id);
                    console.warn("a move was dropped:", error);
                }
            }
            if (!root._runs.size) ticker.stop();
        }
    }
}
