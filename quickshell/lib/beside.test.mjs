// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const { asked, unsure, compare } = createRequire(import.meta.url)("./beside.js");
const file = (path, kind = "text") => ({ path, name: path.split("/").pop(), kind });

const here = ["/a/same", "/a/newer", "/a/longer", "/a/mine", "/a/lost"].map(path => file(path)).concat([file("/a/dir", "dir"), file("/a/odd", "dir")]);
const there = ["/b/same", "/b/newer", "/b/longer", "/b/yours", "/b/lost", "/b/odd"].map(path => file(path)).concat([file("/b/dir", "dir")]);
const facts = {
    "/a/same": { size: 3, modified: 100 }, "/b/same": { size: 3, modified: 102 },
    "/a/newer": { size: 3, modified: 200 }, "/b/newer": { size: 3, modified: 100 },
    "/a/longer": { size: 4, modified: 100 }, "/b/longer": { size: 3, modified: 100 },
    "/a/lost": { error: "gone" }, "/b/lost": { size: 3, modified: 100 }
};

assert.deepEqual(asked(here, there).map(entry => entry.path),
    ["/a/same", "/b/same", "/a/newer", "/b/newer", "/a/longer", "/b/longer", "/a/lost", "/b/lost", "/a/mine", "/b/yours"]);
const said = compare(here, there, path => facts[path]);
assert.deepEqual(said.same, ["/a/same", "/b/same"]);
// what cannot be read is never called the same
assert.deepEqual(said.here, { newer: "changed", longer: "changed", mine: "new", lost: "changed", odd: "changed" });
assert.deepEqual(said.there, { newer: "changed", longer: "changed", yours: "new", lost: "changed", odd: "changed" });
assert.deepEqual([said.onlyHere, said.onlyThere, said.differ], [["/a/mine"], ["/b/yours"], 4]);
// a name like one of Object's own
assert.deepEqual(compare([file("/a/constructor")], [], () => null).onlyHere, ["/a/constructor"]);
// the same folder on both sides
assert.equal(asked(here, here).length, 0);

// Content tells what time and names do not.
const look = path => ({ ...facts, "/a/mine": { size: 9, modified: 1 }, "/b/yours": { size: 9, modified: 2 }, "/a/none": { size: 0, modified: 1 }, "/b/void": { size: 0, modified: 1 } })[path];
const mine = here.concat(file("/a/none")), yours = there.concat(file("/b/void"));
assert.deepEqual(unsure(mine, yours, look), ["/a/newer", "/b/newer", "/a/mine", "/b/yours"]);
const read = compare(mine, yours, look, [["/a/newer", "/b/newer"], ["/a/mine", "/b/yours"]]);
assert.deepEqual(read.same, ["/a/same", "/b/same", "/a/newer", "/b/newer", "/a/mine", "/b/yours"]);
assert.deepEqual([read.here.mine, read.there.yours, read.renamed, read.onlyHere, read.onlyThere, read.differ], ["moved", "moved", 1, ["/a/none"], ["/b/void"], 3]);
// sizes are answered in the order this side meets them, not from small to large
const sized = { "/a/big": 9, "/a/small": 5, "/b/five": 5, "/b/nine": 9, "/b/nine2": 9 };
assert.deepEqual(unsure([file("/a/big"), file("/a/small")], [file("/b/five"), file("/b/nine"), file("/b/nine2")], path => ({ size: sized[path], modified: 1 })),
    ["/a/big", "/a/small", "/b/nine", "/b/nine2", "/b/five"]);
// two copies here and one there: one of them is still missing there
const twice = compare([file("/a/x"), file("/a/y")], [file("/b/z")], () => ({ size: 5, modified: 1 }), [["/a/x", "/a/y", "/b/z"]]);
assert.deepEqual([twice.renamed, twice.onlyHere, twice.onlyThere], [1, ["/a/y"], []]);
console.log("ok two folders are compared");
