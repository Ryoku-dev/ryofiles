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

if (typeof module !== "undefined" && module.exports) {
    module.exports = {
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
