// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// How a planned file job lies on the sheet: what a jobView answer says, put onto
// the files of the folder. Pure, so it can be tested with Node. Lookups go
// through plain objects keyed by path, which all begin with "/".

var kinds = { jpg: "image", jpeg: "image", png: "image", gif: "image", webp: "image", heic: "image", avif: "image",
    bmp: "image", svg: "image", mp4: "video", mkv: "video", webm: "video", mov: "video", avi: "video", pdf: "document",
    mp3: "audio", flac: "audio", ogg: "audio", m4a: "audio", wav: "audio", zip: "archive", gz: "archive", xz: "archive",
    zst: "archive", tar: "archive", "7z": "archive", rar: "archive", txt: "text", md: "text" };

function base(path) { return path.slice(path.lastIndexOf("/") + 1); }
function above(path) { return path.slice(0, path.lastIndexOf("/")) || "/"; }
function join(dir, name) { return (dir === "/" ? "" : dir) + "/" + name; }

// The answer of jobView, or null when there is nothing in it that could be drawn.
function valid(view) {
    if (!view || typeof view.id !== "string" || view.id === "" || typeof view.folder !== "string" || view.folder.charAt(0) !== "/"
        || !view.marks || typeof view.marks.length !== "number") return null;
    for (const mark of view.marks)
        if (!mark || typeof mark.path !== "string" || mark.path.charAt(0) !== "/"
            || !["rename", "move", "trash", "make"].includes(mark.do)) return null;
    return view;
}

// What a mark says under or beside a tile. fresh is the new name, if it has one.
function markOf(mark, folder) {
    const moved = mark.do === "rename" || mark.do === "move";
    const under = above(mark.path);
    return {
        do: mark.do, name: mark.name || "", into: mark.into || "", isNew: !!mark.isNew, note: mark.note || "",
        fresh: moved && mark.name && mark.name !== base(mark.path) ? mark.name : "",
        under: under === folder ? "" : under.slice(folder === "/" ? 1 : folder.length + 1)
    };
}

// A file that lies deeper than the open folder is still shown, so that nothing is
// touched unseen.
function deeper(path, folder) {
    const at = base(path).lastIndexOf(".");
    const ext = at > 0 ? base(path).slice(at + 1).toLowerCase() : "";
    return { name: base(path), path: path, relative: path.slice(folder === "/" ? 1 : folder.length + 1),
        kind: kinds[ext] || "file", linkKind: "" };
}

// view: what jobView answered. files: those of its folder, in the order shown.
// Answers { order, groups, marks, pale, first }. groups is null when the files
// stay where they are, else they are in the order of their groups.
function draw(view, files) {
    const folder = view.folder, inside = folder === "/" ? "/" : folder + "/";
    const marks = {}, known = {}, extra = [];
    for (const entry of files) known[entry.path] = entry;
    const meet = path => {
        if (known[path] || !path.startsWith(inside)) return;
        const entry = deeper(path, folder);
        known[path] = entry;
        extra.push(entry);
    };
    for (const raw of view.marks) {
        marks[raw.path] = markOf(raw, folder);
        meet(raw.path);
    }
    // the copy that stays stands beside those that go
    const likes = {};
    for (const raw of view.marks) if (raw.do === "trash" && raw.like && !marks[raw.like]) likes[raw.path] = raw.like;
    for (const path of (view.stays || []).concat(Object.keys(likes).map(path => likes[path]))) {
        if (typeof path !== "string" || marks[path]) continue;
        meet(path);
        if (known[path]) marks[path] = { do: "", stays: true, under: markOf({ path: path, do: "" }, folder).under };
    }

    const all = files.concat(extra);
    const grouped = view.marks.some(mark => mark.do === "move" || mark.do === "trash");
    const pale = {};
    const out = { order: all, groups: null, marks: marks, pale: pale, first: "" };
    if (!grouped) {
        // what the job is making has its part, also once it is there
        const made = {};
        for (const raw of view.marks) if (raw.do === "make") made[join(above(raw.path), raw.name || "")] = true;
        for (const entry of all) if (!marks[entry.path] && !made[entry.path]) pale[entry.path] = true;
    } else {
        const taken = {}, order = [], groups = [];
        const put = entry => { order.push(entry); taken[entry.path] = true; };
        const doomed = all.filter(entry => marks[entry.path] && marks[entry.path].do === "trash");
        const beside = {};
        for (const entry of doomed) {
            const like = likes[entry.path];
            if (like && known[like]) (beside[like] || (beside[like] = [])).push(entry);
        }
        for (const entry of doomed) {
            if (taken[entry.path]) continue;
            const like = likes[entry.path];
            if (!like || !known[like]) { put(entry); continue; }
            put(known[like]);
            beside[like].forEach(put);
        }
        if (order.length) groups.push({ kind: "trash", title: "", count: order.length, isNew: false });

        const into = {}, names = [];
        for (const entry of all) {
            const mark = marks[entry.path];
            if (!mark || mark.do !== "move" || taken[entry.path]) continue;
            const key = "/" + mark.into;
            if (!into[key]) { into[key] = { title: mark.into, isNew: mark.isNew, files: [] }; names.push(into[key]); }
            into[key].files.push(entry);
        }
        // new folders first, the fuller before the emptier
        names.sort((a, b) => (b.isNew - a.isNew) || (b.files.length - a.files.length) || (a.title < b.title ? -1 : 1));
        for (const group of names) {
            group.files.forEach(put);
            groups.push({ kind: "move", title: group.title, count: group.files.length, isNew: group.isNew });
        }

        const rest = all.filter(entry => !taken[entry.path]);
        for (const entry of rest) {
            put(entry);
            if (!marks[entry.path]) pale[entry.path] = true;
        }
        if (rest.length) groups.push({ kind: "stay", title: "", count: rest.length, isNew: false });
        out.order = order;
        out.groups = groups;
    }
    for (const entry of out.order) if (marks[entry.path] && marks[entry.path].do) { out.first = entry.path; break; }
    return out;
}

// What a job does, for the words about it: rename, move, trash or make.
function kindOf(view) { return view.marks.length ? view.marks[0].do : "rename"; }

// Where the files of a job are once it is done: moved, { old: new }, and fresh,
// what was made or renamed (for a move, the folders that hold them).
function outcome(view) {
    const moved = {}, fresh = {};
    for (const mark of view.marks) {
        const name = mark.name || base(mark.path);
        if (mark.do === "rename") fresh[moved[mark.path] = join(above(mark.path), name)] = true;
        else if (mark.do === "move") {
            const dir = mark.into ? join(view.folder, mark.into) : view.folder;
            moved[mark.path] = join(dir, name);
            fresh[mark.into ? join(view.folder, mark.into.split("/")[0]) : moved[mark.path]] = true;
        } else if (mark.do === "make") fresh[join(above(mark.path), name)] = true;
    }
    return { moved: moved, fresh: Object.keys(fresh) };
}

// The other way round, for taking it back.
function back(moved) {
    const out = {};
    for (const from of Object.keys(moved)) out[moved[from]] = from;
    return out;
}

if (typeof module !== "undefined" && module.exports)
    module.exports = { valid, draw, kindOf, outcome, back };
