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
            if (tidy.lines) assert.ok(tidy.old[3] === 78 && 88 + tidy.lines * tidy.line <= tidy.disk[3], label);
        }
        const shelf = Home.shelf(plan.kept[2], plan.kept[3] - 114, folders);
        assert.ok(shelf.across * shelf.side + (shelf.across - 1) * 12 <= plan.kept[2] - 35);
    }
// few folders are drawn large, and many still find a place
assert.ok(Home.shelf(1300, 400, 6).side > 180);
{ const many = Home.shelf(1300, 400, 24); assert.ok(many.across * many.down >= 24); }
