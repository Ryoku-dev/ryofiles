// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The shelf holds the paths of files from anywhere, to be moved or copied
// together. No Qt here, so the rules can be tested with Node.
var most = 500;

function within(path, root) { return path === root || path.startsWith(root === "/" ? "/" : root + "/"); }

// What is new goes to the end. What lies in a folder that is there goes along
// with it, so it is not there twice. added counts, left is what had no room.
function put(list, paths) {
    let next = list.slice(), added = 0, left = 0;
    for (const path of paths) {
        if (next.some(there => within(path, there))) continue;
        next = next.filter(there => !within(there, path));
        if (next.length >= most) { left++; continue; }
        next.push(path);
        added++;
    }
    return { list: next, added: added, left: left };
}

// These paths are gone, and so is what was in them.
function take(list, paths) { return list.filter(path => !paths.some(gone => within(path, gone))); }

// Things got other names, themselves or a folder above them. All at once: one
// may have now what another was called.
function follow(list, renamed) {
    return list.map(path => {
        const step = renamed.find(step => within(path, step.from));
        return step ? step.to + path.slice(step.from.length) : path;
    });
}

// What the list shows: the paths in their order with what the disk says.
function rows(list, stats) {
    const by = {};
    for (const stat of stats) by[stat.path] = stat;
    return list.map(path => {
        const stat = by[path] || {}, cut = path.lastIndexOf("/");
        return {
            path: path, name: path.slice(cut + 1), folder: path.slice(0, cut) || "/",
            kind: stat.type || stat.kind || "file", linkKind: stat.targetKind || "", size: stat.kind === "dir" ? 0 : stat.size || 0,
            modified: stat.modified || 0, hidden: false,
            // on a disk that is not here now, or gone behind the window's back
            missing: !!stat.error
        };
    });
}

if (typeof module !== "undefined" && module.exports) module.exports = { most: most, put: put, take: take, follow: follow, rows: rows };
