// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// What two folders side by side have in common. No Qt here, so the rules can
// be tested with Node.

// Qt's Set and Map look through all they hold for each entry, so tables here
function named(files) {
    const out = Object.create(null);
    for (const file of files) out[file.name] = file;
    return out;
}

const _file = entry => entry.kind !== "dir";

// The files whose size and time have to be known before the two compare: those
// both have by name, and, when both sides have others, those as well.
function asked(here, there) {
    const mine = named(here), other = named(there);
    const pairs = here.filter(file => { const twin = other[file.name]; return twin && twin.path !== file.path && _file(file) && _file(twin); });
    const lone = here.filter(file => _file(file) && !other[file.name]), away = there.filter(file => _file(file) && !mine[file.name]);
    return [].concat(...pairs.map(file => [file, other[file.name]]), lone.length && away.length ? lone.concat(away) : []);
}

const _known = (a, b) => a && b && !a.error && !b.error;
// A copy keeps the time, and some disks only count every second one.
const _timed = (a, b) => Math.abs(a.modified - b.modified) <= 2;

// The files only their content can tell of: as long as one on the other side,
// with another time or another name.
function unsure(here, there, factsOf) {
    const mine = named(here), other = named(there), out = [], sizes = Object.create(null);
    const lone = here.filter(file => _file(file) && !other[file.name]), away = there.filter(file => _file(file) && !mine[file.name]);
    for (const file of here) {
        const twin = other[file.name];
        if (!twin || !_file(file) || !_file(twin)) continue;
        const a = factsOf(file.path), b = factsOf(twin.path);
        if (_known(a, b) && a.size === b.size && a.size > 0 && !_timed(a, b)) out.push(file.path, twin.path);
    }
    const sizeOf = file => { const facts = factsOf(file.path); return facts && !facts.error ? facts.size : 0; };
    for (const file of away) (sizes[sizeOf(file)] = sizes[sizeOf(file)] || []).push(file.path);
    delete sizes[0];
    // met keeps the order the sizes were met in: a table would give numbers ascending
    const met = [], seen = Object.create(null);
    for (const file of lone) {
        const size = sizeOf(file);
        if (!sizes[size]) continue;
        out.push(file.path);
        if (!seen[size]) { seen[size] = true; met.push(size); }
    }
    for (const size of met) out.push(...sizes[size]);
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
    const group = Object.create(null);
    (alike || []).forEach((paths, i) => paths.forEach(path => { group[path] = i; }));
    const waiting = Object.create(null);
    for (const file of there) if (!mine[file.name] && group[file.path] !== undefined)
        (waiting[group[file.path]] = waiting[group[file.path]] || []).push(file);
    const met = Object.create(null);
    for (const file of here) {
        const twin = other[file.name];
        if (!twin) {
            const known = (waiting[group[file.path]] || []).shift();
            if (known) {
                out.here[file.name] = out.there[known.name] = "moved";
                out.same.push(file.path, known.path);
                met[known.path] = true;
                out.renamed++;
                continue;
            }
            out.here[file.name] = "new";
            out.onlyHere.push(file.path);
            continue;
        }
        if (file.kind === "dir" && twin.kind === "dir") continue;
        const a = factsOf(file.path), b = factsOf(twin.path);
        if (_known(a, b) && a.size === b.size && (_timed(a, b) || a.size === 0 || group[file.path] !== undefined && group[file.path] === group[twin.path])) {
            out.same.push(file.path, twin.path);
            continue;
        }
        out.here[file.name] = out.there[file.name] = "changed";
        out.differ++;
    }
    for (const file of there) if (!mine[file.name] && !met[file.path]) {
        out.there[file.name] = "new";
        out.onlyThere.push(file.path);
    }
    return out;
}

if (typeof module !== "undefined" && module.exports) module.exports = { asked: asked, unsure: unsure, compare: compare };
