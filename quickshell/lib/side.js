// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Where the places at the left stand: as bare icons, and as the rows of the open
// side bar. Every place keeps its one item and travels between the two.
var groups = ["places", "remote", "recent", "devices"];

// What tells a drive from the next one under its /dev name, and mounted from not.
// looks: all but what it is known by.
function driveRow(device, looks) {
    return JSON.stringify([device.device, looks ? "" : device.id, device.name, device.label, device.size, device.path, device.mounted]);
}

// Whether two such texts are one stick, mounted or not. Without an id it has to look the same.
function sameDrive(a, b) {
    if (a[0] !== "[" || b[0] !== "[") return a === b;
    const one = JSON.parse(a), other = JSON.parse(b), upTo = one[1] ? 2 : 5;
    return one.slice(0, upTo).join("\n") === other.slice(0, upTo).join("\n");
}

// The groups that are folded, as view.json keeps them.
function shut(text) {
    try {
        const list = JSON.parse(text);
        return Array.isArray(list) ? list.filter((id, i) => groups.indexOf(id) >= 0 && list.indexOf(id) === i) : [];
    } catch (error) {
        return [];
    }
}
function toggled(text, id, fold) {
    const rest = shut(text).filter(other => other !== id);
    return JSON.stringify(fold ? rest.concat(id) : rest);
}

function icons(lists, size, gap, apart) {
    const y = {};
    let at = 0;
    lists.filter(list => list.length).forEach((list, i) => {
        if (i) at += apart;
        for (const id of list) {
            y[id] = at;
            at += size + gap;
        }
    });
    return { y: y, height: Math.max(0, at - gap) };
}

// A folded row waits under its heading. The one that is open stays in sight.
// sizes.row is one height for all rows, or the height of a row by its id: a
// drive carries its free space on a second line and stands higher.
function rows(parts, folded, open, sizes) {
    const y = {}, heads = {}, shown = {};
    const high = id => typeof sizes.row === "function" ? sizes.row(id) : sizes.row;
    let at = 0;
    parts.forEach((part, i) => {
        if (i) at += sizes.apart;
        heads[part.id] = at;
        at += sizes.head + sizes.gap;
        for (const id of part.rows) {
            shown[id] = folded.indexOf(part.id) < 0 || open(id);
            y[id] = shown[id] ? at : heads[part.id];
            if (shown[id]) at += high(id) + sizes.gap;
        }
    });
    return { y: y, heads: heads, shown: shown, height: Math.max(0, at - sizes.gap) };
}

if (typeof module !== "undefined" && module.exports) module.exports = { driveRow, sameDrive, groups, shut, toggled, icons, rows };
