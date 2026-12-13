// Pure view sizing. QML owns the token-derived base; this module owns one
// shared icon ladder for every view and the column counts that fit each pane.
var modes = ["compact", "normal", "large", "xlarge", "huge", "jumbo", "maximum"];
var icons = [32, 75, 117, 160, 203, 245, 288];
var columns = [9, 8, 7, 6, 5, 4, 3];

function next(mode) {
    return modes[(indexOf(mode) + 1) % modes.length];
}

function indexOf(mode) {
    var at = modes.indexOf(mode);
    return at < 0 ? 1 : at;
}

function metrics(mode, base) {
    var index = indexOf(mode);
    // One icon size drives both the list row and the grid preview.
    var icon = icons[index];
    var labelLine = base.labelLine + index;
    var captionLine = base.captionLine + Math.floor(index / 2);
    // Keep content a small fixed inset from its border at every size.
    var inset = base.padding;
    var rowHeight = icon + inset * 2;
    return {
        rowHeight: rowHeight,
        columns: columns[index],
        imageSize: icon,
        padding: base.padding,
        gap: base.gap,
        inset: inset,
        labelSize: base.label + index,
        captionSize: base.caption + Math.floor(index / 2),
        labelLine: labelLine,
        captionLine: captionLine
    };
}

// A cell must hold the shared icon plus its inset on both sides. Give up a
// column rather than let a preview spill into its neighbour; the icon ladder
// stays intact either way.
function fittedColumns(width, wanted, minimumCell, gap) {
    var usable = Math.max(1, width - gap);
    return Math.max(1, Math.min(wanted, Math.floor(usable / minimumCell)));
}

function gridMetrics(width, mode, base) {
    var m = metrics(mode, base);
    var minimumCell = m.imageSize + base.padding * 2;
    var columns = fittedColumns(width, m.columns, minimumCell, base.gap);
    var cellWidth = Math.max(1, (width - base.gap) / columns);
    return {
        columns: columns,
        cellWidth: cellWidth,
        cellHeight: cellWidth + base.gap + m.labelLine + m.captionLine
    };
}

// Older installs and unknown preferences use the original two-across layout.
function listColumnCount(value) {
    return value === 1 || value === 3 ? value : 2;
}

// Details is a table: its preview stays a quarter of the shared ladder above a
// menu-icon base, and its row keeps one small fixed gap around that preview.
// It still takes exactly one step per mode and its type climbs the same label
// ladder, so the size button changes every view in the same order.
function detailsMetrics(mode, base) {
    var index = indexOf(mode);
    var iconSize = Math.round(icons[index] / 4) + base.menuIcon;
    return {
        iconSize: iconSize,
        rowHeight: iconSize + base.detailGap,
        labelSize: base.label + index,
        detailSize: base.detail + Math.floor(index / 2)
    };
}

function listMetrics(width, mode, base, preferred) {
    var m = metrics(mode, base);
    var usable = Math.max(1, width - base.gap);
    // Reserve five em for the name even at
    // large preview sizes. Fitting the pane never changes the saved choice.
    var nameRoom = 5 * m.labelSize;
    var minimumCell = Math.max(200, m.imageSize + 2 * (m.inset + (base.treeInset || 0))
        + m.gap + nameRoom);
    var columns = fittedColumns(width, listColumnCount(preferred), minimumCell, base.gap);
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
        modes: modes, next: next, metrics: metrics, gridMetrics: gridMetrics,
        listMetrics: listMetrics, listColumnCount: listColumnCount,
        detailsMetrics: detailsMetrics
    };
}
