// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const { twins, compare } = createRequire(import.meta.url)("./beside.js");
const file = (path, kind = "text") => ({ path, name: path.split("/").pop(), kind });

const here = ["/a/same", "/a/newer", "/a/longer", "/a/mine", "/a/lost"].map(path => file(path)).concat([file("/a/dir", "dir"), file("/a/odd", "dir")]);
const there = ["/b/same", "/b/newer", "/b/longer", "/b/yours", "/b/lost", "/b/odd"].map(path => file(path)).concat([file("/b/dir", "dir")]);
const facts = {
    "/a/same": { size: 3, modified: 100 }, "/b/same": { size: 3, modified: 102 },
    "/a/newer": { size: 3, modified: 200 }, "/b/newer": { size: 3, modified: 100 },
    "/a/longer": { size: 4, modified: 100 }, "/b/longer": { size: 3, modified: 100 },
    "/a/lost": { error: "gone" }, "/b/lost": { size: 3, modified: 100 }
};

assert.deepEqual(twins(here, there).map(entry => entry.path),
    ["/a/same", "/b/same", "/a/newer", "/b/newer", "/a/longer", "/b/longer", "/a/lost", "/b/lost"]);
const said = compare(here, there, path => facts[path]);
assert.deepEqual(said.same, ["/a/same", "/b/same"]);
// what cannot be read is never called the same
assert.deepEqual(said.here, { newer: "changed", longer: "changed", mine: "new", lost: "changed", odd: "changed" });
assert.deepEqual(said.there, { newer: "changed", longer: "changed", yours: "new", lost: "changed", odd: "changed" });
assert.deepEqual([said.onlyHere, said.onlyThere, said.differ], [["/a/mine"], ["/b/yours"], 4]);
// a name like one of Object's own
assert.deepEqual(compare([file("/a/constructor")], [], () => null).onlyHere, ["/a/constructor"]);
// the same folder on both sides
assert.equal(twins(here, here).length, 0);
console.log("ok two folders are compared");
