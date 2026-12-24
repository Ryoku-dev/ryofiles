// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The map of what fills a folder: every thing in it as a field, as large as
// its share. No Qt here, so the rules can be tested with Node.

// What has a colour of its own, in the order Home gives them theirs.
var groups = ["media", "image", "archive", "document", "other"];
function groupOf(part) {
    const kind = part.kind === "dir" ? part.most : part.kind;
    return kind === "text" ? "document" : kind === "video" || kind === "audio" ? "media" : groups.indexOf(kind) >= 0 ? kind : "other";
}

function _worst(row, sum, side) {
    const deep = sum / side;
    let worst = 1;
    for (const area of row) { const long = area / deep; worst = Math.max(worst, long / deep, deep / long); }
    return worst;
}
// Rectangles for these sizes, the largest first, as square as they can be
// (Bruls, Huizing and van Wijk). They fill the room from its upper left.
function squares(sizes, x, y, w, h) {
    const total = sizes.reduce((sum, size) => sum + size, 0), out = [];
    if (total <= 0 || w <= 0 || h <= 0) return out;
    const areas = sizes.map(size => size / total * w * h);
    let at = 0;
    while (at < areas.length) {
        const side = Math.min(w, h), row = [areas[at]];
        let sum = areas[at++], worst = _worst(row, sum, side);
        while (at < areas.length) {
            const next = _worst(row.concat([areas[at]]), sum + areas[at], side);
            if (next > worst) break;
            worst = next;
            row.push(areas[at]);
            sum += areas[at++];
        }
        const deep = sum / side;
        let along = 0;
        for (const area of row) {
            const long = area / deep;
            out.push(w >= h ? { x: x, y: y + along, w: deep, h: long } : { x: x + along, y: y, w: long, h: deep });
            along += long;
        }
        if (w >= h) { x += deep; w -= deep; } else { y += deep; h -= deep; }
    }
    return out;
}

// What would be too small to see or to press is one field together, and left out
// when even that is too small. count and size are all there is, told or not.
function _fields(parts, count, size, w, h, least) {
    const room = w * h, kept = [];
    let sum = 0;
    for (const part of parts) {
        if (part.size <= 0 || part.size / size * room < least) break;
        kept.push(part);
        sum += part.size;
    }
    const left = count - kept.length;
    if (left > 0 && (size - sum) / size * room >= least) kept.push({ name: "", kind: "", size: size - sum, files: 0, count: 0, rest: left });
    return kept;
}

var gap = 3, header = 23;
// Flat, in the order they are drawn: a field, then what is in it. told: what
// the backend said of the folder. x and y are those of the map.
function plan(told, w, h) {
    const out = [];
    if (!told || told.size <= 0 || w < 20 || h < 20) return out;
    const fields = _fields(told.parts, told.count, told.size, w, h, 420);
    squares(fields.map(field => field.size), 0, 0, w + gap, h + gap).forEach((at, i) => {
        const field = fields[i], cell = _cell(field, at, i, true);
        out.push(cell);
        cell.open = !!field.parts && cell.w > 74 && cell.h > 58;
        if (!cell.open) return;
        const inner = _fields(field.parts, field.count, field.size, cell.w - 6, cell.h - header - 3, 130);
        squares(inner.map(part => part.size), cell.x + 3, cell.y + header, cell.w - 6 + 2, cell.h - header - 3 + 2).forEach((within, n) => {
            const small = _cell(inner[n], within, i, false);
            // the others of a folder are what the folder is
            if (small.rest) small.group = cell.group;
            if (small.w > 2 && small.h > 2) out.push(small);
        });
    });
    return out;
}
function _cell(part, at, index, top) {
    const space = top ? gap : 2;
    return { name: part.name, kind: part.kind, size: part.size, files: part.files, rest: part.rest || 0, group: part.rest ? "other" : groupOf(part),
        index: index, top: top, open: false, x: at.x, y: at.y, w: Math.max(1, at.w - space), h: Math.max(1, at.h - space) };
}

// the field under a point
function at(cells, x, y) {
    for (const cell of cells) if (cell.top && x >= cell.x && y >= cell.y && x < cell.x + cell.w + gap && y < cell.y + cell.h + gap) return cell;
    return null;
}

// What is known of a folder before it was measured: the parts its parent told.
function inside(told, name) {
    const part = told ? told.parts.find(part => part.name === name) : null;
    return !part || part.kind !== "dir" ? null
        : { path: (told.path === "/" ? "" : told.path) + "/" + name, size: part.size, files: part.files, folders: 0, unread: 0, apart: 0,
            count: part.count, parts: part.parts, largest: [], early: true };
}

// What the folders are for that nobody made by hand: those in a home, and those
// at the top of the disk.
var _homely = { ".cache": "Programs can make it again", ".local": "Kept by programs", ".var": "Kept by programs", ".config": "Settings of programs", ".git": "The project's history", node_modules: "Parts of a project" };
var _top = { usr: "Programs and the system", "var": "Kept by the system", opt: "Programs", nix: "Programs", swap: "Memory kept on the disk", home: "Everyone's own files", etc: "Settings of the system", boot: "Starts the computer", root: "The administrator's files" };
function purpose(path, name) {
    const words = path === "/" ? _top : _homely;
    return Object.prototype.hasOwnProperty.call(words, name) ? words[name] : "";
}

if (typeof module !== "undefined" && module.exports)
    module.exports = { groups: groups, groupOf: groupOf, squares: squares, plan: plan, at: at, inside: inside, purpose: purpose };
