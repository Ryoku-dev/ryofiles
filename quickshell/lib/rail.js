// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// What the scroll bar of a large folder says: where in it the reader is, and
// where the letters or the years begin.

// The letter a name is filed under. Numbers and signs share one.
function letter(name) {
    const first = Array.from(String(name).replace(/^[\s._\-]+/, "").normalize("NFD"))[0] || "";
    const big = first.toUpperCase();
    return big !== first.toLowerCase() || first.codePointAt(0) > 0x2e80 ? Array.from(big)[0] : "#";
}

// The file that belongs to a place on the bar, 0 to 1: the first at the top and
// the last at the foot, so the count begins and ends where the folder does.
function indexAt(share, count) {
    return count < 1 ? -1 : Math.max(0, Math.min(count - 1, Math.round(share * (count - 1))));
}

// Where each new sign begins, for as many as have room on the bar. One that is
// pushed on by those before it still stands beside its own files, or nowhere.
//   signs: one for each file, "" for none.   yOf(index): its place, 0 to 1
function marks(signs, yOf, height, apart) {
    const runs = [];
    signs.forEach((sign, i) => {
        if (!runs.length || runs[runs.length - 1].text !== sign) runs.push({ text: sign, y: yOf(i) * height });
    });
    const out = [];
    let last = -Infinity;
    runs.forEach((run, i) => {
        const y = Math.max(run.y, last + apart);
        const end = i + 1 < runs.length ? runs[i + 1].y : height;
        if (!run.text || y > height - apart / 2 || y > run.y && y > end - apart / 2) return;
        out.push({ text: run.text, y: y });
        last = y;
    });
    // one sign alone tells nothing
    return out.length > 1 ? out : [];
}

if (typeof module !== "undefined" && module.exports) module.exports = { letter, indexAt, marks };
