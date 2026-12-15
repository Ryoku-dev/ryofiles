// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A name clash during copy or move waits for an explicit choice. Keep Both
// accepts a chosen name or leaves the field empty for automatic numbering.
// Replace is the destructive choice and moves the existing item to Trash first.
import QtQuick
import QtQuick.Controls as Controls
import Lithic
import Ryoku.Ui.Singletons
import "lib/drop.js" as Drop
import "lib/files.js" as Files

Dialog {
    id: dialog
    objectName: "conflictDialog"
    property string itemPath: ""
    property string destination: ""
    property string command: "copy"
    property string failure: ""
    property string _pendingAction: ""
    property string _pendingName: ""
    signal resolved(string action, string name)

    function openFor(path, folder, transferCommand, suggestion = "", failureText = "") {
        dialog.itemPath = path;
        dialog.destination = folder;
        dialog.command = transferCommand === "move" ? "move" : "copy";
        dialog._pendingAction = "";
        dialog._pendingName = "";
        field.text = suggestion || "";
        dialog.failure = failureText || "";
        dialog.open();
    }

    function choose(action, name) {
        const allowed = ["skip", "keep-both", "replace"];
        dialog._pendingAction = allowed.indexOf(action) >= 0 ? action : "skip";
        if (dialog._pendingAction === "keep-both" && name !== undefined)
            field.text = name;
        dialog._pendingName = dialog._pendingAction === "keep-both"
            ? field.text.trim() : "";
        dialog.close();
    }

    dialogWidth: 460
    title: I18n.tr("Already in this folder")
    closePolicy: Controls.Popup.CloseOnEscape | Controls.Popup.CloseOnPressOutside
    actions: [
        { text: I18n.tr("Skip"), kind: "quiet", closeOnTrigger: false },
        { text: I18n.tr("Keep Both"), kind: "gold", closeOnTrigger: false },
        { text: I18n.tr("Replace"), kind: "danger", closeOnTrigger: false }
    ]
    onActionTriggered: index => {
        const choices = ["skip", "keep-both", "replace"];
        if (index >= 0 && index < choices.length)
            dialog.choose(choices[index]);
    }
    onOpened: {
        field.forceActiveFocus();
        field.select(0, field.text.length);
    }
    onClosed: {
        const action = dialog._pendingAction || "skip";
        const name = action === "keep-both" ? (dialog._pendingName || "") : "";
        dialog._pendingAction = "";
        dialog._pendingName = "";
        dialog.itemPath = "";
        dialog.destination = "";
        dialog.command = "copy";
        dialog.failure = "";
        dialog.resolved(action, name);
    }

    Column {
        width: parent ? parent.width : 0
        spacing: LithicTokens.space.s2
        Label {
            width: parent.width
            text: I18n.tr("%1 is already in this folder.")
                .arg(Drop.displayPath(Files.basename(dialog.itemPath)))
            textFormat: Text.PlainText
            typeRole: "body"
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
        Label {
            text: I18n.tr("Destination")
            typeRole: "label"
        }
        Label {
            width: parent.width
            text: Drop.displayPath(dialog.destination)
            textFormat: Text.PlainText
            typeRole: "body"
            inkRole: "fg2"
            wrapMode: Text.Wrap
            maximumLineCount: 3
            elide: Text.ElideMiddle
        }
        Label {
            width: parent.width
            text: I18n.tr("Skip leaves the existing item alone. Keep Both uses the name below. Replace moves the existing item to Trash.")
            typeRole: "body"
            inkRole: "fg2"
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
        TextField {
            id: field
            objectName: "conflictName"
            width: parent.width
            label: I18n.tr("New name")
            placeholderText: I18n.tr("Leave empty to name it automatically")
            onTextChanged: dialog.failure = ""
            onAccepted: dialog.choose("keep-both")
        }
        Label {
            width: parent.width
            text: dialog.failure
            visible: text.length > 0
            textFormat: Text.PlainText
            wrapMode: Text.Wrap
            elide: Text.ElideNone
            typeRole: "body"
            inkRole: "jasper"
        }
    }
}
