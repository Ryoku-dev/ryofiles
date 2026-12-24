// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const Progress = require("./progress.js");

{
    const tasks = Progress.start([], 7, "copy", "Copying", 3, 1000);
    assert.equal(tasks.length, 1);
    assert.deepEqual(tasks[0], {
        id: 7, kind: "copy", label: "Copying", done: 0, part: 0, total: 3,
        failed: false, finished: false, startedAt: 1000, finishedAt: 0,
        paused: false, pausedAt: 0, pausedMs: 0, moved: 0, size: 0, known: false, speed: 0, sampleAt: 0, sampleMoved: 0
    });
}

{
    // one large file counts in parts of itself, many in files
    let one = Progress.share(Progress.start([], 1, "extract", "Extracting", 1, 0), 1, 0.426);
    assert.equal(Progress.count(one[0]), "42%");
    assert.equal(Progress.ratio(one[0]), 0.426);
    one = Progress.share(Progress.start([], 1, "copy", "Copying", 4, 0), 1, 1.5);
    assert.equal(Progress.count(one[0]), "0 / 4");
    assert.equal(Progress.ratio(one[0]), 0.375);
}
{
    let tasks = Progress.start([], 1, "copy", "Copying", 2, 0);
    tasks = Progress.advance(tasks, 1, 5);
    assert.equal(tasks[0].done, 2);
}

{
    let tasks = Progress.start([], 1, "copy", "Copying", 2, 0);
    tasks = Progress.finish(tasks, 1, false, 900);
    assert.equal(tasks[0].failed, true);
    assert.equal(tasks[0].finished, true);
    assert.equal(tasks[0].finishedAt, 900);
}

{
    let tasks = Progress.start([], 1, "copy", "Copying", 9, 0);
    tasks = Progress.start(tasks, 2, "move", "Moving", 9, 0);
    tasks = Progress.finish(tasks, 2, false, 0);
    tasks = Progress.start(tasks, 3, "trash", "Trashing", 9, 0);
    const rows = Progress.partition(tasks, false, Progress.collapsedLimit).rows;
    assert.deepEqual(rows.map(t => t.id), [2, 1]);
    assert.equal(Progress.partition(tasks, true, 6).rows.length, 3);
}

{
    let tasks = [];
    for (let id = 1; id <= 9; id++)
        tasks = Progress.start(tasks, id, "copy", "Copying " + id, 10, 0);
    assert.equal(Progress.partition(tasks, false, Progress.collapsedLimit).rows.length, 2);
    assert.equal(Progress.partition(tasks, true, 6).rows.length, 9);
    const hidden = Progress.partition(tasks, true, 6).hidden;
    assert.equal(hidden.length, 3);
    assert.deepEqual(hidden.map(t => t.id), [7, 8, 9]);
}

{
    let tasks = Progress.start([], 1, "copy", "Copying", 9, 0);
    tasks = Progress.start(tasks, 2, "move", "Moving", 9, 0);
    tasks = Progress.finish(tasks, 2, false, 0);
    assert.deepEqual(Progress.partition(tasks, true, 6).rows.map(t => t.id), [2, 1]);
    tasks = Progress.start(tasks, 3, "trash", "Trashing", 9, 0);
    assert.deepEqual(Progress.partition(tasks, false, 6).hidden.map(t => t.id), [3]);
}

{
    const task = Progress.start([], 1, "unknown", "Unknown work", 0, 0)[0];
    assert.equal(Progress.ratio(task), -1);
    assert.equal(Progress.count(task), "");
}

{
    let tasks = Progress.start([], 1, "copy", "Copying", 300, 0);
    tasks = Progress.advance(tasks, 1, 37);
    assert.equal(Progress.count(tasks[0]), "37 / 300");
    assert.equal(Progress.elapsed(tasks[0], 5000), 5);
}

{
    let tasks = Progress.start([], 1, "copy", "Copying", 1, 0);
    tasks = Progress.finish(tasks, 1, true, 1000);
    tasks = Progress.start(tasks, 2, "move", "Moving", 0, 0);
    tasks = Progress.finish(tasks, 2, false, 1000);
    assert.deepEqual(Progress.prune(tasks, 4000, 2000).map(t => t.id), [2]);
}

{
    let tasks = Progress.start([], 1, "copy", "Copying", 10, 0);
    tasks = Progress.start(tasks, 2, "move", "Moving", 10, 0);
    assert.deepEqual(Progress.remove(tasks, 1).map(task => task.id), [2]);
}

{
    let tasks = Progress.start([], 1, "copy", "Copying", 10, 0);
    tasks = Progress.start(tasks, 2, "move", "Moving", 10, 0);
    tasks = Progress.finish(tasks, 1, true, 100);
    tasks = Progress.finish(tasks, 2, false, 100);
    tasks = Progress.start(tasks, 3, "trash", "Trashing", 10, 0);
    assert.deepEqual(Progress.clearCompleted(tasks).map(task => task.id), [3]);
}

{
    assert.equal(Progress.tracked("copy"), true);
    assert.equal(Progress.tracked("move"), true);
    assert.equal(Progress.tracked("link"), true);
    assert.equal(Progress.tracked("trash"), true);
    assert.equal(Progress.tracked("restoreTrashItem"), true);
    assert.equal(Progress.tracked("emptyTrash"), false);
    assert.equal(Progress.tracked("thumbnail"), false);
}

{
    // a move that takes a moment has no bar; a long one keeps it, and a failure too
    let tasks = Progress.start([], 1, "move", "Moving", 1, 1000);
    tasks = Progress.start(tasks, 2, "copy", "Copying", 1, 1000);
    tasks = Progress.start(tasks, 3, "copy", "Copying", 1, 1000);
    assert.deepEqual(Progress.shown(tasks, 1100), []);
    tasks = Progress.finish(Progress.finish(tasks, 1, true, 1040), 3, false, 1040);
    assert.deepEqual(Progress.shown(tasks, 2000).map(t => t.id), [2, 3]);
    // one that had only just come goes with its work
    assert.deepEqual(Progress.shown(Progress.finish(tasks, 2, true, 1900), 2000).map(t => t.id), [3]);
    assert.deepEqual(Progress.shown(Progress.finish(tasks, 2, true, 2600), 2700).map(t => t.id), [2, 3]);
}

{
    // a pause is no time: not while it lasts, not after it
    let tasks = Progress.start([], 1, "copy", "Copying", 4, 1000);
    tasks = Progress.pause(tasks, 1, 6000);
    assert.equal(Progress.worked(tasks[0], 6000), 5000);
    assert.equal(Progress.worked(tasks[0], 66000), 5000);
    assert.equal(Progress.elapsed(tasks[0], 66000), 5);
    tasks = Progress.resume(tasks, 1, 66000);
    assert.equal(Progress.worked(tasks[0], 68000), 7000);
    tasks = Progress.pause(Progress.pause(tasks, 1, 70000), 1, 90000);
    assert.equal(tasks[0].pausedAt, 70000, "a second pause changes nothing");
    tasks = Progress.finish(tasks, 1, true, 100000);
    assert.equal(tasks[0].paused, false);
    assert.equal(Progress.worked(tasks[0], 200000), 100000 - 1000 - 60000 - 30000);
    assert.equal(Progress.resume(tasks, 1, 1)[0], tasks[0], "nothing to go on with");
}

{
    // trash and the like cannot pause, nor what is over
    for (const kind of ["copy", "move", "extract", "compress"]) assert.equal(Progress.pausable(Progress.start([], 1, kind, "x", 1, 0)[0]), true, kind);
    for (const kind of ["trash", "link", "restoreTrashItem"]) assert.equal(Progress.pausable(Progress.start([], 1, kind, "x", 1, 0)[0]), false, kind);
    assert.equal(Progress.pausableCommand("extract"), true);
    assert.equal(Progress.pausableCommand("emptyTrash"), false);
    const done = Progress.finish(Progress.start([], 1, "copy", "x", 1, 0), 1, true, 1);
    assert.equal(Progress.pausable(done[0]), false);
    assert.equal(Progress.pause(Progress.start([], 1, "trash", "x", 1, 0), 1, 5)[0].paused, false);
}

// eight tells a second of one steady speed
function feed(tasks, from, to, perSecond, known = true, size = 1e9) {
    let moved = tasks[0].moved;
    for (let at = from; at <= to; at += 125) {
        moved += perSecond / 8;
        tasks = Progress.bytes(tasks, 1, moved, size, known, at);
    }
    return tasks;
}

{
    // the speed settles on what the bytes do, and does not jump with one slow message
    let tasks = feed(Progress.start([], 1, "copy", "Copying", 1, 0), 0, 8000, 20e6);
    assert.ok(Math.abs(tasks[0].speed - 20e6) < 1e5, tasks[0].speed);
    const before = tasks[0].speed;
    tasks = Progress.bytes(tasks, 1, tasks[0].moved + 0, 1e9, true, 8125);
    assert.ok(tasks[0].speed > before * 0.85 && tasks[0].speed < before, "one empty message moves it a little: " + tasks[0].speed);
    // a message that comes too soon is folded into the next
    const early = Progress.bytes(tasks, 1, tasks[0].moved + 5, 1e9, true, 8150);
    assert.equal(early[0].speed, tasks[0].speed);
    assert.equal(early[0].sampleAt, tasks[0].sampleAt);
}

{
    // no speed in the first second, no time before two seconds of work
    let tasks = feed(Progress.start([], 1, "copy", "Copying", 1, 0), 0, 900, 1e6);
    assert.equal(Progress.rate(tasks[0], 900), 0);
    tasks = feed(tasks, 1000, 1500, 1e6);
    assert.ok(Progress.rate(tasks[0], 1500) > 0);
    assert.equal(Progress.left(tasks[0], 1500), null);
    tasks = feed(tasks, 1625, 2500, 1e6);
    assert.deepEqual(Progress.left(tasks[0], 2500), { unit: "min", n: 17 });
    // not before every request began
    assert.equal(Progress.left(feed(Progress.start([], 1, "copy", "Copying", 2, 0), 0, 4000, 1e6, false), 4000), null);
}

{
    // a short rest is not told, and a long one is told in steps that hold still
    const at = (rest, speed) => Object.assign(Progress.start([], 1, "copy", "x", 1, 0)[0], { known: true, speed: speed, size: rest, moved: 0 });
    assert.equal(Progress.left(at(5e6, 1e6), 9000), null);
    assert.deepEqual(Progress.left(at(5.5e6, 1e6), 9000), { unit: "s", n: 5 });
    assert.deepEqual(Progress.left(at(12e6, 1e6), 9000), { unit: "s", n: 10 });
    assert.deepEqual(Progress.left(at(47e6, 1e6), 9000), { unit: "s", n: 45 });
    assert.deepEqual(Progress.left(at(55e6, 1e6), 9000), { unit: "min", n: 1 });
    assert.deepEqual(Progress.left(at(125e6, 1e6), 9000), { unit: "min", n: 2 });
    assert.deepEqual(Progress.left(at(2400e6, 1e6), 9000), { unit: "min", n: 40 });
    assert.deepEqual(Progress.left(at(3700e6, 1e6), 9000), { unit: "min", n: 60 });
    assert.deepEqual(Progress.left(at(7300e6, 1e6), 9000), { unit: "h", n: 2 });
    // a pause says nothing about speed or time
    const held = Object.assign(at(125e6, 1e6), { paused: true, pausedAt: 5000 });
    assert.equal(Progress.left(held, 9000), null);
    assert.equal(Progress.rate(held, 9000), 0);
}

{
    // while paused the speed keeps what it was and the bytes still count; after it the samples begin at the bytes
    let tasks = feed(Progress.start([], 1, "copy", "Copying", 1, 0), 0, 4000, 10e6);
    const speed = tasks[0].speed;
    tasks = Progress.pause(tasks, 1, 4000);
    tasks = Progress.bytes(tasks, 1, tasks[0].moved + 1e6, 1e9, true, 4200);
    assert.equal(tasks[0].speed, speed);
    const moved = tasks[0].moved;
    tasks = Progress.resume(tasks, 1, 64000);
    assert.equal(tasks[0].sampleMoved, moved);
    tasks = Progress.bytes(tasks, 1, moved + 1e6 / 8, 1e9, true, 64125);
    assert.ok(Math.abs(tasks[0].speed - speed) < speed * 0.1, "the minute of the pause is not in the speed: " + tasks[0].speed);
    // the figures never go back
    tasks = Progress.bytes(tasks, 1, 5, 5, true, 64300);
    assert.ok(tasks[0].moved > 5 && tasks[0].size > 5);
}

{
    const copy = id => Progress.start([], id, "copy", "x", 1, 0)[0];
    const trash = Progress.start([], 4, "trash", "x", 1, 0)[0];
    let tasks = [copy(1), copy(2), trash, Object.assign(copy(3), { finished: true })];
    assert.deepEqual(Progress.pauses(tasks), { count: 2, paused: 0 });
    tasks = Progress.pause(tasks, 2, 10);
    assert.deepEqual(Progress.pauses(tasks), { count: 2, paused: 1 });
}

console.log("ok progress");
