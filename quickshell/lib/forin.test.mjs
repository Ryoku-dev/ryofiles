// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Qt's for-in loses its place in a long-lived object that is deleted from, and
// skips entries: files of one folder stayed on the sheet of the next. A loop
// that deletes goes over Object.keys().
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";

const root = new URL("..", import.meta.url).pathname;
// the statement a loop runs: a block, or up to the end of its line
function body(text, from) {
    const open = text.indexOf("{", from), line = text.indexOf("\n", from);
    if (open < 0 || open > line) return text.slice(from, line);
    let depth = 0;
    for (let i = open; i < text.length; i++) {
        if (text[i] === "{") depth++;
        else if (text[i] === "}" && --depth === 0) return text.slice(from, i);
    }
    return text.slice(from);
}
function deleting(text) {
    const found = [];
    for (const loop of text.matchAll(/for \((?:const|let|var) \w+ in ([\w.]+)\)/g)) {
        const name = loop[1].split(".").pop();
        // Board._leave and Board._put take a tile out as well
        if (new RegExp(`delete [\\w.]*\\b${name}\\[|\\._leave\\(`).test(body(text, loop.index + loop[0].length))) found.push(loop[0]);
    }
    return found;
}

assert.equal(deleting("for (const key in a._b) if (x) delete a._b[key];\n").length, 1);
assert.equal(deleting("for (const key in a._b) {\n if (x) {}\n delete a._b[key];\n}\n").length, 1);
assert.equal(deleting("for (const key of Object.keys(b)) delete b[key];\nfor (const k in b) n++;\n").length, 0);
for (const name of readdirSync(root, { recursive: true }))
    if (/\.(qml|js)$/.test(name)) assert.deepEqual(deleting(readFileSync(root + "/" + name, "utf8")), [], name);
console.log("for-in tests passed");
