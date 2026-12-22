// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Right-side preview pane: one selected item's thumbnail and metadata.
// Qt never decodes the source file; the preview is the backend's validated
// PNG and the metadata comes from the backend's mediaInfo reply.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/files.js" as Files
import "lib/prefetch.js" as Prefetch
import "lib/preview.js" as Preview
import "lib/urls.js" as Urls

Item {
    id: pane
    objectName: "previewPane"

    property string path: ""
    property var entry: null
    property var stat: null
    property var folderSize: null
    property int selectedCount: 0
    property int refreshTick: 0

    property string previewFile: ""
    property var media: null
    property var _thumbTicket: null
    property var _mediaTicket: null

    readonly property int previewSize: 512
    readonly property bool single: pane.path !== "" && pane.entry !== null
    readonly property bool hasPreview: pane.single && Prefetch.eligible(pane.entry.kind)
    readonly property string placeholder: {
        if (pane.selectedCount > 1)
            return I18n.tr("%1 items selected").arg(pane.selectedCount);
        if (pane.selectedCount === 1)
            return I18n.tr("Preview unavailable");
        return I18n.tr("Select a file to preview");
    }
    // A media probe only runs once stat has answered for this exact path, so
    // the request key includes the file state and an edit triggers a fresh
    // probe after refresh. Folders have no media metadata.
    readonly property string mediaRequestKey: {
        if (!pane.single || !pane.stat || pane.stat.error
            || pane.stat.path !== pane.path || pane.stat.kind === "dir")
            return "";
        return pane.path + "|" + pane.stat.size + "|" + pane.stat.modified;
    }
    readonly property var rows: {
        if (!pane.single) return [];
        const out = [{
            label: "Type",
            value: I18n.tr(Files.detailFor(pane.entry.kind)),
            kind: "text"
        }];
        const mediaRows = Preview.mediaRows(pane.media);
        for (let i = 0; i < mediaRows.length; i++)
            out.push(mediaRows[i]);
        if (pane.stat && !pane.stat.error && pane.stat.path === pane.path) {
            const folder = pane.stat.kind === "dir";
            if (folder && !pane.folderSize) {
                out.push({ label: "Size", value: I18n.tr("Calculating..."), kind: "text" });
            } else {
                const size = folder && pane.folderSize && !pane.folderSize.error
                    ? pane.folderSize.size : pane.stat.size;
                out.push({ label: "Size", value: Files.formatSize(size), kind: "mono" });
            }
            out.push({ label: "Modified", value: Files.formatDate(pane.stat.modified), kind: "mono" });
            if (folder && pane.folderSize && !pane.folderSize.error) {
                out.push({
                    label: "Contains",
                    value: I18n.tr("%1 files, %2 folders")
                        .arg(pane.folderSize.files).arg(pane.folderSize.folders),
                    kind: "mono"
                });
            }
        }
        return out;
    }

    onPathChanged: {
        pane.reloadPreview();
        if (pane._mediaTicket) {
            pane._mediaTicket.dead = true;
            pane._mediaTicket = null;
        }
        pane.media = null;
    }
    onEntryChanged: pane.reloadPreview()
    onMediaRequestKeyChanged: pane.requestMedia()
    onRefreshTickChanged: {
        pane.reloadPreview();
        pane.requestMedia();
    }
    Component.onDestruction: pane.cancelTickets()

    function cancelTickets() {
        if (pane._thumbTicket) {
            pane._thumbTicket.dead = true;
            pane._thumbTicket = null;
        }
        if (pane._mediaTicket) {
            pane._mediaTicket.dead = true;
            pane._mediaTicket = null;
        }
    }

    // The ticket is a plain object, so a reply that arrives after this pane is
    // destroyed can drop it without reading a destroyed QML object.
    function reloadPreview() {
        if (pane._thumbTicket) {
            pane._thumbTicket.dead = true;
            pane._thumbTicket = null;
        }
        pane.previewFile = "";
        // Read path and entry directly: derived bindings such as single and
        // hasPreview can still be stale while a change handler is running.
        if (pane.path === "" || pane.entry === null
            || !Prefetch.eligible(pane.entry.kind))
            return;
        const ticket = { dead: false };
        pane._thumbTicket = ticket;
        Backend.thumbnail(pane.path, pane.previewSize, 0, function (file) {
            if (ticket.dead) return;
            pane.previewFile = file || "";
        });
    }

    function requestMedia() {
        if (pane._mediaTicket) {
            pane._mediaTicket.dead = true;
            pane._mediaTicket = null;
        }
        pane.media = null;
        const key = pane.mediaRequestKey;
        if (key === "") return;
        const path = pane.path;
        const ticket = { dead: false };
        pane._mediaTicket = ticket;
        Backend.mediaInfo(path, function (info) {
            if (ticket.dead || pane.path !== path) return;
            pane.media = info;
        }, function () {
            if (ticket.dead) return;
            pane.media = null;
        });
    }

    Rectangle {
        x: I18n.rtl ? parent.width - width : 0
        y: 0
        width: LithicTokens.size.hairline
        height: parent.height
        color: Tone.divider
        visible: Tone.hasDivider
    }

    Label {
        visible: !pane.single
        anchors.centerIn: parent
        width: Math.max(0, parent.width - 2 * LithicTokens.space.s4)
        horizontalAlignment: Text.AlignHCenter
        wrapMode: Text.Wrap
        text: pane.placeholder
        typeRole: "body"
        inkRole: "fg3"
    }

    Column {
        id: body
        visible: pane.single
        x: I18n.rtl ? 0 : LithicTokens.size.hairline
        width: parent.width - LithicTokens.size.hairline
        anchors.top: parent.top
        anchors.bottom: parent.bottom
        spacing: LithicTokens.space.s2

        // Column owns y for its children, so the top inset is a small spacer
        // before the stage instead of a top anchor.
        Item {
            width: 1
            height: LithicTokens.space.s1
        }

        CutRect {
            id: stage
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.leftMargin: LithicTokens.space.s3
            anchors.rightMargin: LithicTokens.space.s3
            height: Math.min(176, Math.max(104, Math.round(pane.height * 0.28)))
            cut: Tone.cardCut
            fill: Tone.card
            strokeWidth: 1
            strokeColor: Tone.cardStroke

            Image {
                id: generated
                objectName: "previewImage"
                anchors.fill: parent
                anchors.margins: LithicTokens.space.s2
                source: pane.previewFile !== "" ? Urls.fileUrl(pane.previewFile) : ""
                fillMode: Image.PreserveAspectFit
                visible: status === Image.Ready
                cache: true
                onStatusChanged: {
                    if (status === Image.Error && pane.previewFile !== "" && pane.hasPreview) {
                        Backend.forgetThumbnail(pane.path, pane.previewSize);
                        pane.reloadPreview();
                    }
                }
            }

            Image {
                id: fallback
                anchors.centerIn: parent
                width: Math.min(64, Math.max(24, stage.height - 2 * LithicTokens.space.s4))
                height: width
                source: pane.single ? Icons.path(Files.iconFor(pane.entry.kind), "text-x-generic") : ""
                sourceSize.width: width * 2
                sourceSize.height: height * 2
                fillMode: Image.PreserveAspectFit
                visible: !generated.visible
            }
        }

        Label {
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.leftMargin: LithicTokens.space.s4
            anchors.rightMargin: LithicTokens.space.s4
            text: pane.single ? Files.basename(pane.path) : ""
            typeRole: "section"
            inkRole: "fg"
            wrapMode: Text.Wrap
            maximumLineCount: 2
            elide: Text.ElideMiddle
            horizontalAlignment: I18n.rtl ? Text.AlignRight : Text.AlignLeft
        }

        Column {
            id: infoColumn
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.leftMargin: LithicTokens.space.s4
            anchors.rightMargin: LithicTokens.space.s4
            spacing: 0

            Repeater {
                model: pane.rows

                Item {
                    readonly property var entry: modelData
                    width: infoColumn.width
                    height: Math.max(24, valueLabel.implicitHeight + 6)

                    Label {
                        id: keyLabel
                        anchors.left: parent.left
                        anchors.top: parent.top
                        anchors.topMargin: 3
                        text: I18n.tr(entry.label)
                        typeRole: "detail"
                        inkRole: "fg3"
                    }

                    Label {
                        id: valueLabel
                        anchors.left: keyLabel.right
                        anchors.leftMargin: LithicTokens.space.s2
                        anchors.right: parent.right
                        anchors.top: parent.top
                        anchors.topMargin: 3
                        horizontalAlignment: Text.AlignRight
                        text: entry.value
                        typeRole: "detail"
                        inkRole: "fg2"
                        font.family: entry.kind === "mono" ? Lithic.font.mono : Lithic.font.sans
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }

                    Rectangle {
                        anchors.left: parent.left
                        anchors.right: parent.right
                        anchors.bottom: parent.bottom
                        height: 1
                        color: Tone.line
                        opacity: 0.5
                    }
                }
            }
        }
    }
}
