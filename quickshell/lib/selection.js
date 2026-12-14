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

// Each pass starts from the selection at press. Shrinking the box therefore
// undoes a Ctrl toggle as soon as the item is outside it again.
function inBox(areas, start, end, original, ctrl, shift) {
    const left = Math.min(start.x, end.x);
    const top = Math.min(start.y, end.y);
    const right = Math.max(start.x, end.x);
    const bottom = Math.max(start.y, end.y);
    const result = new Set(ctrl || shift ? original : []);
    areas.forEach((area, path) => {
        if (area.x > right || area.x + area.width <= left
            || area.y > bottom || area.y + area.height <= top) return;
        if (ctrl && result.has(path)) result.delete(path);
        else result.add(path);
    });
    return result;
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
        inBox: inBox,
        visibleOnly: visibleOnly
    };
}
