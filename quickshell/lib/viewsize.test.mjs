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
