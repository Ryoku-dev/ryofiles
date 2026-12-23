// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const { plain, split, broken, counts, wantsDay, plan, fresh, tally } = createRequire(import.meta.url)("./names.js");
const files = (...names) => names.map(name => ({ path: "/f/" + name, name: name.replace(/\/$/, ""), kind: name.endsWith("/") ? "dir" : "file" }))
    .map(file => ({ ...file, path: file.path.replace(/\/$/, "") }));
const run = (names, rule, taken = names) => plan(files(...names), { ...plain(), ...rule }, () => taken, path => path.includes("b") ? 0 : Date.UTC(2026, 4, 1, 12) / 1000);
const next = rows => rows.map(row => row.next).join("|");
const states = rows => rows.map(row => row.state || "new").join("|");

assert.deepEqual(split("a.tar.gz"), { stem: "a", ending: ".tar.gz" });
assert.deepEqual(split(".hidden"), { stem: ".hidden", ending: "" });
assert.deepEqual(split("Mr. Smith"), { stem: "Mr. Smith", ending: "" });
assert.deepEqual(split("v1.2", true), { stem: "v1.2", ending: "" });

// nothing asked, nothing changed
assert.equal(states(run(["a.txt", "b"], {})), "same|same");

// counted, with as many digits as the last number has
assert.equal(next(run(["x.jpg", "y.png"], { pattern: "Trip {n}" })), "Trip 1.jpg|Trip 2.png");
assert.equal(next(run(["x.jpg", "y.png"], { pattern: "Trip {n}", start: 9 })), "Trip 09.jpg|Trip 10.png");
assert.equal(next(run(["a.jpg", "b.jpg"], { pattern: "{date} {name}" })), "2026-05-01 a.jpg|b.jpg");
// many files cannot all have one name, so they are counted
assert.equal(next(run(["x.jpg", "y.png"], { pattern: "Trip " })), "Trip 1.jpg|Trip 2.png");
assert.equal(next(run(["x.jpg"], { pattern: "Trip" })), "Trip.jpg");
assert.ok(counts({ pattern: "Trip" }, 2) && !counts({ pattern: "Trip" }, 1) && !counts(plain(), 2));
// an empty field asks for nothing
assert.equal(states(run(["a", "b"], { pattern: " " })), "same|same");
assert.ok(wantsDay({ pattern: "{date}" }) && !wantsDay(plain()));

// words changed: capitals do not matter, signs of a pattern are plain
assert.equal(next(run(["IMG_1.jpg", "img_2.JPG"], { find: "img_", into: "Lisbon " })), "Lisbon 1.jpg|Lisbon 2.JPG");
assert.equal(next(run(["a(1).txt"], { find: "(1)", into: "$&$1" })), "a$&$1.txt");
assert.equal(next(run(["12-ab.txt"], { find: "(\\d+)-(\\w+)", into: "$2 $1", exact: true })), "ab 12.txt");
assert.ok(broken({ ...plain(), find: "(", exact: true }) && !broken({ ...plain(), find: "(" }));
assert.equal(next(run(["a.txt"], { find: "(", exact: true })), "a.txt");

assert.equal(next(run(["red RIVER-side.TXT"], { letters: "title" })), "Red River-Side.TXT");
assert.equal(next(run(["Ab.TXT"], { letters: "lower" })), "ab.TXT");
// a folder's dot is no ending
assert.equal(next(run(["v1.2/"], { letters: "upper" })), "V1.2");

// what cannot be: two with one name, one that is taken, no name at all
assert.equal(states(run(["a.txt", "A.txt"], { letters: "lower" })), "twice|twice");
assert.equal(states(run(["a.txt"], { pattern: "c" }, ["a.txt", "c.txt"])), "taken");
assert.equal(states(run(["a"], { find: "a" })), "bad");
assert.equal(states(run(["a"], { pattern: "x/y" })), "bad");
assert.equal(states(run(["a.txt"], { pattern: "ä".repeat(126) })), "bad");
assert.equal(states(run(["a.txt"], { pattern: "ä".repeat(125) })), "new");
// a name one of them gives up is free for another
assert.equal(states(run(["1.txt", "2.txt"], { pattern: "{n}", start: 2 })), "new|new");
// but not one that is kept
assert.equal(states(run(["a1.txt", "1.txt"], { find: "a" })), "twice|twice");
// one of Object's own
assert.equal(states(run(["constructor"], { letters: "upper" })), "new");

assert.deepEqual(fresh("IMG_1.jpg", "Lisbon 1.jpg"), [0, 7]);
assert.deepEqual(fresh("aa", "aaa"), [2, 3]);
assert.deepEqual(fresh("abc", "ac"), [1, 1]);

assert.deepEqual(tally(run(["a.txt", "b.txt", "c.txt"], { find: "a", into: "z" })), { change: 1, wrong: 0 });
console.log("ok new names for many");
