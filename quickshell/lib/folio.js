// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The outlines of the window: a sheet with a folder tab on top and a bay at
// its foot for the find bar. A round style turns corners on a curve. Lithic
// cuts each square corner once at 45 degrees and leaves a slanted one alone;
// a small shoulder then lets the line run through the cut without a kink.

function clamp(value, low, high) { return Math.max(low, Math.min(high, value)); }

// points: [x, y, corner, bow], the last two when they differ from the look's. A
// bow swells the edge that follows its point. look: { cut, corner, slope }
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
        if (!look.cut) turns.push([b[0], b[1], r, b[3]]);
        else if (Math.abs(x * z + y * w) < 0.2 && r > 0.6)
            turns.push([b[0] + x * r, b[1] + y * r, -1], [b[0] + z * r, b[1] + w * r, -1, b[3]]);
        else turns.push([b[0], b[1], b[2] === 0 ? 0 : -1, b[3]]);
    }
    const m = turns.length;
    const at = (x, y) => x.toFixed(2) + " " + y.toFixed(2);
    const ends = turns.map((b, i) => {
        const a = turns[(i + m - 1) % m], c = turns[(i + 1) % m];
        const u = Math.hypot(a[0] - b[0], a[1] - b[1]) || 1;
        const v = Math.hypot(c[0] - b[0], c[1] - b[1]) || 1;
        const r = b[2] < 0 ? Math.min(9, u * 0.21, v * 0.21) : b[2];
        return [b[0] + (a[0] - b[0]) / u * r, b[1] + (a[1] - b[1]) / u * r, b[0] + (c[0] - b[0]) / v * r, b[1] + (c[1] - b[1]) / v * r, r];
    });
    let d = "M" + at(ends[0][0], ends[0][1]);
    for (let i = 0; i < m; i++) {
        const b = turns[i], e = ends[i], g = ends[(i + 1) % m];
        if (e[4] > 0) d += "Q" + at(b[0], b[1]) + " " + at(e[2], e[3]);
        const l = Math.hypot(g[0] - e[2], g[1] - e[3]) || 1;
        if (b[3]) d += "Q" + at((e[2] + g[0]) / 2 + (g[1] - e[3]) / l * b[3] * 2, (e[3] + g[1]) / 2 - (g[0] - e[2]) / l * b[3] * 2) + " " + at(g[0], g[1]);
        else if (i < m - 1) d += "L" + at(g[0], g[1]);
    }
    return d + "Z";
}

// A plain box.
function corners(w, h) { return [[0, 0], [w, 0], [w, h], [0, h]]; }
function box(w, h, look) { return outline(corners(w, h), look); }

// The way round the bay, from right to left. bay: { x, width, depth }
function _bay(height, bay, look) {
    const l = bay.x, r = bay.x + bay.width, top = height - bay.depth;
    if (look.cut) {
        const s = Math.min(look.corner, bay.depth / 3);
        return [[r, height, s * 0.7], [r, top, s], [l, top, s], [l, height, s * 0.7]];
    }
    return [[r + look.slope, height], [r, top], [l, top], [l - look.slope, height]];
}

// A whole sheet. shape: { width, height, tab, lid, bay, bow, footBow }
function points(shape, look) {
    const w = shape.width, h = shape.height, tab = shape.tab, lid = shape.lid;
    const bay = shape.bay && shape.bay.depth > 2 ? shape.bay : null;
    const points = [[0, 0]];
    const run = look.cut ? lid : look.slope * 1.75;
    if (tab > 0 && lid > 0 && tab + run < w - look.corner) points.push([tab, 0], [tab + run, lid], [w, lid, undefined, shape.bow]);
    else points.push([w, 0, undefined, shape.bow]);
    points.push([w, h, undefined, bay ? 0 : shape.footBow]);
    if (bay) points.push(..._bay(h, bay, look));
    points.push([0, h, undefined, shape.bow]);
    return points;
}
function sheet(shape, look) { return outline(points(shape, look), look); }

// The line round a shape as a face of its own, so that light can lie on it.
function rim(corners, look, thick) {
    const n = corners.length;
    const inner = corners.map((b, i) => {
        const a = corners[(i + n - 1) % n], c = corners[(i + 1) % n];
        const u = Math.hypot(b[0] - a[0], b[1] - a[1]) || 1, v = Math.hypot(c[0] - b[0], c[1] - b[1]) || 1;
        // the way in from both edges, for a path that runs clockwise
        const p = [-(b[1] - a[1]) / u, (b[0] - a[0]) / u], q = [-(c[1] - b[1]) / v, (c[0] - b[0]) / v];
        const k = thick / Math.max(0.3, 1 + p[0] * q[0] + p[1] * q[1]);
        const corner = b[2] === undefined ? look.corner : b[2];
        return [b[0] + (p[0] + q[0]) * k, b[1] + (p[1] + q[1]) * k, Math.max(0, corner - 0.6 * thick), b[3]];
    });
    return outline(corners, look) + outline(inner, look);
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

// Where each part of the long line on the left stands: the folder one up, then
// the other tabs. Together they always fill it. ups is 0 or 1.
function line(ups, tabs, height, gap) {
    // ponytail: past about 24 tabs the last ones run out of the window
    const tabHeight = tabs ? clamp((height + gap - (ups ? 72 + gap : 0)) / tabs - gap, 28, ups ? 148 : height) : 0;
    const slots = [];
    let y = 0;
    for (let i = 0; i < ups + tabs; i++) {
        const tall = i < ups ? Math.max(0, height - tabs * (tabHeight + gap)) : tabHeight;
        slots.push({ y: Math.round(y), height: Math.round(tall) });
        y += tall + gap;
    }
    return slots;
}

// Where the parts of a path stand, one after another; each may lie a little
// under the one before it (lap). When there is no room, first the folders after the open one go,
// then those between the root and the open one fold into one part, then the root
// too, and at last the open one gets shorter.
// widths: one for each folder. returns { slots: [{ step, x, width }], folded }
function strip(widths, current, room, lap, fold) {
    const least = 62;
    const wide = list => list.reduce((sum, step) => sum + (step < 0 ? fold : widths[step]) - lap, lap);
    let last = widths.length - 1;
    const all = (from, to) => { const list = []; for (let i = from; i <= to; i++) list.push(i); return list; };
    let list = all(0, last);
    while (last > current && wide(list) > room) list = all(0, --last);
    const folded = [];
    if (wide(list) > room) {
        // the ones closest to the open folder stay the longest
        for (let from = 2; from <= current; from++) {
            list = [0, -1].concat(all(from, last));
            if (wide(list) <= room) break;
        }
        if (wide(list) > room) list = current > 0 ? [-1, current] : [0];
        for (let i = 0; i < widths.length; i++) if (list.indexOf(i) < 0) folded.push(i);
    }
    const over = Math.max(0, wide(list) - room);
    const slots = [];
    let x = 0;
    for (const step of list) {
        const width = step < 0 ? fold : step === current ? Math.max(least, widths[step] - over) : widths[step];
        slots.push({ step: step, x: x, width: width });
        x += width - lap;
    }
    // not even that fits: one part holds them all
    if (slots.length && slots[slots.length - 1].x + slots[slots.length - 1].width > room + 0.5)
        return { slots: room >= fold ? [{ step: -1, x: 0, width: fold }] : [], folded: all(0, widths.length - 1) };
    return { slots: slots, folded: folded };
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
    module.exports = { outline: outline, corners: corners, box: box, points: points, sheet: sheet, rim: rim, foot: foot, line: line, strip: strip, above: above };
