// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { make, commandFor, prune } = require("./clipboard.js");

assert.deepEqual(make("copy", "/home/clem/Notes"),
    { mode: "copy", paths: ["/home/clem/Notes"] });
assert.deepEqual(make("cut", ["/a", "/b"]),
    { mode: "cut", paths: ["/a", "/b"] });
assert.deepEqual(make("copy", []), null);
assert.equal(make("wat", "/home/clem/Notes"), null);
assert.equal(make("copy", ""), null);
assert.equal(commandFor(make("copy", "/a")), "copy");
assert.equal(commandFor(make("cut", ["/a"])), "move");
assert.equal(commandFor(null), "copy");

// prune drops the paths an operation consumed and keeps the rest.
const two = make("cut", ["/a", "/b"]);
assert.deepEqual(prune(two, ["/a"]), { mode: "cut", paths: ["/b"] });
assert.equal(prune(two, ["/a", "/b"]), null);
assert.equal(prune(two, ["/c"]), two, "no match returns the same state");
assert.equal(prune(null, ["/a"]), null);
assert.equal(prune(two, []), two);
assert.equal(prune(two, null), two);
// A QML-side list is array-like, not always a JS array.
const arrayLike = { length: 2, 0: "/a", 1: "/b" };
assert.equal(prune(two, arrayLike), null);
console.log("ok clipboard");
