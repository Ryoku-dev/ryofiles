// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The open folder's paper: a tab on top for its name, a bay at the foot for
// the find bar. What it holds lies between the paper and the edge, which hides
// the files that scroll past the bay.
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
    // the bay, in this item's own pixels; no depth, no bay
    property real bayX: 0
    property real bayWidth: 0
    property real bayDepth: 0
    property color behind: Tone.side
    default property alias content: inside.data

    readonly property real corner: Lithic.partCorner("pane", width, height) || 6
    readonly property var look: ({ cut: Lithic.style.shape !== "round", corner: root.corner, slope: root.corner * 1.25 })
    readonly property var shape: ({
        width: Math.max(1, root.width), height: Math.max(1, root.height), tab: root.tab, lid: root.lid,
        bay: root.bayDepth > 2 ? { x: root.bayX, width: root.bayWidth, depth: root.bayDepth } : null
    })
    readonly property string path: Folio.sheet(root.shape, root.look)

    component Drawn: Shape {
        anchors.fill: parent
        antialiasing: true
        preferredRendererType: Shape.CurveRenderer
        transform: Scale { origin.x: root.width / 2; xScale: I18n.rtl ? -1 : 1 }
    }

    Drawn {
        ShapePath { fillColor: Tone.pane; strokeColor: "transparent"; PathSvg { path: root.path } }
    }
    Item { id: inside; anchors.fill: parent }
    Drawn {
        ShapePath { fillColor: root.behind; strokeColor: "transparent"; PathSvg { path: Folio.foot(root.shape, root.look) } }
        ShapePath {
            fillColor: "transparent"
            strokeWidth: 1
            strokeColor: Tone.paneStroke
            joinStyle: ShapePath.RoundJoin
            PathSvg { path: root.path }
        }
    }
}
