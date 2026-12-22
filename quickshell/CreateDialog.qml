// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A single destination, independent of the file selection. Keep the draft
// and keyboard focus when the backend rejects a name or finds a collision.
import QtQuick
import QtQuick.Controls as Controls
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/drop.js" as Drop

Dialog {
    id: dialog
    objectName: "createDialog"
    property string destination: ""
    property bool folder: false
    property string extension: ""
    property bool busy: false
    property string failure: ""
    readonly property bool canSubmit: !busy && field.text.trim().length > 0
    signal created(string parentPath, string name, string command, string createdPath)

    function openFor(path, makeFolder, suffix = "") {
        if (visible || busy) return;
        destination = path;
        folder = makeFolder;
        extension = makeFolder ? "" : suffix;
        failure = "";
        field.text = title + extension;
        open();
    }

    function submit() {
        if (!visible || !canSubmit) return;
        const request = { path: destination, name: field.text };
        const document = extension === ".docx" || extension === ".xlsx";
        if (document && !field.text.toLowerCase().endsWith(extension)) {
            failure = I18n.tr("Keep the %1 extension for this document").arg(extension);
            return;
        }
        busy = true;
        const command = folder ? "createFolder" : document ? "createDocument" : "createFile";
        Backend.operation(command, request, (ok, code, message, result) => {
            dialog.busy = false;
            if (ok) {
                const base = request.path.length > 1
                    ? request.path.replace(/\/+$/, "") : request.path;
                const createdPath = (typeof result === "string" && result)
                    ? result : (base === "/" ? "" : base) + "/" + request.name;
                dialog.close();
                dialog.created(request.path, request.name, command, createdPath);
                return;
            }
            if (code === "unknown_command")
                dialog.failure = document ? I18n.tr("Update the Ryofiles backend to create Office documents")
                    : I18n.tr("Update the Ryofiles backend to create files and folders");
            else dialog.failure = message || I18n.tr("Operation failed");
            field.forceActiveFocus();
        });
    }

    title: folder ? I18n.tr("New Folder") : I18n.tr("New File")
    dialogWidth: 460
    closePolicy: busy ? Controls.Popup.NoAutoClose
        : Controls.Popup.CloseOnEscape | Controls.Popup.CloseOnPressOutside
    actions: [
        { text: I18n.tr("Cancel"), kind: "quiet", enabled: !dialog.busy },
        { text: I18n.tr("Create"), kind: "gold", enabled: dialog.canSubmit, closeOnTrigger: false }
    ]
    onActionTriggered: index => {
        if (index === 1) submit();
    }
    onOpened: {
        field.forceActiveFocus();
        field.select(0, field.text.length - extension.length);
    }

    Column {
        width: parent ? parent.width : 0
        spacing: LithicTokens.space.s2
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
        TextField {
            id: field
            objectName: "createName"
            width: parent.width
            label: I18n.tr("Name")
            enabled: !dialog.busy
            onTextChanged: dialog.failure = ""
            onAccepted: dialog.submit()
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
