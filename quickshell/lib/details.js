// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Column keys are stable across translations. Only keys and widths are saved.
var defaults = ["name", "type", "size", "modified"];
var optional = ["type", "size", "modified", "owner", "permissions"];
var widths = { type: 106, size: 104, modified: 172, owner: 124, permissions: 144 };
var compact = { type: 72, size: 80, modified: 136 };

function columns(saved) {
    var keys = String(saved).split(",");
    if (keys[0] !== "name") return defaults.slice();
    return keys.filter((k, i) => (k === "name" || optional.indexOf(k) >= 0)
        && keys.indexOf(k) === i);
}

function readWidths(saved) {
    var values;
    try { values = JSON.parse(saved); } catch (_) { return {}; }
    var result = {};
    for (const key of ["name"].concat(optional)) {
        if (values && Number.isFinite(values[key]) && values[key] > 0)
            result[key] = Math.min(4096, Math.round(values[key]));
    }
    return result;
}

// Reserve the preview and a readable sliver of every field. With all six
// columns enabled, leave some room for the user to move a divider too.
function minWidth(keys, available, icon) {
    return Math.min(72, Math.floor(Math.max(0, available - icon) / (keys.length + 1)));
}

// date: what a date with its time needs; it gives way last
function layout(keys, saved, available, icon, date) {
    if (keys.length === 1) return { name: available };
    const result = {};
    const min = minWidth(keys, available, icon);
    const preview = Math.min(icon, available);
    let remaining = available;
    const minName = Math.max(128, icon + 160);
    const more = Math.max(0, (date || 0) - compact.modified);
    const minimum = minName + compact.type + compact.size + compact.modified + more;
    const normal = minName + widths.type + widths.size + widths.modified + more;
    const fraction = Math.max(0, Math.min(1, (available - minimum) / (normal - minimum)));
    for (const key of keys.slice(1)) {
        const small = compact[key] || widths[key];
        // a wide table shares its room, or the facts would lie far from the names
        const ample = 1 + Math.max(0, Math.min(0.7, (available - 1000) / 1100));
        const preferred = Math.floor((small + (key === "modified" ? more : 0) + fraction * (widths[key] - small)) * ample);
        result[key] = Math.max(min, saved[key] || preferred);
        remaining -= result[key];
    }
    result.name = Math.max(preview + min, saved.name || Math.max(minName, remaining));
    remaining -= result.name;
    if (remaining >= 0) {
        // A manually sized Name stays put while the last column fills the pane.
        result[keys[keys.length - 1]] += remaining;
        return result;
    }

    // Shrink only the space above the minimums. Keep the saved preferences
    // intact so widening the window restores them. Carry rounding to the end.
    let room = available - preview - min * keys.length;
    let wanted = room - remaining;
    let kept = keys.includes("modified") ? Math.max(0, Math.min(room, (date || 0) - min, result.modified - min)) : 0;
    // the last one beside the name says the day alone before the name is cut to a few letters
    const spare = keys.length === 2 ? Math.max(0, room - (icon + 120 - preview - min)) : kept;
    if (kept > spare) {
        kept = spare;
        wanted -= result.modified - min - kept;
        result.modified = min + kept;
    }
    room -= kept;
    wanted -= kept;
    for (const key of keys) {
        const floor = key === "name" ? preview + min : key === "modified" ? min + kept : min;
        const extra = result[key] - floor;
        const share = wanted ? Math.round(room * extra / wanted) : 0;
        result[key] = floor + share;
        wanted -= extra;
        room -= share;
    }
    return result;
}

// The columns there is room for. In a narrow table the names come first and the others leave
// one by one; what the reader has set stays as it is and is back with the room. A column
// whose width was drawn by hand stays, and so does a name that was made narrow.
function fitting(keys, saved, available, icon, date) {
    const enough = Math.min(icon + 120, saved.name || Infinity);
    let shown = keys;
    for (const key of ["permissions", "owner", "type", "size"]) {
        if (layout(shown, saved, available, icon, date).name >= enough) break;
        if (!saved[key]) shown = shown.filter(k => k !== key);
    }
    return shown;
}

// Dragging one divider transfers width between its two neighbors only.
function resize(keys, sizes, index, delta, available, icon) {
    if (index < 0 || index >= keys.length - 1) return sizes;
    const left = keys[index], right = keys[index + 1];
    const min = minWidth(keys, available, icon);
    const lower = min + (left === "name" ? Math.min(icon, available) : 0);
    const shift = Math.max(lower - sizes[left], Math.min(sizes[right] - min, Math.round(delta)));
    const result = Object.assign({}, sizes);
    result[left] += shift;
    result[right] -= shift;
    return result;
}

function move(keys, from, to) {
    if (from < 1 || to < 1 || from === to || to >= keys.length) return keys;
    var result = keys.slice();
    result.splice(to, 0, result.splice(from, 1)[0]);
    return result;
}

function needsStat(key) {
    return key !== "name" && key !== "type";
}

// Paths in requests the backend takes: so many in each, and so many letters.
function batches(paths, most, room) {
    const out = [];
    let left = 0;
    for (const path of paths) {
        const length = JSON.stringify(path).length + 1;
        if (!out.length || out[out.length - 1].length >= most || length > left) { out.push([]); left = room; }
        out[out.length - 1].push(path);
        left -= length;
    }
    return out;
}

const digits = /\d+/g;

// The list in order; what compares equal keeps its place. Qt's own sort takes a
// second for some lists that are nearly in order, such as files of a few dates.
// This one joins the stretches that are in order already, two and two.
function inOrder(list, compare) {
    let runs = [];
    list.forEach((item, i) => { if (i && compare(list[i - 1], item) <= 0) runs[runs.length - 1].push(item); else runs.push([item]); });
    while (runs.length > 1) {
        const joined = [];
        for (let r = 0; r < runs.length; r += 2) {
            const left = runs[r], right = runs[r + 1] || [], out = [];
            let a = 0, b = 0;
            while (a < left.length && b < right.length) out.push(compare(left[a], right[b]) <= 0 ? left[a++] : right[b++]);
            joined.push(out.concat(left.slice(a), right.slice(b)));
        }
        runs = joined;
    }
    return runs[0] || [];
}

// "file 2" comes before "file 10": numbers are padded in a key made once per
// name. The key travels with its row, because Qt's Map searches from the start
// on every get and made 10,000 files take seconds. A listing may bring the
// dates along, and then they are taken from there.
function sort(rows, key, ascending, stats) {
    const direction = ascending ? 1 : -1;
    const byName = (a, b) => a.key.localeCompare(b.key) || a.row.name.localeCompare(b.row.name);
    const order = key === "name" ? (a, b) => direction * byName(a, b) : (a, b) => {
        if (key === "type")
            return direction * (a.row.detail.localeCompare(b.row.detail) || byName(a, b));
        const dated = key === "modified" && a.row.modified !== undefined;
        const left = dated ? a.row : stats[a.row.path], right = dated ? b.row : stats[b.row.path];
        const badA = !left || !!left.error, badB = !right || !!right.error;
        if (badA !== badB) return badA ? 1 : -1;
        if (badA) return byName(a, b);
        let delta;
        if (key === "size") {
            // Keep item counts separate from byte sizes in both directions.
            const folder = left.kind === "dir";
            if (folder !== (right.kind === "dir")) return folder ? -1 : 1;
            delta = folder ? left.files + left.folders - right.files - right.folders
                           : left.size - right.size;
        } else if (key === "modified") {
            delta = left.modified - right.modified;
        } else {
            delta = left[key].localeCompare(right[key]);
        }
        return direction * (delta || byName(a, b));
    };
    return inOrder(rows.map(row => ({ row: row, key: row.name.replace(digits, run => run.padStart(12, "0")) })), order).map(item => item.row);
}

// The order by name of a folder's own list, kept whole across a search and for
// the last few tabs: the same folder, hidden choice and direction sort nothing.
let orders = [];
function nameOrder(list, files, showHidden, up) {
    const at = orders.findIndex(one => one.files === files && one.shown === showHidden && one.up === up);
    const one = at < 0 ? { files: files, shown: showHidden, up: up, order: sort(list, "name", up, null) }
        : orders.splice(at, 1)[0];
    orders.unshift(one);
    if (orders.length > 8) orders.pop();
    return one.order;
}
function forget(files) { orders = orders.filter(one => one.files !== files); }

if (typeof module !== "undefined" && module.exports) {
    module.exports = { defaults, columns, readWidths, layout, fitting, resize, move, needsStat, batches, inOrder, sort, nameOrder, forget };
}
