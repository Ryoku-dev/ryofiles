// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Runs a recipe on the real disk, one step after another, through the
// operations the window already has. It tells how far it is; the window keeps
// the bar, the history and the words. A stop ends it after the request that is
// in flight, and what is done stays done.
import QtQuick
import "Singletons"
import "lib/recipe.js" as Recipe
import "lib/names.js" as Names

QtObject {
    id: root

    readonly property bool running: root._on
    // the step that runs, and how many are over; -1 and 0 when none runs
    property int step: -1
    property int done: 0
    // how far the step that runs is, from 0 to 1, and all of them
    property real part: 0
    readonly property real all: (root.done + root.part) / Math.max(1, root._steps)
    property int _steps: 0
    // a run that just ended: "" while one runs or none ran, else "done", "stopped" or "failed"
    property string ended: ""

    // report: { ok, stopped, failed, message, parts, finals, count }
    signal finished(var report)

    property bool _on: false
    property bool _stop: false
    property var _live: ({})

    function stop() {
        if (!root._on) return;
        root._stop = true;
        for (const id of Object.keys(root._live)) Backend.stop(Number(id));
    }

    // steps: the ones to run; files: { path, name, kind, mod }
    function start(steps, files) {
        if (root._on) return false;
        root._stop = false;
        root._live = ({});
        root.step = 0;
        root.done = 0;
        root._steps = steps.length;
        root.part = 0;
        root.ended = "";
        // only now: what is left of the last run is not how far this one is
        root._on = true;
        const told = [], total = files.length;
        // the file that is being done, of how many
        let among = 0, of = 1;
        const host = {
            names: Names, simulated: false,
            listing: () => [], taken: () => [],
            stopped: () => root._stop,
            begin: at => { root.part = 0; among = 0; of = 1; root.step = at; root.done = at; },
            part: (at, count) => { among = at; of = count; root.part = at / count; },
            run: (command, fields, finish) => {
                const id = Backend.operation(command, fields, (ok, code, message, result) => {
                    delete root._live[id];
                    finish(ok, result, code, message);
                }, part => { root.part = (among + part) / of; });
                root._live[id] = true;
            }
        };
        Recipe.execute(steps, files.map(file => Object.assign({}, file, { mod: file.mod || 0 })), host,
            (kind, item, at) => told.push({ kind: kind, item: item, at: at }), result => {
                root._on = false;
                root.step = -1;
                root.done = result.ok ? steps.length : Math.max(0, result.failed);
                // a request that was told to stop answers with an error of its own
                const stopped = !result.ok && (!!result.stopped || root._stop);
                root.ended = result.ok ? "done" : stopped ? "stopped" : "failed";
                root.finished({ ok: result.ok, stopped: stopped, failed: result.failed, message: result.message || "",
                    parts: Recipe.parts(told), finals: result.state.items.map(item => item.path), count: total });
            });
        return true;
    }
}
