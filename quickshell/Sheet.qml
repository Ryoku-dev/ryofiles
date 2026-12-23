// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The paper a folder lies on: a tab on top for its name, a bay at the foot for
// the find bar. The files that scroll past the bay are hidden by a piece of
// what lies behind, and its line lights up near the pointer.
import QtQuick
import QtQuick.Shapes
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/folio.js" as Folio

Item {
    id: root

    property real tab: 0
    property real lid: 44
    // how much of its full size it has while it grows out of a folder
    property real grown: 1
    property real bow: 0
    property real footBow: 0
    // the bay, in this item's own pixels; no depth, no bay
    property real bayX: 0
    property real bayWidth: 0
    property real bayDepth: 0
    property color fill: Tone.pane
    property color behind: Tone.side
    // the pointer, in this item's pixels, and how much light it gives
    property point pointer
    // a little colour at the top of the sheet, from what lies on it
    property color tint: "transparent"
    property real tinted: 0
    property real light: 0
    default property alias content: inside.data

    readonly property real corner: Lithic.partCorner("pane", width, height) || 6
    readonly property bool lined: Lithic.style.shape !== "round"
    readonly property var look: ({ cut: root.lined, corner: root.corner, slope: root.corner * 1.25 * root.grown })
    readonly property var shape: ({
        width: Math.max(1, root.width), height: Math.max(1, root.height), tab: root.tab, lid: root.lid * root.grown,
        bow: root.bow, footBow: root.footBow,
        bay: root.bayDepth > 2 ? { x: I18n.rtl ? root.width - root.bayX - root.bayWidth : root.bayX, width: root.bayWidth, depth: root.bayDepth } : null
    })
    readonly property string path: Folio.sheet(root.shape, root.look)

    component Drawn: Shape {
        anchors.fill: parent
        preferredRendererType: Shape.CurveRenderer
        transform: Scale { origin.x: root.width / 2; xScale: I18n.rtl ? -1 : 1 }
    }

    Drawn {
        ShapePath { fillColor: root.fill; strokeWidth: -1; PathSvg { path: root.path } }
    }
    Loader {
        active: root.tinted > 0.01
        anchors.fill: parent
        opacity: root.tinted
        sourceComponent: Drawn {
            ShapePath {
                strokeWidth: -1
                fillGradient: RadialGradient {
                    centerX: 620; centerY: 620; focalX: 620; focalY: 620; centerRadius: 620
                    GradientStop { position: 0; color: Lithic.alpha(root.tint, 0.15) }
                    GradientStop { position: 1; color: Lithic.alpha(root.tint, 0) }
                }
                // a wide low glow under the name
                fillTransform: Qt.matrix4x4(root.grown, 0, 0, root.width * 0.24 - 620 * root.grown,
                    0, root.grown * 0.36, 0, (root.lid + 40 - 620 * 0.36) * root.grown, 0, 0, 1, 0, 0, 0, 0, 1)
                PathSvg { path: root.path }
            }
        }
    }
    Item { id: inside; anchors.fill: parent }
    Drawn {
        visible: root.grown === 1
        ShapePath { fillColor: root.behind; strokeWidth: -1; PathSvg { path: Folio.foot(root.shape, root.look) } }
    }
    Drawn {
        ShapePath {
            fillColor: "transparent"
            strokeWidth: 1.1
            strokeColor: Tone.paneStroke
            joinStyle: ShapePath.RoundJoin
            PathSvg { path: root.path }
        }
    }
    Loader {
        active: root.light > 0.01
        anchors.fill: parent
        opacity: root.light
        sourceComponent: Drawn {
            ShapePath {
                strokeWidth: -1
                fillRule: ShapePath.OddEvenFill
                fillGradient: RadialGradient {
                    centerX: I18n.rtl ? root.width - root.pointer.x : root.pointer.x
                    centerY: root.pointer.y
                    focalX: centerX
                    focalY: centerY
                    centerRadius: 190
                    GradientStop { position: 0; color: Lithic.alpha(Tone.accent, 0.85) }
                    GradientStop { position: 1; color: Lithic.alpha(Tone.accent, 0) }
                }
                PathSvg { path: Folio.rim(root.shape, root.look, 1.6) }
            }
        }
    }
}
