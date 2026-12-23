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
