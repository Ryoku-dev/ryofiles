// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Pure mapping from the backend's coarse kind to the icon and detail text the
// delegates show. No Qt here, so it shares a Node test with the protocol code.

var iconByKind = {
    dir: "folder",
    link: "emblem-symbolic-link",
    computer: "computer",
    text: "text-x-generic",
    image: "image-x-generic",
    audio: "audio-x-generic",
    video: "video-x-generic",
    archive: "package-x-generic",
    document: "application-pdf",
    partition: "folder-open",
    ssd: "computer",
    hdd: "drive-harddisk",
    drive: "computer",
    file: "text-x-generic"
};

// the mark on the page of a file that has no picture of its own
var glyphByKind = {
    text: "description", image: "image", audio: "music_note", video: "movie", archive: "folder_zip",
    document: "picture_as_pdf", computer: "computer", partition: "hard_drive", ssd: "hard_drive",
    hdd: "hard_drive", drive: "hard_drive", link: "link", file: "draft"
};

var detailByKind = {
    dir: "Folder",
    link: "Link",
    text: "Text file",
    image: "Image",
    audio: "Audio",
    video: "Video",
    archive: "Archive",
    document: "Document",
    computer: "Computer",
    partition: "Partition",
    ssd: "SSD",
    hdd: "HDD",
    drive: "Drive",
    file: "File"
};

function own(map, kind) {
    return Object.prototype.hasOwnProperty.call(map, kind) ? map[kind] : undefined;
}

function iconFor(kind) {
    return own(iconByKind, kind) || iconByKind.file;
}

function glyphFor(kind) {
    return own(glyphByKind, kind) || glyphByKind.file;
}

// The ending of a name, short enough to print on its page.
function ending(name) {
    var at = String(name).lastIndexOf(".");
    var end = at > 0 ? String(name).slice(at + 1) : "";
    return end.length <= 5 ? end.toUpperCase() : "";
}

function detailFor(kind) {
    return own(detailByKind, kind) || detailByKind.file;
}

// Any text is a "Text file" until its ending says more.
var texts = { md: "Markdown", markdown: "Markdown", sh: "Script", bash: "Script", zsh: "Script", fish: "Script", csv: "Table", tsv: "Table", txt: "Text file", text: "Text file" };
function detailOf(kind, name) {
    var end = kind === "text" ? ending(name) : "";
    return own(texts, end.toLowerCase()) || end || detailFor(kind);
}

// What a file is drawn as. Prose is a page, any other text is code.
var prose = { md: 1, markdown: 1, txt: 1, text: 1, rst: 1, org: 1, tex: 1, log: 1, srt: 1, nfo: 1 };
function artKind(data) {
    var kind = !data ? "file" : data.kind === "link" ? data.linkKind || "file" : data.kind;
    if (kind !== "text") return own(glyphByKind, kind) || kind === "dir" ? kind : "file";
    var at = String(data.name).lastIndexOf(".");
    return at < 1 || own(prose, String(data.name).slice(at + 1).toLowerCase()) ? "page" : "code";
}

function fileName(data) {
    return data.name || "";
}

// Where a search result sits below the searched folder. The tile shows it on
// its own line; a one-line row puts it after the name, so the name never gets cut.
function fileFolder(data) {
    const relative = data.relative || "";
    return relative.slice(0, Math.max(0, relative.lastIndexOf("/")));
}

function rowName(data) {
    const folder = fileFolder(data);
    return fileName(data) + (folder ? "  ·  " + folder : "");
}

function fileType(data) {
    return data.detail || "";
}

function iconName(data) {
    return data.icon || "folder";
}

// QML hands signals back as QVariantList, not a JS Array, so use length and
// indexing rather than Array.isArray or map.
function decorate(entries) {
    if (!entries || typeof entries.length !== "number") return [];

    // a folder shares its kinds and endings: work each out once per call, in
    // maps no name can reach
    var icons = Object.create(null), details = Object.create(null);
    var rows = [];
    for (var i = 0; i < entries.length; i++) {
        var entry = entries[i];
        // A link keeps its own kind but draws the target's base icon, so the
        // badge sits on a folder or a file rather than replacing it.
        var baseKind = entry.kind === "link" ? (entry.linkKind || "file") : entry.kind;
        var icon = own(icons, baseKind);
        if (icon === undefined) {
            icon = iconFor(baseKind);
            icons[baseKind] = icon;
        }
        var end = entry.kind === "text" ? ending(entry.name) : "";
        var dkey = entry.kind + "\u0000" + end;
        var detail = own(details, dkey);
        if (detail === undefined) {
            detail = detailOf(entry.kind, "x." + end);
            details[dkey] = detail;
        }
        rows.push({
            name: entry.name,
            relative: entry.relative || "",
            path: entry.path,
            kind: entry.kind,
            linkKind: entry.linkKind || "",
            icon: icon,
            detail: detail,
            hidden: String(entry.name || "").indexOf(".") === 0
        });
        if (entry.modified !== undefined) rows[i].modified = entry.modified;
    }
    return rows;
}

// Two decorated listings that would draw the same rows in the same order.
function same(before, after) {
    if (before.length !== after.length) return false;
    for (var i = 0; i < after.length; i++) {
        var a = before[i], b = after[i];
        if (Object.keys(a).length !== Object.keys(b).length) return false;
        for (var key in b) if (a[key] !== b[key]) return false;
    }
    return true;
}

// Hidden rows are visibly quieter while still selectable and hoverable.
function contentOpacity(hidden) {
    return hidden ? 0.55 : 1;
}

function formatSize(bytes) {
    if (typeof bytes !== "number" || bytes < 0) return "";
    if (bytes < 1024) return bytes + " B";
    var value = bytes;
    var units = ["KB", "MB", "GB", "TB"];
    var index = -1;
    do {
        value /= 1024;
        index++;
    } while (value >= 1024 && index < units.length - 1);
    return (value < 10 ? value.toFixed(1) : Math.round(value)) + " " + units[index];
}

function formatDate(unixSeconds) {
    if (typeof unixSeconds !== "number" || unixSeconds <= 0) return "";
    var date = new Date(unixSeconds * 1000);
    var pad = function (value) { return value < 10 ? "0" + value : String(value); };
    return date.getFullYear() + "-" + pad(date.getMonth() + 1) + "-" + pad(date.getDate());
}

// The widest a time of the day gets, whatever its half of the day is called there.
// The hour and the minutes are looked at one after the other: 84 looks, not 1440.
function widestTime(wide, clock) {
    const at = (hour, minute) => wide(clock(new Date(2026, 0, 1, hour, minute)));
    const most = (count, look) => Math.max(...Array.from({ length: count }, (_, i) => look(i)));
    return most(24, hour => at(hour, 0)) + most(60, minute => at(10, minute)) - at(10, 0);
}

// The same moment the way people say it: { day, time }, where day is "Today",
// "Yesterday" or the date. now is a Date, so a test can hold it still. clock turns
// a Date into words: TimeFormat.format, for the 12 or 24 hours of the desktop.
function when(unixSeconds, now, clock) {
    if (typeof unixSeconds !== "number" || unixSeconds <= 0) return { day: "", time: "" };
    var date = new Date(unixSeconds * 1000);
    var before = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
    var same = function (a, b) { return a.toDateString() === b.toDateString(); };
    if (same(date, now)) return { day: "Today", time: clock(date) };
    if (same(date, before)) return { day: "Yesterday", time: clock(date) };
    return { day: formatDate(unixSeconds), time: "" };
}

function basename(path) {
    return String(path).split("/").pop();
}

// The folder part of an absolute path. Anything at or above the root
// answers "/", so a cut item in "/" is recognized as being in "/".
function dirname(path) {
    var text = String(path);
    var cut = text.lastIndexOf("/");
    if (cut <= 0) return "/";
    return text.slice(0, cut);
}

// The inks that stand beside this one, without the one closest to it.
function apart(ink, others) {
    const far = other => Math.hypot(other.r - ink.r, other.g - ink.g, other.b - ink.b);
    const near = Math.min(...others.map(far));
    return others.filter(other => far(other) > near);
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = {
        same,
        apart: apart,
        widestTime: widestTime,
        iconFor: iconFor,
        glyphFor: glyphFor,
        ending: ending,
        detailOf: detailOf,
        artKind: artKind,
        detailFor: detailFor,
        fileName: fileName,
        fileType: fileType,
        iconName: iconName,
        decorate: decorate,
        fileFolder: fileFolder,
        rowName: rowName,
        contentOpacity: contentOpacity,
        basename: basename,
        dirname: dirname,
        formatSize: formatSize,
        formatDate: formatDate,
        when: when
    };
}
