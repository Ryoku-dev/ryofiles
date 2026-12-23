// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// One sign of the window, drawn as lines. What has no lines of its own is a
// glyph from the desktop's font.
import QtQuick
import QtQuick.Shapes
import Lithic
import "lib/strokes.js" as Strokes

Item {
    id: root
    property string name: ""
    property real size: 20
    property color ink: Lithic.fg
    property real weight: 1.7
    readonly property string _path: Strokes.sign(name)
    implicitWidth: size
    implicitHeight: size

    Loader {
        anchors.centerIn: parent
        active: root._path !== ""
        sourceComponent: Shape {
            width: root.size
            height: root.size
            preferredRendererType: Shape.CurveRenderer
            ShapePath {
                scale: Qt.size(root.size / 24, root.size / 24)
                strokeColor: root.ink
                strokeWidth: root.weight * root.size / 20
                fillColor: "transparent"
                capStyle: ShapePath.RoundCap
                joinStyle: ShapePath.RoundJoin
                PathSvg { path: root._path }
            }
        }
    }
    Loader {
        anchors.centerIn: parent
        active: root._path === "" && root.name !== ""
        sourceComponent: Glyph { name: root.name; size: root.size; ink: root.ink }
    }
}
