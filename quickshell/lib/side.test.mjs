// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import test from "node:test";
import assert from "node:assert/strict";
import Side from "./side.js";

test("the icons stand as they always did", () => {
    const at = Side.icons([["home", "recent", "docs"], ["pin"], ["disk", "net"]], 38, 6, 12);
    assert.deepEqual(at.y, { home: 0, recent: 44, docs: 88, pin: 144, disk: 200, net: 244 });
    assert.equal(at.height, 282);
    // a list with nothing in it takes no room
    assert.equal(Side.icons([["home"], [], ["net"]], 38, 6, 12).y.net, 56);
});

const parts = [{ id: "places", rows: ["home", "docs"] }, { id: "recent", rows: ["today", "week"] }];
const sizes = { row: 34, head: 30, gap: 2, apart: 8 };

test("each group has its heading and its rows below it", () => {
    const at = Side.rows(parts, [], () => false, sizes);
    assert.deepEqual(at.heads, { places: 0, recent: 112 });
    assert.deepEqual(at.y, { home: 32, docs: 68, today: 144, week: 180 });
    assert.deepEqual(at.shown, { home: true, docs: true, today: true, week: true });
    assert.equal(at.height, 214);
});

test("a folded group closes up under its heading", () => {
    const at = Side.rows(parts, ["places"], () => false, sizes);
    assert.equal(at.shown.home, false);
    assert.equal(at.y.home, at.heads.places);
    assert.equal(at.heads.recent, 40);
});

test("the open folder keeps its row in a folded group", () => {
    const at = Side.rows(parts, ["places"], id => id === "docs", sizes);
    assert.equal(at.shown.home, false);
    assert.equal(at.shown.docs, true);
    assert.equal(at.y.docs, 32);
});

test("a kept state this Ryofiles does not know folds nothing", () => {
    assert.deepEqual(Side.shut('["recent","places"]'), ["recent", "places"]);
    for (const bad of ["", "{", "7", '{"places":true}', '["attic",4,null]']) assert.deepEqual(Side.shut(bad), []);
    assert.equal(Side.toggled('["recent"]', "places", true), '["recent","places"]');
    assert.equal(Side.toggled('["recent","places"]', "recent", false), '["places"]');
    assert.equal(Side.toggled("{", "devices", true), '["devices"]');
});
