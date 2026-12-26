// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// One file on the sheet: its art, its name and, in a list, its facts. It is the
// same item in every view, so going from one to another is a move. The board
// says where it lies; this only knows how it looks and how it answers.
import QtQuick
import QtQuick.Effects
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/board.js" as Plan
import "lib/files.js" as Files

Item {
    id: tile

    required property FileDrag transfer
    property var modelData: null
    property int index: -1
    // waits in the pool, out of sight
    property bool idle: false
    property alias live: preview.live
    readonly property Item hitArea: idle || modelData === null ? null : pointer
    property bool isSelected: false
    // files that are cut wait half faded
    property bool carried: false
    // how it differs from the last commit of its repository, "" for not at all
    property string mark: ""
    // While a job is drawn on the files: the new name, a second line, whether
    // that line is what is new, and a file that goes or has no part in it.
    property string fresh: ""
    property string said: ""
    property bool made: false
    // the most a smaller copy will weigh, under its name
    property string limit: ""
    property bool goes: false
    property bool pale: false
    // one line of a list, with its facts at the end
    property bool row: false
    property var facts: ["", "", ""]
    // how wide each of them is; 0 is left out
    property var known: [0, 0, 0]
    // a line under the name says where a search result lies
    property bool places: false
    // how wide a sign of the name is, for one that needs two lines
    property real letter: 8
    property int lines: 1
    property real nameRoom: 100
    property int pictureSize: 200
    property int priority: 0
    property alias standIn: preview.standIn
    readonly property alias preview: preview
    readonly property alias pos: pos
    // the art's own size; what is smaller is this one scaled, so a move is cheap
    property real artWidth: 100
    property real artHeight: 100
    property var cell: null
    // the name comes and goes on its own while the art flies
    property real words: 1
    signal opened()
    signal picked(int modifiers)
    signal contextRequested(var source, real x, real y)
    signal shaped(real ratio)

    // A page or a folder drawn as small as a line says nothing, so it is a sign
    // there. turned is how far a change between a tile and a line has come.
    readonly property bool wordless: modelData !== null && (!preview.needsGenerated || preview.failed)
    property real turned: 1
    onRowChanged: if (!idle) turn.restart()
    NumberAnimation { id: turn; target: tile; property: "turned"; from: 0; to: 1; duration: Tone.move; easing.type: Easing.OutCubic }
    readonly property real signed: !wordless ? 0 : row ? turned : 1 - turned

    readonly property bool hovered: pointer.containsMouse || pointer.dropping
    readonly property real faded: modelData ? Files.contentOpacity(modelData.hidden) : 1
    // how far a file without a part steps back; a page on light paper has less to lose
    property real back: !goes && !pale ? 1 : Lithic.dark ? 0.55 : 0.68
    Behavior on back { NumberAnimation { duration: Tone.move } }
    // the old name stands struck through where the new one took its place
    readonly property string under: fresh !== "" && modelData ? Files.fileName(modelData) : said
    readonly property string shownName: fresh !== "" ? fresh : modelData ? Files.fileName(modelData) : ""

    // tall: how high every art is drawn. place() scales it to its cell, so a tile
    // that is used again for another file has no outline to cut and no font to load.
    function settle(cell, tall) {
        tile.artHeight = Math.max(8, tall);
        tile.artWidth = Math.max(8, tile.artHeight * cell.aw / Math.max(1, cell.ah));
        tile.nameRoom = Math.max(8, cell.nw);
        tile.lines = Math.round(cell.nh / Config.viewMetrics.labelLine);
    }
    function place(cell) {
        tile.cell = cell;
        tile.x = cell.x;
        tile.y = cell.y;
        tile.width = cell.w;
        tile.height = cell.h;
        pos.x = cell.ax;
        pos.y = cell.ay;
        pos.width = Math.max(1, cell.aw);
        pos.height = Math.max(1, cell.ah);
        pos.rotation = cell.turn || 0;
        label.x = cell.nx;
        label.y = cell.ny;
    }

    Loader {
        active: tile.row
        anchors.fill: parent
        sourceComponent: StateWash {
            opacity: tile.isSelected ? 1 : 0.75
            selected: tile.isSelected
            hovered: tile.hovered
            pressSource: pointer
        }
    }

    Item {
        id: pos
        // set by place(); a new file rises into it
        property real rise: 0
        Item {
            id: lift
            width: pos.width
            height: pos.height
            readonly property bool up: tile.hovered && !tile.row
            property real raised: up ? 1 : 0
            Behavior on raised { NumberAnimation { duration: Tone.move; easing.type: Easing.OutBack; easing.overshoot: 0.9 } }
            y: pos.rise - 4 * raised
            scale: pointer.down && !pointer.dragged ? 0.97 : 1
            Behavior on scale { NumberAnimation { duration: pointer.down ? Lithic.duration(80) : Tone.move; easing.type: Easing.OutBack } }

            // a picture lights the sheet under it in its own colour
            Loader {
                active: lift.raised > 0.01 && !tile.row && preview.dragImage != "" && preview.needsGenerated
                x: pos.width * 0.03
                y: pos.height * 0.18
                width: pos.width * 0.94
                height: pos.height * 0.82 + 10
                sourceComponent: RectangularShadow {
                    ColorQuantizer { id: tint; source: preview.dragImage; depth: 0; rescaleSize: 24 }
                    color: tint.colors.length ? tint.colors[0] : "transparent"
                    blur: 30
                    opacity: tint.colors.length ? 0.62 * Math.min(1, lift.raised) : 0
                }
            }

            Loader {
                active: ring > 0
                anchors.fill: parent
                anchors.margins: -5
                property real ring: tile.isSelected && !tile.row && !preview.isFolder ? 1 : 0
                Behavior on ring { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutCubic } }
                opacity: ring
                scale: 1.05 - 0.05 * ring
                sourceComponent: CutRect {
                    design: Lithic.style.shape === "round" ? "native" : ""
                    cut: 11
                    strokeColor: Tone.accent
                    strokeWidth: 2
                }
            }

            FilePreview {
                id: preview
                rich: true
                corner: tile.row ? 14 : 8
                width: tile.artWidth
                height: tile.artHeight
                transformOrigin: Item.TopLeft
                transform: Scale { xScale: pos.width / preview.width; yScale: pos.height / preview.height }
                modelData: tile.modelData
                iconName: tile.modelData ? Files.iconName(tile.modelData) : ""
                imageSize: Math.round(Math.min(pos.width, pos.height))
                pictureSize: tile.pictureSize
                lifted: lift.raised
                chosen: tile.isSelected
                nearViewport: !tile.idle
                priority: tile.priority
                opacity: tile.faded * (tile.carried ? 0.34 : tile.back) * (1 - tile.signed)
                onShaped: ratio => tile.shaped(ratio)
                // a half faded folder must not show its pictures through the flap
                layer.enabled: preview.isFolder && (opacity < 1 || tile.opacity < 1)
            }
            Loader {
                active: tile.signed > 0
                anchors.centerIn: parent
                opacity: tile.signed * tile.faded * (tile.carried ? 0.34 : tile.back)
                sourceComponent: Glyph {
                    name: preview.isFolder ? "folder" : Files.glyphFor(preview.baseKind)
                    size: Math.round(20 * Config.viewMetrics.labelSize / 14)
                    ink: tile.isSelected && !Tone.engraved ? Tone.rowOnInk : preview.isFolder ? Tone.accent : Lithic.fg2
                }
            }
            Loader {
                // it stays until its sign has gone
                property bool stays: false
                active: tile.mark !== "" || stays
                onLoaded: stays = true
                // on a line it goes by the sign, which is as wide for every file
                readonly property real reach: tile.row && tile.wordless ? pos.width / 2 + 13 : pos.width + 5
                x: I18n.rtl ? pos.width - reach : reach - width
                y: tile.row ? pos.height - height + 4 : -5
                sourceComponent: GitSign {
                    objectName: "gitSign"
                    state_: tile.mark
                    size: tile.row ? 13 : 18
                    ringed: true
                    onScaleChanged: if (scale === 0 && tile.mark === "") parent.stays = false
                    // it comes up as a sign too, not only a new one
                    Component.onCompleted: { const now = Qt.binding(() => tile.mark); state_ = ""; state_ = now; }
                }
            }
        }
    }

    Label {
        id: label
        objectName: "tileName"
        // on a line the second words stand after the name. What is new has the room it
        // needs first: the new name over the old one, the smaller copy over its film.
        readonly property real kept: tile.nameRoom * (tile.fresh !== "" ? 0.3 : 0.6)
        width: !tile.row || !second.item ? tile.nameRoom
            : tile.nameRoom - 10 - Math.min(Math.ceil(beside.advanceWidth) + 2, Math.max(kept, tile.nameRoom - 10 - Math.ceil(whole.advanceWidth) - 2))
        height: Config.viewMetrics.labelLine * tile.lines
        // a name that leaves room for more words keeps to its own end
        transform: Translate { x: label.end ? tile.nameRoom - label.width : 0 }
        // a name reads from its own side also right to left, and what goes with it follows
        readonly property bool end: effectiveHorizontalAlignment === Text.AlignRight
        verticalAlignment: tile.lines > 1 ? Text.AlignTop : Text.AlignVCenter
        maximumLineCount: tile.lines
        lineHeight: Config.viewMetrics.labelLine
        wrapMode: tile.lines > 1 ? Text.WrapAtWordBoundaryOrAnywhere : Text.NoWrap
        elide: tile.lines > 1 ? Text.ElideRight : Text.ElideMiddle
        textFormat: Text.PlainText
        text: !tile.modelData ? "" : tile.row ? (tile.fresh !== "" ? tile.fresh : Files.rowName(tile.modelData))
            : Plan.shortened(tile.shownName, tile.nameRoom, tile.lines, tile.letter)
        typeRole: "row"
        font.pixelSize: Config.viewMetrics.labelSize + (tile.row ? 1 : 0)
        font.weight: tile.isSelected ? Font.DemiBold : Font.Normal
        ink: tile.isSelected ? (tile.row && !Tone.engraved ? Tone.rowOnInk : tile.fresh !== "" ? Tone.accent : Lithic.goldInk)
            : tile.fresh !== "" ? Tone.accent : tile.pale || tile.goes ? Lithic.fg3 : tile.row || tile.hovered ? Lithic.fg : Lithic.fg2
        opacity: tile.words * tile.faded * (tile.carried ? 0.34 : 1)
    }
    // the name's own width, which a cut label does not tell
    TextMetrics { id: whole; font: label.font; text: tile.row && tile.under !== "" ? label.text : "" }
    TextMetrics { id: beside; font: second.item ? second.item.font : label.font; text: tile.row && second.item ? second.item.text : "" }
    Loader {
        id: second
        active: tile.under !== "" && tile.modelData !== null
        readonly property real after: label.contentWidth + 10
        x: !tile.row ? label.x : label.end ? label.x + tile.nameRoom - after - width : label.x + after
        // by the baselines: some scripts draw a name lower in its line than others.
        // Under the last line of the name, on a line beside it.
        readonly property real base: label.y + label.baselineOffset + (tile.row ? 0 : (label.lineCount - 1) * Config.viewMetrics.labelLine + Config.viewMetrics.captionLine + 1)
        y: item ? base - item.baselineOffset : label.y
        width: tile.row ? Math.max(0, tile.nameRoom - after) : label.width
        opacity: tile.words * tile.faded
        sourceComponent: Label {
            objectName: "tileSaid"
            text: tile.row && tile.limit !== "" ? tile.under + ", " + tile.limit : tile.under
            textFormat: Text.PlainText
            typeRole: "caption"
            font.pixelSize: Config.viewMetrics.captionSize
            font.strikeout: tile.fresh !== ""
            ink: tile.isSelected && tile.row && !Tone.engraved ? Tone.rowOnInk : tile.made ? Tone.accent : Lithic.fg3
            verticalAlignment: Text.AlignVCenter
            LayoutMirroring.enabled: false
            horizontalAlignment: label.effectiveHorizontalAlignment
            maximumLineCount: tile.goes && !tile.row ? 2 : 1
            wrapMode: maximumLineCount > 1 ? Text.Wrap : Text.NoWrap
            elide: maximumLineCount > 1 ? Text.ElideRight : Text.ElideMiddle
        }
    }
    Loader {
        active: !tile.row && tile.limit !== "" && second.item !== null
        x: second.x
        y: second.y + second.height
        width: second.width
        sourceComponent: Label {
            text: tile.limit
            textFormat: Text.PlainText
            typeRole: "caption"
            font.pixelSize: Config.viewMetrics.captionSize
            ink: Tone.accent
            opacity: tile.words
            LayoutMirroring.enabled: false
            horizontalAlignment: label.effectiveHorizontalAlignment
            elide: Text.ElideRight
        }
    }
    Loader {
        active: tile.places && !tile.row && tile.modelData !== null
        x: label.x
        y: label.y + label.height - 3
        width: label.width
        sourceComponent: Label {
            text: Files.fileFolder(tile.modelData)
            typeRole: "caption"
            font.pixelSize: Config.viewMetrics.captionSize
            inkRole: "fg3"
            elide: Text.ElideMiddle
        }
    }

    Loader {
        id: meta
        active: tile.row
        anchors.right: parent.right
        anchors.rightMargin: 10
        height: parent.height
        opacity: tile.faded * (tile.carried ? 0.34 : 1)
        sourceComponent: Row {
            Repeater {
                model: 3
                Label {
                    required property int index
                    visible: width > 0
                    width: tile.known[index]
                    height: meta.height
                    horizontalAlignment: Text.AlignRight
                    verticalAlignment: Text.AlignVCenter
                    typeRole: index ? "monoSm" : "detail"
                    font.pixelSize: index ? 11 : 13
                    ink: tile.isSelected && !Tone.engraved ? Tone.rowOnInk : Lithic.fg3
                    elide: Text.ElideRight
                    text: tile.facts[index]
                }
            }
        }
    }

    FilePointer {
        id: pointer
        anchors.fill: parent
        artwork: preview
        entry: tile.modelData || ({ path: "", kind: "file" })
        transfer: tile.transfer
        onPicked: modifiers => tile.picked(modifiers)
        onOpened: tile.opened()
        onContextRequested: (x, y) => tile.contextRequested(pointer, x, y)
    }
}
