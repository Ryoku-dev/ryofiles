// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";
const { place, marks, markOf, rows, branches, names, edits, state } = createRequire(import.meta.url)("./git.js");

const entry = (name, staged, work, more) => Object.assign({ name, from: "", kind: "text", staged, work }, more);
const status = {
    path: "/home/me/link/src", root: "/data/repo", inside: "src",
    entries: [
        entry("README.md", "changed", ""),
        entry("src/a.go", "changed", "changed"),
        entry("src/deep/er/b.go", "", "changed"),
        entry("src/fresh", "", "new", { kind: "dir" }),
        entry("src/moved.go", "moved", "", { from: "old.go" }),
        entry("lib/x", "new", "gone"),
        entry("src/war.go", "", "clash")
    ]
};

assert.equal(place(status, "/home/me/link/src"), "src");
assert.equal(place(status, "/home/me/link"), "");
assert.equal(place(status, "/home/me/link/lib/deep"), "lib/deep");
assert.equal(place(status, "/home/me/linked"), null);
assert.equal(place(status, "/home/me"), null);
assert.equal(place({ path: "/x", root: "", inside: "" }, "/x"), null);
assert.equal(place({ path: "/x", root: "/x", inside: "" }, "/x/y"), "y");

assert.deepEqual(marks(status, ""), { "README.md": "changed", src: "inside", lib: "inside" });
assert.deepEqual(marks(status, "src"), { "a.go": "changed", deep: "inside", fresh: "new", "moved.go": "moved", "war.go": "clash" });
assert.equal(markOf(marks(status, "src/fresh/in"), "anything"), "new");
assert.equal(markOf(marks(status, "src/fresh"), "anything"), "new");
assert.equal(markOf({}, "constructor"), "");
assert.equal(markOf(marks(status, "src/freshly"), "anything"), "");
assert.equal(state(status.entries[5]), "gone");

const list = rows(status.entries);
assert.deepEqual(list.map(row => [row.title, row.folder, row.picked]), [
    ["war.go", "src", "none"], ["README.md", "", "all"], ["x", "lib", "part"], ["a.go", "src", "part"],
    ["b.go", "src/deep/er", "none"], ["fresh", "src", "none"], ["moved.go", "src", "all"]]);
assert.deepEqual(list.map(row => row.known), [true, true, true, true, true, false, true]);
assert.deepEqual(names(list[6]), ["src/moved.go", "old.go"]);
assert.deepEqual(names(list[1]), ["README.md"]);

const line = (sign, text) => ({ sign, pieces: text === "" ? [] : [" " + text.slice(0, 2), "k" + text.slice(2)].filter(piece => piece.length > 1) });
assert.deepEqual(edits([line(" ", "same"), line("-", "let a = 1;"), line("+", "let b = 1;"), line("-", "gone"), line(" ", "end")]), { 1: [4, 5], 2: [4, 5] });
assert.deepEqual(edits([line("-", "one two"), line("+", "a wholly other line")]), {});
assert.deepEqual(edits([line("-", "x"), line("+", "x"), line("+", "y")]), {});
assert.deepEqual(edits([line("-", "call(a)"), line("-", "call(b)"), line("+", "call(a, c)"), line("+", "call(b)")]), { 0: [6, 6], 2: [6, 9], 1: [7, 7], 3: [7, 7] });
const all = [{ name: "try", when: 5, words: "Mine", remote: false }, { name: "main", when: 3, words: "x", remote: false }, { name: "team/far", when: 9, words: "y", remote: true }];
const told = (typed, on = { branch: "main" }) => branches(all, on, typed).map(row => (row.here ? "*" : row.begin ? "+" : "") + row.name).join(" ");
assert.equal(told(""), "*main try team/far");
assert.equal(told("TRY"), "try +TRY");
assert.equal(told("try"), "try");
assert.equal(told(" new  one "), "+new-one");
assert.equal(told("team/far"), "team/far");
assert.equal(told("", { branch: "1234567", detached: true }), "try main team/far");
// not by the order they came in: Qt's own sort would not keep it
const mixed = [3, 9, 1, 7, 7].map((when, i) => ({ name: "b" + i, when: when, words: "", remote: i === 1 }));
assert.equal(branches(mixed, null, "").map(row => row.name).join(" "), "b3 b4 b0 b2 b1");
assert.equal(told("", { branch: "first" }), "*first try main team/far", "a repository without a commit");

console.log("ok git");
