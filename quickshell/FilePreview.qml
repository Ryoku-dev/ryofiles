// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The one thumbnail surface for both list rows and grid tiles. Qt never
// decodes a file directly; only the backend's validated PNG is loaded here.
import QtQuick
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/urls.js" as Urls
import "lib/prefetch.js" as Prefetch

Item {
    id: preview

    required property var modelData
    property string iconName: "folder"
    property int imageSize: 0
    // Grid seats wide previews against the name. Row layouts center them.
    property int verticalAlignment: Image.AlignVCenter
    // The owning view clears this while the tile is far outside the viewport,
    // so offscreen delegates do not queue decoder work.
    property bool nearViewport: true
    // Visible tiles are served before the one row margin.
    property int priority: 0

    readonly property bool needsGenerated: modelData && Prefetch.eligible(modelData.kind)
    readonly property string thumbKey: keyFor(modelData, imageSize)
    // A local copy of the decoded file. The shared map is not observed, so a
    // callback or the cache seeds this property instead of a live binding.
    property string previewFile: ""
    // Use the image already on the tile while a drag snapshot is rendering.
    readonly property url dragImage: generated.visible ? generated.source : fallback.source
    readonly property bool eligible: needsGenerated && nearViewport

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
        const key = preview.keyFor(preview.modelData, preview.imageSize);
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
            const size = preview.imageSize;
            const key = preview.thumbKey;
            const ticket = { key: key, dead: false };
            preview._ticket = ticket;
            // Only own the request when this delegate actually sent it. A
            // view-driven prefetch may already be warming the same tile, and
            // the callback still fires when this request merely joins it.
            const sent = Backend.thumbnail(path, size, preview.priority, function (file) {
                if (ticket.dead || preview.thumbKey !== ticket.key) return;
                preview.previewFile = file || "";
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

    Image {
        id: generated
        anchors.fill: parent
        source: preview.needsGenerated ? Urls.fileUrl(preview.previewFile) : ""
        fillMode: Image.PreserveAspectFit
        verticalAlignment: preview.verticalAlignment
        visible: status === Image.Ready
        cache: true

        onStatusChanged: {
            if (status === Image.Error && preview.modelData && preview.previewFile !== "") {
                Backend.forgetThumbnail(preview.modelData.path, preview.imageSize);
                preview.previewFile = "";
                thumbRequest.restart();
            }
        }
    }

    Image {
        id: fallback
        anchors.fill: parent
        source: Icons.path(preview.iconName, "folder")
        sourceSize.width: width * 2
        sourceSize.height: height * 2
        fillMode: Image.PreserveAspectFit
        verticalAlignment: preview.verticalAlignment
        visible: !generated.visible
    }

    // A link keeps the target's folder or file icon and carries the emblem in
    // the corner, the way a desktop shortcut does.
    Image {
        id: linkBadge
        readonly property int edge: Math.min(36,
            Math.max(12, Math.round(preview.imageSize * 0.34)))
        anchors.left: parent.left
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
