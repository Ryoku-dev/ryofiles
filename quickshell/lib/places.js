// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Pure custom Places state. The sidebar and Config share it; the backend
// still validates every path when the user opens one.
var maxLength = 4096;

function valid(path) {
    return typeof path === "string"
        && path.length > 0 && path.length <= maxLength
        && path.charAt(0) === "/"
        && path.indexOf("\u0000") < 0;
}

// A malformed or old config yields an empty list, never a broken tree.
function parse(text) {
    var list;
    try {
        list = JSON.parse(text);
    } catch (e) {
        return [];
    }
    if (!Array.isArray(list)) return [];
    var out = [];
    for (var i = 0; i < list.length; i++) {
        if (valid(list[i]) && out.indexOf(list[i]) < 0) out.push(list[i]);
    }
    return out;
}

function add(list, path) {
    var copy = list.slice();
    if (valid(path) && copy.indexOf(path) < 0) copy.push(path);
    return copy;
}

function remove(list, path) {
    return list.filter(item => item !== path);
}

// The last path segment, or the root itself.
function label(path) {
    var parts = String(path).split("/").filter(part => part !== "");
    return parts.length ? parts[parts.length - 1] : "/";
}

function serialize(list) {
    return JSON.stringify(list);
}

// The mark a well known folder of Home wears. folders: where they really are,
// { Downloads: "/home/clem/Descargas" }.
var marks = { Desktop: "desktop_windows", Documents: "description", Downloads: "download", Music: "music_note",
    Pictures: "image", Videos: "movie", Public: "group", Templates: "draft", Projects: "code", Games: "sports_esports" };
function mark(path, home, folders) {
    if (home && path === home) return "home";
    for (const name in folders || {}) if (folders[name] === path) return marks[name] || "";
    const at = String(path).lastIndexOf("/");
    const name = String(path).slice(at + 1);
    return home && String(path).slice(0, at) === home && Object.prototype.hasOwnProperty.call(marks, name) ? marks[name] : "";
}

// Where a typed path can lead, the likeliest first. "/" often only opened the
// field, so "/Code/shop" is looked for from here and from home as well.
function typed(text, here, home) {
    const tidy = path => {
        const parts = [];
        for (const part of path.split("/"))
            if (part === "..") parts.pop();
            else if (part !== "" && part !== ".") parts.push(part);
        return "/" + parts.join("/");
    };
    if (/^~(\/|$)/.test(text)) return [tidy(home + text.slice(1))];
    const near = [tidy(here + "/" + text), tidy(home + "/" + text)];
    const all = text.charAt(0) === "/" ? [tidy(text)].concat(near) : near.concat(tidy("/" + text));
    return all.filter((path, i) => all.indexOf(path) === i);
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = {
        valid: valid, parse: parse, add: add, remove: remove,
        label: label, mark: mark, typed: typed, serialize: serialize
    };
}
