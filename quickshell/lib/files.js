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

function detailFor(kind) {
    return own(detailByKind, kind) || detailByKind.file;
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

    var rows = [];
    for (var i = 0; i < entries.length; i++) {
        var entry = entries[i];
        // A link keeps its own kind but draws the target's base icon, so the
        // badge sits on a folder or a file rather than replacing it.
        var baseKind = entry.kind === "link" ? (entry.linkKind || "file") : entry.kind;
        rows.push({
            name: entry.name,
            relative: entry.relative || "",
            path: entry.path,
            kind: entry.kind,
            linkKind: entry.linkKind || "",
            originalPath: entry.originalPath || "",
            icon: iconFor(baseKind),
            detail: detailFor(entry.kind),
            hidden: String(entry.name || "").indexOf(".") === 0
        });
    }
    return rows;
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

if (typeof module !== "undefined" && module.exports) {
    module.exports = {
        iconFor: iconFor,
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
        formatDate: formatDate
    };
}
