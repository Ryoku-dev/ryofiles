// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { matches } = require("./search.js");

const files = [
    { name: "Documents", kind: "dir" },
    { name: "notes.txt", kind: "text" },
    { name: "photo.PNG", kind: "image" }
];

assert.equal(matches(files, "").length, 3);
assert.equal(matches(files, "doc").length, 1);
assert.equal(matches(files, "DOC")[0].name, "Documents");
assert.equal(matches(files, "png")[0].name, "photo.PNG");
assert.equal(matches(files, "   ").length, 3);
assert.equal(matches(files, "zzz").length, 0);
assert.deepEqual(matches(null, "x"), []);
console.log("ok search");

// A filter from one folder must not make another folder look empty.
{
    const wallpapers = ["0201.webp", "0202.webp", "0203.webp"].map(name => ({ name }));
    const trash = ["FINAL-REPORT.md", "notes.txt", "picture.png"].map(name => ({ name }));
    assert.equal(matches(wallpapers, "02").length, 3);
    assert.equal(matches(trash, "02").length, 0);
    assert.equal(matches(trash, "").length, 3);
    console.log("ok search filter across folders");
}

// Dot-prefixed files are hidden until the reader asks for them.
{
    const mixed = [
        { name: ".secret", kind: "text" },
        { name: "notes.txt", kind: "text" },
        { name: ".config", kind: "dir" }
    ];
    assert.equal(matches(mixed, "", false).length, 1);
    assert.equal(matches(mixed, "", true).length, 3);
    assert.equal(matches(mixed, "conf", false).length, 0);
    assert.equal(matches(mixed, "conf", true)[0].name, ".config");
    assert.equal(matches(mixed, "notes", false)[0].name, "notes.txt");
    console.log("ok hidden files");
}
