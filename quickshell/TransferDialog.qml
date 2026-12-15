// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Incoming desktop transfers and drops require confirmation. Keep every
// source inspectable, even when an external app offers a large group.
import QtQuick
import QtQuick.Controls as Controls
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/drop.js" as Drop

Dialog {
    id: dialog
    objectName: "transferDialog"
    property var sources: []
    property string destination: ""
    property string mode: "copy"
    property string origin: "clipboard"
    signal confirmed(string transferMode)

    function openFor(paths, folder, transferMode = "copy", source = "clipboard") {
        sources = paths;
        destination = folder;
        mode = transferMode === "cut" || transferMode === "link" ? transferMode : "copy";
        origin = source;
        open();
    }

    dialogWidth: 460
    title: dialog.mode === "cut" ? I18n.tr("Move into folder")
        : dialog.mode === "link" ? I18n.tr("Link into folder") : I18n.tr("Copy into folder")
    closePolicy: Controls.Popup.CloseOnEscape | Controls.Popup.CloseOnPressOutside
    actions: [
        { text: I18n.tr("Cancel"), kind: "quiet" },
        { text: dialog.mode === "cut" ? I18n.tr("Move")
            : dialog.mode === "link" ? I18n.tr("Link") : I18n.tr("Copy"), kind: "gold" }
    ]
    onActionTriggered: index => {
        if (index === 1) confirmed(dialog.mode);
    }
    onClosed: {
        sources = [];
        destination = "";
        mode = "copy";
        origin = "clipboard";
    }

    Column {
        width: parent ? parent.width : 0
        spacing: LithicTokens.space.s2
        Label {
            width: parent.width
            visible: dialog.mode === "cut"
            text: dialog.origin === "drop"
                ? I18n.tr("Moving them removes the originals.")
                : I18n.tr("These items were cut in another app. Moving them removes the originals.")
            typeRole: "body"
            inkRole: "fg2"
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
        Label {
            width: parent.width
            visible: dialog.mode === "link"
            text: I18n.tr("Links point to the originals and stop working if they move.")
            typeRole: "body"
            inkRole: "fg2"
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
        Label {
            text: dialog.sources.length === 1 ? I18n.tr("1 item") : I18n.tr("%1 items").arg(dialog.sources.length)
            typeRole: "label"
        }
        ListView {
            width: parent.width
            height: Math.min(contentHeight, FrameMetrics.fieldHeight * 4)
            clip: true
            model: dialog.sources
            Controls.ScrollBar.vertical: Controls.ScrollBar {}
            delegate: Item {
                id: row
                required property string modelData
                width: ListView.view.width - LithicTokens.space.s3
                height: pathLabel.implicitHeight
                Label {
                    id: pathLabel
                    width: parent.width
                    text: Drop.displayPath(row.modelData)
                    textFormat: Text.PlainText
                    typeRole: "body"
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }
            }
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
            wrapMode: Text.Wrap
            maximumLineCount: 3
            elide: Text.ElideMiddle
        }
    }
}
