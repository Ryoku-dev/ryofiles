// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// An incoming desktop copy requires confirmation. Keep every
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
    signal confirmed()

    function openFor(paths, folder) {
        sources = paths;
        destination = folder;
        open();
    }

    dialogWidth: 460
    title: I18n.tr("Copy into folder")
    closePolicy: Controls.Popup.CloseOnEscape | Controls.Popup.CloseOnPressOutside
    actions: [
        { text: I18n.tr("Cancel"), kind: "quiet" },
        { text: I18n.tr("Copy"), kind: "gold" }
    ]
    onActionTriggered: index => {
        if (index === 1) confirmed();
    }
    onClosed: {
        sources = [];
        destination = "";
    }

    Column {
        width: parent ? parent.width : 0
        spacing: LithicTokens.space.s2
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
