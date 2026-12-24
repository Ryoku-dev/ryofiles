// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Pure filtering of the current listing. Backend stays out of it: no IO, no
// per-delegate work, just a name match on entries already in the model.
function matches(entries, query, showHidden) {
    if (!entries || typeof entries.length !== "number") return [];
    const needle = String(query || "").trim().toLowerCase();
    const out = [];
    for (let i = 0; i < entries.length; i++) {
        const entry = entries[i];
        if (!entry) continue;
        const name = String(entry.name || "");
        if (showHidden === false && name.indexOf(".") === 0) continue;
        if (needle.length === 0 || name.toLowerCase().indexOf(needle) >= 0)
            out.push(entry);
    }
    return out;
}

// Recursive search filters. The dialog keeps human strings; this turns them
// into the backend's request fields, or null when nothing would be searched
// or a size is not a valid number. Dates are local-midnight presets.
var searchTypes = ["any", "file", "dir", "link", "text", "image", "audio", "video", "archive", "document"];
var dateFilters = ["any", "today", "7d", "30d", "year"];

function emptyFilters() {
    return { type: "any", minSize: "", maxSize: "", date: "any", content: "" };
}

function hasFilters(filters) {
    var f = filters || {};
    return String(f.content === undefined || f.content === null ? "" : f.content).trim() !== ""
        || String(f.type || "any").toLowerCase() !== "any"
        || String(f.minSize === undefined || f.minSize === null ? "" : f.minSize).trim() !== ""
        || String(f.maxSize === undefined || f.maxSize === null ? "" : f.maxSize).trim() !== ""
        || String(f.date || "any") !== "any";
}

function parseSizeMB(text) {
    var raw = String(text === undefined || text === null ? "" : text).trim();
    if (raw === "") return 0;
    if (!/^\d+(\.\d+)?$/.test(raw)) return -1;
    var value = parseFloat(raw);
    if (!isFinite(value)) return -1;
    return Math.round(value * 1024 * 1024);
}

function dateFloor(preset, nowMs) {
    if (preset === "today") {
        var now = new Date(nowMs);
        return Math.floor(new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime() / 1000);
    }
    if (preset === "7d") return Math.floor(nowMs / 1000) - 7 * 86400;
    if (preset === "30d") return Math.floor(nowMs / 1000) - 30 * 86400;
    if (preset === "year") {
        var date = new Date(nowMs);
        return Math.floor(new Date(date.getFullYear(), 0, 1).getTime() / 1000);
    }
    return 0;
}

function request(query, filters, showHidden, nowMs) {
    var f = filters || {};
    var q = String(query === undefined || query === null ? "" : query).trim();
    var content = String(f.content === undefined || f.content === null ? "" : f.content).trim();
    var type = String(f.type || "any").toLowerCase();
    if (searchTypes.indexOf(type) < 0) return null;
    var date = String(f.date || "any");
    if (dateFilters.indexOf(date) < 0) return null;
    var minSize = parseSizeMB(f.minSize);
    var maxSize = parseSizeMB(f.maxSize);
    if (minSize < 0 || maxSize < 0) return null;
    if (maxSize > 0 && minSize > maxSize) return null;
    var modifiedAfter = dateFloor(date, typeof nowMs === "number" ? nowMs : Date.now());
    if (q === "" && content === "" && type === "any" && minSize === 0 && maxSize === 0 && modifiedAfter === 0)
        return null;
    return {
        query: q,
        content: content,
        filterType: type,
        minSize: minSize,
        maxSize: maxSize,
        modifiedAfter: modifiedAfter,
        showHidden: !!showHidden
    };
}

// ── a search kept under a name ──
// { line, names, filters, type, scope, root } sits in a file anyone can write,
// so each part is checked and what is wrong is left out. A broken one is a plain
// empty search, never an error. root is the folder it was asked in; "everywhere"
// looks from the top whatever that folder is.
var scopes = ["here", "everywhere"];
var MOST_TEXT = 4096, MOST_NAMES = 20;

function keptFilters(raw) {
    var out = emptyFilters(), f = raw && typeof raw === "object" ? raw : {};
    if (searchTypes.indexOf(f.type) >= 0) out.type = f.type;
    if (dateFilters.indexOf(f.date) >= 0) out.date = f.date;
    if (typeof f.minSize === "string" && f.minSize.length <= 64) out.minSize = f.minSize;
    if (typeof f.maxSize === "string" && f.maxSize.length <= 64) out.maxSize = f.maxSize;
    if (typeof f.content === "string" && f.content.length <= MOST_TEXT) out.content = f.content;
    return out;
}

function keptSearch(raw) {
    var d = raw && typeof raw === "object" && !Array.isArray(raw) ? raw : {};
    var line = typeof d.line === "string" && d.line.length <= MOST_TEXT ? d.line : "";
    var names = Array.isArray(d.names) ? d.names.filter(function (name) { return typeof name === "string" && name !== "" && name.length <= 200; }).slice(0, MOST_NAMES) : [];
    var type = searchTypes.indexOf(d.type) > 0 ? d.type : "";
    var root = typeof d.root === "string" && d.root.charAt(0) === "/" && d.root.length <= MOST_TEXT && d.root.indexOf("\u0000") < 0 ? d.root : "";
    return { line: line, names: names, filters: keptFilters(d.filters), type: type, scope: scopes.indexOf(d.scope) >= 0 ? d.scope : "here", root: root };
}

// Nothing to look for: it is kept as it is, and opens an empty bar.
function keptEmpty(search) { return search.line.trim() === "" && !hasFilters(search.filters); }

// The same search, whatever its capitals or the blanks round the line. Where
// it looks only counts when it looks at one folder.
function sameSearch(a, b) {
    var x = keptSearch(a), y = keptSearch(b), pick = function (s) { return JSON.stringify([s.filters.type, s.filters.minSize.trim(), s.filters.maxSize.trim(), s.filters.date, s.filters.content.trim()]); };
    return x.line.trim().toLowerCase() === y.line.trim().toLowerCase() && pick(x) === pick(y)
        && JSON.stringify(x.names.slice().sort()) === JSON.stringify(y.names.slice().sort())
        && x.scope === y.scope && (x.scope === "everywhere" || x.root === y.root);
}

// What a search is called when it is kept: its line with a capital, or what
// the filters said when there was no line.
function searchName(line, labels) {
    var said = String(line || "").replace(/\s+/g, " ").trim() || (labels || []).join(", ");
    return said.charAt(0).toUpperCase() + said.slice(1);
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = {
        keptSearch: keptSearch,
        keptEmpty: keptEmpty,
        sameSearch: sameSearch,
        searchName: searchName,
        matches: matches,
        request: request,
        emptyFilters: emptyFilters,
        hasFilters: hasFilters,
        parseSizeMB: parseSizeMB,
        dateFloor: dateFloor,
        searchTypes: searchTypes,
        dateFilters: dateFilters
    };
}
