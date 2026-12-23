// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const { layout } = createRequire(import.meta.url)("./gridname.js");

// Deterministic, fixed-width stand-in for the delegate's Qt font metrics.
// Only the font engine gets to choose where to split an unbroken string.
const segmenter = new Intl.Segmenter(undefined, { granularity: "grapheme" });
const glyphs = text => Array.from(segmenter.segment(text), part => part.segment);
const metrics = {
    prefixLength: (text, width) => glyphs(text).slice(0, width).join("").length,
    advanceWidth: text => glyphs(text).length,
    boundingRect: text => ({ width: glyphs(text).length }),
    lastLine(text, width) {
        const parts = glyphs(text);
        if (parts.length <= width) return text;
        const half = Math.floor((width - 1) / 2);
        return parts.slice(0, half).join("") + "…" + parts.slice(-half).join("");
    }
};

assert.equal(layout("Screenshots", 11, 3, metrics), "Screenshots");
assert.equal(layout("ryoku-founder-cards", 13, 3, metrics), "ryoku-\nfounder-cards");
assert.equal(layout("blue sky.png", 7, 3, metrics), "blue \nsky.png");
assert.equal(layout("one_two_three", 6, 3, metrics), "one_\ntwo_\nthree");
assert.equal(layout("gridNameLabel", 6, 3, metrics), "grid\nName\nLabel");
assert.equal(layout(".longhidden", 6, 3, metrics), ".longh\nidden");
assert.equal(layout("zebra-shore.jpg", 12, 3, metrics), "zebra-\nshore.jpg");
assert.equal(layout("lighthouse.png", 11, 3, metrics), "lighthouse\n.png");
assert.equal(layout("line\nbreak.txt", 18, 3, metrics), "line↵break.txt");
assert.equal(layout("ABCDEFGHI0123456789abcdefghijklmnop.png", 9, 3, metrics),
    "ABCDEFGHI\n012345678\n9abc….png");
assert.equal(layout("abcdef", 0, 3, metrics), "");

const unicode = "AB🧑‍🚀e\u0301東京";
assert.equal(layout(unicode, 3, 3, metrics), "AB🧑‍🚀\ne\u0301東京");

// Simulate a letter that becomes wider when placed at the end of a line.
const joined = {
    ...metrics,
    advanceWidth: text => text.length + (text.endsWith("d") ? 1 : 0)
};
assert.equal(layout("abcdefg", 4, 3, joined), "abc\ndefg");

console.log("ok gridname");
