// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// OB-015 guard: the file-read capability in shell.qml is only safe while this
// process runs trusted QML. Fail loudly if an XHR call site, a web view, runtime
// QML creation, a Loader or a second capability pragma ever appears here.
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { dirname, join, relative } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const root = join(here, "..");

function sourceFiles(dir) {
    const found = [];
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
        const path = join(dir, entry.name);
        if (entry.isDirectory())
            found.push(...sourceFiles(path));
        else if (/\.(qml|js|mjs)$/.test(entry.name) && !entry.name.endsWith(".test.mjs"))
            found.push(path);
    }
    return found;
}

const files = sourceFiles(root);
assert.ok(files.length > 0, "no QML or JS files found to guard");

const forbidden = [
    [/XMLHttpRequest/, "an XHR call site"],
    [/\bWebEngine[A-Za-z]*\b|\bWebView\b/, "a web view"],
    [/\b(loadHtml|setHtml)\b/, "HTML injection"],
    [/Qt\.createQmlObject|Qt\.createComponent/, "runtime QML creation"],
    [/\bLoader\s*\{/, "a QML Loader"]
];

for (const file of files) {
    const text = readFileSync(file, "utf8");
    for (const [pattern, label] of forbidden)
        assert.ok(!pattern.test(text), `${relative(root, file)} contains ${label}`);
}

const capabilityLines = [];
for (const file of files) {
    for (const line of readFileSync(file, "utf8").split("\n"))
        if (line.includes("QML_XHR_ALLOW_FILE_READ"))
            capabilityLines.push({ file: relative(root, file), line: line.trim() });
}

assert.equal(capabilityLines.length, 1, "expected exactly one XHR file-read capability");
assert.equal(capabilityLines[0].file, "shell.qml");
assert.equal(capabilityLines[0].line, "//@ pragma Env QML_XHR_ALLOW_FILE_READ=1");

const shell = readFileSync(join(root, "shell.qml"), "utf8");
assert.ok(shell.includes("// OB-015:"), "shell.qml must document why the capability exists");
