// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The window's own signs, as lines in a box of 24 by 24. They go by the name
// of the Material symbol they stand in for; one that is not here is a glyph.
var signs = {
    home: "M4 11l8-7 8 7v9h-5v-6H9v6H4z",
    history: "M12 21a9 9 0 1 0 0-18a9 9 0 0 0 0 18zM12 7v5l3 2",
    download: "M12 4v11M7 11l5 5l5-5M5 20h14",
    image: "M4 5h16v14H4zM4 16l5-5l4 4l3-3l4 4M15 9h0.01",
    description: "M6 3h8l4 4v14H6zM14 3v4h4",
    movie: "M4 6h11v12H4zM15 11l5-3v8l-5-3",
    music_note: "M9 18V6l10-2v12M9 18a2.500 2.500 0 1 1-5 0a2.500 2.500 0 0 1 5 0zM19 16a2.500 2.500 0 1 1-5 0a2.500 2.500 0 0 1 5 0z",
    computer: "M5 5h14v10H5zM3 19h18",
    desktop_windows: "M3 5h18v11H3zM9 20h6M12 16v4",
    hard_drive: "M4 13h16v6H4zM4 13l3-8h10l3 8M16 16h0.01",
    usb: "M7 8h10v12H7zM9 4h6v4H9z",
    lan: "M9 4h6v5H9zM3 15h6v5H3zM15 15h6v5h-6zM12 9v3M6 15v-3h12v3",
    folder: "M4 6h6l2 2.500h8V19H4z",
    code: "M8 7l-5 5l5 5M16 7l5 5l-5 5M13.500 5l-3 14",
    draft: "M6 3h8l4 4v14H6zM14 3v4h4",
    group: "M9 11a3 3 0 1 0 0-6a3 3 0 0 0 0 6zM3 19c0-3 2.500-5 6-5s6 2 6 5M16 5.500a3 3 0 0 1 0 5.500M18 14.500c2 .8 3 2.400 3 4.500",
    sports_esports: "M7 8h10a4 4 0 0 1 4 4l.500 4a2.200 2.200 0 0 1-4 1.300L16 15H8l-1.500 2.300a2.200 2.200 0 0 1-4-1.300L3 12a4 4 0 0 1 4-4zM8 10.500v3M6.500 12h3M16 12h0.01",
    "delete": "M5 7h14M9 7V4h6v3M7 7l1 13h8l1-13",
    add: "M12 5v14M5 12h14",
    search: "M11 18a7 7 0 1 0 0-14a7 7 0 0 0 0 14zM16 16l5 5",
    go: "M5 12h14M13 6l6 6l-6 6",
    back: "M15 5l-7 7l7 7",
    forward: "M9 5l7 7l-7 7",
    close: "M6 6l12 12M18 6L6 18",
    sort: "M4 7h16M4 12h11M4 17h6",
    branch: "M7 15.500v-7M7 8.500a2.500 2.500 0 1 0 0-5a2.500 2.500 0 0 0 0 5zM7 20.500a2.500 2.500 0 1 0 0-5a2.500 2.500 0 0 0 0 5zM17 11a2.500 2.500 0 1 0 0-5a2.500 2.500 0 0 0 0 5zM17 11c0 4-6 2.500-8.500 5",
    shelf: "M3 19h18M5 19V9h5v10M10 19V5h4v14M14.500 9.500l3.500-1l3 10.500",
    beside: "M4 5h7v14H4zM13 5h7v14h-7z",
    side: "M4 5h16v14H4zM9.500 5v14",
    today: "M5 5h14v15H5zM5 10h14M9 3v4M15 3v4M9 14h2v2H9z",
    space: "M4 4h16v16H4zM13 4v16M13 11h7M4 14h9",
    check: "M5 13l4 4L19 7",
    edit: "M5 19l1-4.500L16 4.500l3.500 3.500L9.500 18zM13.500 7l3.500 3.500",
    keep: "M7 4h10v16l-5-4l-5 4z",
    audio_file: "M9 18V6l10-2v12M9 18a2.500 2.500 0 1 1-5 0a2.500 2.500 0 0 1 5 0zM19 16a2.500 2.500 0 1 1-5 0a2.500 2.500 0 0 1 5 0z",
    folder_zip: "M4 6h6l2 2.500h8V19H4zM15 9v2M15 13v2",
    content_copy: "M9 8h11v12H9zM6 16H4V4h11v2",
    unarchive: "M4 6h6l2 2.500h8V19H4zM12 17v-5M9.500 14.500l2.500-2.500l2.500 2.500"
};
function sign(name) { return Object.prototype.hasOwnProperty.call(signs, name) ? signs[name] : ""; }

if (typeof module !== "undefined" && module.exports) module.exports = { signs: signs, sign: sign };
