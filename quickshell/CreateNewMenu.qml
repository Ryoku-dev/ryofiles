// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Keep the whole cascade on one side while the pane has the room for it.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

FileSubmenu {
    id: create
    objectName: "createNewMenu"
    signal chosen(string command, string extension)

    width: Math.min(implicitWidth, Math.max(120, 3 * Tone.menuItem))
    readonly property real outerWidth: Math.min(host.implicitWidth, host.parent.width)
    readonly property real sideWidth: width + outerWidth
    readonly property real leftRoom: host.x
    readonly property real rightRoom: host.parent.width - host.x - host.width
    opensLeft: I18n.rtl ? leftRoom >= Math.min(sideWidth, rightRoom)
        : rightRoom < Math.min(sideWidth, leftRoom)

    function positionHost(preferredX) {
        const last = host.parent.width - host.width;
        const x = Math.max(0, Math.min(preferredX, last));
        if (x >= sideWidth || last - x >= sideWidth || last < sideWidth) return x;
        return x > last / 2 ? sideWidth : last - sideWidth;
    }

    items: [
        { label: I18n.tr("Folder"), action: "createFolder" },
        { label: I18n.tr("File"), action: "createFile", submenu: true }
    ]
    onAction: command => chosen(command, "")
    submenu: NewFileMenu {
        host: create
        hostTop: create.hostTop + create.y
        paneHeight: create.paneHeight
        hostLeft: create.hostLeft + create.x
        paneWidth: create.paneWidth
        width: create.outerWidth
        opensLeft: create.opensLeft
        onAction: type => create.chosen("createFile", type === "empty" ? "" : type)
    }
}
