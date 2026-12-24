// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { matches, request, emptyFilters, hasFilters, parseSizeMB, dateFloor, keptSearch, keptEmpty, sameSearch, searchName } = require("./search.js");

const files = [
    { name: "Documents", kind: "dir" },
    { name: "notes.txt", kind: "text" },
    { name: "photo.PNG", kind: "image" }
];

assert.equal(matches(files, "").length, 3);
assert.equal(matches(files, "doc").length, 1);
assert.equal(matches(files, "DOC")[0].name, "Documents");
assert.equal(matches(files, "png")[0].name, "photo.PNG");
assert.equal(matches(files, "   ").length, 3);
assert.equal(matches(files, "zzz").length, 0);
assert.deepEqual(matches(null, "x"), []);
console.log("ok search");

// A filter from one folder must not make another folder look empty.
{
    const wallpapers = ["0201.webp", "0202.webp", "0203.webp"].map(name => ({ name }));
    const trash = ["FINAL-REPORT.md", "notes.txt", "picture.png"].map(name => ({ name }));
    assert.equal(matches(wallpapers, "02").length, 3);
    assert.equal(matches(trash, "02").length, 0);
    assert.equal(matches(trash, "").length, 3);
    console.log("ok search filter across folders");
}

// Dot-prefixed files are hidden until the reader asks for them.
{
    const mixed = [
        { name: ".secret", kind: "text" },
        { name: "notes.txt", kind: "text" },
        { name: ".config", kind: "dir" }
    ];
    assert.equal(matches(mixed, "", false).length, 1);
    assert.equal(matches(mixed, "", true).length, 3);
    assert.equal(matches(mixed, "conf", false).length, 0);
    assert.equal(matches(mixed, "conf", true)[0].name, ".config");
    assert.equal(matches(mixed, "notes", false)[0].name, "notes.txt");
    console.log("ok hidden files");
}

// Recursive search turns the dialog fields into request fields.
{
    const now = new Date(2026, 11, 15, 13, 30).getTime();
    assert.equal(parseSizeMB(""), 0);
    assert.equal(parseSizeMB("1.5"), 1572864);
    assert.equal(parseSizeMB("-1"), -1);
    assert.equal(parseSizeMB("abc"), -1);
    assert.equal(request("", { type: "any" }, false, now), null);
    assert.equal(request("   ", { content: "  " }, false, now), null);
    const fields = request(" report ", {
        type: "image", minSize: "1", maxSize: "10", date: "7d", content: " needle "
    }, true, now);
    assert.deepEqual(fields, {
        query: "report", content: "needle", filterType: "image",
        minSize: 1048576, maxSize: 10485760,
        modifiedAfter: Math.floor(now / 1000) - 7 * 86400,
        showHidden: true
    });
    assert.equal(request("", { type: "dir" }, false, now).filterType, "dir");
    assert.equal(request("", { date: "today" }, false, now).modifiedAfter,
        Math.floor(new Date(2026, 11, 15).getTime() / 1000));
    assert.equal(dateFloor("year", now), Math.floor(new Date(2026, 0, 1).getTime() / 1000));
    assert.equal(request("x", { type: "bogus" }, false, now), null);
    assert.equal(request("x", { date: "bogus" }, false, now), null);
    assert.equal(request("x", { minSize: "2", maxSize: "1" }, false, now), null);
    assert.deepEqual(emptyFilters(), { type: "any", minSize: "", maxSize: "", date: "any", content: "" });
    assert.equal(hasFilters(emptyFilters()), false);
    assert.equal(hasFilters({ type: "image" }), true);
    assert.equal(hasFilters({ content: " needle " }), true);
    assert.equal(hasFilters({ date: "7d" }), true);
    assert.equal(hasFilters({ minSize: "1" }), true);
    console.log("ok recursive search filters");
}

{
    // what a kept search holds comes back as it was
    const whole = { line: "photos this week", names: ["this week"], filters: { type: "image", minSize: "1", maxSize: "", date: "7d", content: "cat" }, type: "image", scope: "everywhere", root: "/home/a/Pictures" };
    assert.deepEqual(keptSearch(whole), whole);
    assert.deepEqual(keptSearch(JSON.parse(JSON.stringify(whole))), whole);
    // anything wrong is left out, and a broken one is a plain empty search
    const plain = { line: "", names: [], filters: emptyFilters(), type: "", scope: "here", root: "" };
    for (const broken of [undefined, null, 0, "x", [], [1], true]) assert.deepEqual(keptSearch(broken), plain);
    assert.deepEqual(keptSearch({ line: 5, names: "a", filters: "x", type: "virus", scope: "mars", root: "relative" }), plain);
    assert.deepEqual(keptSearch({ line: "x".repeat(5000), root: "/a\u0000b", type: "any" }), plain);
    const odd = keptSearch({ names: ["a", 3, "", null, "b".repeat(300), "c"], filters: { type: "bogus", date: "never", minSize: 4, maxSize: "9", content: {} } });
    assert.deepEqual(odd.names, ["a", "c"]);
    assert.deepEqual(odd.filters, { type: "any", minSize: "", maxSize: "9", date: "any", content: "" });
    assert.equal(keptSearch({ names: new Array(50).fill("a") }).names.length, 20);
    assert.equal(keptEmpty(plain), true);
    assert.equal(keptEmpty(keptSearch({ line: "  " })), true);
    assert.equal(keptEmpty(keptSearch({ filters: { date: "today" } })), false);
    assert.equal(keptEmpty(whole), false);

    // the same search is the same whatever its capitals; where it looks counts only for one folder
    assert.equal(sameSearch(whole, Object.assign({}, whole, { line: " Photos This Week " })), true);
    assert.equal(sameSearch(whole, Object.assign({}, whole, { root: "/elsewhere" })), true);
    assert.equal(sameSearch(whole, Object.assign({}, whole, { scope: "here" })), false);
    assert.equal(sameSearch(Object.assign({}, whole, { scope: "here" }), Object.assign({}, whole, { scope: "here", root: "/b" })), false);
    assert.equal(sameSearch(whole, Object.assign({}, whole, { filters: Object.assign({}, whole.filters, { type: "video" }) })), false);
    assert.equal(sameSearch(whole, Object.assign({}, whole, { names: [] })), false);
    assert.equal(sameSearch(Object.assign({}, whole, { names: ["a", "b"] }), Object.assign({}, whole, { names: ["b", "a"] })), true);
    assert.equal(sameSearch(null, undefined), true);

    // the name: the line with a capital, or what the filters said
    assert.equal(searchName("photos   this week ", []), "Photos this week");
    assert.equal(searchName("", ["Images", "Last 7 days"]), "Images, Last 7 days");
    assert.equal(searchName("  ", []), "");
    assert.equal(searchName("\u00e9t\u00e9", []), "\u00c9t\u00e9");
    console.log("ok kept searches");
}
