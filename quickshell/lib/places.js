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

// The mark a well known folder of Home wears.
var marks = { Desktop: "desktop_windows", Documents: "description", Downloads: "download", Music: "music_note",
    Pictures: "image", Videos: "movie", Public: "group", Templates: "draft", Projects: "code", Games: "sports_esports" };
function mark(path, home) {
    if (home && path === home) return "home";
    const at = String(path).lastIndexOf("/");
    const name = String(path).slice(at + 1);
    return home && String(path).slice(0, at) === home && Object.prototype.hasOwnProperty.call(marks, name) ? marks[name] : "";
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = {
        valid: valid, parse: parse, add: add, remove: remove,
        label: label, mark: mark, serialize: serialize
    };
}
