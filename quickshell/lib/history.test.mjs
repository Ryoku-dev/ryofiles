// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const History = require("./history.js");

let state = History.make();
assert.equal(History.canUndo(state), false);
assert.equal(History.canRedo(state), false);
assert.equal(History.peekUndo(state), null);
assert.equal(History.peekRedo(state), null);

// Unsupported or empty entries are ignored.
for (const bad of [
    null,
    { kind: "deleteTrashItem", items: [{ from: "/a", to: "/b" }] },
    { kind: "emptyTrash", items: [{ from: "/a", to: "/b" }] },
    { kind: "rename", items: [] },
    { kind: "rename", items: [{ from: "/a", to: "/a" }] },
    { kind: "rename", items: [{ from: "/a", to: "/b" }, { from: "/c", to: "/d" }] },
    { kind: "move", items: [{ from: "", to: "/b" }] }
]) {
    state = History.push(state, bad);
    assert.equal(History.canUndo(state), false);
}

// Push rename and verify undo/redo steps.
state = History.push(state, { kind: "rename", items: [{ from: "/dir/a.txt", to: "/dir/b.txt" }] });
assert.equal(History.canUndo(state), true);
assert.equal(History.canRedo(state), false);
assert.equal(History.peekUndo(state).kind, "rename");

const undoRename = History.stepsFor(History.peekUndo(state), "undo");
assert.equal(undoRename.command, "rename");
assert.deepEqual(undoRename.steps, [{
    from: "/dir/a.txt",
    to: "/dir/b.txt",
    source: "/dir/b.txt",
    dest: "/dir/a.txt",
    fields: { path: "/dir/b.txt", name: "a.txt" }
}]);

state = History.applyResult(state, "undo", undoRename.steps);
assert.equal(History.canUndo(state), false);
assert.equal(History.canRedo(state), true);
assert.equal(History.peekRedo(state).kind, "rename");

const redoRename = History.stepsFor(History.peekRedo(state), "redo");
assert.deepEqual(redoRename.steps[0].fields, { path: "/dir/a.txt", name: "b.txt" });

state = History.applyResult(state, "redo", redoRename.steps);
assert.equal(History.canUndo(state), true);
assert.equal(History.canRedo(state), false);

// Multi-item move + root dirname handling + partial undo.
state = History.push(state, {
    kind: "move",
    items: [
        { from: "/a.txt", to: "/sub/a.txt" },
        { from: "/b.txt", to: "/sub/b.txt" }
    ]
});
const undoMove = History.stepsFor(History.peekUndo(state), "undo");
assert.equal(undoMove.command, "move");
assert.deepEqual(undoMove.steps.map(s => s.fields), [
    { path: "/sub/a.txt", target: "/", noCrossDevice: true },
    { path: "/sub/b.txt", target: "/", noCrossDevice: true }
]);

// Partial undo keeps only the item that moved back on the redo stack.
state = History.applyResult(state, "undo", [undoMove.steps[0]]);
assert.equal(History.canRedo(state), true);
assert.deepEqual(History.peekRedo(state).items, [{ from: "/a.txt", to: "/sub/a.txt" }]);
assert.equal(History.peekUndo(state).kind, "rename");

// New edit clears redo stack.
state = History.push(state, { kind: "rename", items: [{ from: "/x", to: "/y" }] });
assert.equal(History.canRedo(state), false);

// Complete failure pops the entry without pushing onto redo.
state = History.applyResult(state, "undo", []);
assert.equal(History.canRedo(state), false);
assert.equal(History.peekUndo(state).kind, "rename");

// Trash and restore entries swap between original and Trash paths.
let trashState = History.push(History.make(), {
    kind: "trash",
    items: [{ from: "/docs/a.txt", to: "/home/.local/share/Trash/files/a.txt" }]
});
assert.equal(History.peekUndo(trashState).kind, "trash");
const undoTrash = History.stepsFor(History.peekUndo(trashState), "undo");
assert.equal(undoTrash.command, "restoreTrashItem");
assert.deepEqual(undoTrash.steps[0].fields, { path: "/home/.local/share/Trash/files/a.txt" });
trashState = History.applyResult(trashState, "undo", undoTrash.steps);
assert.equal(History.peekRedo(trashState).kind, "trash");
const redoTrash = History.stepsFor(History.peekRedo(trashState), "redo");
assert.equal(redoTrash.command, "trash");
assert.deepEqual(redoTrash.steps[0].fields, { path: "/docs/a.txt" });
trashState = History.applyResult(trashState, "redo", redoTrash.steps);
assert.equal(History.peekUndo(trashState).kind, "trash");

let restoreState = History.push(History.make(), {
    kind: "restore",
    items: [{ from: "/home/.local/share/Trash/files/a.txt", to: "/docs/a.txt" }]
});
assert.equal(History.peekUndo(restoreState).kind, "restore");
const undoRestore = History.stepsFor(History.peekUndo(restoreState), "undo");
assert.equal(undoRestore.command, "trash");
assert.deepEqual(undoRestore.steps[0].fields, { path: "/docs/a.txt" });
restoreState = History.applyResult(restoreState, "undo", undoRestore.steps);
assert.equal(History.peekRedo(restoreState).kind, "restore");
const redoRestore = History.stepsFor(History.peekRedo(restoreState), "redo");
assert.equal(redoRestore.command, "restoreTrashItem");
assert.deepEqual(redoRestore.steps[0].fields, { path: "/home/.local/share/Trash/files/a.txt" });

// History stack is bounded at MAX_ENTRIES.
let full = History.make();
for (let i = 0; i < History.MAX_ENTRIES + 10; i++) {
    full = History.push(full, { kind: "rename", items: [{ from: `/d/${i}`, to: `/d/${i}b` }] });
}
assert.equal(full.undo.length, History.MAX_ENTRIES);
assert.equal(full.undo[0].items[0].from, "/d/10");

console.log("ok history");
