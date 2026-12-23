// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// What a file looks like, in every view: its picture, a folder drawn from the
// palette, or a page with its first lines or its kind. Qt never decodes a file
// directly; only the backend's validated PNG is loaded here.
import QtQuick
import QtQuick.Shapes
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/files.js" as Files
import "lib/folio.js" as Folio
import "lib/places.js" as Places
import "lib/urls.js" as Urls
import "lib/prefetch.js" as Prefetch

Item {
    id: preview

    required property var modelData
    property string iconName: "folder"
    property int imageSize: 0
    // A tile: pictures are cut to one height, folders show what is in them and
    // text its first lines. artWidth is the most a picture may take across.
    property bool rich: false
    property int artWidth: preview.imageSize
    // the size asked of the backend, by its longer side
    property int pictureSize: preview.imageSize
    // 0 to 1 while the pointer or a drag is on it
    property real lifted: 0
    property bool chosen: false
    // what lies under the corners
    property color behind: Tone.pane
    // Grid seats wide previews against the name. Row layouts center them.
    property int verticalAlignment: Image.AlignVCenter
    // The owning view clears this while the tile is far outside the viewport,
    // so offscreen delegates do not queue decoder work.
    property bool nearViewport: true
    // Visible tiles are served before the one row margin.
    property int priority: 0

    readonly property bool needsGenerated: modelData && Prefetch.eligible(modelData.kind)
    readonly property string thumbKey: keyFor(modelData, pictureSize)
    // A local copy of the decoded file. The shared map is not observed, so a
    // callback or the cache seeds this property instead of a live binding.
    property string previewFile: ""
    // the backend could not make a picture of it
    property bool failed: false
    // Use the image already on the tile while a drag snapshot is rendering.
    readonly property url dragImage: generated.ready ? generated.source : Icons.path(preview.iconName, "folder")
    readonly property bool eligible: needsGenerated && nearViewport
    readonly property string baseKind: !modelData ? "file" : modelData.kind === "link" ? modelData.linkKind || "file" : modelData.kind
    readonly property bool isFolder: baseKind === "dir"
    // what the art covers, for a ring round it
    readonly property Item art: isFolder ? folder.item : generated.ready ? frame : paper.item

    // The request this delegate owns, so it can cancel exactly that work when
    // the tile scrolls away, is reused for another file, or is destroyed.
    property string requestedPath: ""
    property int requestedSize: 0
    // A callback that joins a shared prefetch can outlive this delegate. The
    // ticket is a plain object, so the reply can drop it without reading a
    // destroyed delegate.
    property var _ticket: null

    width: preview.artWidth
    height: preview.imageSize

    // One key expression for the binding and the cache read.
    function keyFor(data, size) {
        return data && size > 0 ? Backend.thumbnailKey(data.path, size) : "";
    }

    // Read the key from modelData so the value is right even before thumbKey's
    // binding has settled during a delegate reuse.
    function syncFromCache() {
        const key = preview.keyFor(preview.modelData, preview.pictureSize);
        preview.previewFile = key && Backend.thumbnails[key]
            ? Backend.thumbnails[key] : "";
    }

    function reloadFromCache() {
        preview.cancelRequest();
        preview.syncFromCache();
    }

    function cancelRequest() {
        if (preview._ticket) {
            preview._ticket.dead = true;
            preview._ticket = null;
        }
        if (requestedPath === "" || requestedSize <= 0) return;
        Backend.cancelThumbnail(requestedPath, requestedSize);
        requestedPath = "";
        requestedSize = 0;
        preview.previewFile = "";
    }

    // Fast scrolling creates and destroys many delegates. A short debounce
    // means tiles that flash past never queue a decoder request at all. A tile
    // on screen settles quickly; the offscreen margin can wait longer.
    Timer {
        id: thumbRequest
        interval: preview.priority === 0 ? 30 : 120
        onTriggered: {
            if (!preview.eligible || preview.previewFile !== "") return;
            const path = preview.modelData.path;
            const size = preview.pictureSize;
            const key = preview.thumbKey;
            const ticket = { key: key, dead: false };
            preview._ticket = ticket;
            // Only own the request when this delegate actually sent it. A
            // view-driven prefetch may already be warming the same tile, and
            // the callback still fires when this request merely joins it.
            const sent = Backend.thumbnail(path, size, preview.priority, function (file) {
                if (ticket.dead || preview.thumbKey !== ticket.key) return;
                preview.previewFile = file || "";
                preview.failed = !file;
            });
            if (!sent) return;
            preview.requestedPath = path;
            preview.requestedSize = size;
        }
    }

    Component.onCompleted: {
        preview.syncFromCache();
        thumbRequest.restart();
    }
    onModelDataChanged: {
        preview.failed = false;
        preview.reloadFromCache();
        thumbRequest.restart();
    }
    // Scrolling into range and a view size change both need a fresh request
    // for the current size.
    onEligibleChanged: {
        if (!preview.eligible) {
            preview.cancelRequest();
            return;
        }
        if (preview.previewFile === "") thumbRequest.restart();
    }
    onThumbKeyChanged: {
        preview.reloadFromCache();
        if (preview.eligible && preview.previewFile === "") thumbRequest.restart();
    }
    Component.onDestruction: preview.cancelRequest()

    readonly property real corner: Math.min(Lithic.partCorner("tile", imageSize, imageSize), imageSize * 0.09)

    Item {
        id: frame
        // how wide it is for its height; a tile keeps one height and trims the rest
        readonly property real ratio: generated.ready ? generated.implicitWidth / Math.max(1, generated.implicitHeight) : 1.35
        readonly property real wide: preview.rich ? Math.max(preview.height * 0.6, Math.min(preview.artWidth, preview.height * ratio))
            : Math.min(preview.artWidth, preview.height * ratio)
        width: Math.round(wide)
        height: preview.rich ? preview.height : Math.round(Math.min(preview.height, wide / ratio))
        anchors.horizontalCenter: parent.horizontalCenter
        y: preview.verticalAlignment === Image.AlignBottom ? parent.height - height : Math.round((parent.height - height) / 2)
        // only the small zoom under the pointer reaches past the edge
        clip: preview.lifted > 0
        opacity: generated.ready ? 1 : 0
        visible: opacity > 0
        Behavior on opacity { NumberAnimation { duration: Tone.quick } }

        Image {
            id: generated
            readonly property bool ready: status === Image.Ready
            anchors.fill: parent
            source: preview.needsGenerated ? Urls.fileUrl(preview.previewFile) : ""
            fillMode: Image.PreserveAspectCrop
            mipmap: true
            cache: true
            scale: 1 + 0.045 * preview.lifted

            onStatusChanged: {
                if (status === Image.Error && preview.modelData && preview.previewFile !== "") {
                    Backend.forgetThumbnail(preview.modelData.path, preview.pictureSize);
                    preview.previewFile = "";
                    thumbRequest.restart();
                }
            }
        }
        // The corners are painted over in what lies behind: a clip in the shape
        // of each picture would cost a grid of them its smooth scrolling.
        Shape {
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer
            ShapePath {
                strokeWidth: -1
                fillColor: preview.behind
                fillRule: ShapePath.OddEvenFill
                PathSvg {
                    readonly property real w: Math.max(1, frame.width)
                    readonly property real h: Math.max(1, frame.height)
                    path: "M-1 -1H" + (w + 1) + "V" + (h + 1) + "H-1Z"
                        + Folio.outline([[0, 0], [w, 0], [w, h], [0, h]], { cut: Lithic.style.shape !== "round", corner: preview.corner })
                }
            }
        }
        // a film is told from a photo
        CutRect {
            visible: preview.rich && preview.baseKind === "video"
            anchors.left: parent.left
            anchors.bottom: parent.bottom
            anchors.margins: 7
            width: 26
            height: 22
            part: "badge"
            fill: Qt.rgba(0, 0, 0, 0.62)
            Glyph { anchors.centerIn: parent; name: "play_arrow"; filled: true; size: 16; ink: "white" }
        }
    }

    Loader {
        id: folder
        active: preview.isFolder
        anchors.horizontalCenter: parent.horizontalCenter
        anchors.bottom: parent.bottom
        anchors.bottomMargin: preview.verticalAlignment === Image.AlignBottom ? 0 : (parent.height - height) / 2
        width: Math.min(preview.artWidth, preview.rich ? preview.imageSize * 1.2 : preview.imageSize)
        height: width * 113 / 138
        sourceComponent: FolderArt {
            id: drawn
            glyph: preview.modelData ? Places.mark(preview.modelData.path, Quickshell.env("HOME") || "") : ""
            open: preview.lifted
            chosen: preview.rich && preview.chosen
            readonly property string path: preview.modelData ? preview.modelData.path : ""
            onPathChanged: {
                drawn.peek = null;
                drawn.prints = [];
            }
            // asked once the tile has stood still, like a picture
            Timer {
                interval: 60
                running: preview.rich && preview.nearViewport && preview.modelData.kind === "dir" && drawn.peek === null
                onTriggered: {
                    const path = drawn.path;
                    Backend.peekFolder(path, answer => { if (drawn && drawn.path === path) drawn.show(answer); });
                }
            }
            function show(answer) {
                if (!answer) return;
                drawn.peek = answer;
                const made = [];
                let left = answer.pictures.length;
                answer.pictures.forEach((path, i) => Backend.thumbnail(path, 128, 1, file => {
                    made[i] = file || "";
                    if (--left === 0 && drawn && drawn.peek === answer) drawn.prints = made.filter(name => name !== "");
                }));
            }
        }
    }

    Loader {
        id: paper
        // it stays under a picture until that has faded in
        active: !preview.isFolder && frame.opacity < 1
        readonly property bool awaited: preview.needsGenerated && !preview.failed
        anchors.horizontalCenter: parent.horizontalCenter
        anchors.bottom: parent.bottom
        width: awaited ? frame.width : Math.round(height * 0.8)
        height: awaited ? frame.height : preview.imageSize
        sourceComponent: CutRect {
            id: leaf
            readonly property string path: preview.modelData ? preview.modelData.path : ""
            property var page: null
            onPathChanged: leaf.page = null
            design: Lithic.style.shape === "round" ? "native" : ""
            cut: preview.corner
            fill: Lithic.mix(Tone.pane, Lithic.fg, Lithic.dark ? 0.09 : 0.05)
            strokeWidth: 1
            strokeColor: Lithic.alpha(Lithic.fg, Lithic.dark ? 0.1 : 0.14)

            Timer {
                interval: 60
                running: preview.rich && preview.nearViewport && preview.baseKind === "text" && leaf.page === null
                onTriggered: {
                    const path = leaf.path;
                    Backend.firstLines(path, answer => { if (leaf && leaf.path === path) leaf.page = answer; });
                }
            }
            Loader {
                active: leaf.page !== null
                anchors.fill: parent
                anchors.margins: Math.round(leaf.width * 0.09)
                sourceComponent: TextPage { small: true; page: leaf.page; scale: Math.max(0.6, leaf.width / 150) }
            }
            Glyph {
                visible: leaf.page === null && !paper.awaited
                anchors.centerIn: parent
                anchors.verticalCenterOffset: end.visible ? -end.height * 0.6 : 0
                name: Files.glyphFor(preview.baseKind)
                size: Math.round(leaf.height * (preview.rich ? 0.36 : 0.62))
                ink: Lithic.mix(Lithic.fg2, Tone.accent, 0.5)
            }
            Label {
                id: end
                visible: preview.rich && leaf.page === null && !paper.awaited && text !== ""
                anchors.horizontalCenter: parent.horizontalCenter
                anchors.bottom: parent.bottom
                anchors.bottomMargin: Math.round(leaf.height * 0.1)
                typeRole: "caption"
                font.family: Lithic.font.mono
                inkRole: "fg3"
                text: preview.modelData ? Files.ending(preview.modelData.name) : ""
            }
        }
    }

    // A link keeps the target's folder or file icon and carries the emblem in
    // the corner, the way a desktop shortcut does.
    Image {
        id: linkBadge
        readonly property int edge: Math.min(36,
            Math.max(12, Math.round(preview.imageSize * 0.34)))
        x: preview.art ? (preview.width - preview.art.width) / 2 : 0
        anchors.bottom: parent.bottom
        width: edge
        height: edge
        source: Icons.path("emblem-symbolic-link", "")
        sourceSize.width: edge * 2
        sourceSize.height: edge * 2
        fillMode: Image.PreserveAspectFit
        visible: preview.modelData && preview.modelData.kind === "link"
    }
}
