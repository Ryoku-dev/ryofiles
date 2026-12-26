// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A name clash during copy or move waits for an explicit choice. Keep Both
// accepts a chosen name or leaves the field empty for automatic numbering.
// Replace is the destructive choice and moves the existing item to Trash first.
// Both files are shown side by side, so the choice is no guess.
import QtQuick
import QtQuick.Controls as Controls
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/board.js" as Plan
import "lib/conflict.js" as Conflict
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
    // how many more wait after this one, and whether they get the same answer
    property int more: 0
    property bool forAll: false
    // what is there now and what comes, as stat tells it
    property var sides: []
    property bool alike: false
    signal resolved(string action, string name, bool forAll)

    function _ask(path, folder) {
        const paths = [folder.replace(/\/$/, "") + "/" + Files.basename(path), path];
        const wanted = () => dialog.itemPath === path && dialog.destination === folder;
        Backend.stat(paths, stats => {
            if (!wanted() || stats.length !== 2 || stats.some(stat => stat.error)) return;
            dialog.sides = stats.map(stat => Object.assign({}, stat, { name: Files.basename(stat.path), kind: stat.type || stat.kind, linkKind: stat.targetKind }));
            if (Conflict.worthReading(stats[0], stats[1]))
                Backend.alike(paths, result => { if (wanted()) dialog.alike = result.groups.length > 0; });
        });
    }

    function openFor(path, folder, transferCommand, suggestion = "", failureText = "", others = 0) {
        dialog.itemPath = path;
        dialog.destination = folder;
        dialog.command = transferCommand === "move" ? "move" : "copy";
        dialog._pendingAction = "";
        dialog._pendingName = "";
        field.text = suggestion || "";
        dialog.failure = failureText || "";
        dialog.more = others;
        dialog.forAll = false;
        dialog.sides = [];
        dialog.alike = false;
        dialog._ask(path, folder);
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

    dialogWidth: 500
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
        const closing = dialog._pendingAction !== "";
        const action = dialog._pendingAction || "skip";
        const name = action === "keep-both" ? (dialog._pendingName || "") : "";
        dialog._pendingAction = "";
        dialog._pendingName = "";
        dialog.itemPath = "";
        dialog.destination = "";
        dialog.command = "copy";
        dialog.failure = "";
        // closing it is a no to this one, not to all of them
        const all = dialog.forAll && closing;
        dialog.forAll = false;
        dialog.resolved(action, name, all);
    }

    Column {
        width: parent ? parent.width : 0
        spacing: LithicTokens.space.s2
        Label {
            width: parent.width
            text: I18n.tr("%1 is already in %2.")
                .arg(Drop.displayPath(Files.basename(dialog.itemPath)))
                .arg(Drop.displayPath(dialog.destination))
            textFormat: Text.PlainText
            typeRole: "body"
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
        Row {
            id: pair
            width: parent.width
            spacing: 10
            readonly property real tall: Math.max(204, ...[0, 1].map(i => i < cards.count && cards.itemAt(i) ? cards.itemAt(i).filled : 0))
            Repeater {
                id: cards
                model: 2
                CutRect {
                    id: side
                    required property int index
                    readonly property var file: dialog.sides[index] || null
                    readonly property var marks: file ? Conflict.marks(file, dialog.sides[1 - index]) : []
                    objectName: index ? "conflictComing" : "conflictThere"
                    width: (pair.width - pair.spacing) / 2
                    readonly property real filled: 126 + facts.height + 14
                    height: pair.tall
                    cut: 12
                    fill: Lithic.alpha(Lithic.fg, 0.05)
                    Item {
                        width: parent.width
                        height: 124
                        FilePreview {
                            // the whole picture, once its own shape is known
                            readonly property real shape: art && art.ratio > 0 ? art.ratio : Plan.shapeOf(artKind)
                            anchors.centerIn: parent
                            visible: side.file !== null
                            rich: true
                            height: Math.min(96, 160 / shape)
                            width: height * shape
                            imageSize: height
                            pictureSize: 256
                            nearViewport: side.file !== null
                            modelData: side.file
                        }
                    }
                    Column {
                        id: facts
                        x: 14
                        y: 126
                        width: parent.width - 28
                        spacing: 3
                        Label {
                            width: parent.width
                            horizontalAlignment: Text.AlignLeft
                            text: side.index === 0 ? I18n.tr("There now") : dialog.command === "move" ? I18n.tr("The one you move") : I18n.tr("The one you copy")
                            typeRole: "row"
                            font.weight: Font.Bold
                        }
                        Repeater {
                            model: side.file ? [["larger", side.file.kind === "dir" ? I18n.tr("Folder") : Files.formatSize(side.file.size)], ["newer", Conflict.moment(side.file.modified, TimeFormat.format)]] : []
                            Label {
                                required property var modelData
                                readonly property bool stands: side.marks.includes(modelData[0])
                                width: parent.width
                                horizontalAlignment: Text.AlignLeft
                                // the word that tells them apart goes to a line of its own before it is cut off
                                text: modelData[1] + (stands ? " " + ("\u00b7 " + (modelData[0] === "larger" ? I18n.tr("larger") : I18n.tr("newer"))).replace(/ /g, "\u00a0") : "")
                                wrapMode: Text.Wrap
                                elide: Text.ElideNone
                                typeRole: "detail"
                                font.pixelSize: 13
                                numeric: true
                                inkRole: stands ? "fg" : "fg3"
                            }
                        }
                    }
                }
            }
        }
        Label {
            objectName: "conflictWords"
            width: parent.width
            text: dialog.alike ? I18n.tr("Both hold the same, byte for byte. You can skip it.")
                : I18n.tr("Replace puts the one there now in the Trash.")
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
        Item {
            width: parent.width
            height: 30
            visible: dialog.more > 0
            TickBox {
                id: allBox
                objectName: "conflictForAll"
                anchors.left: parent.left
                anchors.leftMargin: -6
                ticked: dialog.forAll ? "all" : "none"
                text: rest.text
                onClicked: dialog.forAll = !dialog.forAll
            }
            Label {
                id: rest
                anchors.left: allBox.right
                anchors.right: parent.right
                anchors.leftMargin: 4
                anchors.verticalCenter: parent.verticalCenter
                horizontalAlignment: Text.AlignLeft
                text: dialog.more === 1 ? I18n.tr("Do the same with the other one") : I18n.tr("Do the same with the other %1").arg(dialog.more)
                typeRole: "body"
                TapHandler { onTapped: dialog.forAll = !dialog.forAll }
                HoverHandler { cursorShape: Qt.PointingHandCursor }
            }
        }
    }
}
