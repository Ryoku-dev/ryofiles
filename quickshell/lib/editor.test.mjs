// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const { starts, lineAt, change, whole, part, repaint, row, step, indent, shift, find } = createRequire(import.meta.url)("./editor.js");

assert.deepEqual(starts("a\n\nbc\n"), [0, 2, 3, 6]);
assert.deepEqual([0, 1, 2, 3, 5, 6, 99].map(at => lineAt([0, 2, 3, 6], at)), [0, 0, 1, 2, 2, 3, 3]);
assert.deepEqual(change("one two", "one big two"), { at: 4, gone: 0, came: 4 });
assert.deepEqual(change("aaa", "aa"), { at: 2, gone: 1, came: 0 });
assert.deepEqual(change("same", "same"), { at: 4, gone: 0, came: 0 });
assert.deepEqual(change("aaa", "aaaa", 1), { at: 0, gone: 0, came: 1 });
assert.deepEqual(change("a  b", "a b", 1), { at: 1, gone: 1, came: 0 });
assert.deepEqual(change("abab", "ab", 0), { at: 0, gone: 2, came: 0 });
assert.deepEqual(change("abc", "axc", 0), { at: 1, gone: 1, came: 1 }, "a caret that went elsewhere changes nothing");
assert.equal(whole("1\u00a0km, 2 km", "1 km, 25 km", 8).words, "1\u00a0km, 25 km");
assert.equal(whole("a\u00a0 b", "a b", 1).words, "a b");
assert.deepEqual(part(["kfunc", " main", "p()"], 2, 9), ["knc", " main", "p("]);

// Whatever is typed, pasted or deleted, the colours still spell the text.
const words = pieces => (pieces || []).map(piece => piece.slice(1)).join("");
const colour = text => text.split("\n").map(line => line ? ["k" + line.slice(0, 3)].concat(line.length > 3 ? [" " + line.slice(3)] : []) : []);
let seed = 7;
const random = most => (seed = seed * 48271 % 2147483647) % (most + 1);
let text = "func main() {\n\treturn 1\n}\n\nvar long = \"words\"\n";
let paint = colour(text);
for (let i = 0; i < 4000; i++) {
    const at = random(text.length), gone = Math.min(text.length - at, random(3) ? random(4) : random(30));
    const came = ["", "x", "\n", "a\nb", "\n\n", "two words", "\t"][random(6)];
    const now = text.slice(0, at) + came + text.slice(at + gone);
    paint = repaint(paint, starts(text), now, change(text, now));
    assert.equal(paint.length, starts(now).length, "one list a line");
    assert.equal(paint.map(words).join("\n"), now);
    text = now.length > 3 ? now : "func a\nb\n";
    if (now.length <= 3) paint = colour(text);
}
// a line that was never coloured stays so, and its neighbours are not moved
const bare = [["ka"], null, ["sc"]];
assert.deepEqual(repaint(bare, [0, 2, 4], "a\nbb\nc", change("a\nb\nc", "a\nbb\nc")), [["ka"], null, ["sc"]]);

assert.equal(row(["k<b>", " a  b\tc"], { k: "#f00" }, 4), "<font color=\"#f00\">&lt;b&gt;</font>a&nbsp;&nbsp;b&nbsp;c");
assert.equal(row([" \tx"], {}, 4), "&nbsp;&nbsp;&nbsp;&nbsp;x");

assert.equal(step("a:\n  b:\n    c\n  d\n"), "  ");
assert.equal(step("if x {\n\ty\n}\n"), "\t");
assert.equal(step("no steps\nat all"), "    ");
assert.equal(indent("\t  x"), "\t  ");
assert.deepEqual(shift("a\nb\nc", 0, 4, "  ", false), { from: 0, to: 3, text: "  a\n  b" });
assert.deepEqual(shift("  a\n b", 3, 3, "  ", true), { from: 0, to: 3, text: "a" });
assert.deepEqual(shift("\ta\n\n    b", 0, 9, "\t", true), { from: 0, to: 9, text: "a\n\nb" });
assert.deepEqual(find("One one ONE", "one"), [0, 4, 8]);
assert.deepEqual(find("aaaa", "aa"), [0, 2]);
assert.deepEqual(find("abc", ""), []);
const long = "0123456789".repeat(2000);
assert.deepEqual(change(long, long.slice(0, 9000) + "x" + long.slice(9000)), { at: 9000, gone: 0, came: 1 });
assert.deepEqual(change(long, long + long), { at: 20000, gone: 0, came: 20000 });
console.log("editor ok");
