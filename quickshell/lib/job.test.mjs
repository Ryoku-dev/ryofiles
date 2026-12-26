// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { valid, draw, outcome, back } = require("./job.js");

function check(name, fn) {
    fn();
    console.log(`ok ${name}`);
}

const file = (name, dir = "/f") => ({ name, path: dir + "/" + name, kind: "image" });
const names = list => list.map(entry => entry.name).join();
const view = (marks, more) => Object.assign({ id: "AAAAAAAAAAAA", folder: "/f", marks }, more);
const files = ["a.jpg", "b.jpg", "c.jpg", "d.jpg", "Old"].map(name => file(name));

check("a view without paths is not drawn", () => {
    assert.ok(valid(view([{ path: "/f/a.jpg", do: "rename", name: "x" }])));
    for (const bad of [null, {}, view([{ path: "a", do: "rename" }]), view([{ path: "/f/a", do: "eat" }]), { id: "x", folder: "rel", marks: [] }])
        assert.equal(valid(bad), null);
});

check("new names leave the files where they are and pale the rest", () => {
    const d = draw(view([{ path: "/f/b.jpg", do: "rename", name: "2026.jpg" }]), files);
    assert.equal(d.groups, null);
    assert.equal(names(d.order), "a.jpg,b.jpg,c.jpg,d.jpg,Old");
    assert.equal(d.marks["/f/b.jpg"].fresh, "2026.jpg");
    assert.deepEqual(Object.keys(d.pale).sort(), ["/f/Old", "/f/a.jpg", "/f/c.jpg", "/f/d.jpg"]);
    assert.equal(d.first, "/f/b.jpg");
});

check("a sort is laid out in folders, new ones first and the fuller before", () => {
    const d = draw(view([
        { path: "/f/a.jpg", do: "move", into: "Old", name: "a.jpg" },
        { path: "/f/b.jpg", do: "move", into: "May", isNew: true },
        { path: "/f/c.jpg", do: "move", into: "June", isNew: true },
        { path: "/f/d.jpg", do: "move", into: "June", isNew: true, name: "d 2.jpg" }]), files);
    assert.deepEqual(d.groups.map(g => [g.kind, g.title, g.count, g.isNew]),
        [["move", "June", 2, true], ["move", "May", 1, true], ["move", "Old", 1, false], ["stay", "", 1, false]]);
    assert.equal(names(d.order), "c.jpg,d.jpg,b.jpg,a.jpg,Old");
    assert.deepEqual(Object.keys(d.pale), ["/f/Old"]);
    assert.equal(d.marks["/f/d.jpg"].fresh, "d 2.jpg");
    assert.equal(d.marks["/f/a.jpg"].fresh, "");
});

check("the copy that stays is among those that stay, first and not pale", () => {
    const d = draw(view([
        { path: "/f/c.jpg", do: "trash", like: "/f/a.jpg", note: "the same as a.jpg" },
        { path: "/f/d.jpg", do: "trash", like: "/f/a.jpg" },
        { path: "/f/b.jpg", do: "trash" }], { stays: ["/f/a.jpg"] }), [file("0.jpg")].concat(files));
    assert.deepEqual(d.groups.map(g => [g.kind, g.count]), [["trash", 3], ["stay", 3]]);
    assert.equal(names(d.order), "b.jpg,c.jpg,d.jpg,a.jpg,0.jpg,Old");
    assert.equal(d.marks["/f/a.jpg"].stays, true);
    assert.deepEqual(Object.keys(d.pale), ["/f/0.jpg", "/f/Old"]);
    assert.equal(d.first, "/f/b.jpg");
});

check("a file deeper down is shown with where it lies", () => {
    const d = draw(view([{ path: "/f/Old/x.pdf", do: "trash", like: "/f/a.jpg" }, { path: "/elsewhere/y", do: "trash" }]), files);
    assert.equal(names(d.order), "x.pdf,a.jpg,b.jpg,c.jpg,d.jpg,Old");
    assert.equal(d.marks["/f/Old/x.pdf"].under, "Old");
    assert.equal(d.order[0].kind, "document");
});

check("smaller copies change no place", () => {
    const d = draw(view([{ path: "/f/a.jpg", do: "make", name: "a smaller.jpg", note: "at most 10 MB" }]), files);
    assert.equal(d.groups, null);
    assert.equal(d.marks["/f/a.jpg"].fresh, "");
    assert.equal(d.marks["/f/a.jpg"].note, "at most 10 MB");
});

check("where the files are once it is done, and back", () => {
    const made = outcome(view([
        { path: "/f/a.jpg", do: "rename", name: "n.jpg" },
        { path: "/f/b.jpg", do: "move", into: "May/1", name: "b.jpg" },
        { path: "/f/c.jpg", do: "trash" },
        { path: "/f/d.jpg", do: "make", name: "d smaller.jpg" }]));
    assert.deepEqual(made.moved, { "/f/a.jpg": "/f/n.jpg", "/f/b.jpg": "/f/May/1/b.jpg" });
    assert.deepEqual(made.fresh, ["/f/n.jpg", "/f/May", "/f/d smaller.jpg"]);
    assert.deepEqual(back(made.moved), { "/f/n.jpg": "/f/a.jpg", "/f/May/1/b.jpg": "/f/b.jpg" });
});

check("five thousand files are laid out at once", () => {
    const many = Array.from({ length: 5000 }, (_, i) => file(`IMG_${i}.jpg`));
    const marks = many.map((f, i) => ({ path: f.path, do: i % 2 ? "move" : "trash", into: "m" + i % 40, like: i % 4 ? "" : many[(i + 2) % 5000].path }));
    const began = performance.now();
    draw(view(marks), many);
    assert.ok(performance.now() - began < 300, "too slow even for a busy machine");
});
