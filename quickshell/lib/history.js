// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Session-only undo/redo history for file operations. Holds paths in memory
// only; the backend remains responsible for validating every path when an
// undo or redo command runs.
var MAX_ENTRIES = 50;

function make() {
    return { undo: [], redo: [] };
}

function validItem(item) {
    return !!item
        && typeof item.from === "string" && item.from !== ""
        && typeof item.to === "string" && item.to !== ""
        && item.from !== item.to;
}

function normalizeEntry(entry) {
    if (!entry || (entry.kind !== "rename" && entry.kind !== "move"
        && entry.kind !== "trash" && entry.kind !== "restore")) return null;
    if (!entry.items || typeof entry.items.length !== "number") return null;
    var clean = [];
    for (var i = 0; i < entry.items.length; i++) {
        if (validItem(entry.items[i]))
            clean.push({ from: entry.items[i].from, to: entry.items[i].to });
    }
    if (!clean.length) return null;
    if (entry.kind === "rename" && clean.length !== 1) return null;
    return { kind: entry.kind, items: clean };
}

function push(state, entry) {
    var base = state || make();
    var normalized = normalizeEntry(entry);
    if (!normalized) return base;
    var nextUndo = base.undo.slice();
    nextUndo.push(normalized);
    if (nextUndo.length > MAX_ENTRIES)
        nextUndo = nextUndo.slice(nextUndo.length - MAX_ENTRIES);
    return { undo: nextUndo, redo: [] };
}

function canUndo(state) {
    return !!(state && state.undo && state.undo.length > 0);
}

function canRedo(state) {
    return !!(state && state.redo && state.redo.length > 0);
}

function peekUndo(state) {
    return canUndo(state) ? state.undo[state.undo.length - 1] : null;
}

function peekRedo(state) {
    return canRedo(state) ? state.redo[state.redo.length - 1] : null;
}

function basename(path) {
    return String(path).split("/").pop();
}

function dirname(path) {
    var text = String(path);
    var cut = text.lastIndexOf("/");
    if (cut <= 0) return "/";
    return text.slice(0, cut);
}

// Build the backend command and per-item fields for undoing or redoing entry.
// Each step preserves `from` and `to` in the forward orientation so partial
// batches only place items that actually succeeded onto the opposite stack.
function stepsFor(entry, direction) {
    var normalized = normalizeEntry(entry);
    if (!normalized) return null;
    var isUndo = direction === "undo";
    if (!isUndo && direction !== "redo") return null;

    var steps = [];
    var command = normalized.kind;
    for (var i = 0; i < normalized.items.length; i++) {
        var item = normalized.items[i];
        var source = isUndo ? item.to : item.from;
        var dest = isUndo ? item.from : item.to;
        if (normalized.kind === "rename") {
            steps.push({
                from: item.from,
                to: item.to,
                source: source,
                dest: dest,
                fields: { path: source, name: basename(dest) }
            });
        } else if (normalized.kind === "move") {
            steps.push({
                from: item.from,
                to: item.to,
                source: source,
                dest: dest,
                fields: { path: source, target: dirname(dest), noCrossDevice: true }
            });
        } else {
            // Trash entries store from = original path and to = trash path;
            // restore entries store the reverse. Restoring always acts on
            // the trash path, trashing always acts on the original path.
            var trashPath = normalized.kind === "trash" ? item.to : item.from;
            var originalPath = normalized.kind === "trash" ? item.from : item.to;
            var restoring = (normalized.kind === "trash") === isUndo;
            command = restoring ? "restoreTrashItem" : "trash";
            steps.push({
                from: item.from,
                to: item.to,
                source: source,
                dest: dest,
                fields: { path: restoring ? trashPath : originalPath }
            });
        }
    }
    return { kind: normalized.kind, command: command, steps: steps };
}

function applyResult(state, direction, succeededItems) {
    var base = state || make();
    var isUndo = direction === "undo";
    if (!isUndo && direction !== "redo") return base;
    var source = isUndo ? base.undo : base.redo;
    var target = isUndo ? base.redo : base.undo;
    if (!source || !source.length) return base;

    var entry = source[source.length - 1];
    var nextSource = source.slice(0, source.length - 1);
    var nextTarget = target ? target.slice() : [];

    var clean = [];
    if (succeededItems && typeof succeededItems.length === "number") {
        for (var i = 0; i < succeededItems.length; i++) {
            if (validItem(succeededItems[i]))
                clean.push({ from: succeededItems[i].from, to: succeededItems[i].to });
        }
    }
    if (clean.length > 0 && (entry.kind !== "rename" || clean.length === 1)) {
        nextTarget.push({ kind: entry.kind, items: clean });
        if (nextTarget.length > MAX_ENTRIES)
            nextTarget = nextTarget.slice(nextTarget.length - MAX_ENTRIES);
    }

    return isUndo
        ? { undo: nextSource, redo: nextTarget }
        : { undo: nextTarget, redo: nextSource };
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = {
        MAX_ENTRIES: MAX_ENTRIES,
        make: make,
        push: push,
        canUndo: canUndo,
        canRedo: canRedo,
        peekUndo: peekUndo,
        peekRedo: peekRedo,
        stepsFor: stepsFor,
        applyResult: applyResult
    };
}
