// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Conflict handling for copy and move. Only an explicit choice ever turns an
// existing destination into a replace request; everything else keeps the
// backend's default no-overwrite refusal.
function isConflict(command, code) {
    return (command === "copy" || command === "move") && code === "exists";
}

function fieldFor(action) {
    if (action === "keep-both") return "keep-both";
    if (action === "replace") return "replace";
    return "";
}

// Mirror the backend's keepBothName so the dialog can suggest the same
// automatic name from the folder listing already on screen.
function extension(name) {
    const dot = name.lastIndexOf(".");
    return dot > 0 ? name.slice(dot) : (dot === 0 ? name : "");
}

function utf8Bytes(text) {
    let bytes = 0;
    for (const ch of text) {
        const code = ch.codePointAt(0);
        bytes += code < 0x80 ? 1 : code < 0x800 ? 2 : code < 0x10000 ? 3 : 4;
    }
    return bytes;
}

function trimUtf8(text, max) {
    let out = "";
    let bytes = 0;
    for (const ch of text) {
        const code = ch.codePointAt(0);
        const size = code < 0x80 ? 1 : code < 0x800 ? 2 : code < 0x10000 ? 3 : 4;
        if (bytes + size > max) break;
        out += ch;
        bytes += size;
    }
    return out;
}

function keepBothName(name, n) {
    const suffix = " (" + n + ")";
    let ext = extension(name);
    let base = ext ? name.slice(0, name.length - ext.length) : name;
    if (base === "") {
        base = name;
        ext = "";
    }
    if (utf8Bytes(ext) + utf8Bytes(suffix) >= 255) {
        base = name;
        ext = "";
    }
    let room = 255 - utf8Bytes(suffix) - utf8Bytes(ext);
    if (room < 1) room = 1;
    base = trimUtf8(base, room);
    if (base === "") base = trimUtf8("copy", room);
    return base + suffix + ext;
}

function suggestName(name, taken) {
    // Qt's Set looks through all it holds for each name it takes in
    const used = Object.create(null);
    for (const other of Array.isArray(taken) ? taken : []) used[other] = true;
    for (let n = 1; n <= 10000; n++) {
        const candidate = keepBothName(name, n);
        if (!used[candidate]) return candidate;
    }
    return keepBothName(name, 1);
}

// ── two files side by side ──

// Which of two files is the newer and which the larger one. Some disks keep only
// every second second, so that much is no difference.
function marks(file, other) {
    if (!file || !other) return [];
    const plain = file.kind !== "dir" && other.kind !== "dir";
    return (file.modified - other.modified > 2 ? ["newer"] : []).concat(plain && file.size > other.size ? ["larger"] : []);
}

// Reading both is worth it when they can be the same and it takes a moment only.
function worthReading(file, other) {
    const plain = one => one.kind !== "dir" && one.kind !== "link";
    return plain(file) && plain(other) && file.size === other.size && file.size > 0 && file.size <= 256 * 1024 * 1024;
}

// clock: as in when() of files.js
function moment(seconds, clock) {
    if (!(seconds > 0)) return "";
    const date = new Date(seconds * 1000), two = value => String(value).padStart(2, "0");
    return date.getFullYear() + "-" + two(date.getMonth() + 1) + "-" + two(date.getDate()) + ", " + clock(date);
}

if (typeof module !== "undefined" && module.exports)
    module.exports = {
        isConflict: isConflict,
        fieldFor: fieldFor,
        keepBothName: keepBothName,
        suggestName: suggestName,
        marks: marks,
        worthReading: worthReading,
        moment: moment
    };
