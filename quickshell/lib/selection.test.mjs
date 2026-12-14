// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { toggle, range, pick, all, visibleOnly, inBox } = require("./selection.js");

const visible = ["a", "b", "c", "d"];

assert.deepEqual(pick([], "a", false, false, visible, ""), ["a"]);
assert.deepEqual(pick(["a"], "b", false, false, visible, "a"), ["b"]);
assert.deepEqual(pick(["a"], "b", true, false, visible, "a"), ["a", "b"]);
assert.deepEqual(pick(["a", "b"], "a", true, false, visible, "a"), ["b"]);
assert.deepEqual(pick([], "c", false, true, visible, "b"), ["b", "c"]);
assert.deepEqual(toggle(["a", "b"], "c"), ["a", "b", "c"]);
assert.deepEqual(range(visible, "b", "d"), ["b", "c", "d"]);
assert.deepEqual(all(visible), visible);
assert.deepEqual(all(null), []);
// Selected rows hidden by a search filter never reach an action.
assert.deepEqual(visibleOnly(["a", "x", "c"], visible), ["a", "c"]);
assert.deepEqual(visibleOnly(["x", "y"], visible), []);
assert.deepEqual(visibleOnly(["c", "a"], visible), ["c", "a"], "keeps selection order");
assert.deepEqual(visibleOnly(null, visible), []);
assert.deepEqual(visibleOnly(["a"], null), []);
// Inherited object keys are not paths on screen.
assert.deepEqual(visibleOnly(["constructor", "__proto__"], visible), []);

// A short name leaves a larger gap below its tile than a wrapped name.
const areas = new Map([
    ["a", { x: 4, y: 10, width: 40, height: 35 }],
    ["b", { x: 54, y: 10, width: 40, height: 55 }],
    ["c", { x: 4, y: 80, width: 40, height: 35 }]
]);
const start = { x: 1, y: 70 };
const end = { x: 60, y: 25 };
const original = ["b", "c"];
assert.deepEqual([...inBox(areas, start, end, original)], ["a", "b"]);
assert.deepEqual([...inBox(areas, end, start, original)], ["a", "b"]);
assert.deepEqual([...inBox(areas, start, { x: 65, y: 50 }, original)], ["b"]);
assert.deepEqual([...inBox(areas, start, { x: 42, y: 45 }, original)], []);
assert.deepEqual([...inBox(areas, start, end, original, true)], ["c", "a"]);
assert.deepEqual([...inBox(areas, start, end, original, false, true)], ["b", "c", "a"]);
assert.deepEqual([...inBox(areas, start, { x: 3, y: 20 }, original, true)], original);
assert.deepEqual(original, ["b", "c"]);
console.log("ok selection");
