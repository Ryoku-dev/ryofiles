// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { isConflict, fieldFor, keepBothName, suggestName, marks, worthReading, moment } = require("./conflict.js");

assert.equal(isConflict("copy", "exists"), true);
assert.equal(isConflict("move", "exists"), true);
assert.equal(isConflict("link", "exists"), false);
assert.equal(isConflict("copy", "bad_target"), false);
assert.equal(isConflict("rename", "exists"), false);

assert.equal(fieldFor("keep-both"), "keep-both");
assert.equal(fieldFor("replace"), "replace");
assert.equal(fieldFor("skip"), "");
assert.equal(fieldFor("bogus"), "");

assert.equal(keepBothName("file.txt", 1), "file (1).txt");
assert.equal(keepBothName("archive.tar.gz", 2), "archive.tar (2).gz");
assert.equal(keepBothName(".env", 1), ".env (1)");
assert.equal(keepBothName("folder", 1), "folder (1)");
assert.equal(keepBothName("a".repeat(255), 1).length, 255);
assert.ok(keepBothName("a".repeat(255), 1).endsWith(" (1)"));
const multibyte = keepBothName("\u00e9".repeat(127), 1);
assert.ok(Buffer.byteLength(multibyte) <= 255);
assert.ok(multibyte.endsWith(" (1)"));

assert.equal(suggestName("file.txt", []), "file (1).txt");
assert.equal(suggestName("file.txt", ["file.txt"]), "file (1).txt");
assert.equal(suggestName("file.txt", ["file.txt", "file (1).txt"]), "file (2).txt");
assert.equal(suggestName("folder", ["folder", "folder (1)", "folder (2)"]), "folder (3)");

const there = { kind: "text", size: 40, modified: 1000 }, comes = { kind: "text", size: 40, modified: 2000 };
assert.deepEqual(marks(comes, there), ["newer"]);
assert.deepEqual(marks(there, comes), []);
assert.deepEqual(marks({ kind: "text", size: 41, modified: 1001 }, there), ["larger"]);
assert.deepEqual(marks({ kind: "dir", size: 4096, modified: 1000 }, there), []);
assert.equal(worthReading(there, comes), true);
for (const other of [{ kind: "text", size: 41 }, { kind: "dir", size: 40 }, { kind: "link", size: 40 }]) assert.equal(worthReading(there, other), false);
assert.equal(worthReading({ kind: "text", size: 0 }, { kind: "text", size: 0 }), false);
assert.equal(moment(new Date(2023, 10, 14, 17, 14) / 1000, date => date.getHours() - 12 + ":14 PM"), "2023-11-14, 5:14 PM");
assert.equal(moment(0), "");

console.log("ok conflict");
