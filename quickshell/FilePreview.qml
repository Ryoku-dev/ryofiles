// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// What a file looks like, in every view: its picture, a folder drawn from the
// palette, or a page with its first lines or its kind. Qt never decodes a file
// directly; only the backend's validated PNG is loaded here.
import QtQuick
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/files.js" as Files
import "lib/places.js" as Places
import "lib/urls.js" as Urls
import "lib/prefetch.js" as Prefetch

Item {
    id: preview
    objectName: "filePreview"

    required property var modelData
    property string iconName: "folder"
    property int imageSize: 0
    // A tile: the art fills this item, which its owner gives the file's shape.
    // Folders show what is in them, text its first lines.
    property bool rich: false
    // the size asked of the backend, by its longer side
    property int pictureSize: preview.imageSize
    // a smaller picture that is already there, until the right one is
    property string standIn: ""
    readonly property string _until: failed ? "" : (generated.asynchronous ? "" : standIn) || Backend.earlier[thumbKey] || ""
    // 0 to 1 while the pointer or a drag is on it
    property real lifted: 0
    property bool chosen: false
    // The owning view clears this while the tile is far outside the viewport,
    // so offscreen delegates do not queue decoder work.
    property bool nearViewport: true
    // what lies on a sheet that is going asks for nothing more
    property bool live: true
    // Visible tiles are served before the one row margin.
    property int priority: 0

    readonly property bool needsGenerated: modelData && Prefetch.eligible(modelData.kind)
    readonly property string thumbKey: keyFor(modelData, pictureSize)
    // A local copy of the decoded file. The shared map is not observed, so a
    // callback or the cache seeds this property instead of a live binding.
    property string previewFile: ""
    // the backend could not make a picture of it
    property bool failed: false
    // its owner asked for the picture itself, and there is none
    property bool refused: false
    // Use the image already on the tile while a drag snapshot is rendering.
    readonly property url dragImage: generated.ready ? generated.source : Icons.path(preview.iconName, "folder")
    readonly property bool eligible: needsGenerated && nearViewport
    readonly property string baseKind: !modelData ? "file" : modelData.kind === "link" ? modelData.linkKind || "file" : modelData.kind
    readonly property bool isFolder: baseKind === "dir"
    // what the art covers, for a ring round it
    readonly property Item art: isFolder ? folder.item : generated.ready ? generated : paper.item
    readonly property string artKind: Files.artKind(modelData)
    property real corner: rich ? 8 : Math.min(Lithic.partCorner("tile", imageSize, imageSize), imageSize * 0.12)
    // the picture turned out to have another shape than was thought
    signal shaped(real ratio)

    // The request this delegate owns, so it can cancel exactly that work when
    // the tile scrolls away, is reused for another file, or is destroyed.
    property string requestedPath: ""
    property int requestedSize: 0
    // A callback that joins a shared prefetch can outlive this delegate. The
    // ticket is a plain object, so the reply can drop it without reading a
    // destroyed delegate.
    property var _ticket: null

    width: preview.imageSize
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
                // the tile itself can be gone by now
                if (ticket.dead || !preview || preview.thumbKey !== ticket.key) return;
                // dropped with everything else, but it is still wanted here
                if (file === undefined) { if (preview.live) thumbRequest.restart(); return; }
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
    onModelDataChanged: preview.again()
    function again() {
        preview.failed = false;
        if (paper.item) paper.item.stale = true;
        preview.reloadFromCache();
        thumbRequest.restart();
    }
    Connections {
        target: Backend
        function onChanged(paths) { if (preview.modelData && (!paths || paths[preview.modelData.path])) preview.again(); }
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

    Print {
        id: generated
        readonly property real wide: Math.min(preview.width, preview.height * (ratio || 1.35))
        anchors.centerIn: parent
        width: preview.rich ? preview.width : Math.round(wide)
        height: preview.rich ? preview.height : Math.round(wide / (ratio || 1.35))
        // a stand-in is there in the frame that shows the tile
        asynchronous: preview.standIn === ""
        source: preview.needsGenerated ? Urls.fileUrl(preview.previewFile || preview._until) : ""
        corner: preview.corner
        backing: Tone.plate
        asked: preview.previewFile !== "" ? Backend.pixels(preview.pictureSize) : 0
        // a page begins at its top
        hold: preview.baseKind === "document" ? 0 : 0.5
        zoom: 1 + 0.045 * preview.zoom
        opacity: ready ? 1 : 0
        visible: opacity > 0
        Behavior on opacity { enabled: preview.previewFile !== "" && !preview._until; NumberAnimation { duration: Tone.quick } }

        onStatusChanged: {
            if (status === Image.Ready && preview.rich && preview.previewFile !== "") preview.shaped(ratio);
            if (status === Image.Error && preview.modelData && preview.previewFile !== "") {
                Backend.forgetThumbnail(preview.modelData.path, preview.pictureSize);
                preview.previewFile = "";
                thumbRequest.restart();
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
    // slower than the lift
    property real zoom: lifted > 0 ? 1 : 0
    Behavior on zoom { NumberAnimation { duration: Lithic.duration(500); easing.type: Easing.OutCubic } }

    Loader {
        id: folder
        active: preview.isFolder
        anchors.centerIn: parent
        width: preview.rich ? preview.width : Math.min(preview.width, preview.imageSize)
        height: width * 113 / 138
        sourceComponent: FolderArt {
            id: drawn
            glyph: preview.modelData ? Places.mark(preview.modelData.path, Quickshell.env("HOME") || "", Backend.folders) : ""
            open: preview.lifted
            chosen: preview.rich && preview.chosen
            whole: preview.modelData && preview.modelData.count !== undefined ? preview.modelData.count : -1
            readonly property string path: preview.modelData ? preview.modelData.path : ""
            property bool asked: false
            Component.onCompleted: drawn.recall()
            onPathChanged: drawn.recall()
            // what the folder showed when it was last seen, until it is read again
            function recall() {
                const known = Backend.covers[drawn.path];
                drawn.asked = false;
                drawn.peek = known ? known.peek : null;
                drawn.prints = known ? known.prints : [];
            }
            Connections { target: Backend; function onReopened() { drawn.asked = false; } }
            // asked once the tile has stood still, like a picture
            Timer {
                interval: 60
                running: preview.rich && preview.nearViewport && preview.modelData.kind === "dir" && !drawn.asked
                onTriggered: {
                    const path = drawn.path;
                    drawn.asked = true;
                    Backend.cover(path, answer => {
                        if (!drawn || drawn.path !== path) return;
                        if (answer === undefined) drawn.asked = !preview.live;
                        if (!answer) return;
                        drawn.peek = answer.peek;
                        if (JSON.stringify(drawn.prints) !== JSON.stringify(answer.prints)) drawn.prints = answer.prints;
                    });
                }
            }
        }
    }

    Loader {
        id: paper
        // it stays under a picture until that has faded in
        active: !preview.isFolder && generated.opacity < 1
        readonly property bool awaited: preview.needsGenerated && !preview.failed && !preview.refused
        anchors.centerIn: parent
        width: preview.rich ? preview.width : awaited ? generated.width : Math.round(height * 0.8)
        height: preview.rich ? preview.height : awaited ? generated.height : preview.imageSize
        sourceComponent: CutRect {
            id: leaf
            objectName: "firstWords"
            readonly property string path: preview.modelData ? preview.modelData.path : ""
            readonly property bool prose: preview.artKind === "page" && preview.rich
            property var page: null
            // the file may have other words by now; the page stays until they are read
            property bool stale: true
            onPathChanged: leaf.page = null
            design: Lithic.style.shape === "round" ? "native" : ""
            cut: preview.corner
            fill: prose ? Tone.paper : Tone.plate
            strokeWidth: prose ? 1 : 0
            strokeColor: Tone.paperEdge

            Timer {
                interval: 60
                running: preview.rich && preview.nearViewport && preview.baseKind === "text" && leaf.stale
                onTriggered: {
                    const path = leaf.path;
                    leaf.stale = false;
                    Backend.firstLines(path, answer => { if (!leaf || leaf.path !== path) return; leaf.page = answer || null; if (answer === undefined) leaf.stale = true; });
                }
            }
            Loader {
                active: leaf.page !== null
                anchors.fill: parent
                anchors.margins: Math.round(leaf.height * 0.09)
                sourceComponent: TextPage { small: true; page: leaf.page; paper: leaf.prose; scale: Math.max(0.6, Math.min(1.5, leaf.height / 128)) }
            }
            // sound: a wave that runs while the pointer is on it
            Loader {
                active: preview.rich && preview.artKind === "audio"
                anchors.fill: parent
                sourceComponent: Row {
                    id: wave
                    leftPadding: leaf.width * 0.07
                    spacing: leaf.width / 95
                    property real beat: 0
                    NumberAnimation on beat {
                        running: preview.lifted > 0 && !Lithic.reduceMotion
                        from: 0; to: 2 * Math.PI; duration: 1500; loops: Animation.Infinite
                    }
                    Repeater {
                        model: 34
                        Rectangle {
                            required property int index
                            anchors.verticalCenter: parent.verticalCenter
                            width: (leaf.width * 0.86 - 33 * wave.spacing) / 34
                            height: leaf.height * (0.12 + 0.62 * Math.abs(Math.sin(index * 1.7) * Math.cos(index * 0.31)))
                                * (1 - 0.32 * preview.lifted * (1 + Math.sin(wave.beat * 2 + index * 0.5)))
                            color: Tone.accent
                        }
                    }
                }
            }
            Glyph {
                objectName: "kindSign"
                visible: leaf.page === null && !paper.awaited && !(preview.rich && preview.artKind === "audio")
                anchors.centerIn: parent
                anchors.verticalCenterOffset: end.visible ? -end.height * 0.6 : 0
                name: Files.glyphFor(preview.baseKind)
                size: Math.round(leaf.height * (preview.rich ? 0.3 : 0.62))
                renderType: Text.QtRendering
                ink: leaf.prose ? Tone.paperFaint : Lithic.fg3
            }
            Label {
                id: end
                visible: preview.rich && leaf.page === null && !paper.awaited && preview.artKind !== "audio" && text !== ""
                anchors.horizontalCenter: parent.horizontalCenter
                y: parent.height * 0.9 - height
                renderType: Text.QtRendering
                typeRole: "monoSm"
                ink: leaf.prose ? Tone.paperFaint : Lithic.fg3
                text: preview.modelData ? Files.ending(preview.modelData.name).toLowerCase() : ""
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
