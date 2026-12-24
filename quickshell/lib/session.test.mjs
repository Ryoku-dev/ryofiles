// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const Session = require("./session.js");

{
    assert.equal(Session.parse(""), null);
    assert.equal(Session.parse("not json"), null);
    assert.equal(Session.parse("{}"), null);
    assert.equal(Session.parse('{"version":99,"tabs":[]}'), null);
    assert.equal(Session.parse('{"version":1,"tabs":[]}'), null);
    assert.equal(Session.parse('{"version":1,"tabs":[{"id":1,"path":"relative"}]}'), null);
}

{
    const state = {
        activeTabId: 2,
        tabs: [
            {
                id: 1,
                path: "/home/clem/Documents",
                history: ["/home/clem", "/home/clem/Documents"],
                historyIndex: 1,
                searchText: "keep",
                searchBarOpen: true,
                selectedPaths: ["/home/clem/Documents/keep.txt"],
                selectionAnchor: "/home/clem/Documents/keep.txt",
                searchActive: true,
                searchFilters: { type: "text", minSize: "1", maxSize: "2", date: "7d", content: "needle" }
            },
            {
                id: 2,
                path: "/home/clem/Projects/beta",
                history: ["/home/clem/Projects/alpha", "/home/clem/Projects/beta"],
                historyIndex: 1,
                selectedPaths: ["/home/clem/Projects/beta/deep.txt"],
                searchFilters: { type: "any", minSize: "", maxSize: "", date: "any", content: "" }
            }
        ]
    };
    const restored = Session.parse(Session.serialize(state));
    assert.equal(restored.activeTabId, 2);
    assert.equal(restored.tabs.length, 2);
    assert.deepEqual(restored.tabs[0].history, state.tabs[0].history);
    assert.equal(restored.tabs[0].historyIndex, 1);
    assert.equal(restored.tabs[0].searchActive, true);
    assert.deepEqual(restored.tabs[0].searchFilters, state.tabs[0].searchFilters);
    assert.deepEqual(restored.tabs[0].selectedPaths, state.tabs[0].selectedPaths);
    assert.equal(restored.tabs[0].selectionAnchor, state.tabs[0].selectionAnchor);
    assert.equal(restored.tabs[1].searchActive, false);
    assert.equal(restored.tabs[1].searchBarOpen, false);
}

{
    const restored = Session.parse(JSON.stringify({
        version: 1,
        activeTabId: 99,
        tabs: [
            { id: 1, path: "/a", history: ["/a", "/b"], historyIndex: 1 },
            { id: 1, path: "/c" },
            { id: 0, path: "/d" },
            { id: 4, path: "relative" },
            { id: 5, path: "/e", history: ["/e"], historyIndex: 99,
              searchText: "q", searchActive: true, searchBarOpen: false,
              searchFilters: { type: "bogus", date: "bogus", content: 7 },
              selectedPaths: ["/e", "/e", "relative", 3] }
        ]
    }));
    assert.equal(restored.activeTabId, 1);
    assert.deepEqual(restored.tabs.map(tab => tab.path), ["/a", "/c", "/d", "/e"]);
    assert.deepEqual(restored.tabs.map(tab => tab.id), [1, 2, 3, 5]);
    assert.equal(restored.tabs[0].historyIndex, 0);
    assert.deepEqual(restored.tabs[0].history, ["/a", "/b"]);
    assert.equal(restored.tabs[3].searchActive, true);
    assert.equal(restored.tabs[3].searchBarOpen, true);
    assert.equal(restored.tabs[3].searchFilters.type, "any");
    assert.equal(restored.tabs[3].searchFilters.date, "any");
    assert.equal(restored.tabs[3].searchFilters.content, "");
    assert.deepEqual(restored.tabs[3].selectedPaths, ["/e"]);
}

{
    const restored = Session.parse(JSON.stringify({
        version: 1,
        tabs: [
            { id: 1, path: "/a", searchText: "", searchActive: true,
              searchFilters: { type: "any", minSize: "", maxSize: "", date: "any", content: "" } },
            { id: 2, path: "trash:", history: ["trash:"], historyIndex: 0 },
            { id: 3, path: "~/Pictures", history: ["~/Pictures"], historyIndex: 0 }
        ]
    }));
    assert.equal(restored.tabs[0].searchActive, false);
    assert.equal(restored.tabs[1].path, "trash:");
    assert.equal(restored.tabs[2].path, "~/Pictures");
}

{
    const restored = Session.parse(JSON.stringify({
        version: 1,
        activeTabId: 1,
        tabs: [{
            id: 1,
            path: "/home/clem/Documents",
            history: ["~", "~/Documents"],
            historyIndex: 1,
            selectedPaths: ["~/Documents/a.txt"],
            selectionAnchor: "~/Documents/a.txt"
        }]
    }), "/home/clem");
    assert.equal(restored.tabs[0].path, "/home/clem/Documents");
    assert.deepEqual(restored.tabs[0].history, ["/home/clem", "/home/clem/Documents"]);
    assert.equal(restored.tabs[0].historyIndex, 1);
    assert.deepEqual(restored.tabs[0].selectedPaths, ["/home/clem/Documents/a.txt"]);
    assert.equal(restored.tabs[0].selectionAnchor, "/home/clem/Documents/a.txt");

    const saved = Session.parse(Session.serialize({
        activeTabId: 1,
        tabs: [{
            id: 1,
            path: "/home/clem/Documents",
            history: ["~", "~/Documents"],
            historyIndex: 1
        }]
    }, "/home/clem"), "/home/clem");
    assert.deepEqual(saved.tabs[0].history, ["/home/clem", "/home/clem/Documents"]);
    assert.equal(saved.tabs[0].historyIndex, 1);
}

{
    // a long session keeps the newest folders, not the first hundred
    const history = Array.from({ length: 150 }, (_, i) => "/d" + i);
    const saved = Session.parse(Session.serialize({
        activeTabId: 1, tabs: [{ id: 1, path: "/d149", history, historyIndex: 149 }]
    }, "/home/clem"), "/home/clem").tabs[0];
    assert.equal(saved.history[saved.historyIndex], "/d149");
    assert.equal(saved.history[saved.historyIndex - 1], "/d148");
}

console.log("ok session");

{
    // a kept search looks in a place of its own, for as long as the search lasts
    const tab = (extra) => Object.assign({ id: 1, path: "/home/a", searchText: "cats", searchActive: true }, extra);
    const placed = Session.parse(Session.serialize({ activeTabId: 1, tabs: [tab({ searchPlace: { scope: "everywhere", root: "/home/a/Pictures" } })] }));
    assert.deepEqual(placed.tabs[0].searchPlace, { scope: "everywhere", root: "/home/a/Pictures" });
    assert.equal(Session.parse(Session.serialize({ tabs: [tab({ searchPlace: { scope: "here", root: "~/Pictures" } })] }, "/home/a"), "/home/a").tabs[0].searchPlace.root, "/home/a/Pictures");
    for (const broken of [undefined, null, "x", { root: "relative" }, { scope: "here" }, { root: 4 }, []])
        assert.equal(Session.parse(Session.serialize({ tabs: [tab({ searchPlace: broken })] })).tabs[0].searchPlace, null);
    // with the search gone there is no place
    assert.equal(Session.parse(Session.serialize({ tabs: [tab({ searchActive: false, searchPlace: { scope: "here", root: "/home/a" } })] })).tabs[0].searchPlace, null);
    assert.equal(Session.parse(Session.serialize({ tabs: [tab({ searchPlace: { scope: "mars", root: "/x" } })] })).tabs[0].searchPlace.scope, "here");
}

{
    // the workspace that is open is remembered, and a wrong id is none
    const tabs = [{ id: 1, path: "/home/a" }];
    for (const good of [7, 1798000000]) assert.equal(Session.parse(Session.serialize({ tabs: tabs, workspace: good })).workspace, good);
    for (const bad of [0, -1, 1.5, "7", null, undefined, 3e9]) assert.equal(Session.parse(Session.serialize({ tabs: tabs, workspace: bad })).workspace, 0);
    assert.equal(Session.parse(JSON.stringify({ version: 1, tabs: tabs })).workspace, 0);
}

{
    // a workspace keeps the tabs and not what was chosen in them
    const history = Array.from({ length: 40 }, (_, i) => "/home/a/d" + i);
    const state = { activeTabId: 2, tabs: [
        { id: 1, path: "/home/a/d39", history: history, historyIndex: 39, selectedPaths: ["/home/a/d39/x"], selectionAnchor: "/home/a/d39/x", searchText: "cats", searchActive: true, searchResults: [{ path: "/big" }], files: [{ name: "big" }] },
        { id: 2, path: "/home/a/Pictures", history: ["/home/a", "/home/a/Pictures"], historyIndex: 1 }] };
    const data = Session.workspace(state, "/home/a/Music", ["/home/a/x.txt", "/home/a/x.txt", "relative", 5], "/home/a");
    assert.deepEqual(Object.keys(data), ["session", "beside", "shelf"]);
    assert.equal(data.session.activeTabId, 2);
    assert.equal(data.session.workspace, undefined);
    assert.deepEqual(data.session.tabs.map(tab => tab.path), ["/home/a/d39", "/home/a/Pictures"]);
    assert.deepEqual(data.session.tabs[0].selectedPaths, []);
    assert.equal(data.session.tabs[0].searchText, "cats");
    assert.equal(data.session.tabs[0].history.length, 12);
    assert.equal(data.session.tabs[0].history[data.session.tabs[0].historyIndex], "/home/a/d39");
    assert.equal(JSON.stringify(data).includes("/big"), false);
    assert.equal(data.beside, "/home/a/Music");
    assert.deepEqual(data.shelf, ["/home/a/x.txt"]);
    // a way back from the middle keeps a little of what lies ahead
    const middle = Session.workspace({ tabs: [{ id: 1, path: history[20], history: history, historyIndex: 20 }] }, "", [], "/home/a").session.tabs[0];
    assert.equal(middle.history[middle.historyIndex], history[20]);
    assert.ok(middle.history.length === 12 && middle.historyIndex < 11);

    // it comes back through the checks of a session
    const back = Session.readWorkspace(JSON.parse(JSON.stringify(data)), "/home/a");
    assert.deepEqual(back.session.tabs.map(tab => tab.path), ["/home/a/d39", "/home/a/Pictures"]);
    assert.equal(back.session.activeTabId, 2);
    assert.equal(back.beside, "/home/a/Music");
    assert.equal(Session.sameWorkspace(data, JSON.parse(JSON.stringify(data)), "/home/a"), true);

    // a file somebody else wrote: what is wrong is left out, and nothing breaks
    for (const raw of [undefined, null, 4, "x", [], {}, { session: 4 }, { session: { version: 2, tabs: [] } }, { session: { version: 1, tabs: [{ path: "relative" }] } }, { session: { version: 1, tabs: [] } }]) {
        const read = Session.readWorkspace(raw);
        assert.equal(read.session, null);
        assert.equal(read.beside, "");
        assert.deepEqual(read.shelf, []);
    }
    const mixed = Session.readWorkspace({ session: { version: 1, tabs: [{ id: 1, path: "/a" }, { path: 9 }, null, { id: 1, path: "/b" }] }, beside: "nope", shelf: ["/x", "y", { a: 1 }, "/x"] });
    assert.deepEqual(mixed.session.tabs.map(tab => tab.path), ["/a", "/b"]);
    assert.notEqual(mixed.session.tabs[0].id, mixed.session.tabs[1].id);
    assert.equal(mixed.beside, "");
    assert.deepEqual(mixed.shelf, ["/x"]);
    assert.equal(Session.readWorkspace({ shelf: new Array(900).fill(0).map((_, i) => "/f" + i) }).shelf.length, 500);

    // the same tabs in the same order, the same second folder and the same shelf: no difference
    const open = tabs => Session.workspace({ activeTabId: 1, tabs: tabs }, "/home/a/Music", ["/home/a/x.txt"], "/home/a");
    const two = [{ id: 1, path: "/home/a" }, { id: 2, path: "/home/a/Pictures" }];
    assert.equal(Session.sameWorkspace(open(two), open(two.map(tab => Object.assign({ selectedPaths: ["/home/a/f"], searchText: "x" }, tab, { id: tab.id + 5 }))), "/home/a"), true);
    assert.equal(Session.sameWorkspace(open(two), open(two.slice().reverse()), "/home/a"), false);
    assert.equal(Session.sameWorkspace(open(two), open(two.slice(0, 1)), "/home/a"), false);
    assert.equal(Session.sameWorkspace(open(two), Session.workspace({ tabs: two }, "", ["/home/a/x.txt"], "/home/a"), "/home/a"), false);
    assert.equal(Session.sameWorkspace(open(two), Session.workspace({ tabs: two }, "/home/a/Music", [], "/home/a"), "/home/a"), false);
    assert.equal(Session.sameWorkspace(open(two), Session.workspace({ tabs: two }, "/home/a/Music", ["/home/a/x.txt", "/home/a/y"], "/home/a"), "/home/a"), false);
    // a broken one differs from any real window
    assert.equal(Session.sameWorkspace({}, open(two), "/home/a"), false);
    console.log("ok workspaces");
}
