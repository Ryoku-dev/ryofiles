// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const Prefetch = require("./prefetch.js");

{
    assert.equal(Prefetch.eligible("image"), true);
    assert.equal(Prefetch.eligible("video"), true);
    assert.equal(Prefetch.eligible("document"), true);
    assert.equal(Prefetch.eligible("dir"), false);
    assert.equal(Prefetch.eligible("audio"), false);
    assert.equal(Prefetch.eligible(undefined), false);
}

{
    assert.equal(Prefetch.direction(0, 100, 1), 1);
    assert.equal(Prefetch.direction(100, 0, 1), -1);
    assert.equal(Prefetch.direction(50, 50, 1), 1);
    assert.equal(Prefetch.direction(50, 50, -1), -1);
    assert.equal(Prefetch.direction(50, 50, 0), 1);
}

{
    const range = Prefetch.rowWindow({
        count: 0, columns: 5, cellHeight: 100, viewHeight: 500
    });
    assert.equal(range.start, 0);
    assert.equal(range.end, -1);
    assert.equal(range.lastRow, -1);
}

{
    // 1000 items, 5 columns, 5 rows on screen, at the top. Three screens
    // ahead is 15 rows, one screen behind is 5.
    const range = Prefetch.rowWindow({
        count: 1000, columns: 5, cellHeight: 100,
        contentY: 0, viewHeight: 500, direction: 1
    });
    assert.equal(range.firstVisible, 0);
    assert.equal(range.lastVisible, 4);
    assert.equal(range.firstRow, 0);
    assert.equal(range.lastRow, 19);
    assert.equal(range.start, 0);
    assert.equal(range.end, 99);
}

{
    // Middle of the list, moving down: one screen behind, three ahead.
    const range = Prefetch.rowWindow({
        count: 1000, columns: 5, cellHeight: 100,
        contentY: 5000, viewHeight: 500, direction: 1
    });
    assert.equal(range.firstVisible, 50);
    assert.equal(range.lastVisible, 54);
    assert.equal(range.firstRow, 45);
    assert.equal(range.lastRow, 69);
    assert.equal(range.start, 225);
    assert.equal(range.end, 349);
}

{
    // The same place, moving up: the leading side is now above.
    const range = Prefetch.rowWindow({
        count: 1000, columns: 5, cellHeight: 100,
        contentY: 5000, viewHeight: 500, direction: -1
    });
    assert.equal(range.firstRow, 35);
    assert.equal(range.lastRow, 59);
    assert.equal(range.start, 175);
    assert.equal(range.end, 299);
}

{
    // The bottom clamps to the last row, and a partial last row is covered.
    const range = Prefetch.rowWindow({
        count: 1003, columns: 5, cellHeight: 100,
        contentY: 99000, viewHeight: 500, direction: 1
    });
    assert.equal(range.firstRow, 195);
    assert.equal(range.lastRow, 200);
    assert.equal(range.start, 975);
    assert.equal(range.end, 1002);
}

{
    // A model smaller than the window is covered in full.
    const range = Prefetch.rowWindow({
        count: 12, columns: 5, cellHeight: 100,
        contentY: 0, viewHeight: 1000, direction: 1
    });
    assert.equal(range.firstRow, 0);
    assert.equal(range.lastRow, 2);
    assert.equal(range.start, 0);
    assert.equal(range.end, 11);
}

{
    // A margin of zero leaves only the visible rows.
    const range = Prefetch.rowWindow({
        count: 1000, columns: 5, cellHeight: 100,
        contentY: 5000, viewHeight: 500, direction: 1,
        aheadScreens: 0, behindScreens: 0
    });
    assert.equal(range.firstRow, 50);
    assert.equal(range.lastRow, 54);
    assert.equal(range.start, 250);
    assert.equal(range.end, 274);
}

{
    // A zero-height view and zero columns must not produce a bad range.
    const range = Prefetch.rowWindow({
        count: 10, columns: 0, cellHeight: 0, viewHeight: 0
    });
    assert.ok(range.start >= 0);
    assert.ok(range.end >= range.start);
    assert.ok(range.end < 10);
}

console.log("ok prefetch");
