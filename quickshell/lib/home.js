// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// How large each tile of Home is. What they hold decides, so a large window
// shows more and larger things instead of more empty tile.
var gap = 8;
var head = 52;
var name = 28;
var between = 12;
// a line of the disk: a folder and what it holds
var line = 28;

// The largest folders that all fit, or as many of the least size as do.
function shelf(width, height, count) {
    const least = 104, most = 230, across = side => Math.max(1, Math.floor((width - 36 + between) / (side + between)));
    const tall = side => side * 0.82 + name + between;
    const down = side => Math.max(1, Math.floor((height + between) / tall(side)));
    let side = most;
    while (side > least && across(side) * down(side) < count) side -= 2;
    // more than fit: no smaller than it takes to show as many
    if (across(side) * down(side) < count) for (let k = side; k < most && across(k) * down(k) === across(side) * down(side); k++) side = k;
    // what is over at the end of a row goes to its folders
    const row = Math.min(across(side), Math.max(count, 1));
    const wide = Math.min(most, Math.floor((width - 36 + between) / row) - between);
    if (Math.ceil(count / row) * tall(wide) - between <= height) side = Math.max(side, wide);
    return { side: side, across: across(side), down: down(side), tall: Math.ceil(count / across(side)) * tall(side) - between };
}

// what: { folders, parts, bay }. Each tile is [x, y, width, height].
function tiles(width, height, what) {
    const g = gap;
    if (width >= 700 && height >= 540) {
        const t = Math.round(Math.max(250, Math.min(420, width * 0.25)));
        const foot = 16 + what.bay;
        const all = shelf(width - t - g, height * 0.52 - head - foot, what.folders);
        const kept = Math.round(Math.min(height - g - 314, Math.max(height * 0.34, Math.min(height * 0.52, all.tall + head + foot))));
        const h = height - g - kept, w = Math.round(width * 0.585);
        // the disk names as many parts as leave room for the tile under it
        // and takes the rest with airier lines when nothing old lies there
        const under = what.tidy ? 78 : 170;
        const lines = Math.max(0, Math.min(what.parts, Math.floor((h - g - under - 88) / line)));
        const each = !what.tidy || lines < 2 ? line : Math.min(46, Math.floor((h - g - under - 88) / lines));
        const r = lines > 1 ? (what.tidy ? h - g - under : 88 + lines * line) : 136;
        return { wide: true, left: [0, 0, w, h], disk: [w + g, 0, width - w - g, r], old: [w + g, r + g, width - w - g, h - r - g],
            today: [0, h + g, t, kept], kept: [t + g, h + g, width - t - g, kept], lines: lines > 1 ? lines : 0, line: each, tall: height };
    }
    const two = width >= 500, half = two ? Math.floor((width - g) / 2) : width;
    const y = 300 + g, below = y + (two ? 158 : 2 * 158 + g) + g;
    const kept = Math.max(210, shelf(width, 400, what.folders).tall + head + 16);
    return { wide: false, left: [0, 0, width, 300], disk: [0, y, half, 158], old: [two ? half + g : 0, two ? y : y + 158 + g, half, 158],
        today: [0, below, width, 250], kept: [0, below + 250 + g, width, kept], lines: 0, line: line, tall: below + 250 + g + kept };
}

if (typeof module !== "undefined" && module.exports) module.exports = { shelf, tiles, gap, head, line };
