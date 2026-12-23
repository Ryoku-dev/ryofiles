// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// What two folders side by side have in common. No Qt here, so the rules can
// be tested with Node.

function named(files) {
    const out = new Map();
    for (const file of files) out.set(file.name, file);
    return out;
}

// The files both have by name: what has to be asked about before they compare.
function twins(here, there) {
    const other = named(there), out = [];
    for (const file of here) {
        const twin = other.get(file.name);
        if (twin && twin.path !== file.path && file.kind !== "dir" && twin.kind !== "dir") out.push(file, twin);
    }
    return out;
}

// Name to sign for each side, in the words of lib/git.js, and the paths that
// are the same on both. A file is the same when its size and its time are; a
// copy keeps the time, and some disks only count every second one. Nobody has
// looked into a folder both have, so nothing is said about it.
function compare(here, there, factsOf) {
    const mine = named(here), other = named(there);
    const out = { here: {}, there: {}, same: [], onlyHere: [], onlyThere: [], differ: 0 };
    for (const file of there) if (!mine.has(file.name)) {
        out.there[file.name] = "new";
        out.onlyThere.push(file.path);
    }
    for (const file of here) {
        const twin = other.get(file.name);
        if (!twin) {
            out.here[file.name] = "new";
            out.onlyHere.push(file.path);
            continue;
        }
        if (file.kind === "dir" && twin.kind === "dir") continue;
        const a = factsOf(file.path), b = factsOf(twin.path);
        if (a && b && !a.error && !b.error && a.size === b.size && Math.abs(a.modified - b.modified) <= 2) {
            out.same.push(file.path, twin.path);
            continue;
        }
        out.here[file.name] = out.there[file.name] = "changed";
        out.differ++;
    }
    return out;
}

if (typeof module !== "undefined" && module.exports) module.exports = { twins: twins, compare: compare };
