// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Pure formatting for the preview pane's media metadata. QML owns the
// translation and layout; this module only turns one mediaInfo reply into
// printable values and rows.

function pad2(value) {
    return value < 10 ? "0" + value : String(value);
}

function formatDuration(seconds) {
    if (typeof seconds !== "number" || !Number.isFinite(seconds) || seconds <= 0) return "";
    const total = Math.round(seconds);
    const hours = Math.floor(total / 3600);
    const minutes = Math.floor((total % 3600) / 60);
    const secs = total % 60;
    if (hours > 0) return hours + ":" + pad2(minutes) + ":" + pad2(secs);
    return minutes + ":" + pad2(secs);
}

function formatDimensions(width, height) {
    if (typeof width !== "number" || typeof height !== "number"
        || !Number.isFinite(width) || !Number.isFinite(height)
        || width <= 0 || height <= 0) return "";
    return Math.round(width) + " × " + Math.round(height);
}

function formatExifDate(raw) {
    if (typeof raw !== "string") return "";
    const match = /^(\d{4}):(\d{2}):(\d{2})[ T](\d{2}):(\d{2})(?::\d{2})?$/.exec(raw.trim());
    if (!match) return "";
    if (match[1] === "0000" || match[2] === "00" || match[3] === "00") return "";
    return match[1] + "-" + match[2] + "-" + match[3] + " " + match[4] + ":" + match[5];
}

function cameraName(exif) {
    if (!exif) return "";
    const make = String(exif.make || "").trim();
    const model = String(exif.model || "").trim();
    if (!make) return model;
    if (!model) return make;
    if (model.toLowerCase().indexOf(make.toLowerCase()) === 0) return model;
    return make + " " + model;
}

// mediaRows turns one validated mediaInfo result into labelled rows. Labels
// stay in English here and QML translates them; empty values are omitted so
// the pane never shows a guessed field.
function mediaRows(info) {
    const rows = [];
    if (!info) return rows;
    const dimensions = formatDimensions(info.width, info.height);
    if (dimensions) rows.push({ label: "Dimensions", value: dimensions, kind: "mono" });
    const duration = formatDuration(info.duration);
    if (duration) rows.push({ label: "Duration", value: duration, kind: "mono" });
    const exif = info.exif || {};
    const camera = cameraName(exif);
    if (camera) rows.push({ label: "Camera", value: camera, kind: "text" });
    const taken = formatExifDate(exif.date);
    if (taken) rows.push({ label: "Taken", value: taken, kind: "mono" });
    return rows;
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = {
        formatDuration: formatDuration,
        formatDimensions: formatDimensions,
        formatExifDate: formatExifDate,
        cameraName: cameraName,
        mediaRows: mediaRows
    };
}
