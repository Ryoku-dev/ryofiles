// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The text editor's sums: where lines start, what a change did, and the colours
// of a line cut to the pieces of it that are on screen. A line's pieces are the
// backend's: strings whose first character names the colour.

function starts(text) {
    const out = [0];
    for (let at = text.indexOf("\n"); at >= 0; at = text.indexOf("\n", at + 1)) out.push(at + 1);
    return out;
}

// The line a position is in.
function lineAt(starts, position) {
    let low = 0, high = starts.length - 1;
    while (low < high) {
        const mid = (low + high + 1) >> 1;
        if (starts[mid] <= position) low = mid;
        else high = mid - 1;
    }
    return low;
}

// What lies between two versions of a text: from at, gone characters became came.
// caret is where the writing ended: in "aaa" it alone tells which a is the new one.
function change(old, now, caret) {
    const most = Math.min(old.length, now.length);
    let at = 0, end = 0;
    // whole stretches first: a key press must not walk through a long file
    const stretch = 4096;
    while (at + stretch <= most && old.slice(at, at + stretch) === now.slice(at, at + stretch)) at += stretch;
    while (at < most && old.charCodeAt(at) === now.charCodeAt(at)) at++;
    while (end + stretch <= most - at && old.slice(old.length - end - stretch, old.length - end) === now.slice(now.length - end - stretch, now.length - end)) end += stretch;
    while (end < most - at && old.charCodeAt(old.length - 1 - end) === now.charCodeAt(now.length - 1 - end)) end++;
    const gone = old.length - at - end, came = now.length - at - end, from = caret - came;
    if (from >= 0 && from < at && old.slice(from + gone, at + gone) === now.slice(from + came, at + came)) at = from;
    return { at: at, gone: gone, came: came };
}

// Qt's field hands out every hard blank as a plain one. This puts the words
// together from what they were and what was written, so only that is new.
function whole(words, now, caret) {
    const done = change(words.includes("\u00a0") ? words.replace(/\u00a0/g, " ") : words, now, caret);
    return { change: done, words: words.slice(0, done.at) + now.slice(done.at, done.at + done.came) + words.slice(done.at + done.gone) };
}

// The part of a line's pieces between two columns.
function part(pieces, from, to) {
    const out = [];
    let at = 0;
    for (let i = 0; i < pieces.length && at < to; i++) {
        const length = pieces[i].length - 1;
        const a = Math.max(from - at, 0), b = Math.min(to - at, length);
        if (b > a) out.push(pieces[i][0] + pieces[i].slice(1 + a, 1 + b));
        at += length;
    }
    return out;
}

// The colours after a change, before the backend has read it again: every line
// that was not touched keeps its own, and new words take those of the words
// they stand in. paint has one list of pieces a line, or null for a line that
// was never coloured.
function repaint(paint, before, now, done) {
    const first = lineAt(before, done.at), last = lineAt(before, done.at + done.gone);
    const column = done.at - before[first];
    const head = part(paint[first] || [], 0, column);
    const tail = part(paint[last] || [], done.at + done.gone - before[last], Infinity);
    const kind = head.length ? head[head.length - 1][0] : tail.length ? tail[0][0] : " ";
    const words = now.slice(done.at, done.at + done.came).split("\n");
    const lines = words.map((text, i) => (i ? [] : head).concat(text ? [kind + text] : [], i === words.length - 1 ? tail : []));
    // a line without colours yet has none to keep
    if (!paint[first] || !paint[last]) for (let i = 0; i < lines.length; i++) lines[i] = null;
    return paint.slice(0, first).concat(lines, paint.slice(last + 1));
}

function escaped(text) {
    return text.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
}

// One row as Qt draws it: every blank kept, and a tab as wide as it is there.
function row(pieces, inks, tab) {
    let out = "", column = 0;
    for (let i = 0; i < pieces.length; i++) {
        let words = "";
        for (const part of pieces[i].slice(1).split(/(\t)/)) {
            if (part === "\t") {
                const wide = tab - column % tab;
                words += "&nbsp;".repeat(wide);
                column += wide;
            } else {
                words += escaped(part).replace(/ /g, "&nbsp;");
                column += part.length;
            }
        }
        const ink = inks[pieces[i][0]];
        out += ink ? "<font color=\"" + ink + "\">" + words + "</font>" : words;
    }
    return out;
}

// What one step in is in this file: a tab, or so many blanks.
function step(text) {
    const lines = text.slice(0, 40000).split("\n");
    const counts = {};
    let last = 0;
    for (const line of lines) {
        if (line[0] === "\t") counts["\t"] = (counts["\t"] || 0) + 1;
        const blanks = /^ */.exec(line)[0].length;
        if (line.length === blanks) continue;
        const more = blanks - last;
        if (more > 1 && more < 9) counts[" ".repeat(more)] = (counts[" ".repeat(more)] || 0) + 1;
        last = blanks;
    }
    const best = Object.keys(counts).sort((a, b) => counts[b] - counts[a] || a.length - b.length)[0];
    return best || "    ";
}

function indent(line) { return /^[ \t]*/.exec(line)[0]; }

// The lines of a selection, one step in or out: { from, to, text }.
function shift(text, from, to, step, out) {
    const start = text.lastIndexOf("\n", from - 1) + 1;
    // a selection that ends before the first letter of a line leaves that line alone
    const last = to > from && text[to - 1] === "\n" ? to - 1 : to;
    const next = text.indexOf("\n", last);
    const end = next < 0 ? text.length : next;
    const width = step === "\t" ? 4 : step.length;
    const lines = text.slice(start, end).split("\n").map(line => {
        if (!out) return line === "" ? line : step + line;
        if (line[0] === "\t") return line.slice(1);
        return line.slice(Math.min(width, /^ */.exec(line)[0].length));
    });
    return { from: start, to: end, text: lines.join("\n") };
}

// Every place the words stand, whatever their case, up to a bound.
function find(text, words) {
    const out = [];
    if (!words) return out;
    // letters that change their length with their case would shift every place after them
    const lower = text.toLowerCase(), same = lower.length === text.length;
    const hay = same ? lower : text, needle = same ? words.toLowerCase() : words;
    for (let at = hay.indexOf(needle); at >= 0 && out.length < 5000; at = hay.indexOf(needle, at + needle.length)) out.push(at);
    return out;
}

if (typeof module !== "undefined" && module.exports)
    module.exports = { starts: starts, lineAt: lineAt, change: change, whole: whole, part: part, repaint: repaint, row: row, step: step, indent: indent, shift: shift, find: find };
