// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// One pointer-following source for all views. Only this window's selection
// can supply the paths for a move or link.
import QtQuick
import Lithic
import "Singletons"
import "lib/files.js" as Files
import "lib/urls.js" as Urls

Item {
    id: dragSource
    required property string currentPath
    required property var pathsFor
    signal requested(var paths, string folder, bool copy, point position)
    signal imported(var paths, string folder, point position)
    signal refused(string message)
    property Item owner: null
    property var paths: []
    property bool canPin: false
    // the folder they are dragged out of, where a drop changes nothing
    property string origin: ""
    property bool copy: false
    // Alt asks what to do, for a link or when in doubt
    property bool ask: false
    property var snapshot: null
    readonly property int edge: owner && owner.artwork ? owner.artwork.imageSize : 0
    // Offset the artwork so it stays distinct from the folder underneath.
    readonly property point grip: Qt.point(Math.round(edge / 5), Math.round(edge * 4 / 5))
    readonly property url image: snapshot ? snapshot.url : owner && owner.artwork ? owner.artwork.dragImage : ""
    readonly property bool active: paths.length > 0
    onOwnerChanged: if (!owner && Drag.active) cancel()

    Drag.source: dragSource
    Drag.keys: ["ryofiles-files"]
    Drag.supportedActions: Qt.MoveAction | Qt.CopyAction

    // these: what is dragged when it is not the selection
    function begin(pointer, entry, these) {
        if (active || !enabled) return;
        origin = these ? Files.dirname(entry.path) : currentPath;
        paths = these || pathsFor(entry.path);
        if (!paths.length) return;
        canPin = paths.length === 1 && entry.kind === "dir";
        owner = pointer;
        // Grab just the rendered icon, thumbnail and any shortcut emblem.
        // A fast exit can use the safe image URL before the grab completes.
        const selection = paths;
        if (pointer.artwork) pointer.artwork.grabToImage(result => {
            if (owner === pointer && paths === selection) snapshot = result;
        });
    }

    function track(pointer, mouse) {
        if (owner !== pointer) return;
        const p = pointer.mapToItem(parent, mouse.x, mouse.y);
        copy = !!(mouse.modifiers & Qt.ControlModifier);
        ask = !!(mouse.modifiers & Qt.AltModifier);
        x = p.x;
        y = p.y;
        // Only crossing the window boundary starts a desktop drag. It can
        // offer a copy, never deletion of the originals on a recipient's say.
        if (!parent.contains(p) && (mouse.buttons & Qt.LeftButton)) {
            const urls = paths.map(path => Urls.fileUrl(path));
            // Keep the grab alive across the handoff, even if the
            // original delegate is recycled while another app has the drag.
            desktop.frame = snapshot;
            // A fast exit may still be using the icon's original SVG. Match
            // the on-screen size even if the theme uses a larger view box.
            desktop.Drag.imageSourceSize = snapshot ? Qt.size(-1, -1) : Qt.size(edge, edge);
            desktop.Drag.imageSource = image;
            desktop.Drag.hotSpot = grip;
            // Keep our own paths until the native drag ends. When the
            // pointer returns, the drop can use the same trusted selection.
            Drag.cancel();
            owner = null;
            snapshot = null;
            desktop.Drag.mimeData = { "text/uri-list": urls };
            desktop.Drag.active = true;
            return;
        }
        if (!Drag.active) Drag.start();
    }

    function finish(pointer, mouse) {
        if (owner !== pointer) return;
        track(pointer, mouse);
        if (owner !== pointer) return;
        Drag.drop();
        clear();
    }

    function cancel() {
        Drag.cancel();
        clear();
    }

    function clear() {
        snapshot = null;
        owner = null;
        paths = [];
    }

    Item {
        id: desktop
        property var frame: null
        Drag.source: dragSource
        Drag.dragType: Drag.Automatic
        Drag.supportedActions: Qt.CopyAction
        Drag.onDragFinished: {
            Drag.mimeData = ({});
            Drag.imageSource = "";
            frame = null;
            dragSource.clear();
        }
    }

    // it draws in where it goes onto the shelf, so that can be read
    property bool small: false
    Image {
        id: ghost
        transform: Scale {
            origin: Qt.vector3d(dragSource.grip.x, dragSource.grip.y, 0)
            xScale: dragSource.small ? 0.42 : 1
            yScale: xScale
            Behavior on xScale { NumberAnimation { duration: Tone.move; easing.type: Easing.OutBack } }
        }
        visible: dragSource.owner !== null
        width: dragSource.edge
        height: width
        x: -dragSource.grip.x
        y: -dragSource.grip.y
        source: dragSource.image
        fillMode: Image.PreserveAspectFit
        opacity: 0.85

        CutRect {
            visible: dragSource.paths.length > 1
            anchors.right: parent.right
            anchors.top: parent.top
            height: count.implicitHeight + LithicTokens.space.s1
            width: Math.max(height, count.implicitWidth + LithicTokens.space.s2)
            cut: Tone.rowCut
            fill: Tone.main
            Label {
                id: count
                anchors.centerIn: parent
                typeRole: "label"
                color: Tone.accentInk
                text: String(dragSource.paths.length)
            }
        }
    }
}
