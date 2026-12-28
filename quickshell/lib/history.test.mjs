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
    { kind: "move", items: [{ from: "", to: "/b" }] },
    { kind: "copy", items: [{ from: "/a", to: "/a" }] },
    { kind: "link", items: [{ from: "/a", to: "" }] },
    { kind: "create", items: [{ path: "/docs/a", command: "delete" }] },
    { kind: "create", items: [{ path: "", command: "createFile" }] },
    { kind: "create", items: [
        { path: "/docs/a", command: "createFile" },
        { path: "/docs/b", command: "createFile" }
    ] },
    { kind: "permissions", items: [{ path: "/a", from: 0o644, to: 0o644 }] },
    { kind: "permissions", items: [{ path: "/a", from: 0o644, to: 0o1000 }] }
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

// A name that was taken gave the file another one on its way: it gets its own back,
// and doing it again lands under the same one. A copy done again does so too.
const crowded = { from: "/a/x.txt", to: "/b/x (1).txt" };
const crowdedMove = History.push(History.make(), { kind: "move", items: [crowded] });
assert.deepEqual(History.stepsFor(History.peekUndo(crowdedMove), "undo").steps[0].fields, { path: "/b/x (1).txt", target: "/a", name: "x.txt", noCrossDevice: true });
assert.deepEqual(History.stepsFor(History.peekUndo(crowdedMove), "redo").steps[0].fields, { path: "/a/x.txt", target: "/b", name: "x (1).txt", noCrossDevice: true });
// Over two disks the way back is a copy too, also when it is done again.
let far = History.push(History.make(), { kind: "move", items: [{ from: "/a/x", to: "/stick/x", across: true }, { from: "/a/y", to: "/b/y" }] });
for (const way of ["undo", "redo"]) {
    const plan = History.stepsFor(way === "undo" ? History.peekUndo(far) : History.peekRedo(far), way);
    assert.deepEqual(plan.steps.map(step => step.fields.noCrossDevice), [undefined, true], way);
    far = History.applyResult(far, way, plan.steps);
}
assert.equal(History.peekUndo(far).items[0].across, true);
const crowdedCopy = History.push(History.make(), { kind: "copy", items: [crowded] });
assert.deepEqual(History.stepsFor(History.peekUndo(crowdedCopy), "redo").steps[0].fields, { path: "/a/x.txt", target: "/b", name: "x (1).txt" });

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
assert.deepEqual(undoTrash.steps[0].fields, { path: "/home/.local/share/Trash/files/a.txt", conflict: "keep-both" });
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
assert.deepEqual(redoRestore.steps[0].fields, { path: "/home/.local/share/Trash/files/a.txt", conflict: "keep-both" });

// Create is undone by trashing the created item and redone with its command.
let createState = History.push(History.make(), {
    kind: "create",
    items: [{ path: "/docs/New Folder", command: "createFolder" }]
});
const undoCreate = History.stepsFor(History.peekUndo(createState), "undo");
assert.equal(undoCreate.command, "trash");
assert.deepEqual(undoCreate.steps, [{
    source: "/docs/New Folder",
    dest: "/docs/New Folder",
    fields: { path: "/docs/New Folder" },
    record: { path: "/docs/New Folder", command: "createFolder" },
    prune: "/docs/New Folder"
}]);
createState = History.applyResult(createState, "undo", undoCreate.steps.map(s => s.record));
assert.equal(History.peekRedo(createState).kind, "create");
const redoCreate = History.stepsFor(History.peekRedo(createState), "redo");
assert.equal(redoCreate.command, "createFolder");
assert.deepEqual(redoCreate.steps[0].fields, { path: "/docs", name: "New Folder" });
assert.equal(redoCreate.steps[0].prune, null);
createState = History.applyResult(createState, "redo", redoCreate.steps.map(s => s.record));
assert.equal(History.peekUndo(createState).kind, "create");

// Copy and link are undone by trashing the created destination and redone
// from the original source into the same folder.
let copyState = History.push(History.make(), {
    kind: "copy",
    items: [{ from: "/docs/a.txt", to: "/docs/sub/a.txt" }]
});
const undoCopy = History.stepsFor(History.peekUndo(copyState), "undo");
assert.equal(undoCopy.command, "trash");
assert.deepEqual(undoCopy.steps[0].fields, { path: "/docs/sub/a.txt" });
assert.equal(undoCopy.steps[0].prune, "/docs/sub/a.txt");
copyState = History.applyResult(copyState, "undo", undoCopy.steps);
const redoCopy = History.stepsFor(History.peekRedo(copyState), "redo");
assert.equal(redoCopy.command, "copy");
assert.deepEqual(redoCopy.steps[0].fields, { path: "/docs/a.txt", target: "/docs/sub" });
assert.equal(redoCopy.steps[0].prune, null);
copyState = History.applyResult(copyState, "redo", redoCopy.steps);
assert.equal(History.peekUndo(copyState).kind, "copy");

let linkState = History.push(History.make(), {
    kind: "link",
    items: [{ from: "/docs/a.txt", to: "/docs/a.txt" }]
});
assert.equal(History.canUndo(linkState), false);
linkState = History.push(History.make(), {
    kind: "link",
    items: [{ from: "/docs/a.txt", to: "/docs/sub/a.txt" }]
});
const undoLink = History.stepsFor(History.peekUndo(linkState), "undo");
assert.equal(undoLink.command, "trash");
assert.deepEqual(undoLink.steps[0].fields, { path: "/docs/sub/a.txt" });
linkState = History.applyResult(linkState, "undo", undoLink.steps);
const redoLink = History.stepsFor(History.peekRedo(linkState), "redo");
assert.equal(redoLink.command, "link");
assert.deepEqual(redoLink.steps[0].fields, { path: "/docs/a.txt", target: "/docs/sub" });
assert.equal(redoLink.steps[0].prune, null);

// What was made from others goes to the Trash, and is made again as it was asked.
const wish = { path: "/docs/a.zip", target: "/docs" };
let madeState = History.push(History.make(), { kind: "extract", items: [{ from: "/docs/a.zip", to: "/docs/a", fields: wish }] });
const undoMade = History.stepsFor(History.peekUndo(madeState), "undo");
assert.equal(undoMade.command, "trash");
assert.deepEqual(undoMade.steps[0].fields, { path: "/docs/a" });
madeState = History.applyResult(madeState, "undo", undoMade.steps.map(s => s.record));
const redoMade = History.stepsFor(History.peekRedo(madeState), "redo");
assert.equal(redoMade.command, "extract");
assert.deepEqual(redoMade.steps[0].fields, wish);
assert.equal(History.push(History.make(), { kind: "compress", items: [{ from: "/a", to: "/a.zip" }] }).undo.length, 0);

// Permission edits restore the previous mode on undo and reapply the new
// mode on redo, for each item in a group.
let permState = History.push(History.make(), {
    kind: "permissions",
    items: [
        { path: "/docs/a.txt", from: 0o644, to: 0o744 },
        { path: "/docs/b.txt", from: 0o644, to: 0o744 }
    ]
});
const undoPerm = History.stepsFor(History.peekUndo(permState), "undo");
assert.equal(undoPerm.command, "setPermissions");
assert.deepEqual(undoPerm.steps.map(s => s.fields), [
    { path: "/docs/a.txt", perm: 0o644 },
    { path: "/docs/b.txt", perm: 0o644 }
]);
assert.deepEqual(undoPerm.steps.map(s => s.prune), [null, null]);
permState = History.applyResult(permState, "undo", undoPerm.steps.map(s => s.record));
assert.equal(History.peekRedo(permState).kind, "permissions");
const redoPerm = History.stepsFor(History.peekRedo(permState), "redo");
assert.equal(redoPerm.command, "setPermissions");
assert.deepEqual(redoPerm.steps.map(s => s.fields), [
    { path: "/docs/a.txt", perm: 0o744 },
    { path: "/docs/b.txt", perm: 0o744 }
]);
permState = History.applyResult(permState, "redo", redoPerm.steps.map(s => s.record));
assert.equal(History.peekUndo(permState).kind, "permissions");

// History stack is bounded at MAX_ENTRIES.
let full = History.make();
for (let i = 0; i < History.MAX_ENTRIES + 10; i++) {
    full = History.push(full, { kind: "rename", items: [{ from: `/d/${i}`, to: `/d/${i}b` }] });
}
assert.equal(full.undo.length, History.MAX_ENTRIES);
assert.equal(full.undo[0].items[0].from, "/d/10");


// Many new names go back in one request, and on again.
{
    const items = [{ from: "/d/a", to: "/d/b" }, { from: "/d/b", to: "/d/c" }];
    const state = History.push(History.make(), { kind: "rename", items: items });
    const undo = History.stepsFor(History.peekUndo(state), "undo"), redo = History.stepsFor(History.peekUndo(state), "redo");
    assert.deepEqual([undo.command, undo.steps.length, undo.steps[0].fields], ["renameAll", 1, { paths: ["/d/b", "/d/c"], names: ["a", "b"] }]);
    assert.deepEqual(redo.steps[0].fields, { paths: ["/d/a", "/d/b"], names: ["b", "c"] });
    assert.deepEqual(undo.steps[0].renamed, [{ from: "/d/b", to: "/d/a" }, { from: "/d/c", to: "/d/b" }]);
    assert.deepEqual(History.peekRedo(History.applyResult(state, "undo", undo.steps[0].items)), { kind: "rename", items: items });
}

// A commit is remembered with its words, and never becomes a file operation.
{
    const entry = { kind: "commit", items: [{ from: "/repo", to: "abc", fields: { text: "words" } }] };
    const state = History.push(History.make(), entry);
    assert.deepEqual(History.peekUndo(state), entry);
    assert.equal(History.stepsFor(entry, "undo"), null);
    assert.equal(History.stepsFor(entry, "redo"), null);
    assert.equal(History.canUndo(History.push(History.make(), { kind: "commit", items: [{ from: "/repo", to: "abc" }] })), false);
    assert.deepEqual(History.applyResult(state, "undo", entry.items).redo, [entry]);
}

// A recipe is one entry that holds the entries of its steps. Taking it back runs them
// the other way round, the last first.
{
    const parts = [
        { kind: "create", items: [{ path: "/q/2026-12", command: "createFolder" }] },
        { kind: "shrink", items: [{ from: "/p/a.jpg", to: "/p/a 1920.jpg", fields: { path: "/p/a.jpg", longest: 1920, quality: 82 } }] },
        { kind: "move", items: [{ from: "/p/a 1920.jpg", to: "/q/2026-12/a 1920.jpg" }] },
        { kind: "trash", items: [{ from: "/p/a.jpg", to: "/trash/a.jpg" }] }
    ];
    const entry = { kind: "recipe", name: "Web", items: parts };
    let state = History.push(History.make(), entry);
    assert.deepEqual(History.peekUndo(state), entry);
    const undo = History.stepsFor(entry, "undo");
    assert.deepEqual(undo.parts.map(one => [one.part.kind, one.plan.command]), [["trash", "restoreTrashItem"], ["move", "move"], ["shrink", "trash"], ["create", "trash"]]);
    assert.deepEqual(undo.parts[2].plan.steps[0].fields, { path: "/p/a 1920.jpg" });
    assert.deepEqual(undo.parts[1].plan.steps[0].fields, { path: "/q/2026-12/a 1920.jpg", target: "/p", noCrossDevice: true });
    const redo = History.stepsFor(entry, "redo");
    assert.deepEqual(redo.parts.map(one => [one.part.kind, one.plan.command]), [["create", "createFolder"], ["shrink", "shrink"], ["move", "move"], ["trash", "trash"]]);
    assert.deepEqual(redo.parts[1].plan.steps[0].fields, { path: "/p/a.jpg", longest: 1920, quality: 82 });
    assert.deepEqual(redo.parts[0].plan.steps[0].fields, { path: "/q", name: "2026-12" });

    // all of it taken back: it moves to the other side whole
    let after = History.applyRecipe(state, "undo", parts, []);
    assert.equal(after.undo.length, 0);
    assert.deepEqual(History.peekRedo(after), entry);
    assert.deepEqual(History.peekUndo(History.applyRecipe(after, "redo", parts, [])), entry);

    // it stopped after two: the first two stay to be taken back, the others can be done again
    after = History.applyRecipe(state, "undo", parts.slice(2), parts.slice(0, 2));
    assert.deepEqual(History.peekUndo(after).items.map(part => part.kind), ["create", "shrink"]);
    assert.deepEqual(History.peekRedo(after).items.map(part => part.kind), ["move", "trash"]);
    assert.equal(History.peekUndo(after).name, "Web");
    // nothing went through: it stays where it was
    after = History.applyRecipe(state, "undo", [], parts);
    assert.deepEqual(History.peekUndo(after), entry);
    assert.equal(History.canRedo(after), false);

    // a recipe is no part of a recipe, nor is git, and a part that is nothing is dropped
    assert.equal(History.push(History.make(), { kind: "recipe", items: [{ kind: "recipe", items: parts }] }).undo.length, 0);
    assert.equal(History.push(History.make(), { kind: "recipe", items: [{ kind: "commit", items: [{ from: "/r", to: "a", fields: {} }] }, { kind: "move", items: [] }] }).undo.length, 0);
    assert.deepEqual(History.peekUndo(History.push(History.make(), { kind: "recipe", items: [{ kind: "move", items: [] }, parts[2]] })).items, [parts[2]]);
    assert.equal(History.peekUndo(History.push(History.make(), { kind: "recipe", items: [parts[2]] })).name, "");
}

// What a picture made smaller left is a new file: taking it back puts that into the Trash.
{
    const entry = { kind: "shrink", items: [{ from: "/p/a.jpg", to: "/p/a 1920.jpg", fields: { path: "/p/a.jpg", longest: 1920, quality: 82 } }] };
    assert.equal(History.stepsFor(entry, "undo").command, "trash");
    assert.equal(History.stepsFor(entry, "redo").command, "shrink");
    assert.equal(History.canUndo(History.push(History.make(), { kind: "shrink", items: [{ from: "/p/a.jpg", to: "/p/b.jpg" }] })), false);
}
console.log("ok history");

// a file job stands once, moves between the sides, and another may put it back
// a stop on the way back: what went is one to do again, the rest is still one to take back
{
    const History = createRequire(import.meta.url)("./history.js");
    const [a, b] = ["a", "b"].map(name => ({ from: "/x/" + name, to: "/y/" + name, across: true }));
    const state = History.push(History.make(), { kind: "move", items: [a, b] });
    const half = History.applyResult(state, "undo", [a], [b]);
    assert.deepEqual([half.undo, half.redo], [[{ kind: "move", items: [b] }], [{ kind: "move", items: [a] }]]);
    assert.deepEqual(History.applyResult(state, "undo", [], [a, b]), state);
    console.log("ok a stop on the way back");
}

{
    const History = createRequire(import.meta.url)("./history.js");
    const job = { kind: "job", id: "AAAAAAAAAAAA", what: "rename" };
    let state = History.push(History.push(History.make(), job), job);
    assert.equal(state.undo.length, 1);
    // told of again, it keeps its place: Undo goes from the newest to the oldest
    const three = ["A", "B", "C"].reduce((sum, id) => History.push(sum, { ...job, id }), History.make());
    assert.deepEqual(History.push(History.push(three, { ...job, id: "A" }), { ...job, id: "B" }).undo.map(one => one.id), ["A", "B", "C"]);
    assert.equal(History.push(History.make(), { kind: "job", id: "" }).undo.length, 0);
    assert.equal(History.stepsFor(job, "undo"), null);
    state = History.moveJob(state, "undo", job.id, job);
    assert.deepEqual([state.undo.length, state.redo[0].id], [0, job.id]);
    state = History.moveJob({ ...state, redo: [...state.redo, { ...job, id: "CCCCCCCCCCCC" }] }, "redo", job.id, { ...job, id: "BBBBBBBBBBBB" });
    assert.equal(state.redo.pop().id, "CCCCCCCCCCCC");
    assert.deepEqual([state.undo[0].id, state.redo.length], ["BBBBBBBBBBBB", 0]);
    state = History.putBack(state, "BBBBBBBBBBBB");
    assert.deepEqual([state.undo.length, state.redo.length], [0, 1]);
    assert.equal(History.putBack(state, "BBBBBBBBBBBB"), state);
    console.log("ok a file job in the history");
}
