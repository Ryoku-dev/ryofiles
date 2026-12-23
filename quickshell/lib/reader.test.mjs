// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const { codeLine, plainText, webAddress, words, mayRead } = createRequire(import.meta.url)("./reader.js");
const inks = { k: "#aa0000" };
const look = { link: "#00f", code: "#0f0", plate: "#111", mono: "M", size: 12 };

assert.equal(codeLine(["kif", "  x < 1 && y"], inks), "<font color=\"#aa0000\">if</font> x &lt; 1 &amp;&amp; y");
assert.equal(codeLine(["     a   b"], inks), "&nbsp;&nbsp;&nbsp;&nbsp;a&nbsp;&nbsp; b");
assert.equal(plainText([["kif", "  a"], [], [" b"]]), "if a\n\nb");

// A file cannot bring markup, a picture or a style of its own.
for (const kind of [" ", "b", "i", "B", "s", "c"]) {
    const out = words([kind + "<img src=\"file:///etc/passwd\"><a href='x'>"], look);
    assert.ok(!/<img|<a /.test(out), out);
}
assert.ok(!/<img|onclick/.test(words(["lhttps://a.b/\"onclick=\"x\n<img>"], look).replace(/&lt;img/g, "")));

// Only web addresses open.
assert.equal(webAddress("https://ryoku.dev/a?b=c"), "https://ryoku.dev/a?b=c");
for (const link of ["file:///etc/passwd", "javascript:x", "ftp://a", "./notes.md", "https://a b", "https://a\"b", ""])
    assert.equal(webAddress(link), "", link);
assert.ok(!words(["lfile:///etc/passwd\nhere"], look).includes("href"));

assert.ok(mayRead("text") && mayRead("file") && !mayRead("image") && !mayRead("dir"));
console.log("reader ok");
