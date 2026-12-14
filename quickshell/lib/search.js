// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Pure filtering of the current listing. Backend stays out of it: no IO, no
// per-delegate work, just a name match on entries already in the model.
function matches(entries, query, showHidden) {
    if (!entries || typeof entries.length !== "number") return [];
    const needle = String(query || "").trim().toLowerCase();
    const out = [];
    for (let i = 0; i < entries.length; i++) {
        const entry = entries[i];
        if (!entry) continue;
        const name = String(entry.name || "");
        if (showHidden === false && name.indexOf(".") === 0) continue;
        if (needle.length === 0 || name.toLowerCase().indexOf(needle) >= 0)
            out.push(entry);
    }
    return out;
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = { matches: matches };
}
