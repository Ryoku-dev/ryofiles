// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

.pragma library
.import QtCore 6.2 as Core

function folder(name, home) {
    const paths = Core.StandardPaths;
    const locations = {
        Downloads: paths.DownloadLocation,
        Pictures: paths.PicturesLocation,
        Documents: paths.DocumentsLocation,
        Videos: paths.MoviesLocation,
        Music: paths.MusicLocation,
        Desktop: paths.DesktopLocation
    };
    if (locations[name] !== undefined) {
        const url = paths.writableLocation(locations[name]).toString();
        if (url.startsWith("file:///"))
            return decodeURIComponent(url.slice(7));
    }
    return home + "/" + name;
}

// Keep the existing shortcut identity for default folders.
function sidebarPath(name, home) {
    const path = folder(name, home);
    return path === home + "/" + name ? "~/" + name : path;
}
