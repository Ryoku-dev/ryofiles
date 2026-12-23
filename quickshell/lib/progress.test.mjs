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
        failed: false, finished: false, startedAt: 1000, finishedAt: 0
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
}

console.log("ok progress");
