// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The outline of a sheet, lit in the accent around the pointer: brightest
// beside it and gone at 190 px.
import QtQuick
import QtQuick.Shapes
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/folio.js" as Folio

Item {
    id: root
    property var points: Folio.corners(width, height)
    property var look: ({ cut: true, corner: Lithic.partCorner("pane", width, height) || 6, slope: 0 })
    readonly property real reach: 190
    readonly property point _at: root.enabled && root.visible && Near.glow > 0 ? root.mapFromItem(null, Near.at) : Qt.point(-1000, -1000)
    readonly property bool lit: Near.glow > 0.01 && _at.x > -reach && _at.y > -reach && _at.x < width + reach && _at.y < height + reach
    anchors.fill: parent

    Loader {
        active: root.lit
        anchors.fill: parent
        opacity: Near.glow
        sourceComponent: Shape {
            preferredRendererType: Shape.CurveRenderer
            transform: Scale { origin.x: root.width / 2; xScale: I18n.rtl ? -1 : 1 }
            ShapePath {
                strokeWidth: -1
                fillRule: ShapePath.OddEvenFill
                fillGradient: RadialGradient {
                    centerX: I18n.rtl ? root.width - root._at.x : root._at.x
                    centerY: root._at.y
                    focalX: centerX
                    focalY: centerY
                    centerRadius: root.reach
                    GradientStop { position: 0; color: Lithic.alpha(Tone.accent, 0.85) }
                    GradientStop { position: 1; color: Lithic.alpha(Tone.accent, 0) }
                }
                PathSvg { path: Folio.rim(root.points, root.look, 1.6) }
            }
        }
    }
}
