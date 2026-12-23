// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A folder drawn from the palette, with its first pictures looking out of it.
// They rise and the flap opens under the pointer or a drag.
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
    // the pictures behind the flap, as files the backend made
    property var prints: []
    property string glyph: ""
    property real open: 0
    property bool chosen: false

    readonly property real u: width / 138
    readonly property real fold: height * 0.4
    readonly property var look: ({ cut: Lithic.style.shape !== "round", corner: 7 * u, slope: 7 * u })
    readonly property color face: Lithic.mix(Tone.pane, Tone.accent, chosen ? 0.72 : Lithic.dark ? 0.4 : 0.42)

    component Leaf: Shape {
        property alias path: line.path
        property alias fill: body.fillColor
        anchors.fill: parent
        antialiasing: true
        preferredRendererType: Shape.CurveRenderer
        ShapePath { id: body; strokeWidth: -1; PathSvg { id: line } }
    }

    Leaf {
        fill: Lithic.mix(art.face, Lithic.dark ? Tone.pane : Lithic.fg, Lithic.dark ? 0.42 : 0.2)
        path: Folio.outline([[0, 0, 5 * art.u], [art.width * 0.36, 0, 5 * art.u], [art.width * 0.36 + 13.6 * art.u, art.height * 0.12, 4 * art.u],
            [art.width, art.height * 0.12], [art.width, art.height], [0, art.height]], art.look)
    }

    Repeater {
        model: art.prints
        Image {
            required property int index
            required property string modelData
            readonly property real turn: index - (art.prints.length - 1) / 2
            source: Urls.fileUrl(modelData)
            asynchronous: true
            fillMode: Image.PreserveAspectCrop
            smooth: true
            mipmap: true
            antialiasing: true
            width: art.width * 0.52
            height: art.height * 0.62
            x: (art.width - width) / 2 + turn * art.width * 0.2
            y: art.height * 0.1 - 15 * art.u * art.open
            rotation: turn * 7 * (1 + 0.9 * art.open)
            opacity: status === Image.Ready ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: Tone.quick } }
        }
    }

    Item {
        id: flap
        anchors.fill: parent
        transform: Scale { origin.y: art.height; yScale: 1 - 0.13 * art.open }
        Leaf {
            fill: art.face
            path: Folio.outline([[0, art.fold], [art.width * 0.52, art.fold, 5 * art.u], [art.width * 0.52 + 13 * art.u, art.fold + 13 * art.u, 4 * art.u],
                [art.width, art.fold + 13 * art.u], [art.width, art.height], [0, art.height]], art.look)
        }
        Glyph {
            visible: art.glyph !== ""
            x: Math.round(11 * art.u)
            y: Math.round(art.height - height - 10 * art.u)
            name: art.glyph
            filled: true
            size: Math.max(9, Math.round(22 * art.u))
            ink: Lithic.alpha(Lithic.fg, 0.72)
        }
        Label {
            visible: art.peek !== null && art.width > 80
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            anchors.rightMargin: 12 * art.u
            anchors.bottomMargin: 8 * art.u
            typeRole: "caption"
            font.family: Lithic.font.mono
            ink: Lithic.alpha(Lithic.fg, 0.72)
            text: !art.peek ? "" : art.peek.count + (art.peek.more ? "+" : "")
        }
    }
}
