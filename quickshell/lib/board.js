// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Where every file of a folder lies on its sheet. Tiles stand in rows of one
// height that fill the width, each picture in its own shape. A list and the
// days of a month place the same tiles, so going from one to another is a move.

// how wide a kind is for its height, when nobody has measured the file
var shapes = { dir: 1.22, page: 0.8, document: 0.77, code: 1.15, audio: 1.7, video: 1.6, image: 1.35, archive: 1 };
var narrowest = 0.5;
var widest = 2.8;

function shapeOf(kind) { return shapes[kind] || 0.8; }

// The shape a picture is shown in: its own, but never a sliver.
function ratio(width, height, kind) {
    if (!(width > 0) || !(height > 0)) return shapeOf(kind);
    return Math.max(narrowest, Math.min(widest, width / height));
}

// nh is how high the name is: one line, or two in a row with a long one.
function _cell(ratio, height, look, x, y, row, extra) {
    const w = Math.max(ratio, look.least / look.tall) * height;
    return { x: x, y: y, w: w, h: height + look.foot + extra, ax: 0, ay: 0, aw: Math.min(w, ratio * height), ah: height, nx: 1, ny: height + look.name, nw: w - 2, nh: look.label + extra, row: row };
}
// Room for a second line under a row whose names do not all fit in one.
// ratios are those of the row, first is the file it begins with.
function _extra(ratios, look, height, first) {
    if (!look.names) return 0;
    const most = ratios.reduce((sum, ratio, i) => Math.max(sum, look.names[first + i] / (Math.max(ratio, look.least / look.tall) * height - 2)), 0);
    // words leave the ends of lines empty, so the third line comes early
    return most > 1.7 && look.deep ? 2 * look.label : most > 1 ? look.label : 0;
}

// What is written of a name in so much room: whole, or without its middle, since
// its end often tells it from the next one. letter is how wide a sign is. Two
// lines part at a space, else at a dash or before the ending, if both have room
// for their half.
function shortened(name, width, lines, letter) {
    const row = Math.max(4, Math.floor(width / letter)), most = row * lines - 2 * (lines - 1);
    if (lines < 2) return name;
    if (name.length <= most) {
        const space = name.lastIndexOf(" ", row);
        if (space > 0 && name.length - space - 1 <= row) return name;
        for (let at = Math.min(row, name.length - 1); at > 0 && name.length - at <= row; at--)
            if (/[-_]/.test(name[at - 1]) || at === name.lastIndexOf(".")) return name.slice(0, at) + "\u200b" + name.slice(at);
        return name;
    }
    const end = Math.min(Math.floor(most / 2), 12);
    return name.slice(0, most - end - 1) + "…" + name.slice(-end);
}

// Rows of equal height that fill the width. The last one keeps the plain
// height, so two files do not grow over the whole sheet.
// look: { width, inset, gap, tall, tallest, least, name, foot }
//   least: no tile is narrower, so its name can be read
//   name: from the art to its name.   foot: all that lies under the art
//   names: how wide the name of every file is, for those that need two lines
//   deep: a name may take three
function _rows(ratios, look, top, first, out) {
    return onward(out, ratios, look, top, first, true).y;
}

// The rows above, from the file `first` on. `last` says the folder ends with
// them: until the files that fill a row are known its height is a guess, so a
// piece that is not last leaves that row to the next. Returns { y, left }: the
// height under the rows it laid and the first file it did not lay.
function onward(out, ratios, look, top, first, last) {
    const wide = Math.max(1, look.width - 2 * look.inset);
    const of = ratio => Math.max(ratio, look.least / look.tall);
    let from = 0;
    let y = top;
    while (from < ratios.length) {
        let sum = 0, to = from, room = wide;
        for (; to < ratios.length; to++) {
            sum += of(ratios[to]);
            room = wide - look.gap * (to - from);
            if (sum * look.tall >= room) { to++; break; }
        }
        const full = sum * look.tall >= room;
        if (!full && !last) break;
        const height = full ? Math.min(look.tallest, room / sum) : look.tall;
        const extra = _extra(ratios.slice(from, to), look, height, first + from);
        // even the flattest file stays inside the sheet
        let x = look.inset;
        for (let i = from; i < to; i++) {
            out.cells[first + i] = _cell(ratios[i], height, look, x, y, out.rows.length, extra);
            x += out.cells[first + i].w + look.gap;
        }
        out.rows.push({ first: first + from, last: first + to - 1, y: y, height: height + look.foot + extra });
        y += height + look.foot + extra + look.between;
        from = to;
    }
    return { y: y, left: first + from };
}

// tiles: all files in one run.   groups: [{ title, count, wide, isNew, alone }],
// each under its heading, which is wide pixels long. Groups that need less than
// a row stand side by side, so a day with one file does not take the whole width.
// alone: it has its rows to itself.
function tiles(ratios, look, groups) {
    const out = { cells: [], rows: [], heads: [], height: 0 };
    let y = look.top;
    if (!groups) y = _rows(ratios, look, y, 0, out);
    else {
        const wide = Math.max(1, look.width - 2 * look.inset), apart = look.apart || 40;
        let first = 0;
        const all = groups.map(group => {
            const own = ratios.slice(first, first + group.count).reduce((sum, ratio) => sum + Math.max(ratio, look.least / look.tall), 0) * look.tall
                + look.gap * (group.count - 1);
            const at = { title: group.title, isNew: !!group.isNew, alone: !!group.alone, count: group.count, first: first, own: own,
                wide: Math.max(own, group.wide || 0) };
            first += group.count;
            return at;
        });
        for (let i = 0; i < all.length;) {
            let to = i, room = wide;
            while (to < all.length && (to === i || !all[i].alone && !all[to].alone) && all[to].wide <= room) room -= all[to++].wide + apart;
            if (to - i < 2) {
                out.heads.push({ title: all[i].title, isNew: all[i].isNew, x: look.inset, y: y, first: all[i].first });
                y = _rows(ratios.slice(all[i].first, all[i].first + all[i].count), look, y + look.head, all[i].first, out) + look.after;
                i++;
                continue;
            }
            let x = look.inset;
            const at = y + look.head, row = out.rows.length, end = all[to - 1].first + all[to - 1].count;
            const extra = _extra(ratios.slice(all[i].first, end), look, look.tall, all[i].first);
            for (let g = i; g < to; g++) {
                const group = all[g];
                out.heads.push({ title: group.title, isNew: group.isNew, x: x, y: y, first: group.first });
                let left = x;
                for (let k = group.first; k < group.first + group.count; k++) {
                    const cell = _cell(ratios[k], look.tall, look, left, at, row, extra);
                    out.cells[k] = cell;
                    left += cell.w + look.gap;
                }
                x += group.wide + apart;
            }
            out.rows.push({ first: all[i].first, last: end - 1, y: at, height: look.tall + look.foot + extra });
            y = at + look.tall + look.foot + extra + look.between + look.after;
            i = to;
        }
    }
    out.height = Math.max(0, y);
    return out;
}

// How tall the art is when all files shall lie in so much height, as large as
// that lets them be. Too many for it stand in as many whole rows as go.
function fitting(ratios, look, room) {
    const most = 240, least = 96;
    const with_ = tall => Object.assign({}, look, { tall: tall, tallest: tall * 1.2 });
    for (let tall = most; tall >= least; tall -= 8) if (tiles(ratios, with_(tall)).height <= room) return tall;
    const line = look.foot + look.between, rows = Math.max(1, Math.floor((room - look.top) / (least + line)));
    // a row that fills the width may be a little taller than this
    return Math.max(least * 0.8, ((room - look.top) / rows - line) / 1.12);
}

// One file to a line: its art small, its name, and room for the facts. A wide
// sheet has two files to a line, and is read across like the tiles.
// look adds: { line, step, thumb: [width, height], facts, label, across }
// groups are as for tiles, each with its own lines under its heading.
function lines(ratios, look, groups) {
    const out = { cells: [], rows: [], heads: [], height: 0 };
    // the scroll bar has the end of the sheet to itself
    const left = look.inset / 2, across = look.across || 1, apart = 24;
    const w = Math.max(1, (look.width - left - look.inset - apart * (across - 1)) / across);
    const at = look.thumb[0] + 22;
    let top = look.top / 2, i = 0;
    for (const group of groups || [{ count: ratios.length }]) {
        if (groups) {
            out.heads.push({ title: group.title, isNew: !!group.isNew, x: left + 10, y: top, first: i });
            top += look.head;
        }
        const before = out.rows.length;
        for (let k = 0; k < group.count; k++, i++) {
            const fit = Math.min(look.thumb[0] / ratios[i], look.thumb[1]);
            const aw = ratios[i] * fit, row = before + Math.floor(k / across), y = top + Math.floor(k / across) * look.step;
            out.cells[i] = {
                x: left + (k % across) * (w + apart), y: y, w: w, h: look.line, ax: 10 + (look.thumb[0] - aw) / 2, ay: (look.line - fit) / 2, aw: aw, ah: fit,
                nx: at, ny: (look.line - look.label) / 2, nw: Math.max(20, w - at - look.facts - 12), nh: look.label, row: row
            };
            if (out.rows.length === row) out.rows.push({ first: i, last: i, y: y, height: look.line });
            else out.rows[row].last = i;
        }
        top += Math.ceil(group.count / across) * look.step + (groups ? look.between : 0);
    }
    out.height = top + look.top / 2;
    return out;
}

// The rows that touch a stretch of the sheet, as a first and last file.
function span(rows, top, bottom) {
    let low = 0, high = rows.length;
    while (low < high) {
        const mid = (low + high) >> 1;
        if (rows[mid].y + rows[mid].height < top) low = mid + 1;
        else high = mid;
    }
    let end = low;
    while (end < rows.length && rows[end].y <= bottom) end++;
    return low < end ? { first: rows[low].first, last: rows[end - 1].last } : { first: 0, last: -1 };
}

// Where an arrow key lands. Up and down go to the file nearest above or below,
// because rows do not share columns. index is -1 when nothing is current yet.
function step(plan, index, move, page) {
    const last = plan.cells.length - 1;
    if (last < 0) return -1;
    if (move === "home") return 0;
    if (move === "end") return last;
    if (index < 0) return move === "up" || move === "left" ? last : 0;
    if (move === "left" || move === "right") return Math.max(0, Math.min(last, index + (move === "left" ? -1 : 1)));
    const cell = plan.cells[index];
    const middle = cell.x + cell.w / 2;
    const down = move === "down" || move === "pagedown";
    let row = cell.row;
    if (move === "up" || move === "down") row += down ? 1 : -1;
    else {
        const goal = cell.y + (down ? page : -page);
        while (row + (down ? 1 : -1) >= 0 && row + (down ? 1 : -1) < plan.rows.length
            && (down ? plan.rows[row + 1].y <= goal : plan.rows[row - 1].y >= goal)) row += down ? 1 : -1;
        if (row === cell.row) row += down ? 1 : -1;
    }
    if (row < 0 || row >= plan.rows.length) return index;
    let best = plan.rows[row].first, near = Infinity;
    for (let i = plan.rows[row].first; i <= plan.rows[row].last; i++) {
        const at = plan.cells[i];
        const far = middle < at.x ? at.x - middle : middle > at.x + at.w ? middle - at.x - at.w : 0;
        if (far < near) { near = far; best = i; }
    }
    return best;
}

// The day a file changed, as a key that groups and a date to name it by. Files
// of this week have their day, older ones their month.
function day(modified, now) {
    if (!(modified > 0)) return { key: "unknown", when: null, kind: "unknown" };
    const date = new Date(modified * 1000);
    const start = new Date(now.getFullYear(), now.getMonth(), now.getDate());
    const days = Math.round((start - new Date(date.getFullYear(), date.getMonth(), date.getDate())) / 86400000);
    const kind = days <= 0 ? "today" : days === 1 ? "yesterday" : days < 7 ? "day" : date.getFullYear() === now.getFullYear() ? "month" : "year";
    const key = kind === "today" || kind === "yesterday" ? kind : kind === "day" ? "day" + days
        : date.getFullYear() + "-" + date.getMonth();
    return { key: key, when: date, kind: kind };
}

// Neighbours that share a day become one group. files are in order already, so
// most lie between the same two midnights as the one before.
function days(files, modifiedOf, now) {
    const out = [];
    const midnight = back => new Date(now.getFullYear(), now.getMonth(), now.getDate() - back) / 1000;
    let from = 1, to = 0;
    for (const file of files) {
        const when = modifiedOf(file);
        if (when >= from && when < to) { out[out.length - 1].count++; continue; }
        const at = day(when, now);
        if (!out.length || out[out.length - 1].key !== at.key) out.push({ key: at.key, when: at.when, kind: at.kind, count: 0 });
        out[out.length - 1].count++;
        const date = at.when;
        if (!date) { from = 1; to = 0; }
        else if (at.kind === "today") { from = midnight(0); to = Infinity; }
        else if (at.kind === "month" || at.kind === "year") {
            from = new Date(date.getFullYear(), date.getMonth(), 1) / 1000;
            to = Math.min(new Date(date.getFullYear(), date.getMonth() + 1, 1) / 1000, midnight(6));
        } else {
            from = new Date(date.getFullYear(), date.getMonth(), date.getDate()) / 1000;
            to = new Date(date.getFullYear(), date.getMonth(), date.getDate() + 1) / 1000;
        }
    }
    return out;
}

function mix(a, b, v) { return a + (b - a) * v; }

// Between two places. A turn only exists while something flies.
function blend(a, b, v) {
    return {
        x: mix(a.x, b.x, v), y: mix(a.y, b.y, v), w: mix(a.w, b.w, v), h: mix(a.h, b.h, v),
        ax: mix(a.ax, b.ax, v), ay: mix(a.ay, b.ay, v), aw: mix(a.aw, b.aw, v), ah: mix(a.ah, b.ah, v),
        nx: mix(a.nx, b.nx, v), ny: mix(a.ny, b.ny, v), turn: mix(a.turn || 0, b.turn || 0, v)
    };
}

function same(a, b) {
    return Math.abs(a.x - b.x) < 0.5 && Math.abs(a.y - b.y) < 0.5 && Math.abs(a.aw - b.aw) < 0.5 && Math.abs(a.ah - b.ah) < 0.5
        && Math.abs(a.ax - b.ax) < 0.5 && Math.abs(a.nx - b.nx) < 0.5 && Math.abs(a.w - b.w) < 0.5;
}

// A spring let go at 0 on its way to 1, t seconds later, and when it is done.
// z: damping, w: speed in 1/s
function spring(z, w, t) {
    if (z >= 1) return 1 - Math.exp(-w * t) * (1 + w * t);
    const d = w * Math.sqrt(1 - z * z);
    return 1 - Math.exp(-z * w * t) * (Math.cos(d * t) + z * w / d * Math.sin(d * t));
}
function seconds(z, w) { return (z >= 1 ? 9.2 : 6.9 / z) / w; }

if (typeof module !== "undefined" && module.exports)
    module.exports = { shapeOf, ratio, shortened, tiles, onward, fitting, lines, span, step, day, days, blend, same, mix, spring, seconds };
