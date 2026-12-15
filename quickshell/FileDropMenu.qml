// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The choice itself confirms a move. Nothing runs just because the mouse
// button was released, and dismissing the popup leaves the selection alone.
import QtQuick
import QtQuick.Controls as Controls
import Lithic
import Ryoku.Ui.Singletons

Controls.Popup {
    id: popup
    objectName: "fileDropMenu"
    property var sources: []
    property string destination: ""
    property bool external: false
    signal chosen(string command, var paths, string folder)

    modal: true
    dim: false
    focus: true
    padding: 0
    margins: LithicTokens.space.s2
    background: null
    closePolicy: Controls.Popup.CloseOnEscape | Controls.Popup.CloseOnPressOutside

    function openFor(paths, folder, point, fromOtherApp = false) {
        sources = paths;
        destination = folder;
        external = fromOtherApp;
        x = point.x + width + margins > parent.width ? point.x - width : point.x;
        y = point.y + height + margins > parent.height ? point.y - height : point.y;
        choices.visible = true;
        open();
    }

    onOpened: choices.forceActiveFocus(Qt.PopupFocusReason)
    onClosed: {
        sources = [];
        destination = "";
        external = false;
    }
    FileContextMenu {
        id: choices
        objectName: "dropChoices"
        items: [
            { label: I18n.tr("Copy Here"), glyph: "content_copy", action: "copy" },
            { label: I18n.tr("Move Here"), glyph: "drive_file_move", action: "move" },
            { label: I18n.tr("Link Here"), glyph: "link", action: "link" },
            { divider: true },
            { label: I18n.tr("Cancel"), glyph: "close", action: "cancel" }
        ]
        onAction: command => {
            if (command !== "cancel") popup.chosen(command, popup.sources, popup.destination);
            popup.close();
        }
    }
}
