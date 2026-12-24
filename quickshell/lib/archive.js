// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// An archive is a flat list of paths. This makes folders of it to walk through.

// What lies directly in one folder of it, folders first. Many archives never
// name the folders themselves, so every step of a path makes one.
function inside(entries, at) {
    const prefix = at ? at + "/" : "";
    const known = {}, rows = [];
    for (const entry of entries) {
        if (!entry.name.startsWith(prefix) || entry.name.length === prefix.length) continue;
        const rest = entry.name.slice(prefix.length);
        const cut = rest.indexOf("/");
        const name = cut < 0 ? rest : rest.slice(0, cut);
        // the slash keeps a file named like something every object has apart
        let row = known["/" + name];
        if (!row) rows.push(row = known["/" + name] = { name: name, path: prefix + name, kind: "", size: 0, files: 0 });
        if (cut >= 0 || entry.kind === "dir") row.kind = "dir";
        else row.kind = entry.kind;
        if (entry.kind !== "dir") {
            row.files++;
            row.size += entry.size;
        }
    }
    return rows.sort((a, b) =>
        (b.kind === "dir") - (a.kind === "dir") || a.name.localeCompare(b.name, undefined, { numeric: true }));
}

// The first folder with a choice in it: one inside the other says nothing.
function start(entries) {
    let at = "";
    for (;;) {
        const rows = inside(entries, at);
        if (rows.length !== 1 || rows[0].kind !== "dir" || !rows[0].files) return at;
        at = rows[0].path;
    }
}

// The steps down to a folder: [{ name, path }]
function steps(at) {
    const names = at ? at.split("/") : [];
    return names.map((name, i) => ({ name: name, path: names.slice(0, i + 1).join("/") }));
}

// A name for a new archive: a zip unless the reader asked for the other kind. The field
// has only the name chosen, so ".tar.gz" typed there comes with the old end behind it.
function named(text) {
    const name = String(text).trim().replace(/(\.tar\.gz)\.zip$/, "$1");
    return name === "" || /\.(zip|tar\.gz)$/.test(name) ? name : name + ".zip";
}

// What to call an archive of these paths, beside what is there already.
function suggest(paths, folder, taken) {
    const whole = String(paths.length === 1 ? paths[0] : folder).split("/").pop() || "Archive";
    const stem = paths.length === 1 ? whole.replace(/(.)\.[^.]{1,5}$/, "$1") : whole;
    let name = stem + ".zip";
    for (let n = 2; taken.includes(name); n++) name = stem + " (" + n + ").zip";
    return name;
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = { inside: inside, start: start, steps: steps, named: named, suggest: suggest };
}
