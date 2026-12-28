// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The backend looks a larger thumbnail up by the sizes Backend.pixels rounds to
// (backend/cacheindex.go `larger`). Another rounding would find none of them.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..", "..");
const number = (file, pattern) => {
    const found = readFileSync(join(root, file), "utf8").match(pattern);
    assert.ok(found, `${file} has ${pattern}`);
    return found.slice(1).map(Number);
};

const [step] = number("backend/rescale.go", /const thumbnailStep = (\d+)/);
const [largest] = number("backend/thumbnails.go", /thumbnailMaxSize\s+= (\d+)/);
const window = "quickshell/Singletons/Backend.qml";
assert.deepEqual(number(window, /Math\.ceil\(size \* backend\.pixelRatio \/ (\d+)\) \* (\d+)/), [step, step], "the window rounds to the step");
assert.deepEqual(number(window, /readonly property int previewMost: (\d+)/), [largest], "the window's largest preview");
assert.equal(largest % step, 0, "counting down from the largest meets every size");

console.log("ok thumbnails");
