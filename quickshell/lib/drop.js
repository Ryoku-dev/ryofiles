// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// These are intent checks only. The backend resolves aliases and enforces
// destination confinement, recursion and no-overwrite at the point of use.
function accepts(paths, folder, current) {
    if (!Array.isArray(paths) || !paths.length || typeof folder !== "string" || folder[0] !== "/"
        || folder === current) return false;
    // Never quietly move just the rest of a selection onto one of its members.
    for (const path of paths) {
        if (typeof path !== "string" || path.length < 2 || path[0] !== "/"
            || path === folder || folder.startsWith(path + "/"))
            return false;
    }
    return true;
}

// Whether every one of these lies on one disk, so a move is a rename and one
// Undo brings it back. What is not known counts as another disk.
function oneDisk(stats) {
    return stats.length > 1 && stats.every(stat => !stat.error && stat.disk > 0 && stat.disk === stats[0].disk);
}

// Decode each URI once. Never turn hosts, relative paths, or a malformed
// member of a group into a different local copy request.
function localPaths(text) {
    if (typeof text !== "string" || !text.length) return { error: "empty" };
    if (text.length > 1024 * 1024) return { error: "limit" };
    // Qt's Set and Map look through all they hold for each entry, so a table
    const seen = Object.create(null), paths = [];
    for (const line of text.split(/\r?\n/)) {
        if (!line || line[0] === "#") continue;
        const match = /^file:(?:\/\/(?:localhost)?)?(\/[^?#\s]*)$/i.exec(line);
        if (!match || /%2f/i.test(line)) return { error: "invalid" };
        let path;
        try {
            path = decodeURIComponent(match[1]).replace(/\/$/, "");
        } catch (error) {
            return { error: "invalid" };
        }
        if (path.length > 4096) return { error: "long" };
        if (path.length < 2 || path.includes("\0")
            || path.includes("//") || /\/(?:\.|\.\.)(?:\/|$)/.test(path)) return { error: "invalid" };
        if (seen[path]) continue;
        seen[path] = true;
        if (paths.push(path) > 1024) return { error: "limit" };
    }
    return paths.length ? { paths: paths } : { error: "empty" };
}

// A filename cannot add a line to a confirmation or reverse the text
// around it. The operation still receives the original, unescaped path.
function displayPath(path) {
    return path.replace(/[\x00-\x1f\x7f-\x9f\u061c\u200e\u200f\u2028-\u202e\u2066-\u2069]/g,
        ch => "\\u" + ch.charCodeAt(0).toString(16).padStart(4, "0"));
}

if (typeof module !== "undefined" && module.exports)
    module.exports = { accepts: accepts, oneDisk: oneDisk, localPaths: localPaths, displayPath: displayPath };
