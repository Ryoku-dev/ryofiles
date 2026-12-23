// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The details panel: what a click on a file tells you before you open it. It
// shows its picture or first lines, its facts and what can be done with it.
// Qt never decodes the source file; the preview is the backend's validated
// PNG and the metadata comes from the backend's mediaInfo reply.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/files.js" as Files
import "lib/prefetch.js" as Prefetch
import "lib/preview.js" as Preview
import "lib/reader.js" as Reader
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
    // the folder on screen, shown while nothing is chosen
    property string folderTitle: ""
    property string folderPath: ""
    property var files: []
    property bool atTrash: false
    // up to three chosen pictures, for the fan
    property var chosen: []

    // what the large look grows out of
    readonly property alias picture: stage

    signal acted(string kind)
    signal looked()

    // the first lines of a text file
    property var page: null
    property var _pageTicket: null
    readonly property bool readable: pane.page !== null
    readonly property bool lookable: pane.previewFile !== "" || pane.readable
    readonly property bool folder: pane.single && pane.entry.kind === "dir"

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
        return pane.folderTitle;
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
            const when = Files.when(pane.stat.modified, new Date());
            out.push({ label: "Modified", value: I18n.tr(when.day) + (when.time ? " " + when.time : ""), kind: "mono" });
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
        if (pane._pageTicket) {
            pane._pageTicket.dead = true;
            pane._pageTicket = null;
        }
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
        pane.requestPage();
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

    function requestPage() {
        if (pane._pageTicket) pane._pageTicket.dead = true;
        pane._pageTicket = null;
        pane.page = null;
        if (pane.path === "" || pane.entry === null || pane.atTrash || !Reader.mayRead(pane.entry.kind)) return;
        const ticket = pane._pageTicket = { dead: false };
        Backend.readText(pane.path, 40, page => {
            if (!ticket.dead) pane.page = page;
        }, () => {});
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

    // What a file is, in one line under its name; the rows hold the rest.
    readonly property string summary: {
        if (!pane.single) return "";
        const value = label => (pane.rows.find(row => row.label === label) || { value: "" }).value;
        const kind = pane.readable && pane.page.language ? pane.page.language : value("Type");
        return [kind, value("Size")].filter(part => part !== "").join("  ·  ");
    }
    readonly property var facts: pane.rows.filter(row => row.label !== "Type" && row.label !== "Size")

    // What the open folder holds, counted from the listing that is on screen.
    readonly property var census: {
        if (pane.selectedCount > 0) return [];
        const names = { dir: "Folders", image: "Pictures", video: "Videos", audio: "Audio", text: "Text files", document: "Documents", archive: "Archives" };
        const counts = {};
        for (let i = 0; i < pane.files.length; i++) {
            const name = names[pane.files[i].kind] || "Other files";
            counts[name] = (counts[name] || 0) + 1;
        }
        return Object.keys(counts).sort((a, b) => counts[b] - counts[a])
            .map(name => ({ label: name, value: String(counts[name]), kind: "mono" }));
    }

    // Something new is on show: its parts settle in, softly.
    readonly property string showing: pane.selectedCount > 1 ? String(pane.selectedCount) : pane.path || pane.folderTitle
    onShowingChanged: arrive.restart()
    property real settled: 1
    NumberAnimation {
        id: arrive
        target: pane
        property: "settled"
        from: 0
        to: 1
        duration: Tone.move
        easing.type: Easing.OutCubic
    }

    CutRect {
        anchors.fill: parent
        part: "pane"
        fill: Tone.pane
        strokeWidth: 1
        strokeColor: Tone.paneStroke
    }

    Flickable {
        id: scroller
        anchors.top: parent.top
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: actions.top
        anchors.bottomMargin: 12
        contentHeight: body.height + 32
        interactive: contentHeight > height
        boundsBehavior: Flickable.StopAtBounds
        clip: true

        Column {
            id: body
            x: 16
            y: 16
            width: parent.width - 32
            opacity: 0.35 + 0.65 * pane.settled

            // ── the picture, the first lines, or the file's sign ──
            Item {
                id: stage
                width: parent.width
                // a picture keeps its own shape
                height: generated.visible ? Math.round(Math.max(96, Math.min(250, width * generated.implicitHeight / Math.max(1, generated.implicitWidth))))
                    : pane.readable ? 190 : 150
                scale: 0.975 + 0.025 * pane.settled

                CutRect {
                    anchors.fill: parent
                    visible: !generated.visible
                    part: "card"
                    fill: Lithic.mix(Tone.pane, Lithic.fg, 0.045)
                }

                CutClip {
                    // a very tall or wide picture is shown whole, with its own corners
                    readonly property real ratio: generated.implicitWidth / Math.max(1, generated.implicitHeight)
                    readonly property bool whole: generated.visible && (ratio < 0.87 || ratio > 2.6)
                    anchors.left: parent.left
                    anchors.verticalCenter: parent.verticalCenter
                    width: whole ? Math.round(Math.min(parent.width, parent.height * ratio)) : parent.width
                    height: whole ? Math.round(width / ratio) : parent.height
                    cut: Lithic.partCorner("card", width, height)
                    behind: Tone.pane
                    Image {
                        id: generated
                        objectName: "previewImage"
                        anchors.fill: parent
                        source: pane.previewFile !== "" ? Urls.fileUrl(pane.previewFile) : ""
                        fillMode: Image.PreserveAspectCrop
                        visible: status === Image.Ready
                        cache: true
                        // a small answer to the pointer: there is more to see
                        scale: stageHover.hovered ? 1.03 : 1
                        Behavior on scale { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
                        onStatusChanged: {
                            if (status === Image.Error && pane.previewFile !== "" && pane.hasPreview) {
                                Backend.forgetThumbnail(pane.path, pane.previewSize);
                                pane.reloadPreview();
                            }
                        }
                    }
                }

                TextPage {
                    visible: pane.readable && !generated.visible
                    anchors.fill: parent
                    anchors.margins: 13
                    anchors.bottomMargin: 0
                    small: true
                    page: visible ? pane.page : null
                }
                // the lines go on below: they fade into the paper
                Rectangle {
                    visible: pane.readable && !generated.visible
                    x: 8
                    width: parent.width - 16
                    height: 44
                    anchors.bottom: parent.bottom
                    gradient: Gradient {
                        GradientStop { position: 0; color: Lithic.alpha(Lithic.mix(Tone.pane, Lithic.fg, 0.045), 0) }
                        GradientStop { position: 0.85; color: Lithic.mix(Tone.pane, Lithic.fg, 0.045) }
                    }
                }

                // several chosen files lie as a loose hand of prints
                Repeater {
                    model: pane.selectedCount > 1 ? pane.chosen.slice(0, 3) : []
                    FilePreview {
                        required property int index
                        readonly property real turn: index - (Math.min(3, pane.chosen.length) - 1) / 2
                        anchors.centerIn: stage
                        anchors.horizontalCenterOffset: turn * 30 * pane.settled
                        rotation: turn * 7 * pane.settled
                        imageSize: 88
                        iconName: Files.iconFor(modelData.kind)
                    }
                }

                Loader {
                    anchors.centerIn: parent
                    active: !generated.visible && !pane.readable && pane.selectedCount < 2
                    sourceComponent: pane.atTrash && !pane.single ? emptied : sign
                }
                Component {
                    id: sign
                    FilePreview {
                        rich: true
                        imageSize: 100
                        artWidth: 128
                        behind: Lithic.mix(Tone.pane, Lithic.fg, 0.045)
                        lifted: signHover.hovered ? 1 : 0
                        Behavior on lifted { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
                        // the pane asks for the picture itself
                        nearViewport: isFolder
                        modelData: pane.single ? pane.entry : { path: pane.folderPath, name: pane.folderTitle, kind: "dir" }
                        HoverHandler { id: signHover }
                    }
                }
                Component { id: emptied; Glyph { name: "delete"; size: 52; ink: Lithic.fg3 } }

                HoverHandler { id: stageHover; enabled: pane.lookable; cursorShape: Qt.PointingHandCursor }
                TapHandler { enabled: pane.lookable; onTapped: pane.looked() }
            }

            Item { width: 1; height: 14 }

            Label {
                width: parent.width
                horizontalAlignment: Text.AlignLeft
                text: pane.single ? Files.basename(pane.path) : pane.placeholder
                typeRole: "row"
                font.pixelSize: 16
                font.weight: Font.DemiBold
                lineHeight: 21
                wrapMode: Text.Wrap
                maximumLineCount: 3
                elide: Text.ElideRight
                transform: Translate { y: (1 - pane.settled) * 8 }
            }
            Item { width: 1; height: 3 }
            Label {
                width: parent.width
                visible: text !== ""
                text: pane.single ? pane.summary
                    : pane.selectedCount === 0 ? (pane.files.length === 1 ? I18n.tr("1 item") : I18n.tr("%1 items").arg(pane.files.length)) : ""
                typeRole: "detail"
                inkRole: "fg3"
                transform: Translate { y: (1 - pane.settled) * 12 }
            }
            Item { width: 1; height: 14 }

            Column {
                id: infoColumn
                width: parent.width
                Repeater {
                    model: pane.single ? pane.facts : pane.census
                    Item {
                        id: fact
                        required property var modelData
                        required property int index
                        width: infoColumn.width
                        height: Math.max(26, valueLabel.implicitHeight + 8)
                        transform: Translate { y: (1 - pane.settled) * (14 + fact.index * 4) }
                        Label {
                            id: keyLabel
                            anchors.left: parent.left
                            y: 4
                            text: I18n.tr(fact.modelData.label)
                            typeRole: "detail"
                            inkRole: "fg3"
                        }
                        Label {
                            id: valueLabel
                            anchors.left: keyLabel.right
                            anchors.leftMargin: LithicTokens.space.s3
                            anchors.right: parent.right
                            y: 4
                            horizontalAlignment: Text.AlignRight
                            text: fact.modelData.value
                            typeRole: "detail"
                            inkRole: "fg"
                            numeric: true
                            wrapMode: Text.Wrap
                            elide: Text.ElideNone
                        }
                    }
                }
            }
        }
    }

    // ── what can be done with it ──
    Column {
        id: actions
        x: 16
        width: parent.width - 32
        anchors.bottom: parent.bottom
        anchors.bottomMargin: pane.selectedCount > 0 ? 16 : 0
        height: pane.selectedCount > 0 ? implicitHeight : 0
        visible: pane.selectedCount > 0
        spacing: 6

        Plaque {
            objectName: "previewLook"
            width: parent.width
            visible: pane.single
            small: true
            height: 36
            kind: "gold"
            glyph: pane.atTrash ? "restore_from_trash" : pane.folder ? "folder_open" : pane.readable ? "menu_book" : pane.previewFile !== "" ? "visibility" : "open_in_new"
            text: pane.atTrash ? I18n.tr("Restore") : pane.folder ? I18n.tr("Open") : pane.readable ? I18n.tr("Read")
                : pane.previewFile !== "" ? I18n.tr("Look closer") : I18n.tr("Open")
            onClicked: pane.atTrash ? pane.acted("restore") : pane.lookable ? pane.looked() : pane.acted("open")
        }
        Row {
            id: tiles
            readonly property var set: pane.atTrash ? [["delete_forever", I18n.tr("Delete"), "deleteTrashItem"]]
                : [["content_copy", I18n.tr("Copy"), "copy"], ["content_cut", I18n.tr("Cut"), "cut"]]
                    .concat(pane.single ? [["edit", I18n.tr("Rename"), "rename"]] : [])
                    .concat([["delete", I18n.tr("Trash"), "trash"]])
            width: parent.width
            spacing: 2
            Repeater {
                model: tiles.set
                LeafAction {
                    required property var modelData
                    required property int index
                    width: (tiles.width - (tiles.set.length - 1) * tiles.spacing) / tiles.set.length
                    first: index === 0
                    last: index === tiles.set.length - 1
                    glyph: modelData[0]
                    text: modelData[1]
                    danger: modelData[2] === "trash" || modelData[2] === "deleteTrashItem"
                    onClicked: pane.acted(modelData[2])
                }
            }
        }
    }
}
