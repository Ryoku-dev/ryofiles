// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Session-only undo/redo history for file operations. Holds paths in memory
// only; the backend remains responsible for validating every path when an
// undo or redo command runs.
var MAX_ENTRIES = 50;

var KINDS = ["rename", "move", "trash", "restore", "copy", "link", "create", "permissions", "extract", "compress", "commit", "branch", "shrink", "recipe", "job"];

// what these made says how in its fields
var MADE = ["extract", "compress", "commit", "branch", "shrink"];

// A recipe is the parts of its steps, each one the entry that step would have made
// by itself. Git is no part of one, nor is a recipe.
function inRecipe(kind) { return kind !== "recipe" && kind !== "commit" && kind !== "branch" && kind !== "job"; }

function make() {
    return { undo: [], redo: [] };
}

function isPath(value) {
    return typeof value === "string" && value !== "";
}

function isMode(value) {
    return typeof value === "number" && Number.isInteger(value)
        && value >= 0 && value <= 0o777;
}

function validCreateCommand(command) {
    return command === "createFile" || command === "createFolder"
        || command === "createDocument";
}

function validItem(kind, item) {
    if (!item) return false;
    if (kind === "create")
        return isPath(item.path) && validCreateCommand(item.command);
    if (kind === "permissions")
        return isPath(item.path) && isMode(item.from) && isMode(item.to)
            && item.from !== item.to;
    if (MADE.indexOf(kind) >= 0 && !item.fields) return false;
    return isPath(item.from) && isPath(item.to) && item.from !== item.to;
}

function normalizeItem(kind, item) {
    if (kind === "create")
        return { path: item.path, command: item.command };
    if (kind === "permissions")
        return { path: item.path, from: item.from, to: item.to };
    // a new thing made from others: the request that makes it again
    if (MADE.indexOf(kind) >= 0)
        return { from: item.from, to: item.to, fields: item.fields };
    // the way back over two disks is a copy, and only asked for where the way there was one
    if (kind === "move" && item.across === true) return { from: item.from, to: item.to, across: true };
    return { from: item.from, to: item.to };
}

function normalizeEntry(entry) {
    if (!entry || KINDS.indexOf(entry.kind) < 0) return null;
    // a file job keeps its own record: its number, and what it did for the words
    if (entry.kind === "job")
        return isPath(entry.id) && isPath(entry.what) ? { kind: "job", id: entry.id, what: entry.what } : null;
    if (!entry.items || typeof entry.items.length !== "number") return null;
    if (entry.kind === "recipe") {
        var made = [];
        for (var p = 0; p < entry.items.length; p++) {
            var part = entry.items[p] && inRecipe(entry.items[p].kind) ? normalizeEntry(entry.items[p]) : null;
            if (part) made.push(part);
        }
        return made.length ? { kind: "recipe", name: typeof entry.name === "string" ? entry.name : "", items: made } : null;
    }
    var clean = [];
    for (var i = 0; i < entry.items.length; i++) {
        if (validItem(entry.kind, entry.items[i]))
            clean.push(normalizeItem(entry.kind, entry.items[i]));
    }
    if (!clean.length) return null;
    if (entry.kind === "create" && clean.length !== 1) return null;
    return { kind: entry.kind, items: clean };
}

function push(state, entry) {
    var base = state || make();
    var normalized = normalizeEntry(entry);
    if (!normalized) return base;
    // one job stands there once and keeps its place, however often it is told of
    if (normalized.kind === "job" && base.undo.some(function (other) { return other.id === normalized.id; })) return base;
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

// The request that puts source where dest was. A name taken there gave it another
// one on the way, and it gets its own back.
function placing(source, dest, more) {
    var fields = { path: source, target: dirname(dest) };
    if (basename(source) !== basename(dest)) fields.name = basename(dest);
    return Object.assign(fields, more);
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
// Create and permissions steps carry an explicit `record` for that same reason.
function stepsFor(entry, direction) {
    var normalized = normalizeEntry(entry);
    if (!normalized) return null;
    var isUndo = direction === "undo";
    if (!isUndo && direction !== "redo") return null;

    var kind = normalized.kind;
    // git does and undoes these, not a file operation
    if (kind === "commit" || kind === "branch" || kind === "job") return null;
    // the last thing done is the first to be taken back
    if (kind === "recipe") {
        var order = isUndo ? normalized.items.slice().reverse() : normalized.items;
        return { kind: kind, command: "recipe", name: normalized.name, parts: order.map(function (part) {
            return { part: part, plan: stepsFor(part, direction) };
        }) };
    }
    var steps = [];
    var command = kind;

    if (kind === "create") {
        var created = normalized.items[0];
        command = isUndo ? "trash" : created.command;
        steps.push({
            source: created.path,
            dest: created.path,
            fields: isUndo
                ? { path: created.path }
                : { path: dirname(created.path), name: basename(created.path) },
            record: { path: created.path, command: created.command },
            prune: isUndo ? created.path : null
        });
        return { kind: kind, command: command, steps: steps };
    }

    if (kind === "copy" || kind === "link") {
        command = isUndo ? "trash" : kind;
        for (var c = 0; c < normalized.items.length; c++) {
            var copyItem = normalized.items[c];
            steps.push({
                from: copyItem.from,
                to: copyItem.to,
                source: isUndo ? copyItem.to : copyItem.from,
                dest: isUndo ? copyItem.from : copyItem.to,
                fields: isUndo
                    ? { path: copyItem.to }
                    : kind === "copy" ? placing(copyItem.from, copyItem.to) : { path: copyItem.from, target: dirname(copyItem.to) },
                prune: isUndo ? copyItem.to : null
            });
        }
        return { kind: kind, command: command, steps: steps };
    }

    if (kind === "extract" || kind === "compress" || kind === "shrink") {
        command = isUndo ? "trash" : kind;
        for (var m = 0; m < normalized.items.length; m++) {
            var made = normalized.items[m];
            steps.push({
                from: made.from,
                to: made.to,
                source: isUndo ? made.to : made.from,
                dest: isUndo ? made.from : made.to,
                fields: isUndo ? { path: made.to } : made.fields,
                record: { from: made.from, to: made.to, fields: made.fields },
                prune: isUndo ? made.to : null
            });
        }
        return { kind: kind, command: command, steps: steps };
    }

    if (kind === "permissions") {
        command = "setPermissions";
        for (var p = 0; p < normalized.items.length; p++) {
            var permItem = normalized.items[p];
            steps.push({
                source: permItem.path,
                dest: permItem.path,
                fields: {
                    path: permItem.path,
                    perm: isUndo ? permItem.from : permItem.to
                },
                record: { path: permItem.path, from: permItem.from, to: permItem.to },
                prune: null
            });
        }
        return { kind: kind, command: command, steps: steps };
    }

    // many new names are one request: all of them or none
    if (kind === "rename" && normalized.items.length > 1) {
        var renamed = normalized.items.map(function (item) {
            return isUndo ? { from: item.to, to: item.from } : item;
        });
        steps.push({
            source: renamed[0].from,
            dest: renamed[0].to,
            fields: {
                paths: renamed.map(function (item) { return item.from; }),
                names: renamed.map(function (item) { return basename(item.to); })
            },
            renamed: renamed,
            items: normalized.items
        });
        return { kind: kind, command: "renameAll", steps: steps };
    }

    for (var i = 0; i < normalized.items.length; i++) {
        var item = normalized.items[i];
        var source = isUndo ? item.to : item.from;
        var dest = isUndo ? item.from : item.to;
        if (kind === "rename") {
            steps.push({
                from: item.from,
                to: item.to,
                source: source,
                dest: dest,
                fields: { path: source, name: basename(dest) }
            });
        } else if (kind === "move") {
            var step = {
                from: item.from,
                to: item.to,
                source: source,
                dest: dest,
                fields: placing(source, dest, item.across ? {} : { noCrossDevice: true })
            };
            if (item.across) step.across = true;
            steps.push(step);
        } else {
            // Trash entries store from = original path and to = trash path;
            // restore entries store the reverse. Restoring always acts on
            // the trash path, trashing always acts on the original path.
            var trashPath = kind === "trash" ? item.to : item.from;
            var originalPath = kind === "trash" ? item.from : item.to;
            var restoring = (kind === "trash") === isUndo;
            command = restoring ? "restoreTrashItem" : "trash";
            steps.push({
                from: item.from,
                to: item.to,
                source: source,
                dest: dest,
                // where its name was taken meanwhile it comes back beside that one
                fields: restoring ? { path: trashPath, conflict: "keep-both" } : { path: originalPath }
            });
        }
    }
    return { kind: kind, command: command, steps: steps };
}

// leftItems are those a stop left as they were: they stay the next to go.
function applyResult(state, direction, succeededItems, leftItems) {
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
            if (validItem(entry.kind, succeededItems[i]))
                clean.push(normalizeItem(entry.kind, succeededItems[i]));
        }
    }
    if (clean.length > 0 && (entry.kind !== "create" || clean.length === 1)) {
        nextTarget.push({ kind: entry.kind, items: clean });
        if (nextTarget.length > MAX_ENTRIES)
            nextTarget = nextTarget.slice(nextTarget.length - MAX_ENTRIES);
    }
    var rest = normalizeEntry({ kind: entry.kind, items: leftItems });
    if (rest) nextSource.push(rest);

    return isUndo
        ? { undo: nextSource, redo: nextTarget }
        : { undo: nextTarget, redo: nextSource };
}

// A recipe that was taken back or done again as far as it got. done and left are
// parts as they stand in the entry, oldest first: what went through, and what is
// still to go. Taking back leaves the earlier parts where they were, doing again
// the later ones.
function applyRecipe(state, direction, done, left) {
    var base = state || make();
    var isUndo = direction === "undo";
    if (!isUndo && direction !== "redo") return base;
    var source = isUndo ? base.undo : base.redo;
    var target = isUndo ? base.redo : base.undo;
    if (!source || !source.length) return base;

    var entry = source[source.length - 1];
    var nextSource = source.slice(0, source.length - 1);
    var nextTarget = target ? target.slice() : [];
    var rest = normalizeEntry({ kind: "recipe", name: entry.name, items: left });
    var went = normalizeEntry({ kind: "recipe", name: entry.name, items: done });
    if (rest) nextSource.push(rest);
    if (went) nextTarget.push(went);
    if (nextTarget.length > MAX_ENTRIES) nextTarget = nextTarget.slice(nextTarget.length - MAX_ENTRIES);
    return isUndo
        ? { undo: nextSource, redo: nextTarget }
        : { undo: nextTarget, redo: nextSource };
}

// A job of one side was taken back or done again: entry goes to the
// other side, a new one for a job that was made anew, none for one that is lost.
// By its id: the bubble may have put another one on top meanwhile.
function moveJob(state, direction, id, entry) {
    var base = state || make();
    var isUndo = direction === "undo";
    var from = isUndo ? base.undo : base.redo;
    var target = (isUndo ? base.redo : base.undo).slice();
    var source = from.filter(function (one) { return one.kind !== "job" || one.id !== id; });
    if (source.length === from.length) return base;
    var next = normalizeEntry(entry);
    if (next) target.push(next);
    return isUndo ? { undo: source, redo: target } : { undo: target, redo: source };
}

// Somebody else put a job back: it is one to do again, wherever it stood.
function putBack(state, id) {
    var base = state || make();
    var gone = base.undo.filter(function (entry) { return entry.id === id; });
    if (!gone.length) return base;
    return { undo: base.undo.filter(function (entry) { return entry.id !== id; }), redo: base.redo.concat(gone) };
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
        applyResult: applyResult,
        applyRecipe: applyRecipe,
        moveJob: moveJob,
        putBack: putBack
    };
}
