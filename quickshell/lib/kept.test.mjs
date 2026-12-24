// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";
const kept = createRequire(import.meta.url)("./kept.js");

let { list, item } = kept.add([], "search", "  Photos \n this week ", { line: "photos this week" }, 5);
assert.deepEqual(item, { id: 5, kind: "search", name: "Photos this week", at: 5, data: { line: "photos this week" } });

// a name is taken only within its kind, whatever its capitals
list = kept.add(list, "search", "photos THIS week", {}, 6).list;
list = kept.add(list, "workspace", "Photos this week", {}, 7).list;
assert.deepEqual(list.map(item => item.name), ["Photos this week", "photos THIS week 2", "Photos this week"]);
assert.equal(kept.change(list, 5, { name: "Photos This Week" })[0].name, "Photos This Week");
assert.equal(kept.change(list, 5, { name: "  " })[0].name, "Photos this week");
assert.deepEqual(kept.change(list, 5, { data: { line: "x" } })[0].data, { line: "x" });

// dropped and put back, it stands where it stood
const less = kept.drop(list, 6);
assert.deepEqual(kept.put(less, list[1], 1), list);
assert.equal(kept.put(list, list[1], 0), list);
assert.equal(kept.add(less, "recipe", "Zip", {}, 0).item.id, 8);
// the number of the newest is not given again: another window may still stand on it
assert.equal(kept.add(kept.drop(list, 7), "workspace", "Next", {}, 60).item.id, 60);

// it comes back from the file as it was, and a broken file is nothing
assert.deepEqual(kept.parse(kept.text(list)), list);
for (const text of ["", "{", "[]", "null", '{"version":2,"kept":[]}', '{"version":1,"kept":{}}', "x".repeat(2 ** 20 + 1)]) assert.deepEqual(kept.parse(text), []);
const odd = kept.parse(JSON.stringify({ version: 1, kept: [null, 5, { kind: "virus", name: "a", data: {} }, { kind: "search", name: "", data: {} },
    { kind: "search", name: "a", data: [] }, { kind: "search", name: "b\u0000c", data: {}, id: 1 }, { kind: "search", name: "d", data: {}, id: 1 }] }));
assert.deepEqual(odd.map(item => [item.id, item.name]), [[1, "b c"], [2, "d"]]);

// a file that says more than is understood is not whole, and is put aside before it is written over
for (const text of ["", kept.text(list), kept.text([])]) assert.equal(kept.whole(text), true);
for (const text of ["{ nope", "[]", "null", '{"version":2,"kept":[]}'.replace("[]", "[1]"), '{"version":1,"kept":[{"id":1,"kind":"later","name":"a","data":{}}]}']) assert.equal(kept.whole(text), false, text);

// there is an end to it
let full = [];
for (let i = 0; i < kept.most; i++) full = kept.add(full, "recipe", "r", {}, 0).list;
assert.equal(kept.add(full, "recipe", "r", {}, 0), null);
assert.equal(kept.add(full, "search", "r", {}, 0).list.length, kept.most + 1);

assert.deepEqual(kept.meant(list, "week ph").length, 3);
assert.deepEqual(kept.meant(list, "hotos"), []);
assert.deepEqual(kept.meant(list, " "), []);

assert.equal(kept.sign({ filters: { type: "video" } }), "movie");
assert.equal(kept.sign({ type: "image", filters: { type: "any" } }), "image");
assert.equal(kept.sign({}), "description");

// what would not be read back whole is not written
{
    const big = { line: "x".repeat(4000), names: new Array(300).fill("y".repeat(200)) };
    let list = [];
    for (let i = 0; i < 40; i++) list = (kept.add(list, "search", "s" + i, big, 0) || { list }).list;
    assert.ok(kept.fits(list) && list.length < 40 && list.length > 0);
    assert.equal(kept.add(list, "search", "one more", big, 0), null);
    assert.equal(kept.change(list, 1, { data: { line: "z".repeat(2 ** 20) } }), list);
    assert.equal(kept.parse(kept.text(list)).length, list.length);
}
