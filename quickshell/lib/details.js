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

function layout(keys, saved, available, icon) {
    if (keys.length === 1) return { name: available };
    const result = {};
    const min = minWidth(keys, available, icon);
    const preview = Math.min(icon, available);
    let remaining = available;
    const minName = Math.max(128, icon + 160);
    const minimum = minName + compact.type + compact.size + compact.modified;
    const normal = minName + widths.type + widths.size + widths.modified;
    const fraction = Math.max(0, Math.min(1, (available - minimum) / (normal - minimum)));
    for (const key of keys.slice(1)) {
        const small = compact[key] || widths[key];
        const preferred = Math.floor(small + fraction * (widths[key] - small));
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
    for (const key of keys) {
        const floor = key === "name" ? preview + min : min;
        const extra = result[key] - floor;
        const share = wanted ? Math.round(room * extra / wanted) : 0;
        result[key] = floor + share;
        wanted -= extra;
        room -= share;
    }
    return result;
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

// "file 2" comes before "file 10": runs of digits compare as numbers. The
// names are split once, not in every comparison, for folders of thousands.
function nameOrder(rows) {
    const parts = new Map(rows.map(row => [row.name, row.name.match(/\d+|\D+/g) || []]));
    return (a, b) => {
        const left = parts.get(a.name), right = parts.get(b.name);
        const shared = Math.min(left.length, right.length);
        for (let i = 0; i < shared; i++) {
            if (left[i] === right[i]) continue;
            const delta = left[i] - right[i] || left[i].localeCompare(right[i]);
            if (delta) return delta;
        }
        return left.length - right.length || a.name.localeCompare(b.name);
    };
}

function sort(rows, key, ascending, stats) {
    const direction = ascending ? 1 : -1;
    const names = nameOrder(rows);
    if (key === "name")
        return rows.slice().sort((a, b) => direction * names(a, b));
    return rows.slice().sort((a, b) => {
        const byName = () => names(a, b);
        if (key === "type") return direction * (a.detail.localeCompare(b.detail) || byName());
        const left = stats[a.path], right = stats[b.path];
        const badA = !left || !!left.error, badB = !right || !!right.error;
        if (badA !== badB) return badA ? 1 : -1;
        if (badA) return byName();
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
        return direction * (delta || byName());
    });
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = { defaults, columns, readWidths, layout, resize, move, needsStat, sort };
}
