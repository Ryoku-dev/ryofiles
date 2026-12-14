// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Pure prefetch window math. QML owns the view geometry and sends the
// requests; this module only turns a scroll position into a clamped range of
// model indices, so the window can be tested without a running shell.

var eligibleKinds = { image: true, video: true, document: true };

function eligible(kind) {
    return eligibleKinds[kind] === true;
}

// 1 while the content moves down, -1 while it moves up. A still frame keeps
// the last direction so the leading side does not collapse.
function direction(previousY, currentY, fallback) {
    if (currentY > previousY) return 1;
    if (currentY < previousY) return -1;
    return fallback < 0 ? -1 : 1;
}

// rowWindow returns the rows to warm for one viewport. The visible rows are
// always included; the leading side gets aheadScreens of margin and the
// trailing side behindScreens. Everything is clamped to the model, and the
// start and end are item indices so a partial last row is covered.
//
// contentY already includes the view's top margin: a view at rest reports
// -topMargin, so no separate margin is subtracted here.
function rowWindow(input) {
    var count = Math.max(0, Math.floor(input.count || 0));
    var columns = Math.max(1, Math.floor(input.columns || 1));
    var cellHeight = Math.max(1, input.cellHeight || 1);
    var contentY = input.contentY || 0;
    var viewHeight = Math.max(0, input.viewHeight || 0);
    var aheadScreens = input.aheadScreens == null ? 3 : Math.max(0, input.aheadScreens);
    var behindScreens = input.behindScreens == null ? 1 : Math.max(0, input.behindScreens);
    var dir = input.direction < 0 ? -1 : 1;

    if (count === 0) {
        return {
            firstRow: 0, lastRow: -1, firstVisible: 0, lastVisible: -1,
            start: 0, end: -1
        };
    }

    var rowCount = Math.ceil(count / columns);
    var firstVisible = Math.floor(contentY / cellHeight);
    firstVisible = Math.max(0, Math.min(rowCount - 1, firstVisible));
    // A row whose top is exactly at the bottom edge is not visible, so the
    // last visible row is one less than the boundary.
    var lastVisible = Math.ceil((contentY + viewHeight) / cellHeight) - 1;
    lastVisible = Math.max(firstVisible, Math.min(rowCount - 1, lastVisible));

    var screenRows = Math.max(1, Math.ceil(viewHeight / cellHeight));
    var ahead = Math.ceil(aheadScreens * screenRows);
    var behind = Math.ceil(behindScreens * screenRows);

    var firstRow, lastRow;
    if (dir >= 0) {
        firstRow = firstVisible - behind;
        lastRow = lastVisible + ahead;
    } else {
        firstRow = firstVisible - ahead;
        lastRow = lastVisible + behind;
    }
    firstRow = Math.max(0, firstRow);
    lastRow = Math.min(rowCount - 1, lastRow);

    return {
        firstRow: firstRow,
        lastRow: lastRow,
        firstVisible: firstVisible,
        lastVisible: lastVisible,
        start: firstRow * columns,
        end: Math.min(count - 1, (lastRow + 1) * columns - 1)
    };
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = {
        eligible: eligible,
        direction: direction,
        rowWindow: rowWindow
    };
}
