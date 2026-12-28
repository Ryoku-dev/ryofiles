// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";
const Home = createRequire(import.meta.url)("./home.js");

const names = ["left", "disk", "old", "today", "kept"];
for (const [width, height] of [[300, 500], [560, 700], [700, 540], [830, 1080], [1000, 620], [1780, 1130], [2400, 1400]])
    for (const folders of [0, 1, 3, 7, 12, 24]) for (const parts of [0, 1, 4]) {
        const label = `${width}x${height}, ${folders} folders, ${parts} parts`;
        const plan = Home.tiles(width, height, { folders, parts, bay: 46 });
        const at = names.map(name => plan[name]);
        at.forEach(([x, y, w, h], i) => {
            assert.ok(x >= 0 && y >= 0 && w >= 200 && h >= 130 && x + w <= width + 0.5 && y + h <= plan.tall + 0.5, `${names[i]} of ${label}: ${at[i]}`);
            at.forEach(([a, b, c, d], k) => {
                if (k > i) assert.ok(x + w <= a || a + c <= x || y + h <= b || b + d <= y, `${names[i]} and ${names[k]} of ${label} overlap`);
            });
        });
        // the tiles and the gaps between them are all there is
        if (plan.wide) {
            const area = at.reduce((sum, [, , w, h]) => sum + w * h, 0);
            assert.ok(area > (width - Home.gap) * (height - 2 * Home.gap) * 0.985, `${label} leaves a hole`);
            assert.ok(plan.old[3] >= 160, `${label}: ${plan.old[3]}`);
            // nothing old: two lines of words, and the disk has the rest
            const tidy = Home.tiles(width, height, { folders, parts, bay: 46, tidy: true });
            assert.equal(tidy.disk[3] + tidy.old[3], plan.disk[3] + plan.old[3]);
            // no such folder: no word about it, and the disk has all of it
            const none = Home.tiles(width, height, { folders, parts, bay: 46, tidy: true, none: true });
            assert.equal(none.old[2], 0);
            assert.equal(none.disk[3], none.left[3], label);
            if (none.lines) assert.ok(88 + none.lines * none.line <= none.disk[3], label);
            if (tidy.lines) assert.ok(tidy.old[3] === 78 && 88 + tidy.lines * tidy.line <= tidy.disk[3], label);
        }
        // a small window has the folders right under what was open last
        else {
            assert.ok(plan.kept[1] < plan.disk[1] && plan.kept[1] < plan.today[1], label);
            const tidy = Home.tiles(width, height, { folders, parts, bay: 46, tidy: true });
            assert.ok(tidy.old[2] === 0 && tidy.disk[2] === width && tidy.disk[1] + tidy.disk[3] + Home.gap === tidy.today[1], label);
            assert.equal(tidy.today[1] + tidy.today[3], tidy.tall);
        }
        const shelf = plan.shelf;
        assert.ok(Math.min(shelf.down, Math.ceil(folders / shelf.across)) * (shelf.side * 0.82 + 40) - 12 <= plan.kept[3] - Home.head - 16 + 0.5, `${label}: the folders leave their tile`);
        if (!plan.wide) assert.ok(shelf.across * shelf.down >= folders, label);
        assert.ok(shelf.across * shelf.side + (shelf.across - 1) * 12 <= plan.kept[2] - 35);
    }
// few folders are drawn large, and many still find a place
assert.ok(Home.shelf(1300, 400, 6).side > 180);
{ const many = Home.shelf(1300, 400, 24); assert.ok(many.across * many.down >= 24); }

// what the last folder shows is never blown up
{
    const big = n => ({ path: "/big" + n, kind: "image", width: 4000, height: 3000 });
    const logo = n => ({ path: "/logo" + n, kind: "image", width: 96, height: 60 });
    const text = { path: "/text", kind: "text", width: 0, height: 0 };
    const paths = list => list.map(item => item.path).join();
    assert.equal(paths(Home.hung([logo(1), big(1), logo(2), big(2), text], 600, 300, 1.33)), "/big1,/big2,/text");
    assert.equal(paths(Home.hung([logo(1), big(1)], 600, 300, 1.33)), "/big1");
    assert.equal(paths(Home.hung([logo(1), logo(2), logo(3)], 600, 300, 1.33)), "");
    assert.equal(paths(Home.hung([], 600, 300, 1.33)), "");
    // asked for at least as large as it is drawn, and not the whole original
    for (const item of Home.hung([big(1), big(2), big(3)], 600, 300, 1.33)) assert.ok(item.size >= 400 && item.size < 4000, item.size);
}

// kept searches stand after the folders, and two of them always show
{
    const fit = Home.fit;
    assert.deepEqual(fit(5, 0, 12), { folders: 5, searches: 0 });
    assert.deepEqual(fit(5, 3, 12), { folders: 5, searches: 3 });
    assert.deepEqual(fit(5, 9, 12), { folders: 5, searches: 7 });
    assert.deepEqual(fit(12, 4, 12), { folders: 10, searches: 2 });
    assert.deepEqual(fit(30, 1, 12), { folders: 11, searches: 1 });
    assert.deepEqual(fit(0, 40, 6), { folders: 0, searches: 6 });
    assert.deepEqual(fit(3, 2, 1), { folders: 0, searches: 2 });
    for (let folders = 0; folders < 30; folders += 3) for (let searches = 0; searches < 20; searches += 2) for (let room = 1; room < 30; room += 2) {
        const got = fit(folders, searches, room);
        assert.ok(got.searches >= Math.min(2, searches) && got.searches <= searches && got.folders <= folders, `${folders} ${searches} ${room}`);
        // as many as fit, and no more
        if (room >= 2) assert.ok(got.folders + got.searches <= room && got.folders + got.searches === Math.min(room, folders + searches), `${folders} ${searches} ${room}`);
    }
}
