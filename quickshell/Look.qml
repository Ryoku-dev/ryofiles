// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A closer look at one file without leaving the folder: a picture as large as
// the window lets it be, or a page to read. Space or Escape puts it back.
import QtQuick
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/files.js" as Files
import "lib/prefetch.js" as Prefetch
import "lib/reader.js" as Reader
import "lib/urls.js" as Urls

FocusScope {
    id: root
    objectName: "look"

    // the files that can be looked at, in the order they are listed
    property var entries: []
    property var entry: null
    // where the picture came from, in this item's own pixels
    property rect origin: Qt.rect(0, 0, 0, 0)
    property var page: null
    property string file: ""
    property string problem: ""
    property bool source: false
    property real textScale: 1
    property var _ticket: null
    readonly property bool open: entry !== null
    readonly property bool picture: open && Prefetch.eligible(entry.kind)

    signal opened(string path)
    signal moved(string path)
    signal closed()

    visible: grow.value > 0.004 || open
    enabled: open

    function show(next, from) {
        if (!next) return;
        const fresh = !root.open;
        root.origin = from || Qt.rect(width / 2 - 60, height / 2 - 40, 120, 80);
        root.turn = 0;
        root._load(next);
        if (fresh) root.forceActiveFocus();
    }

    function close() {
        if (!root.open) return;
        if (root._ticket) root._ticket.dead = true;
        root.last = root.picture;
        root.entry = null;
        root.closed();
    }
    // what stays on screen while it goes back
    property bool last: false

    // To the next or the previous file that can be looked at.
    property int turn: 0
    function step(by) {
        const at = root.entries.findIndex(file => root.entry && file.path === root.entry.path);
        const next = root.entries[at + by];
        if (at < 0 || !next) return;
        root.turn = by;
        root._load(next);
        slide.restart();
        root.moved(next.path);
    }

    function _load(next) {
        if (root._ticket) root._ticket.dead = true;
        const ticket = root._ticket = { dead: false };
        root.entry = next;
        root.page = null;
        root.problem = "";
        if (Prefetch.eligible(next.kind)) {
            root._measure(next, ticket);
            // the panel's or the tile's picture stands in until the large one is ready
            root.file = Backend.largest(next.path);
            Backend.thumbnail(next.path, root.wanted, 0, made => {
                if (ticket.dead) return;
                if (made) root.file = made;
                else if (root.file === "") root.problem = I18n.tr("No preview available");
                root._ahead();
            });
            return;
        }
        root.file = "";
        root._read(next.path, ticket, false);
    }
    // reveal: the reader asked for the words of a file that keeps a secret
    function _read(path, ticket, reveal) {
        Backend.readText(path, 0, page => {
            if (!ticket.dead) root.page = page;
        }, message => {
            if (!ticket.dead) root.problem = message || I18n.tr("Could not read that file");
        }, reveal);
    }

    // One size for a range of windows, so that a window that changes a little
    // finds the picture made. It counts in pixels of the screen.
    readonly property int wanted: Math.max(1536, Math.min(Backend.viewMost, Math.ceil(Math.max(root.width, root.height) * Backend.pixelRatio / 512) * 512))
    onWantedChanged: if (root.picture) resized.restart()
    Timer { id: resized; interval: 300; onTriggered: if (root.picture) root._load(root.entry) }
    // the next one is made while this one is looked at
    function _ahead() {
        const at = root.entries.findIndex(file => root.entry && file.path === root.entry.path);
        const next = root.entries[at + (root.turn < 0 ? -1 : 1)];
        if (at >= 0 && next && next.kind === "image") Backend.thumbnail(next.path, root.wanted, 1, null);
    }

    // the file's own size, when its header tells it
    property var real: null
    function _measure(entry, ticket) {
        const told = () => { const known = Backend.shapes[entry.path]; return known && known.width > 0 && !known.guessed ? known : null; };
        root.real = told();
        if (entry.kind === "image" && root.real === null) Backend.pictureShapes([entry.path], () => { if (!ticket.dead) root.real = told(); });
    }

    Spring { id: grow; kind: "move"; target: root.open ? 1 : 0; duration: root.open ? 300 : 200 }
    property real slid: 1
    NumberAnimation { id: slide; target: root; property: "slid"; from: 0; to: 1; duration: Tone.move; easing.type: Easing.OutCubic }

    Keys.onPressed: event => {
        event.accepted = true;
        const key = event.key;
        if (key === Qt.Key_Escape || key === Qt.Key_Space) root.close();
        else if (key === Qt.Key_Left) root.step(-1);
        else if (key === Qt.Key_Right) root.step(1);
        else if (key === Qt.Key_Return || key === Qt.Key_Enter) root.opened(root.entry.path);
        else if (key === Qt.Key_C && event.modifiers & Qt.ControlModifier) root.copyAll();
        else if (key === Qt.Key_Plus || key === Qt.Key_Equal) root.zoom(1);
        else if (key === Qt.Key_Minus) root.zoom(-1);
        else if (key === Qt.Key_0) root.textScale = 1;
        else if (key === Qt.Key_Down) reading.scrollBy(0.12);
        else if (key === Qt.Key_Up) reading.scrollBy(-0.12);
        else if (key === Qt.Key_PageDown) reading.scrollBy(0.9);
        else if (key === Qt.Key_PageUp) reading.scrollBy(-0.9);
        else if (key === Qt.Key_Home) reading.toEdge(false);
        else if (key === Qt.Key_End) reading.toEdge(true);
        else event.accepted = false;
    }
    function zoom(by) { root.textScale = Math.max(0.7, Math.min(2, root.textScale + by * 0.1)); }
    property bool copied: false
    Timer { id: copiedFor; interval: 1400; onTriggered: root.copied = false }
    function copyAll() {
        if (!root.page) return;
        Quickshell.clipboardText = Reader.plainText(root.page.lines);
        root.copied = true;
        copiedFor.restart();
    }

    Rectangle {
        anchors.fill: parent
        color: Qt.rgba(Lithic.scrim.r, Lithic.scrim.g, Lithic.scrim.b, 1)
        opacity: Math.max(0, Math.min(1, grow.value)) * (Lithic.dark ? 0.84 : 0.74)
        MouseArea {
            anchors.fill: parent
            hoverEnabled: true
            acceptedButtons: Qt.AllButtons
            onClicked: root.close()
            onWheel: event => event.accepted = true
        }
    }

    // ── a picture: it leaves its place and grows ──
    Item {
        id: shot
        visible: root.picture || (!root.open && root.last && root.file !== "")
        readonly property var real: root.real
        readonly property real shape: image.implicitWidth > 0 ? image.implicitWidth / image.implicitHeight : real ? real.width / real.height : 1.4
        // a small one grows to twice its size and no more: beyond that it is only blur
        readonly property real most: real ? Math.max(160, 2 * real.height / Backend.pixelRatio) : 1e6
        readonly property real h: Math.min(root.height - 104, (root.width - (root.width > 900 ? 120 : 40)) / shape, most)
        readonly property real w: h * shape
        readonly property real k: grow.value
        function mix(a, b) { return a + (b - a) * k; }
        x: mix(root.origin.x, (root.width - w) / 2) + (1 - root.slid) * root.turn * 70
        y: mix(root.origin.y, (root.height - 56 - h) / 2 + 8)
        width: Math.max(1, mix(root.origin.width, w))
        height: Math.max(1, mix(root.origin.height, h))
        opacity: (root.open ? 1 : Math.min(1, k * 1.6)) * (0.2 + 0.8 * root.slid)
        // a picture that is partly clear lies on something
        Rectangle { anchors.fill: parent; anchors.margins: 1; visible: image.implicitWidth > 0; color: Tone.plate }
        Image {
            id: image
            objectName: "lookImage"
            anchors.fill: parent
            source: root.file !== "" ? Urls.fileUrl(root.file) : ""
            fillMode: Image.PreserveAspectCrop
            retainWhileLoading: true
            smooth: true
            mipmap: true
        }
        TapHandler { onTapped: root.close() }
    }

    // ── a page: it rises from the panel ──
    CutRect {
        id: sheet
        visible: !root.picture && (root.open || (!root.last && grow.value > 0.004))
        readonly property real k: grow.value
        width: Math.min(root.width - 2 * (root.width > 900 ? 76 : 12), 860)
        height: root.height - 40
        x: (root.width - width) / 2 + (1 - root.slid) * root.turn * 60
        y: 20 + (1 - k) * 34
        scale: 0.965 + 0.035 * k
        opacity: Math.min(1, k * 1.3) * (0.2 + 0.8 * root.slid)
        part: "dialog"
        shadow: "dialog"
        fill: Tone.pane
        strokeWidth: 1
        strokeColor: Tone.paneStroke
        MouseArea { anchors.fill: parent; hoverEnabled: true; onWheel: event => event.accepted = true }

        Item {
            id: head
            x: 28
            width: parent.width - x - 12
            height: 58
            Column {
                anchors.verticalCenter: parent.verticalCenter
                width: Math.max(0, tools.x - 16)
                Label {
                    width: parent.width
                    text: root.entry ? Files.fileName(root.entry) : ""
                    typeRole: "row"
                    font.weight: Font.DemiBold
                    elide: Text.ElideMiddle
                }
                Label {
                    width: parent.width
                    visible: text !== ""
                    typeRole: "caption"
                    inkRole: "fg3"
                    text: {
                        if (reading.hoveredLink !== "") return reading.hoveredLink;
                        if (!root.page) return "";
                        const count = root.page.lines.length;
                        const parts = [root.page.language || I18n.tr("Text"), count === 1 ? I18n.tr("1 line") : I18n.tr("%1 lines").arg(count)];
                        if (root.page.tidied) parts.push(I18n.tr("laid out to read"));
                        if (root.page.partial) parts.push(I18n.tr("only the start is shown"));
                        return parts.join("  ·  ");
                    }
                }
            }
            Row {
                id: tools
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                spacing: 2
                Segmented {
                    objectName: "lookSource"
                    visible: root.page !== null && root.page.form === "markdown"
                    anchors.verticalCenter: parent.verticalCenter
                    model: [I18n.tr("Page"), I18n.tr("Source")]
                    currentIndex: root.source ? 1 : 0
                    accessibleName: I18n.tr("Show as")
                    onActivated: index => root.source = index === 1
                }
                Item { width: 6; height: 1 }
                Repeater {
                    model: [
                        ["text_decrease", I18n.tr("Smaller text")], ["text_increase", I18n.tr("Larger text")],
                        [root.copied ? "check" : "content_copy", root.copied ? I18n.tr("Copied") : I18n.tr("Copy all")],
                        ["open_in_new", I18n.tr("Open in its app")], ["close", I18n.tr("Close")]
                    ]
                    Plaque {
                        id: tool
                        required property var modelData
                        required property int index
                        part: "iconButton"
                        width: 36
                        height: 36
                        kind: "quiet"
                        focusPolicy: Qt.NoFocus
                        visible: root.page !== null || index > 2
                        glyph: modelData[0]
                        accessibleName: modelData[1]
                        onClicked: [() => root.zoom(-1), () => root.zoom(1), root.copyAll, () => root.opened(root.entry.path), root.close][index]()
                        Tooltip {
                            parent: root
                            anchorItem: tool
                            text: tool.accessibleName
                            visible: tool.hovered
                        }
                    }
                }
            }
            Rectangle {
                x: -8
                width: parent.width + 4
                height: 1
                anchors.bottom: parent.bottom
                color: Tone.line
            }
        }

        TextPage {
            id: reading
            anchors.fill: parent
            anchors.topMargin: head.height
            anchors.bottomMargin: 6
            page: root.page
            source: root.source
            scale: root.textScale
            onRevealed: root._read(root.entry.path, root._ticket, true)
            onLinkOpened: link => { if (Reader.webAddress(link)) Qt.openUrlExternally(link); }
        }
    }

    Label {
        anchors.centerIn: parent
        visible: root.open && root.problem !== ""
        text: root.problem
        inkRole: "fg2"
    }

    // ── under a picture: its name, and the way on ──
    Row {
        visible: root.picture
        opacity: Math.max(0, grow.value * 2 - 1)
        anchors.horizontalCenter: parent.horizontalCenter
        y: root.height - 56
        spacing: 6
        component Way: Plaque {
            part: "iconButton"
            width: 36
            height: 36
            kind: "quiet"
            focusPolicy: Qt.NoFocus
            // on the dark behind the picture in every palette
            tint: Lithic.inkOn(Lithic.scrim)
        }
        Way { glyph: "chevron_left"; accessibleName: I18n.tr("Previous"); onClicked: root.step(-1) }
        Label {
            anchors.verticalCenter: parent.verticalCenter
            // one width, so the arrows stay under the pointer from file to file
            width: Math.min(260, root.width - 220)
            horizontalAlignment: Text.AlignHCenter
            text: root.entry ? Files.fileName(root.entry) : ""
            typeRole: "row"
            ink: Lithic.inkOn(Lithic.scrim)
            elide: Text.ElideMiddle
        }
        Way { glyph: "chevron_right"; accessibleName: I18n.tr("Next"); onClicked: root.step(1) }
        Way { glyph: "open_in_new"; accessibleName: I18n.tr("Open in its app"); onClicked: root.opened(root.entry.path) }
        Way { glyph: "close"; accessibleName: I18n.tr("Close"); onClicked: root.close() }
    }
}
