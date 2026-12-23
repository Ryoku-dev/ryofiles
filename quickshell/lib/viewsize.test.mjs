// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const ViewSize = require("./viewsize.js");

const base = {
    rowGap: 4, gap: 8, label: 15, caption: 12,
    labelLine: 20, captionLine: 16,
    detail: 13, menuIcon: 20
};

{
    assert.equal(ViewSize.modes.length, 7);
    assert.equal(ViewSize.modes[6], "maximum");
    for (const [index, mode] of ViewSize.modes.entries()) {
        assert.equal(ViewSize.modeForStep(index + 1), mode);
        assert.equal(ViewSize.indexOf(mode) + 1, index + 1);
    }
    assert.equal(ViewSize.modeForStep(0), "compact");
    assert.equal(ViewSize.modeForStep(2.6), "large");
    assert.equal(ViewSize.modeForStep(8), "maximum");
    assert.equal(ViewSize.indexOf("unknown"), 1);
}

{
    const compact = ViewSize.metrics("compact", base);
    assert.equal(compact.imageSize, 32);
    assert.equal(compact.inset, 5);

    const normal = ViewSize.metrics("normal", base);
    assert.equal(normal.imageSize, 75);

    const maximum = ViewSize.metrics("maximum", base);
    assert.equal(maximum.imageSize, 288);
    assert.equal(maximum.labelSize, 17);
    assert.equal(maximum.captionSize, 15);
    assert.equal(maximum.inset, 13);
    assert.equal(maximum.rowHeight, 324);

    for (const mode of ViewSize.modes) {
        const m = ViewSize.metrics(mode, base);
        assert.equal(m.itemGap, 10);
        assert.ok(m.imageSize > 0);
        assert.ok(m.imageSize <= m.rowHeight);
        assert.ok(m.labelSize >= base.label - 1);
    }

    assert.deepEqual(ViewSize.modes.map(mode => ViewSize.metrics(mode, base).inset),
        [5, 6, 8, 9, 10, 12, 13], "highlight padding grows gradually with the preview");
}

{
    // Step five at 644 px: two tiles 274 wide plus their padding, and three equal gaps.
    const grid = ViewSize.modes.map(mode => ViewSize.gridMetrics(644, mode, base, 55));
    assert.deepEqual(grid.map(g => g.artWidth), [43, 101, 158, 216, 274, 331, 389], "art is wider than high");
    assert.deepEqual(grid.map(g => g.columns), [5, 5, 3, 2, 2, 1, 1]);
    assert.equal(grid[4].tileWidth, 294);
    assert.ok(Math.abs(grid[4].cellWidth - 294 - 56 / 3) < 1e-9);
    for (const count of [0, 1, 2])
        assert.equal(ViewSize.gridMetrics(644, "huge", base, count).cellWidth, 304,
            "a folder or search result with only one row stays compact");
    assert.equal(ViewSize.gridMetrics(644, "huge", base, 3).cellWidth, grid[4].cellWidth,
        "a partial final row follows the same columns");
    assert.equal(ViewSize.gridMetrics(0, "maximum", base, 4).columns, 1);
    // a search says under each name where the file lies
    assert.equal(ViewSize.gridMetrics(644, "large", base, 9, true).cellHeight
        - ViewSize.gridMetrics(644, "large", base, 9).cellHeight, ViewSize.metrics("large", base).captionLine);
    for (const g of grid) assert.ok(g.pictureSize >= g.artWidth, "a picture is asked for at least as wide as it is shown");
}

{
    const pane = 927;
    for (const mode of ViewSize.modes) {
        const list = ViewSize.listMetrics(pane, mode, base);
        const m = ViewSize.metrics(mode, base);
        assert.equal(list.columns, 2, "a normal pane lists two across");
        assert.ok(Math.abs(pane - m.itemGap - list.columns * list.cellWidth) < 0.001);
        assert.equal(list.cellHeight - m.itemGap, list.imageSize + 2 * m.inset,
            "the List highlight has the same padding above, below and beside the preview");
        assert.equal(list.imageSize, Math.max(24, Math.round(m.imageSize / 2)), "a row takes half a tile's picture");
    }

    const narrow = ViewSize.listMetrics(400, "normal", base);
    assert.equal(narrow.columns, 1, "a narrow pane falls back to one column");
    assert.equal(narrow.cellWidth, 400 - 10);
    assert.equal(ViewSize.listMetrics(0, "normal", base).columns, 1);
}

{
    // Cross every wrap point. GridView lays out whole cells between the
    // pane margins, so the prefetch count must agree even on wide screens.
    for (const mode of ViewSize.modes) {
        const m = ViewSize.metrics(mode, base);
        assert.equal(m.gridNameGap, base.gap, "Grid leaves room for the ring between art and name");
        assert.equal(m.gap, base.gap, "List keeps the existing icon-to-name gap");
        const contentHeight = m.imageSize + m.gridNameGap + 2 * m.labelLine;
                assert.ok(m.labelLine / m.labelSize >= base.labelLine / base.label);
        for (let pane = 400; pane <= 1920; pane++) {
            const grid = ViewSize.gridMetrics(pane, mode, base, 100);
            const contentWidth = Math.max(Math.min(Math.round(m.imageSize * 1.35), pane - 2 * m.inset - 20), 7 * m.labelSize);
            const list = ViewSize.listMetrics(pane, mode, base);
            const gap = grid.cellWidth - grid.tileWidth;
            const trailingGap = pane - grid.columns * grid.cellWidth;
            assert.equal(grid.tileWidth, contentWidth + 2 * m.inset);
            assert.equal(grid.nameLines, 2, "all sizes allow two lines");
            assert.ok(gap >= 10, "tile padding and the minimum gap always fit");
            assert.ok(Math.abs(trailingGap - gap) < 1e-9, "both edges match the gaps between tiles");
            assert.equal(Math.floor(pane / grid.cellWidth), grid.columns);
            assert.ok((grid.columns + 1) * (grid.tileWidth + m.itemGap) + m.itemGap > pane,
                "wrap only when another tile would crowd the row");
            assert.equal(grid.cellHeight - contentHeight - 2 * m.inset, 10);
            assert.ok(list.columns >= 1 && list.columns <= 2, "list keeps a sane column count");
            assert.ok(list.cellWidth >= list.imageSize + 2 * m.inset + m.itemGap + m.gap,
                "the List preview and its padding fit inside the row");
        }
    }
    assert.equal(ViewSize.gridMetrics(600, "normal", base, 12).columns, 4,
        "a narrow pane gives up a column instead of clipping the preview");
}

{
    // The saved List count is what the reader chose. An unknown value falls
    // back to the original two across, and a wide pane honours one or three.
    for (const count of [1, 2, 3])
        assert.equal(ViewSize.listColumnCount(count), count);
    for (const saved of [0, 4, undefined, -1])
        assert.equal(ViewSize.listColumnCount(saved), 2);
    assert.equal(ViewSize.listMetrics(927, "normal", base, 1).columns, 1);
    assert.equal(ViewSize.listMetrics(927, "normal", base, 3).columns, 3);
    const three = ViewSize.listMetrics(927, "normal", base, 3);
    assert.equal(three.cellWidth, Math.floor(2 * (927 - 10) / 3) / 2,
        "thirds round down so the last item cannot wrap");
    assert.equal(ViewSize.listMetrics(400, "normal", base, 3).columns, 1,
        "a narrow pane still falls back to one column");
}

{
    // Details takes one step per view size on the same ladder. The preview
    // stays small because it is a table, but it never stands still or jumps
    // two steps, and its type grows with the rest of the app.
    const compact = ViewSize.detailsMetrics("compact", base);
    const normal = ViewSize.detailsMetrics("normal", base);
    const maximum = ViewSize.detailsMetrics("maximum", base);
    assert.deepEqual(compact,
        { iconSize: 28, inset: 5, rowHeight: 48, labelSize: 14, detailSize: 13 });
    assert.equal(normal.iconSize, 39);
    assert.equal(normal.rowHeight, 59);
    assert.equal(maximum.iconSize, 92);
    assert.equal(maximum.rowHeight, 116);
    assert.equal(maximum.labelSize, 17);
    assert.equal(maximum.detailSize, 16);

    let previousIcon = 0;
    let previousDetail = 0;
    for (const mode of ViewSize.modes) {
        const details = ViewSize.detailsMetrics(mode, base);
        assert.ok(details.iconSize > previousIcon, "each size step grows the details preview");
        // 36 is the toolbar field height; a row never sits below the header.
        assert.ok(details.rowHeight >= 36);
        assert.equal(details.rowHeight - 10, details.iconSize + 2 * details.inset);
        assert.equal(details.labelSize, ViewSize.metrics(mode, base).labelSize,
            "Details type follows the shared label ladder");
        assert.ok(details.detailSize >= previousDetail);
        previousIcon = details.iconSize;
        previousDetail = details.detailSize;
    }
}


console.log("ok viewsize");
