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
    // shows through a picture that is partly clear, so it is never lost on the sheet
    property color backing: "transparent"
    // The size it was asked for, in pixels of the screen. A picture that came
    // smaller has no more pixels: it stands in the middle at about its own size,
    // because blown up it would be a blur. 0: whatever comes fills the place.
    property int asked: 0
    // 0 keeps the top of what is cut off, 0.5 the middle
    property real hold: 0.5
    property alias asynchronous: image.asynchronous
    readonly property alias status: image.status
    readonly property bool ready: image.status === Image.Ready
    readonly property real ratio: ready ? image.implicitWidth / Math.max(1, image.implicitHeight) : 0
    // the software renderer has no filled outlines: it shows the bare picture
    readonly property bool _drawn: GraphicsInfo.api !== GraphicsInfo.Software
    readonly property real _iw: Math.max(1, image.implicitWidth)
    readonly property real _ih: Math.max(1, image.implicitHeight)
    readonly property bool small: ready && asked > 0 && Math.max(_iw, _ih) < asked * 0.97
    // pixels of the picture on one of the window's
    readonly property real _cover: Math.min(Math.max(width / _iw, height / _ih), small ? 1.5 / Backend.pixelRatio : 1e6) * zoom
    readonly property real _w: Math.min(width, _iw * _cover)
    readonly property real _h: Math.min(height, _ih * _cover)
    readonly property string _path: {
        const x = (width - _w) / 2, y = (height - _h) / 2, r = x + Math.max(1, _w), b = y + Math.max(1, _h);
        return Folio.outline([[x, y], [r, y], [r, b], [x, b]],
            { cut: Lithic.style.shape !== "round", corner: Math.min(corner, _w / (small ? 6 : 2), _h / (small ? 6 : 2)) });
    }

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
            fillColor: root.backing
            strokeWidth: -1
            // a little smaller, or it would line the edge of a full picture
            PathSvg {
                path: Folio.outline([[0.8, 0.8], [root.width - 0.8, 0.8], [root.width - 0.8, root.height - 0.8], [0.8, root.height - 0.8]],
                    { cut: Lithic.style.shape !== "round", corner: Math.min(root.corner, root.width / 2, root.height / 2) })
            }
        }
        ShapePath {
            strokeWidth: -1
            fillItem: image
            // the outline measures a texture in the screen's own pixels
            fillTransform: Qt.matrix4x4(root._cover * Backend.pixelRatio, 0, 0, (root.width - root._iw * root._cover) / 2,
                0, root._cover * Backend.pixelRatio, 0, (root.height - root._ih * root._cover) * (root._ih * root._cover > root.height ? root.hold : 0.5), 0, 0, 1, 0, 0, 0, 0, 1)
            PathSvg { path: root._path }
        }
    }
}
