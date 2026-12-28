// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const Details = createRequire(import.meta.url)("./details.js");
const defaults = Details.defaults;

assert.deepEqual(Details.columns("type,name"), defaults);
assert.deepEqual(Details.columns("name,type,type,other,owner"), ["name", "type", "owner"]);
assert.deepEqual(Details.move(defaults, 3, 1), ["name", "modified", "type", "size"]);
assert.deepEqual(Details.move(defaults, 1, 0), defaults);
assert.deepEqual(Details.move(defaults, 0, 2), defaults);
assert.deepEqual(Details.readWidths("{broken"), {});
const widths = Details.readWidths('{"name":230,"size":-1,"type":"wide","custom":1}');
assert.deepEqual(widths, { name: 230 });

// Automatic widths fill the pane. An old saved width is a preference, even
// when it would put the last column outside a narrower window.
function checkFit(keys, sizes, width) {
    assert.equal(keys.reduce((total, key) => total + sizes[key], 0), width);
    for (const key of keys) assert.ok(Number.isInteger(sizes[key]) && sizes[key] > 0);
}
const all = [...defaults, "owner", "permissions"];
const oversized = { name: 4096, type: 90, permissions: 310 };
for (let width = 428; width <= 930; ++width) {
    const sizes = Details.layout(defaults, {}, width, 39);
    checkFit(defaults, sizes, width);
    assert.ok(sizes.name >= 139);
    checkFit(defaults, Details.layout(defaults, widths, width, 39), width);
    checkFit(all, Details.layout(all, oversized, width, 92), width);
}
assert.ok(Details.layout(defaults, widths, 428, 39).name < 230);
// Little room: the names stay readable and the other columns leave, the least wanted first.
assert.deepEqual(Details.fitting(defaults, {}, 900, 39), defaults);
assert.deepEqual(Details.fitting(all, {}, 900, 39), all);
assert.deepEqual(Details.fitting(all, {}, 500, 39), defaults);
assert.deepEqual(Details.fitting(defaults, {}, 440, 39, 190), ["name", "size", "modified"]);
assert.deepEqual(Details.fitting(defaults, {}, 330, 39, 190), ["name", "modified"]);
assert.deepEqual(Details.fitting(defaults, { type: 90, size: 80, modified: 180 }, 330, 39, 190), ["name", "modified"]);
assert.deepEqual(Details.fitting(defaults, { name: 90 }, 440, 39, 190), defaults);
// "p. m." behind the time has room, and the table still fits
for (let width = 480; width <= 1800; width += 60) {
    const late = Details.layout(defaults, {}, width, 39, 190);
    checkFit(defaults, late, width);
    assert.ok(late.modified >= 190, width + " " + late.modified);
    assert.ok(late.name >= 139);
    // a short one takes no more than it always did
    if (width >= 600) assert.deepEqual(Details.layout(defaults, {}, width, 39, 130), Details.layout(defaults, {}, width, 39));
    checkFit(all, Details.layout(all, oversized, width, 92, 190), width);
}
// who drew the column narrower keeps it so
{
    const drawn = Details.resize(defaults, Details.layout(defaults, {}, 780, 39, 190), 2, 60, 780, 39);
    assert.deepEqual(Details.layout(defaults, drawn, 780, 39, 190), drawn);
    assert.ok(drawn.modified < 190);
}
assert.equal(Details.layout(defaults, widths, 700, 39).name, 230);
assert.deepEqual(Details.layout(["name"], oversized, 428, 39), { name: 428 });
// a date of the full length leaves the name its letters in the smallest window
assert.ok(Details.layout(["name", "modified"], {}, 330, 39, 213).name >= 150);

// A divider moves only its two neighbors. Even a drag beyond either edge
// leaves room for the preview, every field, and the column chooser.
const initial = Details.layout(defaults, {}, 608, 39);
const moved = Details.resize(defaults, initial, 1, 20, 608, 39);
assert.deepEqual(moved, { ...initial, type: initial.type + 20, size: initial.size - 20 });
for (const keys of [defaults, all]) {
    const start = Details.layout(keys, {}, 428, 92);
    for (let i = 0; i < keys.length - 1; ++i) {
        for (const delta of [-5000, 5000]) {
            const result = Details.resize(keys, start, i, delta, 428, 92);
            checkFit(keys, result, 428);
            assert.ok(result.name >= 140);
            assert.ok(keys.slice(1).every(key => result[key] >= 48));
            assert.deepEqual(Details.layout(keys, result, 428, 92), result);
        }
    }
    assert.deepEqual(Details.resize(keys, start, keys.length - 1, 100, 428, 92), start);
}

const rows = ["d", "b", "c", "a", "e"].map(name => ({
    name, path: "/" + name, detail: name < "c" ? "File" : "Folder"
}));
const stats = {
    "/a": { kind: "file", size: 11, modified: 0, owner: "bob" },
    "/b": { kind: "file", size: 2, modified: 11, owner: "ann" },
    "/c": { kind: "dir", files: 1, folders: 4, modified: 2, owner: "bob" },
    "/d": { kind: "dir", files: 2, folders: 0, modified: 1, owner: "ann" },
    "/e": { error: "Could not read file" }
};
const names = items => items.map(item => item.name).join("");
const order = (key, ascending = true) => names(Details.sort(rows, key, ascending, stats));
assert.equal(order("name"), "abcde");
assert.equal(order("type", false), "edcba");
assert.equal(order("size"), "dcbae");
assert.equal(order("size", false), "cdabe");
assert.equal(order("modified"), "adcbe");
assert.equal(order("owner"), "bdace");
assert.equal(names(rows), "dbcae");
const numbered = ["file 10", "file 2", "File 1", "file 02", "2 b", "10 a", "__proto__"].map(name => ({ name, path: "/" + name, detail: "" }));
assert.deepEqual(Details.sort(numbered, "name", true, null).map(row => row.name).filter(name => /^file|^\d/.test(name)),
    ["2 b", "10 a", "file 02", "file 2", "file 10"]);
assert.equal(Details.needsStat("type"), false);
assert.equal(Details.needsStat("size"), true);

// requests stay under the count and the length the backend takes, and lose no path
{
    const paths = Array.from({ length: 1200 }, (_, i) => "/a/" + "x".repeat(i % 90) + "\"é" + i);
    const parts = Details.batches(paths, 500, 20000);
    assert.deepEqual(parts.flat(), paths);
    assert.ok(parts.every(part => part.length <= 500 && JSON.stringify(part).length <= 20002));
    assert.deepEqual(Details.batches([], 500, 20000), []);
    assert.equal(Details.batches(["/" + "y".repeat(30000)], 500, 20000).length, 1);
}

// a listing that brings its dates needs no others, and the same date goes by name
{
    const dated = [["b", 5], ["a", 5], ["c", 9], ["d", 1]].map(([name, modified]) => ({ name, path: "/" + name, detail: "", modified }));
    assert.equal(names(Details.sort(dated, "modified", true, {})), "dabc");
    assert.equal(names(Details.sort(dated, "modified", false, {})), "cbad");
}

// any list comes out as it should, equal things keep their order, and one that
// is in order takes one look at each
{
    let seed = 7, asked = 0;
    const next = most => (seed = seed * 48271 % 2147483647) % most;
    const compare = (a, b) => { asked++; return a[0] - b[0]; };
    for (const size of [0, 1, 2, 3, 100, 1001]) for (const kinds of [2, 40, 1e6]) {
        const list = Array.from({ length: size }, (_, i) => [next(kinds), i]);
        assert.deepEqual(Details.inOrder(list, compare), list.slice().sort((a, b) => a[0] - b[0] || a[1] - b[1]));
    }
    asked = 0;
    Details.inOrder(Array.from({ length: 1000 }, (_, i) => [i]), compare);
    assert.equal(asked, 999);
}

// the folder's own order by name is kept while its list and direction are the same
{
    const files = [{ name: "b.txt", path: "/b.txt" }, { name: "a.txt", path: "/a.txt" }];
    const shown = [files[1], files[0]];
    const first = Details.nameOrder(shown, files, false, true);
    assert.deepEqual(first.map(row => row.name), ["a.txt", "b.txt"], "the list comes out by name");
    assert.equal(Details.nameOrder(shown, files, false, true), first, "the same folder keeps its order");
    assert.notEqual(Details.nameOrder(shown, files, false, false), first, "another direction sorts anew");
    assert.notEqual(Details.nameOrder(shown, files.slice(), false, true), first, "another folder sorts anew");
    assert.notEqual(Details.nameOrder(shown, files, true, true), first, "hidden files coming back sorts anew");
}

// a few tabs keep their orders at once, and a closed one gives its files up
{
    const folders = Array.from({ length: 9 }, (_, i) => [{ name: "f" + i, path: "/f" + i }]);
    const order = i => Details.nameOrder(folders[i], folders[i], false, true);
    const first = order(0), second = order(1);
    assert.equal(order(0), first, "back from another tab the order is the same");
    for (let i = 2; i < 9; i++) order(i);
    assert.equal(order(0), first, "the ones used last stay");
    assert.notEqual(order(1), second, "no more than eight are remembered");
    const last = order(8);
    Details.forget(folders[8]);
    assert.notEqual(order(8), last, "a closed tab's order is let go");
}
