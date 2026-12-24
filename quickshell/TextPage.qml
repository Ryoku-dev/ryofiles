// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A file's words: code and text line by line, Markdown as the page it
// describes. It draws only the pieces the backend made of the file, and builds
// only what is on screen.
import QtQuick
import Lithic
import Ryoku.Ui as Ui
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/reader.js" as Reader
import "lib/urls.js" as Urls

Item {
    id: root

    // the readText reply, and whether to show Markdown as it is written
    property var page: null
    property bool source: false
    property real scale: 1
    // a small look inside the details panel: no numbers, no scrolling
    property bool small: false
    // it lies on a tile that is scaled and turned, where fixed pixels are ragged
    readonly property int drawn: root.small ? Text.QtRendering : Text.NativeRendering
    property real sideInset: small ? 0 : 28
    signal linkOpened(string link)
    // the reader's own words can go in there
    property bool changeable: false
    signal pressed(int index, int times)
    // the reader wants to see what is covered
    signal revealed()
    readonly property bool covered: root.page !== null && root.page.form === "secret"
    readonly property string hoveredLink: _link
    property string _link: ""

    readonly property bool composed: root.page !== null && root.page.form === "markdown" && !root.source
    readonly property bool numbered: !root.small && root.page !== null && root.page.form !== "text" && !root.composed
    readonly property var items: !root.page ? [] : root.composed ? root.page.blocks : root.page.lines
    readonly property int wordSize: Math.round((root.small ? 10 : 15) * root.scale)
    readonly property int codeSize: Math.round((root.small ? 8 : 12.5) * root.scale)
    // on paper the words are dark in every palette
    property bool paper: false
    readonly property color ink: root.paper ? Tone.paperInk : Lithic.fg
    readonly property color faint: root.paper ? Tone.paperFaint : Lithic.fg3
    readonly property var look: Object.assign({ size: Math.round(root.wordSize * 0.88) }, Ink.words,
        root.paper ? { link: String(root.ink), code: String(root.ink), plate: "transparent" } : {})
    // a small look at code is one item, so a folder full of them scrolls well
    readonly property bool still: root.small && !root.composed
    readonly property int codeLine: Math.round(root.codeSize * 1.62)

    onPageChanged: list.positionViewAtBeginning()
    onSourceChanged: list.positionViewAtBeginning()

    function scrollBy(share) {
        list.contentY = Math.max(list.originY, Math.min(list.contentY + list.height * share,
            list.originY + Math.max(0, list.contentHeight - list.height)));
    }
    function toEdge(last) {
        if (last) list.positionViewAtEnd();
        else list.positionViewAtBeginning();
    }

    FontMetrics {
        id: codeFont
        font.family: Lithic.font.mono
        font.pixelSize: root.codeSize
    }

    component Words: Text {
        property var pieces: []
        color: root.ink
        textFormat: Text.RichText
        text: Reader.words(pieces || [], root.look)
        font.family: Lithic.font.sans
        font.pixelSize: root.wordSize
        lineHeight: 1.45
        wrapMode: Text.Wrap
        renderType: root.drawn
        onLinkActivated: link => { if (!root.small) root.linkOpened(link); }
        onLinkHovered: link => root._link = link
    }

    component Code: Text {
        property var pieces: []
        color: root.ink
        textFormat: Text.StyledText
        text: Reader.codeLine(pieces || [], Ink.code)
        font.family: Lithic.font.mono
        font.pixelSize: root.codeSize
        lineHeightMode: Text.FixedHeight
        lineHeight: root.codeLine
        wrapMode: root.small ? Text.NoWrap : Text.Wrap
        renderType: root.drawn
    }

    ListView {
        id: list
        objectName: "textPage"
        anchors.fill: parent
        anchors.leftMargin: root.sideInset
        anchors.rightMargin: root.sideInset
        clip: true
        // a page on a card is a picture: it must not take the wheel from the files
        enabled: !root.small
        interactive: !root.small
        boundsBehavior: Flickable.StopAtBounds
        cacheBuffer: root.small ? 0 : 400
        topMargin: root.small ? 0 : 20
        bottomMargin: root.small ? 0 : 34
        model: root.still ? 0 : root.items.length
        delegate: root.composed ? blockItem : lineItem

        Ui.WheelScroll { acceptedDevices: PointerDevice.Mouse }
        PadScroll {}
        HoverHandler { cursorShape: root._link !== "" ? Qt.PointingHandCursor : root.changeable ? Qt.IBeamCursor : Qt.ArrowCursor }
        TapHandler {
            onTapped: point => {
                if (root._link !== "" || root.covered) return;
                const at = list.indexAt(1, point.position.y);
                root.pressed(at < 0 && point.position.y > 0 ? root.items.length - 1 : at, tapCount);
            }
        }
    }

    Code {
        visible: root.still
        anchors.fill: list
        clip: true
        pieces: null
        text: root.still ? root.items.slice(0, Math.ceil(height / root.codeLine))
            .map(line => Reader.codeLine(line || [], Ink.code)).join("<br>") : ""
    }

    // a key or a password: a closed eye, and never a word of it
    Column {
        objectName: "covered"
        visible: root.covered
        anchors.centerIn: parent
        width: parent.width
        spacing: 10
        Glyph {
            anchors.horizontalCenter: parent.horizontalCenter
            name: "visibility_off"
            size: root.small ? Math.round(Math.max(16, Math.min(40, Math.min(root.width, root.height) * 0.42))) : 40
            ink: root.faint
        }
        Label {
            visible: !root.small
            width: Math.min(parent.width - 32, 340)
            anchors.horizontalCenter: parent.horizontalCenter
            horizontalAlignment: Text.AlignHCenter
            text: I18n.tr("This file holds a key or a password")
            typeRole: "row"
            wrapMode: Text.Wrap
        }
        PaneButton {
            objectName: "revealButton"
            visible: !root.small
            anchors.horizontalCenter: parent.horizontalCenter
            text: I18n.tr("Show it")
            onClicked: root.revealed()
        }
    }

    ScrollRail {
        visible: !root.small && !root.covered
        flickable: list
        anchors.top: parent.top
        anchors.bottom: parent.bottom
        anchors.right: parent.right
        anchors.rightMargin: 4
    }

    Component {
        id: lineItem
        Item {
            id: line
            required property int index
            readonly property real gutter: root.numbered
                ? Math.ceil(codeFont.averageCharacterWidth * String(root.items.length).length) + 22 : 0
            width: ListView.view.width
            height: words.height
            Text {
                visible: root.numbered
                width: line.gutter - 22
                horizontalAlignment: Text.AlignRight
                text: line.index + 1
                color: root.faint
                opacity: 0.7
                font.family: Lithic.font.mono
                font.pixelSize: root.codeSize
                lineHeightMode: Text.FixedHeight
                lineHeight: root.codeLine
                renderType: root.drawn
            }
            Code {
                id: words
                x: line.gutter
                width: line.width - x
                height: Math.max(root.codeLine, implicitHeight)
                pieces: root.items[line.index]
            }
        }
    }

    Component {
        id: blockItem
        Item {
            id: block
            required property int index
            readonly property var data_: root.items[index] || ({ kind: "p" })
            readonly property var before: index > 0 ? root.items[index - 1] : null
            readonly property real gap: {
                if (!before) return 0;
                const unit = root.wordSize;
                if (data_.kind === "h") return unit * (data_.level < 3 ? 1.9 : 1.4);
                if (before.kind === "h") return unit * 0.6;
                if (data_.kind === "li" && before.kind === "li") return unit * 0.3;
                return unit * 0.95;
            }
            width: ListView.view.width
            height: gap + body.height
            Loader {
                id: body
                y: block.gap
                width: parent.width
                readonly property var item_: block.data_
                sourceComponent: {
                    switch (block.data_.kind) {
                    case "h": return heading;
                    case "li": return listLine;
                    case "quote": return quote;
                    case "code": return codeBlock;
                    case "table": return table;
                    case "image": return picture;
                    case "rule": return rule;
                    default: return paragraph;
                    }
                }
            }
        }
    }

    Component {
        id: paragraph
        Words { pieces: parent ? parent.item_.pieces : [] }
    }
    Component {
        id: heading
        Words {
            pieces: parent ? parent.item_.pieces : []
            readonly property int level: parent ? parent.item_.level || 1 : 1
            font.pixelSize: Math.round(root.wordSize * (root.small ? [1.35, 1.2, 1.1, 1, 1, 1] : [1.9, 1.5, 1.22, 1.08, 1, 1])[level - 1])
            font.weight: level < 3 ? Font.Bold : Font.DemiBold
            lineHeight: 1.2
        }
    }
    Component {
        id: listLine
        Item {
            id: entry
            readonly property var data_: parent ? parent.item_ : ({})
            readonly property bool task: data_.mark === "todo" || data_.mark === "done"
            readonly property real indent: root.wordSize * (0.2 + 1.5 * (data_.level || 0))
            height: words.height
            Text {
                visible: !entry.task
                x: entry.indent
                width: root.wordSize * 1.3
                text: entry.data_.mark || ""
                color: root.faint
                font.family: Lithic.font.sans
                font.pixelSize: root.wordSize
                lineHeight: 1.45
                renderType: root.drawn
            }
            Glyph {
                visible: entry.task
                x: entry.indent - 1
                y: Math.round(root.wordSize * 0.06)
                size: root.wordSize * 1.15
                name: entry.data_.mark === "done" ? "check_box" : "check_box_outline_blank"
                ink: entry.data_.mark === "done" ? Lithic.goldInk : root.faint
            }
            Words {
                id: words
                x: entry.indent + root.wordSize * 1.6
                width: parent.width - x
                pieces: entry.data_.pieces
                opacity: entry.data_.mark === "done" ? 0.6 : 1
            }
        }
    }
    Component {
        id: quote
        Item {
            height: words.height
            // a quote stands in and speaks softer; it needs no bar beside it
            Words {
                id: words
                x: root.wordSize * 1.8
                width: parent.width - x * 2
                pieces: parent.parent ? parent.parent.item_.pieces : []
                color: root.faint
                font.italic: true
            }
        }
    }
    Component {
        id: codeBlock
        CutRect {
            id: plate
            readonly property var lines: parent ? parent.item_.lines || [] : []
            part: "card"
            fill: root.paper ? Lithic.alpha(root.ink, 0.07) : Lithic.mix(Tone.pane, Lithic.fg, 0.05)
            height: column.height + root.wordSize * 1.6
            Column {
                id: column
                x: root.wordSize
                y: root.wordSize * 0.8
                width: parent.width - 2 * x
                Repeater {
                    // a very long block is a file of its own
                    model: Math.min(plate.lines.length, root.small ? 12 : 400)
                    Code {
                        required property int index
                        width: column.width
                        height: Math.max(root.codeLine, implicitHeight)
                        pieces: plate.lines[index]
                    }
                }
                Label {
                    visible: !root.small && plate.lines.length > 400
                    text: I18n.tr("%1 more lines").arg(plate.lines.length - 400)
                    typeRole: "caption"
                    inkRole: "fg3"
                }
            }
        }
    }
    Component {
        id: table
        Column {
            id: grid
            readonly property var rows: parent ? parent.item_.rows || [] : []
            readonly property int columns: rows.reduce((most, row) => Math.max(most, row.length), 1)
            // a column is as wide as its longest cell asks, within reason
            readonly property var shares: {
                const out = [];
                for (let c = 0; c < columns; c++)
                    out.push(Math.max(4, Math.min(34, rows.reduce((most, row) => Math.max(most, row[c] ? Reader.plainLine(row[c]).length : 0), 0))));
                const total = out.reduce((a, b) => a + b, 0);
                return out.map(share => share / total);
            }
            Repeater {
                model: Math.min(grid.rows.length, root.small ? 6 : 200)
                Item {
                    id: tableRow
                    required property int index
                    readonly property var cells: grid.rows[index]
                    width: grid.width
                    height: cellRow.height + root.wordSize * 0.9
                    Row {
                        id: cellRow
                        y: root.wordSize * 0.4
                        Repeater {
                            model: grid.columns
                            Words {
                                required property int index
                                width: grid.width * grid.shares[index]
                                rightPadding: root.wordSize
                                pieces: tableRow.cells[index] || []
                                font.pixelSize: Math.round(root.wordSize * 0.93)
                                font.weight: tableRow.index === 0 ? Font.DemiBold : Font.Normal
                            }
                        }
                    }
                    Rectangle {
                        anchors.bottom: parent.bottom
                        width: parent.width
                        height: 1
                        color: tableRow.index === 0 ? Tone.guide : Tone.line
                    }
                }
            }
        }
    }
    Component {
        id: rule
        Item {
            height: root.wordSize
            Rectangle {
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width
                height: 1
                color: Tone.guide
            }
        }
    }
    Component {
        id: picture
        Item {
            id: frame
            readonly property var data_: parent ? parent.item_ : ({})
            property string file: ""
            height: file !== "" ? image.height : note.height
            Component.onCompleted: {
                if (!data_.path || root.small) return;
                const ticket = frame._ticket = { dead: false };
                Backend.thumbnail(data_.path, 1024, 0, made => { if (!ticket.dead) frame.file = made || ""; });
            }
            property var _ticket: null
            Component.onDestruction: if (_ticket) _ticket.dead = true
            Image {
                id: image
                visible: frame.file !== ""
                source: frame.file !== "" ? Urls.fileUrl(frame.file) : ""
                width: Math.min(frame.width, implicitWidth)
                height: implicitWidth > 0 ? width * implicitHeight / implicitWidth : 0
            }
            Row {
                id: note
                visible: !image.visible
                spacing: 8
                Glyph {
                    name: "image"
                    size: root.wordSize * 1.2
                    ink: root.faint
                    anchors.verticalCenter: parent.verticalCenter
                }
                Text {
                    // the page never fetches anything
                    text: (frame.data_.name || I18n.tr("Picture"))
                        + (frame.data_.path ? "" : "  ·  " + (/^https?:/i.test(frame.data_.mark || "") ? I18n.tr("on the web, not loaded") : I18n.tr("not found")))
                    textFormat: Text.PlainText
                    color: root.faint
                    font.family: Lithic.font.sans
                    font.pixelSize: Math.round(root.wordSize * 0.9)
                    renderType: root.drawn
                    width: Math.min(implicitWidth, frame.width - root.wordSize * 2)
                    elide: Text.ElideRight
                }
            }
        }
    }
}
