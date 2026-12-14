// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// QML lint does not resolve JavaScript imports, so a missing `as Protocol`
// import can fail only at runtime. This guard catches that class of mistake.
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { dirname, join, relative } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const root = join(here, "..");

function qmlFiles(dir) {
    const found = [];
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
        const path = join(dir, entry.name);
        if (entry.isDirectory())
            found.push(...qmlFiles(path));
        else if (entry.name.endsWith(".qml"))
            found.push(path);
    }
    return found;
}

for (const file of qmlFiles(root)) {
    const text = readFileSync(file, "utf8");
    if (!text.includes("Protocol."))
        continue;
    const imported = /import\s+"[^"]*protocol\.js"\s+as\s+Protocol\b/.test(text);
    assert.ok(imported, `${relative(root, file)} uses Protocol without importing protocol.js`);
}

console.log("ok qml js imports");
