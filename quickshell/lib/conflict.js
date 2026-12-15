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
    const used = new Set(Array.isArray(taken) ? taken : []);
    for (let n = 1; n <= 10000; n++) {
        const candidate = keepBothName(name, n);
        if (!used.has(candidate)) return candidate;
    }
    return keepBothName(name, 1);
}

if (typeof module !== "undefined" && module.exports)
    module.exports = {
        isConflict: isConflict,
        fieldFor: fieldFor,
        keepBothName: keepBothName,
        suggestName: suggestName
    };
