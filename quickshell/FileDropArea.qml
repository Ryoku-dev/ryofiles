// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A live drag from our own window can move files or pin a folder. Drops from
// other apps open the same drop menu; their drag action stays copy-only on the
// wire, and the chosen action goes through a confirmation dialog.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/drop.js" as Drop

DropArea {
    id: area
    required property FileDrag transfer
    property string folder: ""
    property bool pin: false
    // its owner shows by itself that something hangs over it
    property bool bare: false
    signal pinRequested(string path)
    // the shelf takes what this window drags, and moves nothing
    property bool keeps: false
    signal kept(var paths)

    keys: ["ryofiles-files", "text/uri-list"]
    enabled: transfer.enabled && (transfer.active
        ? (keeps || (pin ? transfer.canPin : Drop.accepts(transfer.paths, folder, transfer.origin)))
        : folder.startsWith("/"))

    function offer(event) {
        if (transfer.active && event.source === transfer)
            event.accept(pin || keeps || !transfer.owner || transfer.copy ? Qt.CopyAction : Qt.MoveAction);
        else if (!transfer.active && !pin && event.hasUrls && (event.supportedActions & Qt.CopyAction))
            event.accept(Qt.CopyAction);
        else
            event.accepted = false;
    }

    function reason(error) {
        if (error === "empty") return I18n.tr("The other app provided no file paths");
        if (error === "limit") return I18n.tr("The file list is too large. Drop fewer items at once.");
        if (error === "long") return I18n.tr("A dropped path is too long");
        if (error === "invalid") return I18n.tr("Only valid local file URLs can be copied");
        return I18n.tr("A folder cannot be copied into itself");
    }

    onEntered: event => offer(event)
    onPositionChanged: event => offer(event)
    onDropped: event => {
        offer(event);
        if (!event.accepted) return;
        if (!transfer.active) {
            const result = Drop.localPaths(event.getDataAsString("text/uri-list"));
            if (result.error || !Drop.accepts(result.paths, folder, "")) {
                event.accepted = false;
                transfer.refused(reason(result.error));
                return;
            }
            transfer.imported(result.paths, folder,
                area.mapToItem(transfer.parent, event.x, event.y));
        } else if (keeps) {
            kept(transfer.paths);
        } else if (pin) {
            pinRequested(transfer.paths[0]);
        } else {
            // The native drag can come back to this window. Its original
            // pointer no longer owns the mouse, so use the new drop point.
            const copy = transfer.owner ? transfer.copy : !!(event.modifiers & Qt.ControlModifier);
            transfer.requested(transfer.paths, folder, copy,
                area.mapToItem(transfer.parent, event.x, event.y));
        }
    }

    CutRect {
        anchors.fill: parent
        visible: area.containsDrag && !area.bare
        cut: Tone.rowCut
        fill: Tone.hoverWash
        strokeWidth: 2 * LithicTokens.size.hairline
        strokeColor: Tone.accent
    }
}
