// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The details panel: what a click on a file tells you before you open it. It
// shows its picture or first lines, its facts and what can be done with it. Drawn
// wide, it is the drawer that shows a picture large beside the files.
// Qt never decodes the source file; the preview is the backend's validated
// PNG and the metadata comes from the backend's mediaInfo reply.
import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/board.js" as Plan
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
    property bool atTrash: false
    // the open folder, told about while nothing is chosen: { path, title, counts }
    property var place: null
    property bool canCreate: false
    property var _disk: null
    onPlaceChanged: {
        const path = pane.place ? pane.place.path : "";
        if (path.charAt(0) === "/") Backend.overview(path, got => { if (pane.place && pane.place.path === path) pane._disk = got; });
    }
    // up to three chosen pictures, for the fan
    property var chosen: []

    // what the large look grows out of
    readonly property alias picture: stage

    property bool wide: false
    // where the file stands among those that can be looked at
    property string order: ""
    property int wideSize: 1024

    signal closeWanted()
    signal acted(string kind)
    signal looked()
    signal pointed(string path)
    signal entered(string path)

    // the first lines of a text file
    property var page: null
    property var _pageTicket: null
    readonly property bool readable: pane.page !== null
    readonly property bool archive: pane.single && pane.selectedCount < 2 && !pane.atTrash && pane.entry.kind === "archive"
    readonly property bool lookable: pane.previewFile !== "" || pane.readable || pane.archive
    readonly property bool folder: pane.single && pane.entry.kind === "dir"

    property string previewFile: ""
    // no picture can be made of it
    property bool refused: false
    // the tile's own picture, until the right one is there
    property string standIn: ""
    property var media: null
    property var _thumbTicket: null
    property var _mediaTicket: null

    readonly property int previewSize: pane.wide ? pane.wideSize : 512
    onPreviewSizeChanged: if (pane.hasPreview) pane.reloadPreview()
    readonly property bool single: pane.path !== "" && pane.entry !== null
    readonly property bool hasPreview: pane.single && Prefetch.eligible(pane.entry.kind)
    readonly property string placeholder: {
        if (pane.selectedCount > 1)
            return I18n.tr("%1 chosen").arg(pane.selectedCount);
        if (pane.selectedCount === 1)
            return I18n.tr("Preview unavailable");
        return "";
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
        if (pane.place) return pane._placeRows();
        if (!pane.single) return [];
        const out = [{
            label: "Type",
            value: I18n.tr(pane.entry.detail || Files.detailFor(pane.entry.kind)),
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
            const when = Files.when(pane.stat.modified, new Date(), TimeFormat.format);
            out.push({ label: "Modified", value: I18n.tr(when.day) + (when.time ? ", " + when.time : ""), kind: "mono" });
            if (folder && pane.folderSize && !pane.folderSize.error) {
                const files = pane.folderSize.files, inner = pane.folderSize.folders;
                out.push({
                    label: "Contains",
                    value: (files === 1 ? I18n.tr("1 file") : I18n.tr("%1 files").arg(files))
                        + (inner === 0 ? "" : ", " + (inner === 1 ? I18n.tr("1 folder") : I18n.tr("%1 folders").arg(inner))),
                    kind: "mono"
                });
            }
        }
        return out;
    }

    function _placeRows() {
        const counts = pane.place.counts;
        const out = [];
        const names = { dir: "Folders", image: "Pictures", video: "Videos", audio: "Sounds", document: "Documents", text: "Texts", archive: "Archives", link: "Links", file: "Other files" };
        for (const kind of Object.keys(names).filter(kind => counts[kind]).sort((a, b) => (b === "dir") - (a === "dir") || counts[b] - counts[a]))
            out.push({ label: names[kind], value: String(counts[kind]), kind: "mono" });
        if (pane._disk && pane._disk.path === pane.place.path)
            out.push({ label: "Free on this disk", value: Files.formatSize(pane._disk.free), kind: "mono" });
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
        if (pane.wide) pane.standIn = Backend.largest(pane.path);
        pane.previewFile = "";
        pane.refused = false;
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
            pane.refused = !file;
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

    // The picture is on its way here from its tile
    property bool awaited: false
    // where it lands, in this item's own pixels
    function seat(ratio) { return Qt.rect(16, 16, width - 32, pane._tall(ratio)); }
    function _tall(ratio) { return Math.round(Math.max(110, Math.min(Math.max(200, height * (pane.wide ? 0.68 : 0.36)), (width - 32) / Math.max(0.1, ratio)))); }

    // Something new is on show: its words come up one after another.
    readonly property string showing: pane.place ? pane.place.path : pane.selectedCount > 1 ? String(pane.selectedCount) : pane.path
    onShowingChanged: arrive()
    readonly property string _run: Clock.name()
    property real settled: 1
    function arrive() { Clock.run(pane._run, [1, 14], v => pane.settled = v); }
    function _came(i) { return Math.max(0, Math.min(1, pane.settled * (1 + 0.12 * i) - 0.12 * i)); }

    DrawerHead {
        id: head
        visible: pane.wide
        width: parent.width
        glyph: pane.place ? "folder" : pane.single ? Files.glyphFor(pane.entry.kind) : "select_all"
        title: pane.place ? pane.place.title : pane.single ? Files.basename(pane.path) : pane.placeholder
        caption: pane.order
        expandable: pane.previewFile !== ""
        onExpandWanted: pane.looked()
        onCloseWanted: pane.closeWanted()
        PaneTool {
            visible: pane.single && !pane.folder && !pane.atTrash
            glyph: "open_in_new"
            accessibleName: I18n.tr("Open in its app")
            onClicked: pane.acted("open")
        }
    }

    Flickable {
        id: scroller
        anchors.fill: parent
        anchors.margins: 1
        anchors.topMargin: pane.wide ? head.height : 1
        contentHeight: body.height + 32
        interactive: contentHeight > height
        boundsBehavior: Flickable.StopAtBounds
        clip: true
        PadScroll {}

        Column {
            id: body
            x: 15
            y: 15
            width: pane.width - 32

            // ── the picture, the first lines, or the file itself ──
            Item {
                id: stage
                width: parent.width
                height: generated.visible ? pane._tall(generated.ratio) : pane.readable ? Math.max(170, Math.round(pane.height * 0.36)) : 170

                Print {
                    id: generated
                    objectName: "previewImage"
                    anchors.fill: parent
                    readonly property string file: pane.previewFile || (pane.hasPreview ? pane.standIn : "")
                    source: file !== "" ? Urls.fileUrl(file) : ""
                    corner: 8
                    asked: pane.previewFile !== "" ? Backend.pixels(pane.previewSize) : 0
                    backing: small ? Tone.plate : "transparent"
                    visible: ready
                    opacity: pane.awaited ? 0 : 1
                    // a wide picture that is taller than its place stands in the middle of it
                    anchors.leftMargin: pane.wide ? Math.max(0, (parent.width - height * ratio) / 2) : 0
                    anchors.rightMargin: anchors.leftMargin
                    // a small answer to the pointer: there is more to see
                    zoom: stageHover.hovered ? 1.045 : 1
                    Behavior on zoom { NumberAnimation { duration: Lithic.duration(500); easing.type: Easing.OutCubic } }
                    onStatusChanged: {
                        if (status === Image.Error && pane.previewFile !== "" && pane.hasPreview) {
                            Backend.forgetThumbnail(pane.path, pane.previewSize);
                            pane.reloadPreview();
                        }
                    }
                }

                Item {
                    visible: pane.readable && !generated.visible
                    anchors.fill: parent
                    opacity: pane._came(0)
                    readonly property bool prose: Files.artKind(pane.entry) === "page"
                    CutRect {
                        anchors.fill: parent
                        design: Lithic.style.shape === "round" ? "native" : ""
                        cut: 8
                        fill: parent.prose ? Tone.paper : Tone.plate
                        strokeWidth: parent.prose ? 1 : 0
                        strokeColor: Tone.paperEdge
                    }
                    TextPage {
                        anchors.fill: parent
                        anchors.margins: 14
                        anchors.bottomMargin: 10
                        small: true
                        paper: parent.prose
                        page: parent.visible ? pane.page : null
                    }
                }

                // several chosen files lie as a loose hand of prints
                Repeater {
                    model: pane.selectedCount > 1 ? pane.chosen.slice(0, 3) : []
                    FilePreview {
                        required property int index
                        readonly property real turn: index - (Math.min(3, pane.chosen.length) - 1) / 2
                        readonly property real shape: Files.artKind(modelData) === "image" ? 1.34 : Plan.shapeOf(Files.artKind(modelData))
                        anchors.centerIn: stage
                        anchors.horizontalCenterOffset: turn * 22 * pane._came(1)
                        rotation: turn * 8 * pane._came(1)
                        rich: true
                        height: 112
                        width: height * shape
                        imageSize: 150
                        iconName: Files.iconFor(modelData.kind)
                    }
                }

                Loader {
                    anchors.centerIn: parent
                    active: pane.place !== null || !generated.visible && !pane.readable && pane.single && pane.selectedCount < 2
                    opacity: pane._came(0)
                    sourceComponent: FilePreview {
                        readonly property real shape: Plan.shapeOf(artKind)
                        rich: true
                        height: Math.min(150, 200 / shape)
                        width: height * shape
                        imageSize: height
                        lifted: signHover.hovered ? 1 : 0
                        Behavior on lifted { NumberAnimation { duration: Tone.move; easing.type: Easing.OutBack } }
                        // the pane asks for the picture itself
                        nearViewport: isFolder
                        refused: pane.refused
                        modelData: pane.place ? { path: pane.place.path, name: pane.place.title, kind: "dir", count: pane.place.count } : pane.entry
                        HoverHandler { id: signHover }
                    }
                }

                HoverHandler { id: stageHover; enabled: pane.lookable; cursorShape: Qt.PointingHandCursor }
                TapHandler { enabled: pane.lookable; onTapped: pane.looked() }
            }

            Item { width: 1; height: 14 }
            Label {
                visible: !pane.wide
                width: parent.width
                horizontalAlignment: Text.AlignLeft
                text: pane.place ? pane.place.title : pane.single && pane.selectedCount < 2 ? Files.basename(pane.path) : pane.placeholder
                typeRole: "row"
                font.pixelSize: 16
                font.weight: Font.Bold
                lineHeight: 21
                wrapMode: Text.Wrap
                maximumLineCount: 3
                elide: Text.ElideRight
                opacity: pane._came(1)
                transform: Translate { y: (1 - pane._came(1)) * 10 }
            }
            Item { width: 1; height: 8 }

            Grid {
                columns: pane.wide ? 2 : 1
                columnSpacing: 32
                Repeater {
                model: pane.place || pane.single && pane.selectedCount < 2 ? pane.rows : []
                    Item {
                        id: fact
                        required property var modelData
                        required property int index
                        width: pane.wide ? (body.width - 32) / 2 : body.width
                        height: Math.max(28, valueLabel.implicitHeight + 10)
                        opacity: pane._came(2 + index)
                        transform: Translate { y: (1 - pane._came(2 + fact.index)) * 10 }
                        Label {
                            id: keyLabel
                            anchors.left: parent.left
                            y: 5
                            text: I18n.tr(fact.modelData.label === "Type" ? "Kind" : fact.modelData.label === "Modified" ? "Changed" : fact.modelData.label)
                            typeRole: "detail"
                            font.pixelSize: 13
                            inkRole: "fg3"
                        }
                        Label {
                            id: valueLabel
                            // in two columns a value stands by its own label
                            anchors.left: pane.wide ? parent.left : keyLabel.right
                            anchors.leftMargin: pane.wide ? Math.max(96, keyLabel.implicitWidth + 12) : LithicTokens.space.s3
                            anchors.right: parent.right
                            y: 5
                            horizontalAlignment: pane.wide ? Text.AlignLeft : Text.AlignRight
                            text: fact.modelData.value
                            typeRole: fact.modelData.kind === "mono" ? "monoSm" : "detail"
                            font.pixelSize: fact.modelData.kind === "mono" ? 11 : 13
                            inkRole: "fg2"
                            numeric: true
                            wrapMode: Text.Wrap
                            elide: Text.ElideNone
                        }
                    }
                }
            }
            Item { width: 1; height: 14 }

            // ── what can be done with it ──
            Flow {
                id: actions
                width: parent.width
                spacing: 6
                visible: pane.selectedCount > 0 || pane.place !== null && pane.canCreate
                opacity: pane._came(5)
                transform: Translate { y: (1 - pane._came(5)) * 10 }
                Repeater {
                    model: pane.place ? [[I18n.tr("New folder"), "createFolder"], [I18n.tr("New file"), "createFile"], [I18n.tr("What fills it"), "space"]]
                        : pane.atTrash ? [[I18n.tr("Restore"), "restore"], [I18n.tr("Delete"), "deleteTrashItem"]]
                        : (pane.archive ? [[I18n.tr("Extract"), "extract"]] : []).concat(pane.single && pane.selectedCount < 2 ? [[I18n.tr("Open"), "open"]] : [])
                            .concat([[I18n.tr("Copy"), "copy"], [I18n.tr("Cut"), "cut"], [I18n.tr("Rename"), "rename"], [I18n.tr("Shelf"), "shelve"]])
                            .concat(pane.selectedCount > 1 ? [[I18n.tr("Compress"), "compress"]] : [])
                            .concat(pane.folder && pane.selectedCount < 2 ? [[I18n.tr("What fills it"), "space"]] : [[I18n.tr("Recipes"), "recipes"]])
                            .concat([[I18n.tr("Trash"), "trash"]])
                    PaneButton {
                        required property var modelData
                        required property int index
                        objectName: "pane-" + modelData[1]
                        main: index === 0
                        text: modelData[0]
                        onClicked: modelData[1] === "open" && pane.lookable ? pane.looked() : pane.acted(modelData[1])
                    }
                }
            }

            // ── what changed last in the open folder ──
            Column {
                id: latest
                objectName: "paneLatest"
                readonly property var list: pane.place && pane._disk && pane._disk.path === pane.place.path && pane._disk.newest.length > 3 ? pane._disk.newest : []
                visible: list.length > 0
                x: -8
                width: parent.width + 16
                topPadding: 22
                Label { x: 8; opacity: pane._came(5); width: latest.width - 16; horizontalAlignment: Text.AlignLeft; bottomPadding: 6; text: I18n.tr("Changed last"); typeRole: "row"; font.pixelSize: 14; font.weight: Font.Bold }
                Repeater {
                    model: latest.list
                    T.AbstractButton {
                        id: fresh
                        required property var modelData
                        required property int index
                        readonly property var when: Files.when(modelData.modified, new Date(), TimeFormat.format)
                        width: latest.width
                        height: 34
                        hoverEnabled: true
                        focusPolicy: Qt.TabFocus
                        opacity: pane._came(6 + index)
                        Accessible.name: Files.basename(modelData.path)
                        onClicked: {
                            again.path = modelData.path;
                            again.restart();
                            pane.pointed(modelData.path);
                        }
                        HoverHandler { cursorShape: Qt.PointingHandCursor }
                        background: CutRect { cut: 6; fill: fresh.hovered ? Tone.warmed : "transparent"; FocusRing { anchors.fill: parent; anchors.margins: -outset; keyboardFocusVisible: fresh.visualFocus; part: "row" } }
                        contentItem: Item {
                            Glyph { anchors.left: parent.left; anchors.leftMargin: 8; anchors.verticalCenter: parent.verticalCenter; name: fresh.modelData.kind === "dir" ? "folder" : Files.glyphFor(fresh.modelData.kind); size: 16; ink: Lithic.fg3 }
                            Label {
                                anchors.left: parent.left
                                anchors.leftMargin: 32
                                anchors.right: day.left
                                anchors.rightMargin: 8
                                anchors.verticalCenter: parent.verticalCenter
                                horizontalAlignment: Text.AlignLeft
                                text: Files.basename(fresh.modelData.path)
                                typeRole: "detail"
                                font.pixelSize: 13
                                inkRole: fresh.hovered ? "fg" : "fg2"
                                elide: Text.ElideMiddle
                                maximumLineCount: 1
                            }
                            Label {
                                id: day
                                anchors.right: parent.right
                                anchors.rightMargin: 8
                                anchors.verticalCenter: parent.verticalCenter
                                text: fresh.when.day === "Today" && fresh.when.time ? fresh.when.time : I18n.tr(fresh.when.day)
                                typeRole: "monoSm"
                                font.pixelSize: 11
                                inkRole: "fg3"
                            }
                        }
                    }
                }
            }
        }
    }

    // The first press on a file of that list turns the panel to it, and the second one
    // of a double click must not land on a button that has just come there.
    MouseArea {
        anchors.fill: parent
        z: 5
        visible: again.running
        onPressed: {
            again.stop();
            pane.entered(again.path);
        }
        Timer { id: again; property string path: ""; interval: Application.styleHints.mouseDoubleClickInterval }
    }
}
