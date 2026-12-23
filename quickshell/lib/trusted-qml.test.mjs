// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// OB-015 guard: the file-read capability in shell.qml is only safe while this
// process runs trusted QML. Fail loudly if an XHR call site, a web view, runtime
// QML creation, a Loader that takes a file or a second capability pragma ever
// appears here. A Loader may only build a component written in the same file, and
// shell.qml may name MainWindow.qml, so no path from outside can become QML.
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
    [/Qt\.createQmlObject|Qt\.createComponent(?!\("MainWindow\.qml", Component\.Asynchronous\))/, "runtime QML creation"],
    [/\bsetSource\s*\(/, "a Loader given a file"]
];

for (const file of files) {
    const text = readFileSync(file, "utf8");
    for (const [pattern, label] of forbidden)
        assert.ok(!pattern.test(text), `${relative(root, file)} contains ${label}`);
}

// the text between a Loader's braces
function loaderBodies(text) {
    const bodies = [];
    for (const match of text.matchAll(/\b(?:Lazy)?Loader\s*\{/g)) {
        let depth = 1, at = match.index + match[0].length;
        const start = at;
        while (at < text.length && depth > 0) {
            if (text[at] === "{") depth++;
            else if (text[at] === "}") depth--;
            at++;
        }
        bodies.push(text.slice(start, at));
    }
    return bodies;
}

for (const file of files) {
    for (const body of loaderBodies(readFileSync(file, "utf8"))) {
        // its own properties only: an Image inside the component has a source too
        let own = "", depth = 0;
        for (const char of body) {
            if (char === "{") depth++;
            if (depth === 0) own += char;
            if (char === "}") depth--;
        }
        assert.ok(!/(^|[\s;])source\s*:/.test(own), `${relative(root, file)} has a Loader given a file`);
    }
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

// Tone keeps the sidebar and the files on two tones. A surface that asks the
// library for its planes skips that, and in light mode the two ran together.
for (const file of files)
    if (!file.endsWith("Tone.qml"))
        assert.ok(!readFileSync(file, "utf8").includes("Lithic.planes("), `${relative(root, file)} takes a plane past Tone`);
