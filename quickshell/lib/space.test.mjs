// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const space = createRequire(import.meta.url)("./space.js");
const close = (a, b) => assert.ok(Math.abs(a - b) < 0.01, a + " is " + b);
const apart = (a, b) => a.x + a.w <= b.x + 0.01 || b.x + b.w <= a.x + 0.01 || a.y + a.h <= b.y + 0.01 || b.y + b.h <= a.y + 0.01;

// the areas are the shares, nothing overlaps and nothing is left over
const sizes = [6, 6, 4, 3, 2, 2, 1], rects = space.squares(sizes, 10, 20, 600, 400);
rects.forEach((rect, i) => close(rect.w * rect.h, sizes[i] / 24 * 240000));
rects.forEach((a, i) => rects.slice(i + 1).forEach(b => assert.ok(apart(a, b))));
assert.ok(rects.every(rect => rect.x >= 10 && rect.y >= 20 && rect.x + rect.w <= 610.01 && rect.y + rect.h <= 420.01));
assert.ok(rects.every(rect => Math.max(rect.w / rect.h, rect.h / rect.w) < 3), "about square");
assert.deepEqual(space.squares([], 0, 0, 10, 10), []);
assert.deepEqual(space.squares([0, 0], 0, 0, 10, 10), []);

const file = (name, size, kind = "file") => ({ name, kind, size, files: 1, count: 0, parts: [] });
const folder = (name, size, parts, most = "", count = parts.length) => ({ name, kind: "dir", most, size, files: 9, count, parts });
const told = {
    path: "/home", size: 1000, count: 5,
    parts: [folder("Films", 700, [file("a.mkv", 500, "video"), file("b.mkv", 200, "video")], "video"), file("c.zip", 294, "archive"), file("d", 2), file("e", 2), file("f", 2)]
};
const cells = space.plan(told, 500, 300), top = cells.filter(cell => cell.top);
// what nobody could see is one field, large enough to be pressed
assert.deepEqual(top.map(cell => cell.name + cell.rest), ["Films0", "c.zip0", "3"]);
assert.deepEqual(cells.map(cell => cell.name), ["Films", "a.mkv", "b.mkv", "c.zip", ""]);
// what is in a folder lies in its field, under its name
for (const cell of cells.filter(cell => !cell.top)) assert.ok(cell.x >= top[0].x && cell.y >= top[0].y + 20 && cell.x + cell.w <= top[0].x + top[0].w && cell.y + cell.h <= top[0].y + top[0].h);
assert.deepEqual(top.map(cell => cell.group), ["media", "archive", "other"]);
assert.equal(space.at(cells, top[1].x + 4, top[1].y + 4), top[1]);
assert.equal(space.at(cells, -5, 4), null);
assert.deepEqual(space.plan({ path: "/x", size: 0, count: 0, parts: [] }, 500, 300), []);
assert.deepEqual(space.plan(null, 500, 300), []);
// beside a giant even all of them together are nothing to press
assert.deepEqual(space.plan({ path: "/x", size: 100001, count: 2, parts: [file("big", 100000), file("small", 1)] }, 500, 300).map(cell => cell.name), ["big"]);

// what a folder has beside the largest is told as one field too
const many = space.plan({ path: "/x", size: 1000, count: 1, parts: [folder("a", 1000, [file("b", 400)], "", 30)] }, 500, 300);
assert.deepEqual(many.map(cell => cell.name + cell.rest), ["a0", "b0", "29"]);

assert.equal(space.groupOf(file("x", 1, "text")), "document");
assert.equal(space.groupOf(folder("x", 1, [], "link")), "other");

const early = space.inside(told, "Films");
assert.deepEqual([early.path, early.size, early.parts.length, early.early], ["/home/Films", 700, 2, true]);
assert.equal(space.inside(told, "c.zip"), null);
assert.equal(space.inside({ ...told, path: "/" }, "Films").path, "/Films");
assert.equal(space.purpose("/home/me", ".cache"), "Programs can make it again");
assert.equal(space.purpose("/", "usr"), "Programs and the system");
for (const [path, name] of [["/home/me", "usr"], ["/", ".cache"], ["/", "constructor"], ["/home/me", "Films"]]) assert.equal(space.purpose(path, name), "");
console.log("ok space map");
