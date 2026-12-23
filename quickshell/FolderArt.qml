// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A folder drawn from the palette, with its first pictures looking out of it.
// They rise and the flap tips forward under the pointer or a drag.
import QtQuick
import QtQuick.Shapes
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/folio.js" as Folio
import "lib/urls.js" as Urls

Item {
    id: art

    // a peekFolder reply, or nothing for a plain folder
    property var peek: null
    // the pictures behind the flap: { path, file }
    property var prints: []
    property string glyph: ""
    property real open: 0
    property bool chosen: false

    readonly property real u: width / 138
    readonly property real fold: height * 0.4
    readonly property bool lined: Lithic.style.shape !== "round"
    readonly property var look: ({ cut: lined, corner: 7 * u, slope: 7 * u })

    // where picture i stands when the folder is shut, for one that flies out
    function seat(i) {
        const w = art.width * 0.52;
        const turn = i - (art.prints.length - 1) / 2;
        return { x: (art.width - w) / 2 + turn * art.width * 0.2, y: art.height * 0.1, w: w, h: art.height * 0.6, turn: turn * 7 };
    }

    component Leaf: Shape {
        property alias path: line.path
        property alias body: drawn
        anchors.fill: parent
        preferredRendererType: Shape.CurveRenderer
        ShapePath { id: drawn; strokeWidth: -1; joinStyle: ShapePath.RoundJoin; PathSvg { id: line } }
    }

    Leaf {
        body.fillColor: Tone.folderBack
        path: Folio.outline([[0, 0, 5 * art.u], [art.width * 0.36, 0, 5 * art.u], [art.width * 0.36 + 13.6 * art.u, art.height * 0.12, 4 * art.u],
            [art.width, art.height * 0.12], [art.width, art.height], [0, art.height]], art.look)
    }

    Repeater {
        model: art.prints
        Print {
            required property int index
            required property var modelData
            readonly property var seat: art.seat(index)
            // each a moment after the one before it
            readonly property real up: Math.max(0, Math.min(1.1, art.open * 1.12 - index * 0.06))
            source: Urls.fileUrl(modelData.file)
            asynchronous: true
            corner: 4 * art.u
            width: seat.w
            height: seat.h
            x: seat.x
            y: seat.y - 15 * art.u * up
            rotation: seat.turn * (1 + 0.9 * up)
            opacity: ready ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: Tone.quick } }
        }
    }

    Item {
        anchors.fill: parent
        transform: Rotation { origin.x: art.width / 2; origin.y: art.height; axis { x: 1; y: 0; z: 0 } angle: -22 * art.open }
        Leaf {
            body.fillColor: art.chosen ? Tone.chosenFill : Tone.folderFront
            body.strokeWidth: art.lined ? 1.1 : 1.5
            body.strokeColor: art.lined ? Tone.folderLine : Tone.pane
            path: Folio.outline([[0, art.fold], [art.width * 0.52, art.fold, 5 * art.u], [art.width * 0.52 + 13 * art.u, art.fold + 13 * art.u, 4 * art.u],
                [art.width, art.fold + 13 * art.u], [art.width, art.height], [0, art.height]], art.look)
        }
        Glyph {
            visible: art.glyph !== ""
            x: Math.round(11 * art.u)
            y: Math.round(art.height - height - 10 * art.u)
            name: art.glyph
            size: Math.max(9, Math.round(20 * art.u))
            ink: Lithic.fg3
        }
        Label {
            visible: art.peek !== null && art.peek.count > 0
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            anchors.rightMargin: 12 * art.u
            anchors.bottomMargin: 8 * art.u
            typeRole: "monoSm"
            font.pixelSize: Math.max(8, Math.round(11 * art.u))
            inkRole: "fg3"
            text: !art.peek ? "" : art.peek.count + (art.peek.more ? "+" : "")
        }
    }
}
