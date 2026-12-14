// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Pure view sizing. QML owns the token-derived base; this module owns one
// shared icon ladder for every view and the column counts that fit each pane.
var modes = ["compact", "normal", "large", "xlarge", "huge", "jumbo", "maximum"];
var icons = [32, 75, 117, 160, 203, 245, 288];
var gridNameLines = 3;

function indexOf(mode) {
    var at = modes.indexOf(mode);
    return at < 0 ? 1 : at;
}

// The slider and the menu both show one-based steps. Stop at either end.
function modeForStep(step) {
    return modes[Math.max(1, Math.min(modes.length, Math.round(step))) - 1];
}

// Keep a little breathing room for small text, then add a pixel per 32 px
// of preview. Extra space from a wide column stays outside the highlight.
function itemInset(icon, base) {
    return base.rowGap + Math.round(icon / 32);
}

// Leave a usable strip for starting a selection box at every size.
// The space inside a highlight and the icon-to-name gap stay independent.
function itemGap(base) {
    return Math.max(10, base.rowGap);
}

function metrics(mode, base) {
    var index = indexOf(mode);
    // One icon size drives both the list row and the grid preview.
    var icon = icons[index];
    // Preserve the type token's leading as multiline grid labels grow.
    var labelSize = base.label + index;
    var labelLine = Math.ceil(base.labelLine * labelSize / base.label);
    var captionLine = base.captionLine + Math.floor(index / 2);
    var inset = itemInset(icon, base);
    var spacing = itemGap(base);
    return {
        rowHeight: icon + inset * 2 + spacing,
        itemGap: spacing,
        imageSize: icon,
        gap: base.gap,
        gridNameGap: base.rowGap / 2,
        inset: inset,
        labelSize: labelSize,
        captionSize: base.caption + Math.floor(index / 2),
        labelLine: labelLine,
        captionLine: captionLine
    };
}

// Count whole cells between the two pane margins. Keep one column while
// the view is starting up and has no width yet.
function fittedColumns(width, minimumCell, gap) {
    var usable = Math.max(1, width - gap);
    return Math.max(1, Math.floor(usable / minimumCell));
}

function gridMetrics(width, mode, base, itemCount) {
    var m = metrics(mode, base);
    // Small previews still need a readable measure for filenames.
    var tileWidth = Math.max(m.imageSize, 7 * m.labelSize) + 2 * m.inset;
    var minimumGap = m.itemGap;
    var columns = fittedColumns(width, tileWidth + minimumGap, minimumGap);
    // Dolphin's Icons layout keeps a single row compact. With more rows,
    // N tiles share N + 1 gaps, including the two edges. Each GridView
    // cell owns its leading gap and the last gap remains after the row.
    var gap = itemCount > columns
        ? Math.max(minimumGap, (width - columns * tileWidth) / (columns + 1))
        : minimumGap;
    return {
        columns: columns,
        tileWidth: tileWidth,
        cellWidth: tileWidth + gap,
        nameLines: gridNameLines,
        cellHeight: m.rowHeight + m.gridNameGap + gridNameLines * m.labelLine + m.captionLine,
        imageSize: m.imageSize
    };
}

// Older installs and unknown preferences use the original two-across layout.
function listColumnCount(value) {
    return value === 1 || value === 3 ? value : 2;
}

// Details uses the smaller table preview when computing the same inset.
function detailsMetrics(mode, base) {
    var index = indexOf(mode);
    var iconSize = Math.round(icons[index] / 4) + base.menuIcon;
    var inset = itemInset(iconSize, base);
    return {
        iconSize: iconSize,
        inset: inset,
        rowHeight: iconSize + inset * 2 + itemGap(base),
        labelSize: base.label + index,
        detailSize: base.detail + Math.floor(index / 2)
    };
}

function listMetrics(width, mode, base, preferred) {
    var m = metrics(mode, base);
    var usable = Math.max(1, width - m.itemGap);
    // Reserve five em for the name even at
    // large preview sizes. Fitting the pane never changes the saved choice.
    var nameRoom = 5 * m.labelSize;
    var minimumCell = Math.max(200, m.imageSize + 2 * m.inset + m.itemGap
        + m.gap + nameRoom);
    var columns = Math.min(listColumnCount(preferred), fittedColumns(width, minimumCell, m.itemGap));
    return {
        columns: columns,
        // Keep half pixels for pairs. Round thirds down so the last item
        // cannot wrap to a new row because of a fractional pixel.
        cellWidth: Math.floor(2 * usable / columns) / 2,
        cellHeight: m.rowHeight,
        imageSize: m.imageSize
    };
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = {
        modes: modes, indexOf: indexOf, modeForStep: modeForStep,
        metrics: metrics, gridMetrics: gridMetrics,
        listMetrics: listMetrics, listColumnCount: listColumnCount,
        detailsMetrics: detailsMetrics
    };
}
