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

const mixed = [{ id: "places", rows: ["home", "docs"] }, { id: "devices", rows: ["drive:a", "drive:b"] }];
const varied = { row: id => (id.startsWith("drive:") ? 42 : 34), head: 30, gap: 2, apart: 8 };

test("rows of different heights leave their room to each other", () => {
    const at = Side.rows(mixed, [], () => false, varied);
    assert.deepEqual(at.heads, { places: 0, devices: 112 });
    assert.deepEqual(at.y, { home: 32, docs: 68, "drive:a": 144, "drive:b": 188 });
    assert.equal(at.height, 230, "the tall rows add their 8 each");
    assert.equal(Side.rows(mixed, [], () => false, { ...varied, row: 34 }).height, 214, "one height for all");
    const order = ["home", "docs", "drive:a", "drive:b"];
    for (let i = 1; i < order.length; i++) {
        const before = order[i - 1], high = before.startsWith("drive:") ? 42 : 34;
        assert.ok(at.y[order[i]] >= at.y[before] + high, order[i] + " stands clear of " + before);
    }
});

test("a folded group of tall rows closes up", () => {
    const at = Side.rows(mixed, ["devices"], () => false, varied);
    assert.equal(at.shown["drive:a"], false);
    assert.equal(at.y["drive:a"], at.heads.devices);
    assert.equal(at.height, 142, "no room is kept for rows that are away");
    const open = Side.rows(mixed, ["devices"], id => id === "drive:b", varied);
    assert.equal(open.y["drive:b"], 144, "the one that stays stands under its heading");
    assert.equal(open.height, 186, "and keeps its own height");
});

test("a kept state this Ryofiles does not know folds nothing", () => {
    assert.deepEqual(Side.shut('["recent","places"]'), ["recent", "places"]);
    for (const bad of ["", "{", "7", '{"places":true}', '["attic",4,null]']) assert.deepEqual(Side.shut(bad), []);
    assert.equal(Side.toggled('["recent"]', "places", true), '["recent","places"]');
    assert.equal(Side.toggled('["recent","places"]', "recent", false), '["places"]');
    assert.equal(Side.toggled("{", "devices", true), '["devices"]');
});

test("a stick is the same one mounted or not, and another one under its name is not", () => {
    const stick = { device: "/dev/sdb1", id: "A/one", name: "USB", label: "USB", size: "8G", path: "/run/media/x/USB", mounted: true };
    const same = (a, b) => Side.sameDrive(Side.driveRow({ ...stick, ...a }), Side.driveRow({ ...stick, ...b }));
    assert.ok(same({}, { path: "", mounted: false, name: "8G" }));
    assert.ok(!same({}, { id: "B/two" }));
    assert.ok(!same({}, { device: "/dev/sdc1" }));
    assert.ok(!same({}, { id: "" }));
    assert.ok(same({ id: "" }, { id: "", mounted: false, path: "" }));
    assert.ok(!same({ id: "" }, { id: "", size: "16G" }));
    assert.ok(Side.sameDrive("/mnt", "/mnt") && !Side.sameDrive("/mnt", Side.driveRow(stick)));
});
