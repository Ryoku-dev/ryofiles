import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const ViewSize = require("./viewsize.js");

const base = {
    padding: 10, gap: 8, label: 15, caption: 12,
    labelLine: 20, captionLine: 16,
    detail: 13, menuIcon: 20, detailGap: 13
};

{
    assert.equal(ViewSize.modes.length, 7);
    assert.equal(ViewSize.modes[6], "maximum");
    assert.equal(ViewSize.next("compact"), "normal");
    assert.equal(ViewSize.next("large"), "xlarge");
    assert.equal(ViewSize.next("xlarge"), "huge");
    assert.equal(ViewSize.next("huge"), "jumbo");
    assert.equal(ViewSize.next("jumbo"), "maximum");
    assert.equal(ViewSize.next("maximum"), "compact");
}

{
    const compact = ViewSize.metrics("compact", base);
    assert.equal(compact.columns, 9);
    assert.equal(compact.imageSize, 32);
    assert.equal(compact.inset, 10);

    const normal = ViewSize.metrics("normal", base);
    assert.equal(normal.columns, 8);
    assert.equal(normal.imageSize, 75);

    const maximum = ViewSize.metrics("maximum", base);
    assert.equal(maximum.columns, 3);
    assert.equal(maximum.imageSize, 288);
    assert.equal(maximum.labelSize, 21);
    assert.equal(maximum.captionSize, 15);
    assert.equal(maximum.rowHeight, 308);

    for (const mode of ViewSize.modes) {
        const m = ViewSize.metrics(mode, base);
        assert.ok(m.imageSize > 0);
        assert.ok(m.imageSize <= m.rowHeight);
        assert.ok(m.columns >= 3);
        assert.ok(m.labelSize >= base.label);
    }

    const counts = ViewSize.modes.map(mode => ViewSize.metrics(mode, base).columns);
    for (let i = 1; i < counts.length; i++)
        assert.ok(counts[i] < counts[i - 1], "each size step adds a column of room");
}

{
    const pane = 927;
    const small = ViewSize.gridMetrics(pane, "compact", base);
    const large = ViewSize.gridMetrics(pane, "maximum", base);
    assert.equal(small.columns, 9);
    assert.equal(large.columns, 2);
    assert.ok(Math.abs(pane - base.gap - large.columns * large.cellWidth) < 0.001);
    assert.equal(ViewSize.metrics("compact", base).imageSize, 32);
    assert.equal(ViewSize.metrics("maximum", base).imageSize, 288);
    for (const mode of ViewSize.modes) {
        const list = ViewSize.listMetrics(pane, mode, base);
        assert.equal(list.imageSize, ViewSize.metrics(mode, base).imageSize, "both views use one icon size");
    }
}

{
    const pane = 927;
    for (const mode of ViewSize.modes) {
        const list = ViewSize.listMetrics(pane, mode, base);
        const m = ViewSize.metrics(mode, base);
        assert.equal(list.columns, 2, "a normal pane lists two across");
        assert.ok(Math.abs(pane - base.gap - list.columns * list.cellWidth) < 0.001);
        assert.equal(list.cellHeight, m.rowHeight, "a row is its icon plus the inset");
        assert.equal(list.imageSize, m.imageSize);
    }
    const maximum = ViewSize.listMetrics(pane, "maximum", base);
    const grid = ViewSize.gridMetrics(pane, "maximum", base);
    assert.ok(grid.cellWidth >= ViewSize.metrics("maximum", base).imageSize + base.padding * 2,
        "the largest tile still fits its preview and inset");
    assert.ok(maximum.cellWidth >= ViewSize.metrics("maximum", base).imageSize + base.padding * 2,
        "the largest row still fits its icon and inset");

    const narrow = ViewSize.listMetrics(400, "normal", base);
    assert.equal(narrow.columns, 1, "a narrow pane falls back to one column");
    assert.equal(narrow.cellWidth, 400 - base.gap);
    assert.equal(ViewSize.listMetrics(0, "normal", base).columns, 1);
}

{
    // A preview must never be wider than the wash around its own cell.
    for (const pane of [400, 600, 927, 1200]) {
        for (const mode of ViewSize.modes) {
            const m = ViewSize.metrics(mode, base);
            const grid = ViewSize.gridMetrics(pane, mode, base);
            const list = ViewSize.listMetrics(pane, mode, base);
            assert.ok(grid.columns >= 1 && grid.columns <= m.columns, "grid keeps a sane column count");
            assert.ok(grid.cellWidth + 0.001 >= m.imageSize + base.padding * 2,
                "grid cell fits the icon and both insets");
            assert.ok(list.columns >= 1 && list.columns <= 2, "list keeps a sane column count");
            if (list.columns === 2)
                assert.ok(list.cellWidth + 0.001 >= m.imageSize + base.padding * 2,
                    "a two-across row fits its icon and both insets");
            assert.equal(list.imageSize, m.imageSize, "both views keep one icon size");
        }
    }
    assert.equal(ViewSize.gridMetrics(600, "normal", base).columns, 6,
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
    assert.equal(three.cellWidth, Math.floor(2 * (927 - base.gap) / 3) / 2,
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
        { iconSize: 28, rowHeight: 41, labelSize: 15, detailSize: 13 });
    assert.equal(normal.iconSize, 39);
    assert.equal(normal.rowHeight, 52);
    assert.equal(maximum.iconSize, 92);
    assert.equal(maximum.rowHeight, 105);
    assert.equal(maximum.labelSize, 21);
    assert.equal(maximum.detailSize, 16);

    let previousIcon = 0;
    let previousDetail = 0;
    for (const mode of ViewSize.modes) {
        const details = ViewSize.detailsMetrics(mode, base);
        assert.ok(details.iconSize > previousIcon, "each size step grows the details preview");
        // 36 is the toolbar field height; a row never sits below the header.
        assert.ok(details.rowHeight >= 36);
        assert.equal(details.rowHeight, details.iconSize + base.detailGap);
        assert.equal(details.labelSize, ViewSize.metrics(mode, base).labelSize,
            "Details type follows the shared label ladder");
        assert.ok(details.detailSize >= previousDetail);
        previousIcon = details.iconSize;
        previousDetail = details.detailSize;
    }
}


console.log("ok viewsize");
