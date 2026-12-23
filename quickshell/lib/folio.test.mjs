// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only
import assert from "node:assert/strict";
import { createRequire } from "node:module";
const folio = createRequire(import.meta.url)("./folio.js");

const roots = [{ path: "/", title: "Computer" }, { path: "/home/ana", title: "Home" }, { path: "/run/media/ana/USB", title: "USB" }];
const names = path => folio.above(path, roots).map(up => up.title).join(">");
assert.equal(names("/home/ana"), "");
assert.equal(names("/home/ana/Pictures/Lisbon"), "Home>Pictures");
assert.equal(names("/home/anabel/x"), "Computer>home>anabel");
assert.equal(names("/run/media/ana/USB/a/b"), "USB>a");
assert.equal(names("/etc"), "Computer");
assert.equal(names("/"), "");
assert.equal(names("trash:///"), "");
assert.equal(folio.above("/home/ana/Pictures/Lisbon", roots)[1].path, "/home/ana/Pictures");
assert.equal(folio.above("/etc/ssh", roots)[1].path, "/etc");

// the line always fills its height, whatever stands in it
for (const [ups, tabs] of [[1, 0], [1, 1], [0, 1], [0, 4], [1, 6]]) {
    const slots = folio.line(ups, tabs, 700, 5);
    assert.equal(slots.length, ups + tabs);
    const last = slots.at(-1);
    assert.ok(Math.abs(last.y + last.height - 700) <= 2, `${ups}+${tabs}: ${last.y + last.height}`);
    slots.forEach((slot, i) => assert.ok(slot.height >= 36 && (!i || slot.y >= slots[i - 1].y + slots[i - 1].height + 3)));
}

// the path beside the tab: whole when it fits, never wider than its room, and
// the open folder is the last to go
const strip = (widths, current, room) => folio.strip(widths, current, room, 16, 44);
const shown = plan => plan.slots.map(slot => slot.step).join();
assert.equal(shown(strip([100, 100, 100], 2, 400)), "0,1,2");
assert.equal(shown(strip([100, 100, 100, 100], 1, 200)), "0,1", "the way back down goes first");
assert.equal(shown(strip([100, 100, 100, 100, 100], 4, 300)), "0,-1,3,4");
assert.deepEqual(strip([100, 100, 100, 100, 100], 4, 300).folded, [1, 2]);
assert.equal(shown(strip([100, 100, 100, 100, 100], 4, 130)), "-1,4");
assert.equal(shown(strip([100, 100, 100], 2, 60)), "-1");
assert.equal(shown(strip([100, 100, 100], 2, 20)), "");
assert.equal(shown(strip([], 0, 300)), "");
for (let room = 0; room < 900; room += 7) for (const current of [0, 3, 7]) {
    const plan = strip([90, 160, 70, 120, 150, 100, 130, 110], current, room);
    const last = plan.slots.at(-1);
    assert.ok(!last || last.x + last.width <= room + 0.5, `room ${room}`);
    if (room > 120) assert.ok(plan.slots.some(slot => slot.step === current), `the open folder shows in ${room}`);
}
// going up changes nothing on the way that is left
assert.deepEqual(strip([90, 90, 90], 1, 400).slots, strip([90, 90, 90], 2, 400).slots);

for (const look of [{ cut: true, corner: 14, slope: 0 }, { cut: false, corner: 16, slope: 20 }])
    for (const bay of [null, { x: 300, width: 340, depth: 46 }])
        for (const path of [folio.sheet({ width: 900, height: 700, tab: 200, lid: 44, bay }, look), folio.foot({ width: 900, height: 700, bay }, look)]) {
            assert.ok(path.startsWith("M") && path.endsWith("Z") && !/NaN|undefined|Infinity/.test(path));
            for (const [, x, y] of path.matchAll(/(-?[\d.]+) (-?[\d.]+)/g)) assert.ok(x >= -1 && x <= 901 && y >= -1 && y <= 701);
        }
// a sheet that grows swells at its sides, and its rim is two whole outlines
const cut = { cut: true, corner: 14, slope: 0 };
const grown = folio.sheet({ width: 300, height: 200, tab: 90, lid: 20, bay: null, bow: 9, footBow: 4 }, cut);
const xs = [...grown.matchAll(/(-?[\d.]+) (-?[\d.]+)/g)].map(m => +m[1]);
assert.ok(Math.max(...xs) > 310 && Math.min(...xs) < -10);
const rim = folio.rim(folio.points({ width: 300, height: 200, tab: 90, lid: 20, bay: null }, cut), cut, 1.6);
assert.equal(rim.match(/M/g).length, 2);
assert.ok(rim.split("Z")[1].match(/[\d.]+/g).every(n => +n >= 1.5));
console.log("folio ok");
