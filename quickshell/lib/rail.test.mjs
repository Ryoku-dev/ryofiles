// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";
const { letter, indexAt, marks } = createRequire(import.meta.url)("./rail.js");

assert.deepEqual(["mira.png", "Écran", ".zshrc", "_old", "2024.txt", "(1)", "", "ß", "日本", "😀"].map(letter),
    ["M", "E", "Z", "O", "#", "#", "#", "S", "日", "😀"]);

assert.equal(indexAt(0, 5000), 0);
assert.equal(indexAt(1, 5000), 4999);
assert.equal(indexAt(2, 5000), 4999);
assert.equal(indexAt(0.5, 0), -1);

const signs = [..."AAAABCDDDDDDDDDDDDDZ"];
const texts = (height) => marks(signs, i => i / signs.length, height, 12).map(m => m.text);
assert.deepEqual(texts(400), ["A", "B", "C", "D", "Z"]);
// at 5 px a file C has no room, but D goes on long enough to be pushed down
assert.deepEqual(texts(100), ["A", "B", "D"]);
assert.deepEqual(marks([..."ABCD", ..."LLLLLLLLLLLLLLLL"], i => i / 20, 100, 12), [{ text: "A", y: 0 }, { text: "D", y: 15 }, { text: "L", y: 27 }]);
assert.deepEqual(marks(["", "23", "24", "24"], i => i / 4, 100, 12), [{ text: "23", y: 25 }, { text: "24", y: 50 }]);
assert.deepEqual(marks([..."FFFF"], i => i / 4, 100, 12), []);
console.log("rail tests passed");
