// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

FileSubmenu {
    id: openWith

    objectName: "openWithMenu"
    signal chosen(string id)

    property string asked: ""
    property var rows: []
    readonly property bool blocked: rows.length === 0

    items: openWith.rows.map(row => ({
        label: row.name,
        icon: row.icon,
        fallback: "open_in_new",
        action: row.id
    }))
    onAction: id => openWith.chosen(id)

    opensLeft: I18n.rtl ? host.x >= width
        : host.x + host.width + width > host.parent.width

    property string target: host.visible ? host.filePath : ""
    onTargetChanged: ask()

    function ask() {
        const path = host.visible && !host.isFolder && !host.atTrash
            && host.selectionCount < 2 ? host.filePath : "";
        asked = path;
        rows = [];
        if (path === "")
            return;
        Backend.appsFor(path, list => {
            if (asked === path && host.visible)
                rows = list || [];
        }, () => {
            asked = "";
        });
    }
}
