// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";
const Board = createRequire(import.meta.url)("./board.js");

const look = { label: 20, width: 900, inset: 20, gap: 16, tall: 122, tallest: 158, least: 72, top: 18, name: 6, foot: 28, between: 14, head: 30, after: 0,
    line: 36, step: 37, thumb: [32, 24], facts: 350 };
const shapes = [1.22, 1.22, 1.22, 1.5, 0.8, 1.5, 2, 0.8, 1.5, 0.8, 1.5, 1.5, 1.5, 1.5, 0.3, 2.8];

// full rows end at the right edge, none is higher than the most, nothing overlaps
for (const width of [220, 480, 900, 1700, 3000]) {
    const plan = Board.tiles(shapes, { ...look, width });
    assert.equal(plan.cells.length, shapes.length);
    plan.rows.forEach((row, r) => {
        const cells = plan.cells.slice(row.first, row.last + 1);
        const end = cells.at(-1).x + cells.at(-1).w;
        assert.ok(end <= width - look.inset + 0.01, `row ${r} of ${width} ends at ${end}`);
        assert.ok(cells[0].ah <= look.tallest + 0.01);
        if (r < plan.rows.length - 1 && cells[0].ah < look.tallest) assert.ok(Math.abs(end - (width - look.inset)) < 0.01, `row ${r} of ${width} is full`);
        cells.forEach((cell, i) => {
            assert.equal(cell.ah, cells[0].ah);
            assert.ok(cell.aw <= cell.w && cell.w >= Math.min(look.least, cell.ah * look.least / look.tall) - 0.01);
            if (i) assert.ok(Math.abs(cell.x - cells[i - 1].x - cells[i - 1].w - look.gap) < 0.01);
        });
        if (r) assert.ok(row.y > plan.rows[r - 1].y + plan.rows[r - 1].height);
    });
    assert.ok(plan.height >= plan.rows.at(-1).y + plan.rows.at(-1).height);
}
assert.equal(Board.tiles([1.5, 1.5], look).cells[0].ah, look.tall, "two files are not stretched");
assert.equal(Board.tiles([], look).rows.length, 0);

// a long name gets a second line, and its whole row the room for it
const named = Board.tiles(shapes, { ...look, names: shapes.map((_, i) => i === 1 ? 400 : 40) });
assert.deepEqual(named.rows.map(row => named.cells[row.first].nh), named.rows.map((_, i) => i ? 20 : 40));
assert.equal(named.rows[0].height, named.cells[0].ah + look.foot + look.label);
assert.equal(named.rows[1].y, named.rows[0].y + named.rows[0].height + look.between);
assert.equal(Board.shortened("pre-commit.sample", 90, 1, 8), "pre-commit.sample", "one line is cut by the label itself");
assert.equal(Board.shortened("pre-commit.sample", 90, 2, 8), "pre-commit\u200b.sample");
assert.equal(Board.shortened("ryomanager-128.png", 90, 2, 8), "ryomanager-\u200b128.png");
assert.equal(Board.shortened("abcdefghijklmn", 90, 2, 8), "abcdefghijklmn");
assert.equal(Board.shortened("Invoice March.pdf", 110, 2, 8), "Invoice March.pdf", "a space parts it, not the ending");
assert.equal(Board.shortened("2026-08-04 14.11 harbour.png", 90, 3, 8), "2026-08-04 14.11 harbour.png");
const cut = Board.shortened("a very long name of a holiday picture 0412.jpg", 90, 2, 8);
assert.ok(cut.length <= 20 && cut.startsWith("a very l") && cut.endsWith("0412.jpg"), cut);

// days: a group that needs the width has its own rows under its heading
const grouped = Board.tiles(shapes, look, [{ title: "a", count: 3 }, { title: "b", count: 13 }]);
assert.deepEqual(grouped.heads.map(head => head.first), [0, 3]);
assert.equal(grouped.rows[0].last, 2);
assert.equal(grouped.cells[3].y, grouped.heads[1].y + look.head);

// small days share a row, in order, each with its files under its own heading
for (const width of [400, 900, 1800]) {
    const counts = [1, 1, 2, 3, 1, 5, 3], wide = { ...look, width };
    const shared = Board.tiles(shapes, wide, counts.map((count, i) => ({ title: "g" + i, count, wide: 90 })));
    assert.equal(shared.heads.length, counts.length);
    assert.equal(shared.cells.filter(cell => cell).length, shapes.length);
    if (width > 800) assert.ok(shared.rows.length < counts.length, `${width}: ${shared.rows.length} rows for ${counts.length} days`);
    shared.heads.forEach((head, i) => {
        const own = shared.cells.slice(head.first, head.first + counts[i]);
        assert.ok(Math.abs(own[0].x - head.x) < 0.01 && Math.abs(own[0].y - head.y - look.head) < 0.01, "the files start under their heading");
        const next = shared.heads[i + 1];
        if (next && next.y === head.y) assert.ok(next.x >= head.x + 90 && next.x >= own.at(-1).x + own.at(-1).w + look.gap, "headings do not meet");
    });
    shared.cells.forEach(cell => assert.ok(cell.x + cell.w <= width - look.inset + 0.01));
    shared.rows.forEach((row, i) => { if (i) assert.ok(row.first === shared.rows[i - 1].last + 1 && row.y >= shared.rows[i - 1].y + shared.rows[i - 1].height); });
}

// two files to a line on a wide sheet, read across
const pairs = Board.lines(shapes, { ...look, width: 1700, across: 2 });
assert.equal(pairs.rows.length, 8);
assert.ok(pairs.cells[1].y === pairs.cells[0].y && pairs.cells[1].x > pairs.cells[0].x + pairs.cells[0].w && pairs.cells[1].x + pairs.cells[1].w <= 1700 - look.inset + 0.01);
assert.equal(Board.step(pairs, 0, "down"), 2);
assert.equal(Board.step(pairs, 0, "right"), 1);

// list: the art keeps its shape in its small frame
const list = Board.lines(shapes, look);
list.cells.forEach((cell, i) => {
    assert.ok(cell.aw <= 32.01 && cell.ah <= 24.01 && Math.abs(cell.aw / cell.ah - shapes[i]) < 0.01);
    assert.ok(cell.nx + cell.nw + look.facts < cell.w + 1);
});

// what is on screen
const many = Board.lines(Array(1000).fill(1), look);
const seen = Board.span(many.rows, 370, 740);
assert.ok(seen.first >= 8 && seen.first <= 10 && seen.last >= 19 && seen.last <= 21);
assert.deepEqual(Board.span([], 0, 100), { first: 0, last: -1 });
assert.deepEqual(Board.span(many.rows, 1e6, 2e6), { first: 0, last: -1 });

// the arrow keys go to what lies there
const plan = Board.tiles(shapes, look);
assert.equal(Board.step(plan, -1, "down"), 0);
assert.equal(Board.step(plan, 0, "left"), 0);
assert.equal(Board.step(plan, 0, "end"), shapes.length - 1);
for (let i = 0; i < shapes.length; i++) {
    const below = Board.step(plan, i, "down");
    if (plan.cells[i].row === plan.rows.length - 1) assert.equal(below, i);
    else {
        assert.equal(plan.cells[below].row, plan.cells[i].row + 1);
        assert.equal(plan.cells[Board.step(plan, below, "up")].row, plan.cells[i].row);
    }
}
assert.equal(Board.step(many, 0, "pagedown", 370), 10);
assert.equal(Board.step(many, 999, "pagedown", 370), 999);
assert.equal(Board.step(Board.tiles([], look), 0, "down"), -1);

// days and months
const now = new Date(2026, 11, 23, 10);
const at = (...parts) => new Date(...parts).getTime() / 1000;
assert.equal(Board.day(at(2026, 11, 23, 0, 1), now).kind, "today");
assert.equal(Board.day(at(2026, 11, 24, 9), now).kind, "today", "a clock that runs ahead");
assert.equal(Board.day(at(2026, 11, 22, 23, 59), now).kind, "yesterday");
assert.equal(Board.day(at(2026, 11, 20, 9), now).kind, "day");
assert.equal(Board.day(at(2026, 11, 2), now).kind, "month");
assert.equal(Board.day(at(2025, 11, 2), now).kind, "year");
assert.equal(Board.day(0, now).kind, "unknown");
const times = { a: at(2026, 11, 23, 9), b: at(2026, 11, 23, 8), c: at(2026, 10, 4), d: at(2026, 10, 2) };
assert.deepEqual(Board.days(["a", "b", "c", "d"].map(path => ({ path })), file => times[file.path], now).map(group => group.count), [2, 2]);
// the short way over the days is the same as asking about every file
for (const turn of [1, -1]) {
    const dates = Array.from({ length: 3000 }, (_, i) => i % 50 ? now / 1000 - (i * i) % 45000000 : 0).concat(now / 1000 + 90000).sort((a, b) => turn * (a - b));
    const each = [];
    for (const when of dates) { const key = Board.day(when, now).key; if (each.at(-1)?.[0] !== key) each.push([key, 0]); each.at(-1)[1]++; }
    assert.deepEqual(Board.days(dates, when => when, now).map(group => [group.key, group.count]), each);
}

// a picture's own shape, but never a sliver
assert.equal(Board.ratio(0, 0, "dir"), 1.22);
assert.equal(Board.ratio(4000, 100, "image"), 2.8);
assert.equal(Board.ratio(300, 200, "image"), 1.5);

// springs land where they should, the soft one goes past it first
assert.ok(Math.abs(Board.spring(1, 17, Board.seconds(1, 17)) - 1) < 0.01);
assert.ok(Math.abs(Board.spring(0.8, 21, Board.seconds(0.8, 21)) - 1) < 0.01);
assert.ok([...Array(50)].some((_, i) => Board.spring(0.62, 27, i / 100) > 1.01));

// all files in the height there is: few are large, many become whole rows
{
    const look = { width: 700, inset: 14, top: 6, gap: 14, least: 74, tall: 117, tallest: 140, foot: 46, between: 14, head: 40, after: 20, bottom: 0 };
    const few = Board.fitting(Array(3).fill(1.2), look, 360), some = Board.fitting(Array(8).fill(1.2), look, 360);
    assert.ok(few > some, `${few} ${some}`);
    for (const [count, tall] of [[3, few], [8, some]])
        assert.ok(Board.tiles(Array(count).fill(1.2), { ...look, tall, tallest: tall * 1.2 }).height <= 360, `${count} files leave the height`);
    const many = Board.tiles(Array(200).fill(1.2), { ...look, tall: Board.fitting(Array(200).fill(1.2), look, 360), tallest: 999 });
    const whole = many.rows.filter(row => row.y + row.height <= 360);
    assert.ok(whole.length >= 2 && whole[whole.length - 1].y + whole[whole.length - 1].height > 360 * 0.75, "the rows leave a hole");
}
// groups given from outside: each under its heading, on lines too, and one that
// wants its rows to itself shares none
{
    const look = { width: 1000, inset: 20, gap: 16, tall: 120, tallest: 150, least: 120, name: 6, foot: 26, between: 14, head: 30, after: 2,
        label: 18, top: 18, line: 36, step: 37, thumb: [32, 24], facts: 200, across: 2 };
    const groups = [{ title: "A", count: 1, wide: 40, isNew: true }, { title: "B", count: 1, wide: 40 }, { title: "Stays", count: 1, wide: 40, alone: true }];
    const tiles = Board.tiles([1, 1, 1], look, groups);
    assert.equal(tiles.heads[0].y, tiles.heads[1].y);
    assert.ok(tiles.heads[2].y > tiles.heads[1].y);
    assert.equal(tiles.heads[0].isNew, true);
    const list = Board.lines([1, 1, 1, 1], look, [{ title: "A", count: 3 }, { title: "B", count: 1 }]);
    assert.deepEqual(list.heads.map(head => head.first), [0, 3]);
    assert.deepEqual(list.rows.map(row => [row.first, row.last]), [[0, 1], [2, 2], [3, 3]]);
    assert.ok(list.cells[0].y >= list.heads[0].y + look.head && list.heads[1].y > list.cells[2].y);
    assert.equal(Board.lines([1, 1], look).height, look.top + look.step);
}
// A plan made in pieces is the plan made at once: the row a piece leaves
// unfilled waits for the files that fill it, so no tile moves when the rest
// comes.
{
    let seed = 7;
    const rnd = () => (seed = (seed * 1103515245 + 12345) % 2147483648) / 2147483648;
    const many = n => Array.from({ length: n }, () => Math.round((0.5 + rnd() * 2.3) * 100) / 100);
    for (const trial of [[0, 3], [1, 1], [9, 4], [140, 7], [400, 2]]) {
        const [n, each] = trial;
        const ratios = many(n);
        const piece = { ...look, width: 220 + Math.round(rnd() * 1900), tall: 90 + Math.round(rnd() * 80),
            names: many(n).map(r => Math.round(r * 60)), deep: rnd() > 0.5 };
        const cut = { cells: [], rows: [], heads: [], height: 0 };
        let left = 0, fed = 0, y = piece.top;
        while (fed < n) {
            fed = Math.min(n, fed + 1 + Math.floor(rnd() * each));
            const went = Board.onward(cut, ratios.slice(left, fed), piece, y, left, fed === n);
            y = went.y;
            left = went.left;
        }
        cut.height = Math.max(0, y);
        assert.deepEqual(cut, Board.tiles(ratios, piece), `pieces of about ${each} of ${n} at ${piece.width}`);
    }
}

console.log("board ok");
