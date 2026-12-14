// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Turn a local path into a file:// URL with each segment encoded, so spaces
// and characters like # or ? do not break image loading. Pure, no Qt.
function fileUrl(path) {
    if (typeof path !== "string" || path.length === 0) return "";
    const encoded = path.split("/").map(function (segment) {
        return encodeURIComponent(segment);
    }).join("/");
    return encoded.charAt(0) === "/" ? "file://" + encoded : "file:///" + encoded;
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = { fileUrl: fileUrl };
}
