// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Pure saved-session state for restoring folder tabs across launches. Paths
// are only navigation hints: the backend validates every path again when it
// reads or acts on it. Malformed or oversized state yields null so the app
// falls back to opening Home.

var VERSION = 1;
var MAX_TABS = 64;
var MAX_HISTORY = 100;
var MAX_SELECTION = 500;
var MAX_TEXT = 4096;
var MAX_STATE = 256 * 1024;

var searchTypes = ["any", "file", "dir", "link", "text", "image", "audio", "video", "archive", "document"];
var dateFilters = ["any", "today", "7d", "30d", "year"];

function validPath(value) {
    if (typeof value !== "string" || value.length === 0 || value.length > MAX_TEXT)
        return false;
    if (value.indexOf("\u0000") >= 0) return false;
    return value.charAt(0) === "/" || value === "~" || value.indexOf("~/") === 0
        || value === "trash:";
}

// Expand the home shorthand when the caller knows HOME, so history entries
// and the tab's own path compare equal even after a backend listing resolves
// ~/Documents to its absolute path.
function normalizePath(value, home) {
    if (!validPath(value)) return "";
    if (typeof home !== "string" || home.length === 0) return value;
    if (value === "~") return home;
    if (value.indexOf("~/") === 0) {
        const base = home.length > 1 && home.charAt(home.length - 1) === "/"
            ? home.slice(0, -1) : home;
        return base + value.slice(1);
    }
    return value;
}

function emptyFilters() {
    return { type: "any", minSize: "", maxSize: "", date: "any", content: "" };
}

function normalizeFilters(raw) {
    var filters = emptyFilters();
    if (!raw || typeof raw !== "object") return filters;
    if (typeof raw.type === "string" && searchTypes.indexOf(raw.type) >= 0)
        filters.type = raw.type;
    if (typeof raw.date === "string" && dateFilters.indexOf(raw.date) >= 0)
        filters.date = raw.date;
    if (typeof raw.minSize === "string" && raw.minSize.length <= 64)
        filters.minSize = raw.minSize;
    if (typeof raw.maxSize === "string" && raw.maxSize.length <= 64)
        filters.maxSize = raw.maxSize;
    if (typeof raw.content === "string" && raw.content.length <= MAX_TEXT)
        filters.content = raw.content;
    return filters;
}

function hasFilters(filters) {
    return String(filters.content || "").trim() !== ""
        || String(filters.type || "any") !== "any"
        || String(filters.minSize || "").trim() !== ""
        || String(filters.maxSize || "").trim() !== ""
        || String(filters.date || "any") !== "any";
}

function normalizeHistory(raw, path, rawIndex, home) {
    var history = [];
    if (Array.isArray(raw)) {
        for (var i = 0; i < raw.length; i++) {
            var entry = normalizePath(raw[i], home);
            if (entry) history.push(entry);
        }
    }
    if (history.length > MAX_HISTORY)
        history = history.slice(history.length - MAX_HISTORY);
    var index = Number.isInteger(rawIndex) ? rawIndex : history.length - 1;
    if (history.length === 0 || history[index] !== path) {
        var at = history.lastIndexOf(path);
        if (at >= 0) index = at;
        else {
            history = [path];
            index = 0;
        }
    }
    index = Math.max(0, Math.min(index, history.length - 1));
    return { history: history, historyIndex: index };
}

function normalizeSelection(raw, home) {
    var selected = [];
    if (!Array.isArray(raw)) return selected;
    for (var i = 0; i < raw.length && selected.length < MAX_SELECTION; i++) {
        var entry = normalizePath(raw[i], home);
        if (entry && selected.indexOf(entry) < 0)
            selected.push(entry);
    }
    return selected;
}

// A kept search looks in a place of its own, which lives and ends with the
// search it belongs to: { scope: "here"|"everywhere", root }.
function normalizePlace(raw, home) {
    if (!raw || typeof raw !== "object") return null;
    var root = normalizePath(raw.root, home);
    if (root.charAt(0) !== "/") return null;
    return { scope: raw.scope === "everywhere" ? "everywhere" : "here", root: root };
}

function normalizeTab(raw, id, home) {
    var path = normalizePath(raw.path, home);
    var hist = normalizeHistory(raw.history, path, raw.historyIndex, home);
    var searchText = typeof raw.searchText === "string" && raw.searchText.length <= MAX_TEXT
        ? raw.searchText : "";
    var filters = normalizeFilters(raw.searchFilters);
    var searchActive = raw.searchActive === true
        && (searchText.trim() !== "" || hasFilters(filters));
    return {
        id: id,
        path: path,
        history: hist.history,
        historyIndex: hist.historyIndex,
        searchText: searchText,
        searchBarOpen: raw.searchBarOpen === true || searchActive,
        selectedPaths: normalizeSelection(raw.selectedPaths, home),
        selectionAnchor: normalizePath(raw.selectionAnchor, home),
        searchActive: searchActive,
        searchFilters: filters,
        searchPlace: searchActive ? normalizePlace(raw.searchPlace, home) : null
    };
}

// The id of the workspace that is open, or 0. It is the second it was kept in.
function normalizeWorkspace(value) {
    return Number.isInteger(value) && value > 0 && value <= 2147483647 ? value : 0;
}

function parse(text, home) {
    if (typeof text !== "string" || text.length === 0 || text.length > MAX_STATE)
        return null;
    var doc;
    try {
        doc = JSON.parse(text);
    } catch (e) {
        return null;
    }
    return fromDoc(doc, home);
}

// The same from what was read already, so that a workspace has the checks of a
// session: { activeTabId, tabs, workspace } or null.
function fromDoc(doc, home) {
    if (!doc || typeof doc !== "object" || doc.version !== VERSION
        || !Array.isArray(doc.tabs))
        return null;
    var tabs = [];
    var used = {};
    var nextId = 1;
    for (var i = 0; i < doc.tabs.length && tabs.length < MAX_TABS; i++) {
        var raw = doc.tabs[i];
        if (!raw || typeof raw !== "object" || !validPath(raw.path)) continue;
        var id = raw.id;
        if (!Number.isInteger(id) || id <= 0 || id > 1000000000 || used[id])
            id = 0;
        if (id === 0) {
            while (used[nextId]) nextId++;
            id = nextId;
        }
        used[id] = true;
        tabs.push(normalizeTab(raw, id, home));
    }
    if (!tabs.length) return null;
    var active = Number.isInteger(doc.activeTabId) && used[doc.activeTabId]
        ? doc.activeTabId : tabs[0].id;
    return { activeTabId: active, tabs: tabs, workspace: normalizeWorkspace(doc.workspace) };
}

function snapshot(state, home) {
    var source = state && Array.isArray(state.tabs) ? state.tabs : [];
    var tabs = [];
    var used = {};
    var nextId = 1;
    for (var i = 0; i < source.length && tabs.length < MAX_TABS; i++) {
        var tab = source[i];
        if (!tab || !validPath(tab.path)) continue;
        var id = tab.id;
        if (!Number.isInteger(id) || id <= 0 || id > 1000000000 || used[id])
            id = 0;
        if (id === 0) {
            while (used[nextId]) nextId++;
            id = nextId;
        }
        used[id] = true;
        var clean = normalizeTab(tab, id, home);
        if (!clean.path) continue;
        tabs.push({
            id: clean.id,
            path: clean.path,
            history: clean.history,
            historyIndex: clean.historyIndex,
            searchText: clean.searchText,
            searchBarOpen: clean.searchBarOpen,
            selectedPaths: clean.selectedPaths,
            selectionAnchor: clean.selectionAnchor,
            searchActive: clean.searchActive,
            searchFilters: clean.searchFilters,
            searchPlace: clean.searchPlace
        });
    }
    var active = state && Number.isInteger(state.activeTabId) && used[state.activeTabId]
        ? state.activeTabId : (tabs.length ? tabs[0].id : 1);
    return { version: VERSION, activeTabId: active, tabs: tabs, workspace: normalizeWorkspace(state && state.workspace) };
}

function serialize(state, home) {
    return JSON.stringify(snapshot(state, home));
}

// ── a workspace: all the tabs, the second folder and the shelf ──
// { session, beside, shelf }. The session is what a saved one would hold, with
// no chosen files and a short way back, so that many of them stay small.
var MAX_SHELF = 500;
var WORKSPACE_HISTORY = 12;

function absolute(value, home) {
    var path = normalizePath(value, home);
    return path.charAt(0) === "/" ? path : "";
}

function cleanShelf(raw, home) {
    var out = [];
    if (!Array.isArray(raw)) return out;
    for (var i = 0; i < raw.length && out.length < MAX_SHELF; i++) {
        var path = absolute(raw[i], home);
        if (path && out.indexOf(path) < 0) out.push(path);
    }
    return out;
}

function shortWay(tab) {
    var way = Array.isArray(tab.history) ? tab.history : [], at = Number.isInteger(tab.historyIndex) ? tab.historyIndex : way.length - 1;
    var from = Math.max(0, Math.min(at - WORKSPACE_HISTORY + 4, way.length - WORKSPACE_HISTORY));
    return { history: way.slice(from, from + WORKSPACE_HISTORY), historyIndex: at - from };
}

function workspace(state, beside, shelf, home) {
    var tabs = (state && Array.isArray(state.tabs) ? state.tabs : []).map(function (tab) {
        return Object.assign({}, tab, shortWay(tab), { selectedPaths: [], selectionAnchor: "" });
    });
    var doc = snapshot({ activeTabId: state && state.activeTabId, tabs: tabs }, home);
    delete doc.workspace;
    return { session: doc, beside: absolute(beside, home), shelf: cleanShelf(shelf, home) };
}

// What a kept workspace holds, or what is left of it: session is null when no
// tab could be read, beside is "" and shelf [] when they are not there.
function readWorkspace(raw, home) {
    var data = raw && typeof raw === "object" && !Array.isArray(raw) ? raw : {};
    return {
        session: fromDoc(data.session, home),
        beside: absolute(data.beside, home),
        shelf: cleanShelf(data.shelf, home)
    };
}

// The same tabs in the same order, the same second folder and the same shelf.
function sameWorkspace(a, b, home) {
    var x = readWorkspace(a, home), y = readWorkspace(b, home);
    var ways = function (w) { return JSON.stringify([w.session ? w.session.tabs.map(function (tab) { return tab.path; }) : [], w.beside, w.shelf]); };
    return ways(x) === ways(y);
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = {
        VERSION: VERSION,
        parse: parse,
        fromDoc: fromDoc,
        serialize: serialize,
        snapshot: snapshot,
        workspace: workspace,
        readWorkspace: readWorkspace,
        sameWorkspace: sameWorkspace,
        validPath: validPath,
        emptyFilters: emptyFilters
    };
}
