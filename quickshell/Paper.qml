// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// One open folder: its sheet, its name on the tab and its files. It can lie
// anywhere between a folder on another sheet and its own full size; its pose
// says where. What is on it is laid out for the full size all the while.
import QtQuick
import QtQuick.Templates as T
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/folio.js" as Folio
import "lib/urls.js" as Urls

Sheet {
    id: paper

    required property FileDrag transfer
    // the paper the reader has in front of them
    property bool front: false
    // Home lies here in its place, so a sheet that follows the window stays unseen
    property bool shown: true
    property string title: ""
    property string count: ""
    property bool closable: false
    property string closeLabel: ""
    property string emptyText: ""
    property bool emptyIsError: false
    // where it lies when nothing moves, and the bar it leaves room for
    property rect place: Qt.rect(0, 0, 100, 100)
    property real floor: 100
    property real barX: 0
    property real barWidth: 0
    property real depth: 0
    signal closed()

    readonly property alias board: board
    readonly property real _named: 20 + words.implicitWidth + (closable ? 34 : 0) + 26
    readonly property real _wide: place.width * 0.56
    // The count goes before the name is cut short, and what is hidden goes before
    // the count.
    readonly property real _spare: tabWidth - _named - 12
    readonly property string told: whole.advanceWidth <= _spare ? count : first.advanceWidth <= _spare ? first.text : ""
    readonly property bool counted: told !== ""
    readonly property real tabWidth: Math.min(_wide, FrameMetrics.tabWidth(board.windowWidth))
    readonly property var rest: ({ x: place.x, y: place.y, w: place.width, h: place.height, k: 1, o: shown ? 1 : 0, tab: tabWidth, bay: 1 })
    property var pose: ({ x: 0, y: 0, w: 100, h: 100, k: 1, o: 0, tab: 0, bay: 0 })
    // the words of the lid come and go on their own
    property real head: 1
    property bool leaving: false
    property bool settled: false
    readonly property string _go: Clock.name()

    x: pose.x
    y: pose.y
    width: pose.w
    height: pose.h
    opacity: Math.max(0, Math.min(1, pose.o))
    visible: opacity > 0
    enabled: front
    tab: pose.tab
    grown: pose.k
    lid: FrameMetrics.lid
    bow: !lined || pose.k > 0.999 || Clock.still ? 0
        : Math.sin(Math.PI * Folio.clamp((pose.k - 0.16) / 0.84, 0, 1)) * (leaving ? -7 : 9)
    readonly property real _low: pose.y + pose.h
    footBow: bow * 1.5 * Folio.clamp((floor - 62 - _low) / 60, 0, 1)
    bayX: barX - pose.x - FrameMetrics.bayGap
    bayWidth: barWidth + 2 * FrameMetrics.bayGap
    bayDepth: depth * Folio.clamp(pose.bay, 0, 1) * Folio.clamp((_low - floor + 62) / 60, 0, 1)

    function put(to) {
        Clock.stop(paper._go);
        paper.pose = to;
    }
    // Go to a pose. also(v, pose) moves what belongs to it.
    function go(to, also, done) {
        const from = Object.assign({}, paper.pose);
        Clock.run(paper._go, Clock.big, v => {
            const pose = {};
            for (const key in to) pose[key] = from[key] + (to[key] - from[key]) * v;
            if (v === 1) Object.assign(pose, to);
            paper.pose = pose;
            if (also) also(v, pose);
        }, done);
    }
    function halt() { Clock.stop(paper._go); }

    onRestChanged: if (front && settled) Qt.callLater(paper._follow)
    property real _window: 0
    function _follow() {
        if (!paper.front || !paper.settled) return;
        const to = paper.rest, at = paper.pose;
        const resized = board.windowWidth !== paper._window;
        paper._window = board.windowWidth;
        if (resized && !Clock.busy(paper._go)) return paper.put(to);
        for (const key in to) if (Math.abs(to[key] - at[key]) > 0.3) return paper.go(to);
        paper.put(to);
    }

    // the first picture gives the top of its sheet a little of its colour
    readonly property string _first: {
        const files = paper.board.entries;
        for (let i = 0; i < Math.min(files.length, 60); i++) if (files[i].kind === "image") return files[i].path;
        return "";
    }
    property string _firstFile: ""
    on_FirstChanged: { _firstFile = ""; asking.restart(); }
    Timer {
        id: asking
        interval: 200
        onTriggered: {
            const path = paper._first;
            if (path) Backend.thumbnail(path, 128, 1, file => { if (paper && paper._first === path) paper._firstFile = file || ""; });
        }
    }
    ColorQuantizer {
        id: quantizer
        source: paper._firstFile ? Urls.fileUrl(paper._firstFile) : ""
        depth: 0
        rescaleSize: 24
        onColorsChanged: if (colors.length) paper.tint = colors[0]
    }
    tinted: quantizer.colors.length && _firstFile ? 1 : 0
    Behavior on tinted { NumberAnimation { duration: Lithic.duration(420) } }

    Item {
        width: paper.width / paper.grown
        height: paper.height / paper.grown
        transformOrigin: Item.TopLeft
        scale: paper.grown

        Item {
            id: lidRow
            anchors.left: parent.left
            width: paper.tabWidth
            height: paper.lid
            opacity: paper.head
            Label {
                id: name
                objectName: "folderName"
                anchors.left: parent.left
                anchors.leftMargin: 20
                anchors.verticalCenter: parent.verticalCenter
                width: Math.min(implicitWidth, Math.max(40, parent.width - 20 - (paper.counted ? 12 + number.implicitWidth : 0) - (paper.closable ? 34 : 0) - 24))
                text: paper.title
                typeRole: "section"
                font.pixelSize: 19
                font.weight: Font.Bold
                elide: Text.ElideMiddle
            }
            // the name's whole length, for a tab that is as long as it
            TextMetrics { id: words; font: name.font; text: paper.title; readonly property real implicitWidth: advanceWidth }
            TextMetrics { id: whole; font: number.font; text: paper.count }
            TextMetrics { id: first; font: number.font; text: paper.count.split("    ")[0] }
            Label {
                id: number
                objectName: "folderCount"
                visible: paper.counted
                anchors.left: name.right
                anchors.leftMargin: 12
                anchors.verticalCenter: parent.verticalCenter
                anchors.verticalCenterOffset: 1
                text: paper.told
                typeRole: "monoSm"
                font.pixelSize: 11
                inkRole: "fg3"
            }
            Plaque {
                objectName: "leaveFolder"
                visible: paper.closable
                // at the end of the tab, where it stays from folder to folder
                anchors.right: parent.right
                anchors.rightMargin: 14
                anchors.verticalCenter: parent.verticalCenter
                part: "iconButton"
                kind: "quiet"
                width: 24
                height: 24
                glyph: "close"
                focusPolicy: Qt.NoFocus
                accessibleName: paper.closeLabel
                onClicked: paper.closed()
            }
        }

        // in the margin beside the files, so it takes no room from them
        Item {
            id: rail
            objectName: "fileScrollRail"
            readonly property bool needed: board.contentHeight > board.height + 1
            visible: needed && paper.grown === 1
            anchors.right: parent.right
            anchors.rightMargin: 2
            y: paper.lid + 4
            z: 2
            width: 16
            height: board.height - board.footRoom - 4
        }

        Item {
            y: paper.lid
            width: parent.width
            height: Math.max(0, paper.place.height - paper.lid)
            // nothing is cut off while it grows
            clip: paper.grown === 1
            Board {
                id: board
                objectName: "board"
                transfer: paper.transfer
                width: paper.place.width
                height: parent.height
                live: paper.front
                interactive: paper.front
                T.ScrollBar.vertical: FileScrollBar {
                    parent: rail
                    view: board
                    files: board.entries
                    facts: board.facts
                    // what was found lately stands in no order of its own
                    order: !board.facts || board.places && board.facts.order === "name" ? "" : board.facts.order
                    placeOf: index => { const cell = board.plan.cells[index]; return cell ? cell.y : 0; }
                }
                // An empty sheet says why, and a failed read says so here too, so
                // blank space is never a guess.
                Label {
                    x: 24
                    y: 150
                    width: board.width - 48
                    horizontalAlignment: Text.AlignHCenter
                    wrapMode: Text.Wrap
                    visible: paper.emptyText !== ""
                    text: paper.emptyText
                    typeRole: "body"
                    inkRole: paper.emptyIsError ? "jasper" : "fg3"
                }
            }
        }
    }
}
