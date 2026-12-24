// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// What a repository says about its files, shaped for the window. No Qt here,
// so the rules can be tested with Node.

// A sign for each state; the word and the colour belong to the window.
var signs = { clash: "priority_high", "new": "add", gone: "remove", moved: "arrow_forward", changed: "edit", inside: "fiber_manual_record" };
var weight = { clash: 5, inside: 4, changed: 3, moved: 2, gone: 1, "new": 0 };

function state(entry) {
    if (entry.work === "clash") return "clash";
    if (entry.staged === "new" || entry.staged === "moved") return entry.work === "gone" ? "gone" : entry.staged;
    return entry.work || entry.staged;
}

// Where a folder lies in the repository, "" for its top, null for outside.
// The window can have come there through a link, so it is told by the ends.
function place(status, path) {
    if (!status || status.root === "") return null;
    if (path === status.path) return status.inside;
    const top = status.inside === "" ? status.path
        : status.path.endsWith("/" + status.inside) ? status.path.slice(0, -status.inside.length - 1) : status.root;
    if (path === top) return "";
    return path.startsWith(top + "/") ? path.slice(top.length + 1) : null;
}

// Name to state, for what lies in one folder. A folder with changes under it
// says so with "inside".
function marks(status, inside) {
    const out = {};
    const before = inside === "" ? "" : inside + "/";
    for (const entry of status.entries) {
        const how = state(entry);
        // everything in a new folder is new
        if (entry.kind === "dir" && how === "new" && (inside === entry.name || before.startsWith(entry.name + "/"))) return { "*": "new" };
        if (!entry.name.startsWith(before)) continue;
        const rest = entry.name.slice(before.length), cut = rest.indexOf("/");
        const name = cut < 0 ? rest : rest.slice(0, cut);
        const says = cut < 0 ? how : "inside";
        if (out[name] === undefined || weight[says] > weight[out[name]]) out[name] = says;
    }
    return out;
}

function markOf(marks, name) {
    const how = marks["*"] || marks[name];
    // a file can be called constructor
    return typeof how === "string" ? how : "";
}

// The list of the drawer: what clashes first, then by name.
function rows(entries) {
    return entries.map(entry => {
        const cut = entry.name.lastIndexOf("/");
        return {
            name: entry.name, from: entry.from, kind: entry.kind, state: state(entry),
            // nothing of it was ever given to git
            known: entry.staged !== "" || entry.work !== "new",
            title: entry.name.slice(cut + 1), folder: cut < 0 ? "" : entry.name.slice(0, cut),
            // in the next commit: all of it, a part or nothing
            picked: entry.staged === "" ? "none" : entry.work === "" ? "all" : "part"
        };
    }).sort((a, b) => (b.state === "clash") - (a.state === "clash") || (a.name < b.name ? -1 : 1));
}

// The rows of the branch list: the open one first, then the last used, and at
// the end a new one when what was typed is no branch yet.
function branches(all, status, typed) {
    const words = String(typed || "").trim(), here = status && !status.detached ? status.branch : "";
    const low = words.toLowerCase();
    const own = all.some(one => one.name === here) || here === "" ? all : [{ name: here, when: 0, words: "", remote: false }].concat(all);
    const out = own.filter(one => one.name.toLowerCase().includes(low))
        .map(one => Object.assign({ here: one.name === here && !one.remote, begin: false }, one))
        // Qt's sort mixes up equal ones, so the newest first is said again
        .sort((a, b) => b.here - a.here || a.remote - b.remote || b.when - a.when || (a.name < b.name ? -1 : 1));
    // git takes no blanks in a name
    const name = words.replace(/\s+/g, "-");
    if (name !== "" && !own.some(one => one.name === name)) out.push({ name: name, when: 0, words: "", remote: false, here: false, begin: true });
    return out;
}

// The names git needs to put a file in or take it out: a moved one has two.
function names(row) { return row.from ? [row.name, row.from] : [row.name]; }

function plain(line) { return line.pieces.map(piece => piece.slice(1)).join(""); }

// What differs inside lines that were only changed a little: for each line its
// first and last different sign. Runs of lines that went and came are pairs.
function edits(lines) {
    const out = {};
    for (let i = 0; i < lines.length; i++) {
        if (lines[i].sign !== "-") continue;
        let gone = i;
        while (gone < lines.length && lines[gone].sign === "-") gone++;
        let came = gone;
        while (came < lines.length && lines[came].sign === "+") came++;
        if (gone - i === came - gone) for (let n = 0; n < gone - i; n++) {
            const a = plain(lines[i + n]), b = plain(lines[gone + n]);
            let head = 0, tail = 0;
            while (head < a.length && head < b.length && a[head] === b[head]) head++;
            while (tail < a.length - head && tail < b.length - head && a[a.length - 1 - tail] === b[b.length - 1 - tail]) tail++;
            // two lines that share little are two lines, not one that changed
            if ((head + tail) * 3 < Math.max(a.length, b.length)) continue;
            out[i + n] = [head, a.length - tail];
            out[gone + n] = [head, b.length - tail];
        }
        i = came - 1;
    }
    return out;
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = { signs: signs, state: state, place: place, marks: marks, markOf: markOf, rows: rows, branches: branches, names: names, edits: edits };
}
