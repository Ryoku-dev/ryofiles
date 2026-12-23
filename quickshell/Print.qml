// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A picture cut to the style's corner. The outline itself is filled with it,
// so its edge is smooth and nothing has to be painted over it.
import QtQuick
import QtQuick.Shapes
import Lithic
import "Singletons"
import "lib/folio.js" as Folio

Item {
    id: root

    property url source
    property real corner: 6
    property real zoom: 1
    property alias asynchronous: image.asynchronous
    readonly property alias status: image.status
    readonly property bool ready: image.status === Image.Ready
    readonly property real ratio: ready ? image.implicitWidth / Math.max(1, image.implicitHeight) : 0
    // the software renderer has no filled outlines: it shows the bare picture
    readonly property bool _drawn: GraphicsInfo.api !== GraphicsInfo.Software
    readonly property string _path: Folio.box(Math.max(1, width), Math.max(1, height),
        { cut: Lithic.style.shape !== "round", corner: Math.min(corner, width / 2, height / 2) })

    Image {
        id: image
        anchors.fill: parent
        visible: !root._drawn
        source: root.source
        fillMode: Image.PreserveAspectCrop
        retainWhileLoading: true
        smooth: true
        mipmap: true
    }
    Shape {
        visible: root._drawn && image.implicitWidth > 0
        anchors.fill: parent
        preferredRendererType: Shape.CurveRenderer
        ShapePath {
            // the outline measures a texture in the screen's own pixels
            readonly property real cover: Math.max(root.width / Math.max(1, image.implicitWidth), root.height / Math.max(1, image.implicitHeight)) * root.zoom
            strokeWidth: -1
            fillItem: image
            fillTransform: Qt.matrix4x4(cover * Backend.pixelRatio, 0, 0, (root.width - image.implicitWidth * cover) / 2,
                0, cover * Backend.pixelRatio, 0, (root.height - image.implicitHeight * cover) / 2, 0, 0, 1, 0, 0, 0, 0, 1)
            PathSvg { path: root._path }
        }
    }
}
