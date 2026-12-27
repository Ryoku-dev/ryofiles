// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A folder drawn from the palette, with its first pictures looking out of it.
// They rise and the flap tips forward under the pointer or a drag.
import QtQuick
import QtQuick.Shapes
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/files.js" as Files
import "lib/folio.js" as Folio
import "lib/urls.js" as Urls

Item {
    id: art

    // a drawing reads the same way in every language
    LayoutMirroring.enabled: false
    LayoutMirroring.childrenInherit: true

    // a peekFolder reply, or nothing for a plain folder
    property var peek: null
    // how many lie in it, when the caller has counted them all
    property int whole: -1
    // the cards behind the flap: { path, kind, file }; one without a file has no picture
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
        Item {
            id: card
            required property int index
            required property var modelData
            readonly property bool pictured: modelData.file !== ""
            readonly property string name: Files.basename(modelData.path)
            readonly property bool prose: Files.artKind({ kind: modelData.kind, name: name }) === "page"
            readonly property var seat: art.seat(index)
            // each a moment after the one before it
            readonly property real up: Math.max(0, Math.min(1.1, art.open * 1.12 - index * 0.06))
            width: seat.w
            height: seat.h
            x: seat.x
            y: seat.y - 15 * art.u * up
            rotation: seat.turn * (1 + 0.9 * up)
            Loader {
                active: card.pictured
                anchors.fill: parent
                sourceComponent: Print {
                    source: Urls.fileUrl(card.modelData.file)
                    asynchronous: true
                    corner: 4 * art.u
                    backing: Tone.plate
                    asked: Backend.pixels(128)
                    opacity: ready ? 1 : 0
                    Behavior on opacity { NumberAnimation { duration: Tone.quick } }
                }
            }
            // anything else is a sheet of paper that says what it is
            Loader {
                active: !card.pictured
                anchors.fill: parent
                sourceComponent: CutRect {
                    id: leaf
                    design: Lithic.style.shape === "round" ? "native" : ""
                    cut: 4 * art.u
                    fill: card.prose ? Tone.paper : Lithic.mix(Tone.pane, Lithic.fg, 0.2)
                    strokeWidth: 1
                    strokeColor: Tone.folderLine
                    // its own first lines, once somebody looks
                    property var page: null
                    Timer {
                        interval: 40
                        running: art.open > 0.2 && leaf.page === null && card.modelData.kind === "text"
                        onTriggered: Backend.firstLines(card.modelData.path, answer => { if (leaf) leaf.page = answer || null; })
                    }
                    Loader {
                        active: leaf.page !== null
                        anchors.fill: parent
                        anchors.margins: 6 * art.u
                        sourceComponent: TextPage { small: true; page: leaf.page; paper: card.prose; scale: Math.max(0.5, 0.62 * art.u) }
                    }
                    Glyph {
                        visible: leaf.page === null
                        x: 5 * art.u
                        y: 5 * art.u
                        name: Files.glyphFor(card.modelData.kind)
                        size: Math.max(8, Math.round(15 * art.u))
                        renderType: Text.QtRendering
                        ink: card.prose ? Tone.paperFaint : Lithic.fg2
                    }
                    Label {
                        visible: leaf.page === null
                        anchors.right: parent.right
                        anchors.rightMargin: 6 * art.u
                        y: 7 * art.u
                        typeRole: "monoSm"
                        font.pixelSize: Math.max(7, Math.round(9 * art.u))
                        renderType: Text.QtRendering
                        ink: card.prose ? Tone.paperFaint : Lithic.fg3
                        text: card.modelData.kind === "dir" ? "" : Files.ending(card.name).toLowerCase()
                    }
                }
            }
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
            renderType: Text.QtRendering
            ink: Lithic.fg3
        }
        Label {
            // not where it could only be a speck
            visible: art.peek !== null && 11 * art.u >= 6
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            anchors.rightMargin: 12 * art.u
            anchors.bottomMargin: 8 * art.u
            typeRole: "monoSm"
            font.pixelSize: Math.max(8, Math.round(11 * art.u))
            renderType: Text.QtRendering
            inkRole: "fg3"
            text: art.whole > 0 ? art.whole : !art.peek ? "" : art.peek.count === 0 ? I18n.tr("empty") : art.peek.count + (art.peek.more ? "+" : "")
        }
    }
}
