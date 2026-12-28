// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const Files = require("./files.js");
const { iconFor, detailFor, fileName, fileType, iconName, decorate, same, fileFolder, rowName, basename, dirname, formatSize, formatDate, contentOpacity } = Files;

assert.equal(iconFor("dir"), "folder");
assert.equal(iconFor("link"), "emblem-symbolic-link");
assert.equal(iconFor("image"), "image-x-generic");
assert.equal(iconFor("unknown"), "text-x-generic");
assert.equal(detailFor("dir"), "Folder");
assert.equal(detailFor("link"), "Link");
assert.equal(detailFor("video"), "Video");
assert.equal(fileName({ name: "Notes" }), "Notes");
assert.equal(fileName({}), "");
assert.equal(fileType({ detail: "Video" }), "Video");
assert.equal(fileType({}), "");
assert.equal(iconName({ icon: "folder" }), "folder");
assert.equal(iconName({}), "folder");

const rows = decorate([
    { name: "Notes", path: "/home/clem/Notes", kind: "dir" },
    { name: "clip.mp4", path: "/home/clem/clip.mp4", kind: "video" }
]);
assert.equal(rows.length, 2);
assert.equal(rows[0].icon, "folder");
assert.equal(rows[1].detail, "Video");
assert.deepEqual(decorate(["notes.md", "todo.txt", "LICENSE", "main.go", "run.sh", "list.csv"].map(name => ({ name, path: "/" + name, kind: "text" }))).map(row => row.detail),
    ["Markdown", "Text file", "Text file", "GO", "Script", "Table"]);
assert.deepEqual(decorate(null), []);
assert.equal(basename("/home/clem/Notes"), "Notes");
assert.equal(basename("/home/clem/Notes/"), "");
assert.equal(dirname("/home/clem/Notes"), "/home/clem");
assert.equal(dirname("/Notes"), "/");
assert.equal(dirname("/"), "/");
assert.equal(dirname(""), "/");
assert.equal(formatSize(512), "512 B");
assert.equal(formatSize(2048), "2.0 KB");
assert.equal(formatSize(5 * 1024 * 1024), "5.0 MB");
assert.equal(formatSize(-1), "");
const date = new Date(2026, 0, 5, 12);
assert.equal(formatDate(date.getTime() / 1000), "2026-01-05");
assert.equal(formatDate(0), "");
const marked = decorate([
    { name: ".secret", path: "/home/clem/.secret", kind: "text" },
    { name: "notes.txt", path: "/home/clem/notes.txt", kind: "text" }
]);
assert.equal(marked[0].hidden, true);
assert.equal(marked[1].hidden, false);
const links = decorate([
    { name: "folder-link", path: "/home/clem/folder-link", kind: "link", linkKind: "dir" },
    { name: "file-link", path: "/home/clem/file-link", kind: "link", linkKind: "file" },
    { name: "broken-link", path: "/home/clem/broken-link", kind: "link" }
]);
assert.equal(links[0].kind, "link");
assert.equal(links[0].detail, "Link");
assert.equal(links[0].icon, "folder");
assert.equal(links[1].icon, "text-x-generic");
assert.equal(links[2].icon, "text-x-generic");
assert.equal(links[2].linkKind, "");
const found = decorate([
    { name: "report.txt", path: "/home/clem/sub/report.txt", kind: "text", relative: "sub/report.txt" }
]);
assert.equal(fileName(found[0]), "report.txt");
assert.equal(fileFolder(found[0]), "sub");
assert.equal(rowName(found[0]), "report.txt  ·  sub");
assert.equal(rowName({ name: "a.txt", relative: "a.txt" }), "a.txt");
assert.equal(found[0].hidden, false);
assert.equal(contentOpacity(true), 0.55);
assert.equal(contentOpacity(false), 1);
{
    const now = new Date(2026, 0, 1, 9, 30);
    const at = (...parts) => new Date(...parts).getTime() / 1000;
    // the time is told the way the desktop does it
    const clock = date => date.getHours() % 12 + ":" + date.getMinutes() + (date.getHours() < 12 ? " AM" : " PM");
    assert.deepEqual(Files.when(at(2026, 0, 1, 5, 37), now, clock), { day: "Today", time: "5:37 AM" });
    assert.deepEqual(Files.when(at(2025, 11, 31, 23, 59), now, clock), { day: "Yesterday", time: "11:59 PM" });
    // the widest hour and the widest minute need not be in the same time
    const wide = text => text.replace(/4/g, "44").length;
    assert.equal(Files.widestTime(wide, date => date.getHours() + ":" + date.getMinutes() + (date.getHours() === 14 ? " after noon" : "")), "144:4444 after noon".length);
    assert.deepEqual(Files.when(at(2025, 11, 30, 12, 0), now, clock), { day: "2025-12-30", time: "" });
    assert.equal(Files.when(0, now, clock).day, "");
    assert.equal(Files.ending("a.tar.gz"), "GZ");
    for (const name of ["README", ".bashrc", "a.verylongend"]) assert.equal(Files.ending(name), "");
    assert.equal(Files.glyphFor("audio"), "music_note");
    assert.equal(Files.glyphFor("toString"), Files.glyphFor("file"));
}

// a green accent beside jade: two inks are always left, and jade is not one
{
    const ink = hex => ({ r: parseInt(hex.slice(0, 2), 16) / 255, g: parseInt(hex.slice(2, 4), 16) / 255, b: parseInt(hex.slice(4), 16) / 255 });
    const [jade, lapis, amber] = ["7ab8a0", "8aa2d6", "d8ad52"].map(ink);
    assert.deepEqual(Files.apart(ink("97d5a5"), [jade, lapis, amber]), [lapis, amber]);
    assert.deepEqual(Files.apart(ink("e9bd6a"), [jade, lapis, amber]), [jade, lapis]);
}

console.log("ok files");

// closing the find bar reads the folder again, and the same answer is not put twice
const listed = [{ name: "a.txt", path: "/a.txt", kind: "file" }];
assert.equal(same(decorate(listed), decorate(listed)), true);
assert.equal(same(decorate(listed), decorate([])), false);
assert.equal(same(decorate(listed), decorate([{ name: "a.txt", path: "/a.txt", kind: "image" }])), false);
assert.equal(same(decorate(listed), decorate([{ name: "a.txt", path: "/a.txt", kind: "file", modified: 5 }])), false);
assert.equal(same(decorate([{ name: "a.txt", path: "/a.txt", kind: "file", modified: 5 }]), decorate(listed)), false);

// Rows come out as if every entry were looked at on its own, also when each
// kind and ending is worked out once per call: a memo must not bend a detail,
// reach one call into the next, or trip over a name like __proto__.
function plainDecorate(entries) {
    const rows = [];
    for (let i = 0; i < entries.length; i++) {
        const entry = entries[i];
        const baseKind = entry.kind === "link" ? (entry.linkKind || "file") : entry.kind;
        rows.push({
            name: entry.name,
            relative: entry.relative || "",
            path: entry.path,
            kind: entry.kind,
            linkKind: entry.linkKind || "",
            icon: Files.iconFor(baseKind),
            detail: Files.detailOf(entry.kind, entry.name),
            hidden: String(entry.name || "").indexOf(".") === 0
        });
        if (entry.modified !== undefined) rows[i].modified = entry.modified;
    }
    return rows;
}
{
    const kinds = ["dir", "file", "text", "image", "video", "audio", "archive", "link", "unknown",
        "__proto__", "constructor", ""];
    const names = [".bashrc", "LICENSE", "a.md", "b.MD", "c.markdown", "d.abcdefg", "e.__proto__",
        "f.constructor", "g.SH", "h.tsv", "i", "", undefined, "j.co"];
    const entries = [];
    for (const kind of kinds) for (const name of names) {
        entries.push({ name, path: "/x/" + entries.length, kind,
            linkKind: kind === "link" ? "dir" : "", modified: 5 });
        entries.push({ name, path: "/y/" + entries.length, kind, linkKind: "__proto__" });
    }
    assert.deepEqual(decorate(entries), plainDecorate(entries), "one look gives the same rows");
    assert.deepEqual(decorate(entries), plainDecorate(entries), "a second call remembers nothing");
    const few = decorate([{ name: "a.md", path: "/a.md", kind: "text" },
        { name: "b.md", path: "/b.md", kind: "text", modified: 2 }]);
    assert.deepEqual(few, plainDecorate([{ name: "a.md", path: "/a.md", kind: "text" },
        { name: "b.md", path: "/b.md", kind: "text", modified: 2 }]));
    assert.equal(Object.getPrototypeOf({}), Object.prototype, "no map bent a prototype");
}
