// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The outlines of the window: a sheet with a folder tab on top and a bay at
// its foot for the find bar. A round style turns corners on a curve. Lithic
// cuts each square corner once at 45 degrees and leaves a slanted one alone;
// a small shoulder then lets the line run through the cut without a kink.

function clamp(value, low, high) { return Math.max(low, Math.min(high, value)); }

// points: [x, y] or [x, y, corner]. look: { cut, corner, slope }
function outline(points, look) {
    const n = points.length;
    const turns = [];
    for (let i = 0; i < n; i++) {
        const a = points[(i + n - 1) % n], b = points[i], c = points[(i + 1) % n];
        const u = Math.hypot(a[0] - b[0], a[1] - b[1]) || 1;
        const v = Math.hypot(c[0] - b[0], c[1] - b[1]) || 1;
        const r = Math.max(0, Math.min(b[2] === undefined ? look.corner : b[2], u / 2, v / 2));
        const x = (a[0] - b[0]) / u, y = (a[1] - b[1]) / u;
        const z = (c[0] - b[0]) / v, w = (c[1] - b[1]) / v;
        if (!look.cut) turns.push([b[0], b[1], r]);
        else if (Math.abs(x * z + y * w) < 0.2 && r > 0.6)
            turns.push([b[0] + x * r, b[1] + y * r, -1], [b[0] + z * r, b[1] + w * r, -1]);
        else turns.push([b[0], b[1], b[2] === 0 ? 0 : -1]);
    }
    const m = turns.length;
    const at = (x, y) => x.toFixed(2) + " " + y.toFixed(2);
    let d = "";
    for (let i = 0; i < m; i++) {
        const a = turns[(i + m - 1) % m], b = turns[i], c = turns[(i + 1) % m];
        const u = Math.hypot(a[0] - b[0], a[1] - b[1]) || 1;
        const v = Math.hypot(c[0] - b[0], c[1] - b[1]) || 1;
        const r = b[2] < 0 ? Math.min(9, u * 0.21, v * 0.21) : b[2];
        d += (i ? "L" : "M") + at(b[0] + (a[0] - b[0]) / u * r, b[1] + (a[1] - b[1]) / u * r);
        if (r > 0) d += "Q" + at(b[0], b[1]) + " " + at(b[0] + (c[0] - b[0]) / v * r, b[1] + (c[1] - b[1]) / v * r);
    }
    return d + "Z";
}

// The way round the bay, from right to left. bay: { x, width, depth }
function _bay(height, bay, look) {
    const l = bay.x, r = bay.x + bay.width, top = height - bay.depth;
    if (look.cut) {
        const s = Math.min(look.corner, bay.depth / 3);
        return [[r, height, s * 0.7], [r, top, s], [l, top, s], [l, height, s * 0.7]];
    }
    return [[r + look.slope, height], [r, top], [l, top], [l - look.slope, height]];
}

// A whole sheet. shape: { width, height, tab, lid, bay }
function sheet(shape, look) {
    const w = shape.width, h = shape.height, tab = shape.tab, lid = shape.lid;
    const points = [[0, 0]];
    const run = look.cut ? lid : look.slope * 1.75;
    if (tab > 0 && lid > 0 && tab + run < w - look.corner) points.push([tab, 0], [tab + run, lid], [w, lid]);
    else points.push([w, 0]);
    points.push([w, h]);
    if (shape.bay && shape.bay.depth > 2) points.push(..._bay(h, shape.bay, look));
    points.push([0, h]);
    return outline(points, look);
}

// What lies around the foot of that sheet, to lay over the files that scroll
// under the bay. Its inner edge is the sheet's own.
function foot(shape, look) {
    const w = shape.width, h = shape.height;
    const from = h - Math.max(look.corner * 2, (shape.bay ? shape.bay.depth : 0)) - 8;
    const points = [[0, from, 0], [0, h]];
    if (shape.bay && shape.bay.depth > 2) points.push(..._bay(h, shape.bay, look).reverse());
    points.push([w, h], [w, from, 0], [w + 1, from, 0], [w + 1, h + 1, 0], [-1, h + 1, 0], [-1, from, 0]);
    return outline(points, look);
}

// Where each part of the long line on the left stands. The folders above share
// what the tabs leave; a folder too many folds the first ones into one part.
// ups and tabs are counts; returns { hidden, slots: [{ y, height }] }
function line(ups, tabs, height, gap) {
    const least = 72;
    // ponytail: past about 24 tabs the last ones run out of the window
    const tabHeight = tabs ? clamp((height + gap - (ups ? least + gap : 0)) / tabs - gap, 28, ups ? 148 : height) : 0;
    const tabRoom = tabs * (tabHeight + gap);
    const room = Math.max(0, height + gap - tabRoom);
    const fits = Math.max(1, Math.floor(room / (least + gap)));
    const shown = Math.min(ups, fits);
    const each = shown ? room / shown - gap : 0;
    const slots = [];
    let y = 0;
    for (let i = 0; i < shown + tabs; i++) {
        const tall = Math.round(i < shown ? each : tabHeight);
        slots.push({ y: Math.round(y), height: tall });
        y += (i < shown ? each : tabHeight) + gap;
    }
    return { hidden: ups - shown, slots: slots };
}

// The folders above a place, nearest root first: from Home, a mounted disk or
// the top of the system, whichever holds it. roots: [{ path, title }]
function above(path, roots) {
    if (!path || path.charAt(0) !== "/") return [];
    let root = null;
    for (let i = 0; i < roots.length; i++) {
        const base = roots[i].path;
        if (!base || (path !== base && base !== "/" && !path.startsWith(base + "/"))) continue;
        if (!root || base.length > root.path.length) root = roots[i];
    }
    if (!root || path === root.path) return [];
    const out = [root];
    const rest = path.slice(root.path === "/" ? 1 : root.path.length + 1).split("/");
    let at = root.path === "/" ? "" : root.path;
    for (let i = 0; i < rest.length - 1; i++) {
        at += "/" + rest[i];
        out.push({ path: at, title: rest[i] });
    }
    return out;
}

if (typeof module !== "undefined" && module.exports)
    module.exports = { outline: outline, sheet: sheet, foot: foot, line: line, above: above };
