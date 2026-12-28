// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Pure selection rules for file rows. No Qt and no filesystem access here, so
// the same rules can be tested with Node.
function toggle(paths, path) {
    const current = Array.isArray(paths) ? paths.slice() : [];
    const at = current.indexOf(path);
    if (at >= 0)
        current.splice(at, 1);
    else
        current.push(path);
    return current;
}

function range(allPaths, anchorPath, path) {
    if (!Array.isArray(allPaths)) return [];
    const a = allPaths.indexOf(anchorPath);
    const b = allPaths.indexOf(path);
    if (a < 0 || b < 0) return [path];
    const lo = Math.min(a, b);
    const hi = Math.max(a, b);
    return allPaths.slice(lo, hi + 1);
}

function pick(paths, path, ctrlHeld, shiftHeld, allPaths, anchorPath) {
    if (shiftHeld && anchorPath)
        return range(allPaths, anchorPath, path);
    if (ctrlHeld)
        return toggle(paths, path);
    return [path];
}

function all(allPaths) {
    return Array.isArray(allPaths) ? allPaths.slice() : [];
}

// Where a movement key lands in a grid read left to right. index is -1 when
// nothing is current yet; page is the number of rows on screen.
function step(count, index, columns, move, page) {
    if (count < 1) return -1;
    const last = count - 1;
    if (move === "home") return 0;
    if (move === "end") return last;
    if (index < 0) return move === "up" || move === "left" ? last : 0;
    const rows = move === "up" ? -1 : move === "down" ? 1
        : move === "pageup" ? -page : move === "pagedown" ? page : 0;
    if (rows === 0) return Math.max(0, Math.min(last, index + (move === "left" ? -1 : 1)));
    const row = Math.floor(index / columns);
    const target = Math.max(0, Math.min(Math.floor(last / columns), row + rows));
    if (target === row) return index;
    return Math.min(last, target * columns + index % columns);
}

// Typing a name jumps to the first match from the current item on. The same
// letter again walks through every name that starts with it. When no name
// starts that way, 4237 still finds IMG_4237.
function typed(names, text, index) {
    const wanted = text.toLowerCase();
    const same = wanted.split("").every(c => c === wanted[0]);
    const needle = same ? wanted[0] : wanted;
    const from = Math.max(0, index + (same ? 1 : 0));
    let inside = -1;
    for (let i = 0; i < names.length; i++) {
        const at = (from + i) % names.length;
        const found = names[at].toLowerCase().indexOf(needle);
        if (found === 0) return at;
        if (found > 0 && inside < 0) inside = at;
    }
    return inside;
}

// Each pass starts from the selection at press. Shrinking the box therefore
// undoes a Ctrl toggle as soon as the item is outside it again.
function inBox(areas, start, end, original, ctrl, shift) {
    const left = Math.min(start.x, end.x);
    const top = Math.min(start.y, end.y);
    const right = Math.max(start.x, end.x);
    const bottom = Math.max(start.y, end.y);
    const base = ctrl || shift ? original : [];
    const table = Object.create(null), added = [];
    for (const path of base) table[path] = true;
    areas.forEach((area, path) => {
        if (area.x > right || area.x + area.width <= left
            || area.y > bottom || area.y + area.height <= top) return;
        if (!table[path]) { table[path] = true; added.push(path); }
        else if (ctrl) table[path] = false;
    });
    // the same answers as among(), and no Qt Set for the same reason
    const kept = base.filter(path => table[path]).concat(added);
    return { size: kept.length, has: path => table[path] === true, values: () => kept.values() };
}

// Answers has(path) for many paths. Qt's Set looks through all it holds for each
// one it takes in: 20,000 chosen files stood the window still for a second.
function among(paths) {
    const table = Object.create(null);
    let size = 0;
    for (const path of paths) if (!table[path]) { table[path] = true; size++; }
    return { size: size, has: path => table[path] === true, values: () => paths.values() };
}

// visibleOnly keeps the selected paths that are on screen, in selection
// order. A search filter can hide selected rows; an action must never reach
// a file the user cannot see, least of all a permanent delete in Trash.
function visibleOnly(paths, shownPaths) {
    if (!Array.isArray(paths) || !Array.isArray(shownPaths)) return [];
    const shown = {};
    for (const path of shownPaths) shown[path] = true;
    return paths.filter(path => shown[path] === true);
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = {
        toggle: toggle,
        range: range,
        pick: pick,
        all: all,
        step: step,
        typed: typed,
        inBox: inBox,
        among: among,
        visibleOnly: visibleOnly
    };
}
