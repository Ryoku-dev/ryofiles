// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// New names for many files at once, worked out from one rule. Nothing is
// renamed here: the window shows the result and the backend does it.

// The rule that changes nothing.
function plain() { return { pattern: "{name}", find: "", into: "", exact: false, letters: "", start: 1 }; }

// { stem, ending }: the ending is never touched by a rule. A folder has none.
function split(name, folder) {
    if (folder) return { stem: name, ending: "" };
    const found = /^(.+?)(\.tar\.[a-z0-9]{1,4}|\.[^. ]{1,8})$/i.exec(name);
    return found ? { stem: found[1], ending: found[2] } : { stem: name, ending: "" };
}

function _plain(text) { return text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"); }

// What to look for, or null for a pattern that is not finished yet. Capitals
// make no difference in plain words.
function finder(rule) {
    if (rule.find === "") return null;
    try {
        return new RegExp(rule.exact ? rule.find : _plain(rule.find), rule.exact ? "g" : "gi");
    } catch (error) {
        return null;
    }
}
function broken(rule) { return rule.exact && rule.find !== "" && finder(rule) === null; }

function _letters(text, how) {
    if (how === "lower") return text.toLowerCase();
    if (how === "upper") return text.toUpperCase();
    return how === "title" ? text.toLowerCase().replace(/(^|[\s_\-(.])(\S)/g, (all, before, first) => before + first.toUpperCase()) : text;
}

function _two(number) { return String(number).padStart(2, "0"); }
function day(seconds) {
    const when = new Date(seconds * 1000);
    return when.getFullYear() + "-" + _two(when.getMonth() + 1) + "-" + _two(when.getDate());
}

// The name as it was asked for. Without a word for the old name or a number many
// files would all be called the same, so they are counted.
function _pattern(rule, count) {
    const text = rule.pattern.trim() === "" ? "{name}" : rule.pattern;
    return count > 1 && !/\{(name|n)\}/.test(text) ? text.replace(/\s+$/, "") + " {n}" : text;
}
function counts(rule, count) { return _pattern(rule, count).indexOf("{n}") >= 0; }
function wantsDay(rule) { return rule.pattern.indexOf("{date}") >= 0; }

// UTF-8 takes up to four bytes for a sign, and a name has room for 255.
function _bytes(text) {
    let count = 0;
    for (const sign of text) { const code = sign.codePointAt(0); count += code < 0x80 ? 1 : code < 0x800 ? 2 : code < 0x10000 ? 3 : 4; }
    return count;
}

// files: { path, name, kind } in the order they are counted. takenIn(folder):
// the names that are there already. dayOf(path): seconds, or 0 when unknown.
// A row's state is "" for a new name, "same", "taken", "twice" or "bad".
function plan(files, rule, takenIn, dayOf) {
    const seek = finder(rule), into = rule.exact ? rule.into : rule.into.replace(/\$/g, "$$$$");
    const pattern = _pattern(rule, files.length);
    const long = String(rule.start + Math.max(0, files.length - 1)).length;
    const rows = files.map((file, i) => {
        const parts = split(file.name, file.kind === "dir");
        const stem = _letters(seek ? parts.stem.replace(seek, into) : parts.stem, rule.letters);
        const when = wantsDay(rule) ? dayOf(file.path) : 0;
        const next = pattern.replace(/\{(name|n|date)\}/g, (all, what) => what === "name" ? stem
            : what === "n" ? String(rule.start + i).padStart(long, "0") : when ? day(when) : "").trim();
        return { path: file.path, kind: file.kind, linkKind: file.linkKind, name: file.name, folder: file.path.slice(0, file.path.lastIndexOf("/")) || "/",
            next: next === "" ? "" : next + parts.ending, state: "" };
    });
    // By path, in plain objects: Qt searches a Set from its start. How often
    // each new name is wanted, what is there, and what gives its name up.
    const wanted = {}, there = {}, going = {}, read = {};
    const place = (folder, name) => (folder === "/" ? "" : folder) + "/" + name;
    for (const row of rows) {
        const at = place(row.folder, row.next);
        wanted[at] = (wanted[at] || 0) + 1;
        if (row.next !== row.name) going[row.path] = true;
        if (read[row.folder]) continue;
        read[row.folder] = true;
        for (const name of takenIn(row.folder)) there[place(row.folder, name)] = true;
    }
    for (const row of rows) {
        const at = place(row.folder, row.next);
        if (row.next === "" || row.next === "." || row.next === ".." || /[\/\\\0]/.test(row.next) || _bytes(row.next) > 255) row.state = "bad";
        else if (wanted[at] > 1) row.state = "twice";
        else if (row.next === row.name) row.state = "same";
        else if (there[at] && !going[at]) row.state = "taken";
    }
    return rows;
}

// The signs of the new name that are new: [first, last + 1].
function fresh(name, next) {
    let head = 0, tail = 0;
    while (head < name.length && head < next.length && name[head] === next[head]) head++;
    while (tail < name.length - head && tail < next.length - head && name[name.length - 1 - tail] === next[next.length - 1 - tail]) tail++;
    return [head, next.length - tail];
}

// { change, wrong }: how many get a new name, and how many cannot
function tally(rows) {
    let change = 0, wrong = 0;
    for (const row of rows) if (row.state === "") change++; else if (row.state !== "same") wrong++;
    return { change: change, wrong: wrong };
}

if (typeof module !== "undefined" && module.exports)
    module.exports = { plain: plain, split: split, broken: broken, counts: counts, wantsDay: wantsDay, plan: plan, fresh: fresh, tally: tally };
