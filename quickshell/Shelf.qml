// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// What lies on the shelf: files from any folder, to be moved or copied
// together. It keeps their paths and nothing else; the files stay where they
// are until they are put down. Nothing is drawn here.
import QtQuick
import "Singletons"
import "lib/shelf.js" as Rules

Item {
    id: root
    visible: false

    readonly property var paths: Config.shelf
    readonly property int count: paths.length
    // the same with what the disk says about each
    property var _said: []
    readonly property var rows: Rules.rows(root.paths, root._said)
    readonly property var present: root.rows.filter(row => !row.missing).map(row => row.path)
    // it is looked at, so it wants to be true
    property bool shown: false

    function holds(paths) { return paths.length > 0 && paths.every(path => root.paths.some(there => Rules.within(path, there))); }
    function put(paths) {
        const next = Rules.put(root.paths, paths);
        if (next.added) Config.setShelf(next.list);
        return next;
    }
    function take(paths) {
        const next = Rules.take(root.paths, paths);
        if (next.length !== root.paths.length) Config.setShelf(next);
    }
    // renamed: [{ from, to }]
    function follow(renamed) {
        const next = Rules.follow(root.paths, renamed);
        if (next.some((path, at) => path !== root.paths[at])) Config.setShelf(next);
    }
    function clear() { Config.setShelf([]); }

    onPathsChanged: root._look()
    onShownChanged: if (shown) root._look()
    function _look() {
        if (root.shown && root.count) Backend.stat(root.paths, stats => root._said = stats);
    }
}
