// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert";
import { createRequire } from "node:module";
const A = createRequire(import.meta.url)("./archive.js");

const file = (name, size = 1) => ({ name, kind: "text", size });
const dir = name => ({ name, kind: "dir", size: 0 });
const names = rows => rows.map(row => row.name);

// folders nobody named, one named after its files, and names that JS knows
const entries = [file("box/b10.txt", 5), file("box/b9.txt", 3), file("box/sub/deep/x", 7), dir("box/sub"), dir("box/none"), file("box/__proto__", 2)];
assert.deepEqual(names(A.inside(entries, "")), ["box"]);
assert.deepEqual(A.inside(entries, "")[0], { name: "box", path: "box", kind: "dir", size: 17, files: 4 });
assert.deepEqual(names(A.inside(entries, "box")), ["none", "sub", "__proto__", "b9.txt", "b10.txt"]);
assert.deepEqual(names(A.inside(entries, "bo")), []);
assert.equal(A.start(entries), "box");
assert.equal(A.start([dir("only")]), "");
assert.equal(A.start([]), "");
assert.equal(A.start([file("a/b/c/x"), file("a/b/c/y")]), "a/b/c");
assert.deepEqual(A.steps("a/b"), [{ name: "a", path: "a" }, { name: "b", path: "a/b" }]);
assert.deepEqual(A.steps(""), []);

assert.equal(A.named(" x "), "x.zip");
assert.equal(A.named("x.tar.gz"), "x.tar.gz");
assert.equal(A.named("x.tar.gz.zip"), "x.tar.gz");
assert.equal(A.named(""), "");
assert.equal(A.suggest(["/h/a.txt"], "/h", []), "a.zip");
assert.equal(A.suggest(["/h/.env"], "/h", []), ".env.zip");
assert.equal(A.suggest(["/h/v1.2 final build"], "/h", ["v1.2 final build.zip"]), "v1.2 final build (2).zip");
assert.equal(A.suggest(["/h/a", "/h/b"], "/h/Trip", []), "Trip.zip");
assert.equal(A.suggest(["/a", "/b"], "/", []), "Archive.zip");
console.log("archive ok");
