// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// What the reader keeps under a name: searches, workspaces and recipes. A kept
// thing is { id, kind, name, at, data }; what data holds is for its own kind to
// read and to check. No Qt here, so the rules can be tested with Node.
var kinds = ["search", "workspace", "recipe"];
var most = 60;       // of one kind
var longest = 80;    // signs of a name
var largest = 1024 * 1024;

function tidy(name) { return String(name || "").replace(/[\u0000-\u001f\u007f]+/g, " ").replace(/\s+/g, " ").trim().slice(0, longest).trim(); }

// A broken or foreign file is an empty list, never a broken window.
function parse(text) {
    let read;
    try {
        read = typeof text === "string" && text.length <= largest ? JSON.parse(text) : null;
    } catch (error) {
        return [];
    }
    if (!read || read.version !== 1 || !Array.isArray(read.kept)) return [];
    const out = [], count = {};
    for (const raw of read.kept) {
        const kind = raw && raw.kind, name = raw && typeof raw.name === "string" ? tidy(raw.name) : "";
        if (kinds.indexOf(kind) < 0 || name === "" || !raw.data || typeof raw.data !== "object" || Array.isArray(raw.data)) continue;
        if ((count[kind] = (count[kind] || 0) + 1) > most) continue;
        const id = Number.isInteger(raw.id) && raw.id > 0 && !out.some(item => item.id === raw.id) ? raw.id : next(out);
        out.push({ id: id, kind: kind, name: name, at: Number(raw.at) || 0, data: raw.data });
    }
    return out;
}
// false when a file says more than was read of it: it is damaged, or from a newer window
function whole(text) { return !text || parse(text).length === (() => { try { return JSON.parse(text).kept.length; } catch (error) { return -1; } })(); }
function text(list) { return JSON.stringify({ version: 1, kept: list }); }

// The next free one. The time as the least of it, so that the number of something
// forgotten is not given again while another window still has it open.
function next(list) { return list.reduce((top, item) => Math.max(top, item.id), 0) + 1; }
function of(list, kind) { return list.filter(item => item.kind === kind); }
function find(list, id) { return list.find(item => item.id === id) || null; }

// A name nobody else of its kind has: "Photos", "Photos 2".
function free(list, kind, name, besides) {
    const base = tidy(name) || "1", taken = of(list, kind).filter(item => item.id !== besides).map(item => item.name.toLowerCase());
    if (taken.indexOf(base.toLowerCase()) < 0) return base;
    for (let n = 2; ; n++) if (taken.indexOf((base + " " + n).toLowerCase()) < 0) return base + " " + n;
}

// What is written must be read back whole: a file over the limit is read as nothing.
function fits(list) { return text(list).length <= largest; }

// null when there is no room for one more
function add(list, kind, name, data, now) {
    if (kinds.indexOf(kind) < 0 || of(list, kind).length >= most) return null;
    const item = { id: Math.max(next(list), now || 0), kind: kind, name: free(list, kind, name), at: now || 0, data: data };
    const out = list.concat([item]);
    return fits(out) ? { list: out, item: item } : null;
}
// change: { name, data }, either or both. The same list when it would not fit.
function change(list, id, change) {
    const out = list.map(item => item.id !== id ? item : Object.assign({}, item,
        change.data ? { data: change.data } : {}, tidy(change.name) ? { name: free(list, item.kind, change.name, id) } : {}));
    return fits(out) ? out : list;
}
function drop(list, id) { return list.filter(item => item.id !== id); }
// what was dropped, back at its place
function put(list, item, at) {
    if (!item || find(list, item.id)) return list;
    const next = list.slice();
    next.splice(Math.max(0, Math.min(at, next.length)), 0, item);
    return next;
}

// What a line may mean: every word of it begins a word of the name.
function meant(list, line) {
    const words = String(line || "").toLowerCase().split(/\s+/).filter(word => word);
    if (!words.length) return [];
    return list.filter(item => {
        const there = item.name.toLowerCase().split(/[\s\-_.]+/);
        return words.every(word => there.some(part => part.startsWith(word)));
    });
}

// The sign of what a kept search looks for, and of each step of a recipe.
var kindSigns = { image: "image", video: "movie", audio: "music_note", dir: "folder", archive: "folder_zip" };
var stepSigns = { rename: "edit", shrink: "image", copy: "content_copy", move: "go", zip: "folder_zip", extract: "unarchive", trash: "delete" };
function sign(search) { return kindSigns[search && (search.type || (search.filters && search.filters.type))] || "description"; }

if (typeof module !== "undefined" && module.exports)
    module.exports = { kinds, most, longest, tidy, parse, whole, text, fits, of, find, free, add, change, drop, put, meant, stepSigns, sign };
