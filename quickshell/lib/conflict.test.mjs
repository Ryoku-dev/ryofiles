// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { isConflict, fieldFor, keepBothName, suggestName } = require("./conflict.js");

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

console.log("ok conflict");
