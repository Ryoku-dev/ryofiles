// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { toggle, range, pick, all, among, visibleOnly, inBox, step, typed } = require("./selection.js");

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
const some = among(["b", "a", "b", "__proto__"]);
assert.deepEqual([some.size, some.has("a"), some.has("c"), some.has("__proto__"), some.has("constructor")], [3, true, false, true, false]);
assert.equal(among(["a"]).values().next().value, "a");
assert.equal(among([]).size, 0);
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
assert.deepEqual([...inBox(areas, start, end, original).values()], ["a", "b"]);
assert.deepEqual([...inBox(areas, end, start, original).values()], ["a", "b"]);
assert.deepEqual([...inBox(areas, start, { x: 65, y: 50 }, original).values()], ["b"]);
assert.deepEqual([...inBox(areas, start, { x: 42, y: 45 }, original).values()], []);
assert.deepEqual([...inBox(areas, start, end, original, true).values()], ["c", "a"]);
assert.deepEqual([...inBox(areas, start, end, original, false, true).values()], ["b", "c", "a"]);
assert.deepEqual([...inBox(areas, start, { x: 3, y: 20 }, original, true).values()], original);
assert.deepEqual(original, ["b", "c"]);
const boxed = inBox(areas, start, end, original, true);
assert.deepEqual([boxed.size, boxed.has("a"), boxed.has("b"), boxed.has("c"), boxed.has("constructor")], [2, true, false, true, false]);

// eight items in rows of three: 0 1 2 / 3 4 5 / 6 7
const at = (index, move) => step(8, index, 3, move, 2);
assert.equal(at(-1, "down"), 0);
assert.equal(at(-1, "up"), 7);
assert.equal(at(0, "left"), 0);
assert.equal(at(2, "right"), 3);
assert.equal(at(1, "up"), 1);
assert.equal(at(1, "down"), 4);
assert.equal(at(5, "down"), 7);
assert.equal(at(7, "down"), 7);
assert.equal(at(0, "pagedown"), 6);
assert.equal(at(7, "pageup"), 1);
assert.equal(at(4, "home"), 0);
assert.equal(at(4, "end"), 7);
assert.equal(step(0, -1, 3, "down", 2), -1);

const named = ["alpha", "Beta", "bin", "Zed"];
assert.equal(typed(named, "b", -1), 1);
assert.equal(typed(named, "b", 1), 2);
assert.equal(typed(named, "bb", 2), 1);
assert.equal(typed(named, "bi", 1), 2);
assert.equal(typed(named, "q", 0), -1);
assert.equal(typed(["IMG_4100", "IMG_4237", "scan 4237"], "4237", 0), 1);
assert.equal(typed(["IMG_4237", "4237 copy"], "4237", 0), 1);
assert.equal(typed([], "a", -1), -1);
console.log("ok selection");
