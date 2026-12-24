// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// What two folders side by side have in common. No Qt here, so the rules can
// be tested with Node.

function named(files) {
    const out = new Map();
    for (const file of files) out.set(file.name, file);
    return out;
}

const _file = entry => entry.kind !== "dir";

// The files whose size and time have to be known before the two compare: those
// both have by name, and, when both sides have others, those as well.
function asked(here, there) {
    const mine = named(here), other = named(there);
    const pairs = here.filter(file => { const twin = other.get(file.name); return twin && twin.path !== file.path && _file(file) && _file(twin); });
    const lone = here.filter(file => _file(file) && !other.has(file.name)), away = there.filter(file => _file(file) && !mine.has(file.name));
    return [].concat(...pairs.map(file => [file, other.get(file.name)]), lone.length && away.length ? lone.concat(away) : []);
}

const _known = (a, b) => a && b && !a.error && !b.error;
// A copy keeps the time, and some disks only count every second one.
const _timed = (a, b) => Math.abs(a.modified - b.modified) <= 2;

// The files only their content can tell of: as long as one on the other side,
// with another time or another name.
function unsure(here, there, factsOf) {
    const mine = named(here), other = named(there), out = [], sizes = new Map();
    const lone = here.filter(file => _file(file) && !other.has(file.name)), away = there.filter(file => _file(file) && !mine.has(file.name));
    for (const file of here) {
        const twin = other.get(file.name);
        if (!twin || !_file(file) || !_file(twin)) continue;
        const a = factsOf(file.path), b = factsOf(twin.path);
        if (_known(a, b) && a.size === b.size && a.size > 0 && !_timed(a, b)) out.push(file.path, twin.path);
    }
    const sizeOf = file => { const facts = factsOf(file.path); return facts && !facts.error ? facts.size : 0; };
    for (const file of away) sizes.set(sizeOf(file), (sizes.get(sizeOf(file)) || []).concat(file.path));
    sizes.delete(0);
    const met = new Set();
    for (const file of lone) if (sizes.has(sizeOf(file))) { out.push(file.path); met.add(sizeOf(file)); }
    for (const size of met) out.push(...sizes.get(size));
    return out;
}

// Name to sign for each side, in the words of lib/git.js, and the paths that
// are the same on both. A file is the same when its size and its time are, or
// when its content is: alike holds the groups the backend found. One that lies
// there under another name is no missing one. Nobody has looked into a folder
// both have, so nothing is said about it.
function compare(here, there, factsOf, alike) {
    const mine = named(here), other = named(there);
    const out = { here: {}, there: {}, same: [], onlyHere: [], onlyThere: [], differ: 0, renamed: 0 };
    const group = new Map();
    (alike || []).forEach((paths, i) => paths.forEach(path => group.set(path, i)));
    const waiting = new Map();
    for (const file of there) if (!mine.has(file.name) && group.has(file.path))
        waiting.set(group.get(file.path), (waiting.get(group.get(file.path)) || []).concat(file));
    const met = new Set();
    for (const file of here) {
        const twin = other.get(file.name);
        if (!twin) {
            const known = (waiting.get(group.get(file.path)) || []).shift();
            if (known) {
                out.here[file.name] = out.there[known.name] = "moved";
                out.same.push(file.path, known.path);
                met.add(known.path);
                out.renamed++;
                continue;
            }
            out.here[file.name] = "new";
            out.onlyHere.push(file.path);
            continue;
        }
        if (file.kind === "dir" && twin.kind === "dir") continue;
        const a = factsOf(file.path), b = factsOf(twin.path);
        if (_known(a, b) && a.size === b.size && (_timed(a, b) || a.size === 0 || group.has(file.path) && group.get(file.path) === group.get(twin.path))) {
            out.same.push(file.path, twin.path);
            continue;
        }
        out.here[file.name] = out.there[file.name] = "changed";
        out.differ++;
    }
    for (const file of there) if (!mine.has(file.name) && !met.has(file.path)) {
        out.there[file.name] = "new";
        out.onlyThere.push(file.path);
    }
    return out;
}

if (typeof module !== "undefined" && module.exports) module.exports = { asked: asked, unsure: unsure, compare: compare };
