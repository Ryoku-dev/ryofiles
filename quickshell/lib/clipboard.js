// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The clipboard note for file operations. It holds path strings only;
// the backend stays responsible for validating and using every path.
function normalizePaths(paths) {
    if (Array.isArray(paths))
        return paths.filter(path => typeof path === "string" && path !== "");
    return typeof paths === "string" && paths !== "" ? [paths] : [];
}

function make(mode, paths) {
    if (mode !== "copy" && mode !== "cut") return null;
    const clean = normalizePaths(paths);
    if (!clean.length) return null;
    return { mode: mode, paths: clean };
}

function commandFor(state) {
    return state && state.mode === "cut" ? "move" : "copy";
}

// After a successful trash, delete or rename the old paths are gone, so the
// clipboard must not keep offering them (OB-035). Length-and-index walking
// matches decorate's rule: values crossing the QML boundary are not always
// JS arrays. Returns the state unchanged when nothing matched, null when the
// clipboard is now empty.
function prune(state, paths) {
    if (!state || !state.paths || typeof state.paths.length !== "number") return state;
    var gone = {};
    if (paths && typeof paths.length === "number") {
        for (var i = 0; i < paths.length; i++) gone[paths[i]] = true;
    }
    var kept = [];
    for (var j = 0; j < state.paths.length; j++) {
        if (!gone[state.paths[j]]) kept.push(state.paths[j]);
    }
    if (kept.length === state.paths.length) return state;
    if (!kept.length) return null;
    return { mode: state.mode, paths: kept };
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = { make: make, commandFor: commandFor, prune: prune };
}
