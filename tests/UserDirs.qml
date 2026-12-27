// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only
import QtQml
import QtCore
import "../quickshell/lib/userDirs.js" as UserDirs

QtObject {
    Component.onCompleted: {
        const home = decodeURIComponent(StandardPaths.writableLocation(StandardPaths.HomeLocation).toString().slice(7));
        const expected = { Downloads: "Descargas con %20 ñ", Documents: "Documentos", Videos: "Vídeos", Pictures: "Imágenes" };
        for (const name of Object.keys(expected)) {
            const path = home + "/" + expected[name];
            if (UserDirs.folder(name, home) !== path || UserDirs.sidebarPath(name, home) !== path)
                return Qt.exit(1);
        }
        if (UserDirs.sidebarPath("Music", home) !== "~/Music" || UserDirs.folder("Projects", home) !== home + "/Projects")
            return Qt.exit(1);
        Qt.exit(0);
    }
}
