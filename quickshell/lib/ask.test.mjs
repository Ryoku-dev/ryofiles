// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";
const { parse } = createRequire(import.meta.url)("./ask.js");
const places = [{ name: "Lisbon", path: "/h/Lisbon" }, { name: "Pictures", path: "/h/Pictures" }, { name: "C++ (old)", path: "/h/c" }];

let got = parse("photos from lisbon over 5 MB", places);
assert.deepEqual([got.text, got.root, got.filters], ["", "/h/Lisbon", { minSize: "5", type: "image" }]);
assert.deepEqual(got.chips.map(chip => chip.kind), ["place", "min", "type"]);

got = parse("documents today", places);
assert.deepEqual([got.text, got.filters], ["", { date: "today", type: "document" }]);

// one word is a name, and so is a line that asks for nothing else
for (const name of ["music", "Miso", "  pictures ", "the old map"]) {
    got = parse(name, places);
    assert.deepEqual([got.text, got.root, got.filters, got.chips], [name.trim(), "", {}, []]);
}
got = parse("miso photos", places);
assert.deepEqual([got.text, got.filters.type], ["miso", "image"]);
// a word can be turned back into a name
got = parse("old music", places, ["music"]);
assert.deepEqual([got.text, got.chips], ["old music", []]);
// names with signs in them do not break the rules
got = parse("notes in c++ (old) under 2 gb", places);
assert.deepEqual([got.text, got.root, got.filters], ["", "/h/c", { maxSize: "2048", type: "text" }]);
assert.equal(parse(null, null).text, "");
