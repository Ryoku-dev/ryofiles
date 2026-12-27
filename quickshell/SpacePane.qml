// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// What fills a folder: a map with a field for everything in it, as large as
// its share of the disk, and the same as a list. A press on a folder goes into
// it. The other lists are the largest files and those that are there twice.
import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/files.js" as Files
import "lib/folio.js" as Folio
import "lib/space.js" as Space

FocusScope {
    id: root
    objectName: "spacePane"

    // the window's places, for the names of the folders above
    property var roots: []
    property bool shown: false
    property bool expanded: false
    signal closeWanted()
    signal expandWanted()
    // a folder to open and a file to show in the list beside
    signal opened(string path)
    signal pointed(string path)
    signal trashWanted(var paths)
    signal exited()

    property string path: ""
    // what was measured, by folder; what is shown may be the parent's word for it
    property var _known: ({})
    property var told: null
    property string problem: ""
    readonly property bool counting: root.told === null && root.problem === "" || root.told !== null && root.told.early === true
    property int _asked: 0
    // what the whole disk says is in use
    property real _used: 0
    // the field under the pointer, on the map or in the list
    property string over: ""
    readonly property string title: _titled(root.path)
    readonly property real size: root.told ? root.told.size : 0

    function _titled(path) {
        const known = root.roots.find(place => place.path === path);
        return known ? known.title : Files.basename(path) || "/";
    }
    function _join(name) { return (root.path === "/" ? "" : root.path) + "/" + name; }

    // ── the folder ──
    function start(path) {
        root._known = {};
        root.path = path;
        root.told = null;
        tabs.currentIndex = 0;
        root._forget();
        root.load();
        arrive.restart();
    }
    function load() {
        if (!root.shown || root.path === "") return;
        const path = root.path;
        Backend.cancel(root._asked);
        root.problem = "";
        root._asked = Backend.space(path, told => {
            root._known[path] = told;
            if (path !== root.path) return;
            const first = root.told === null;
            root.told = told;
            if (first) arrive.restart();
            Backend.overview(path, got => { if (path === root.path) root._used = got ? got.total - got.free : 0; });
        }, message => {
            if (path !== root.path) return;
            // what was counted before is not there to be shown any more
            root.told = null;
            root.problem = message;
        });
    }
    function go(path) {
        if (path === root.path) return;
        const from = root.path, down = path.startsWith(from === "/" ? "/" : from + "/");
        const near = (down ? path.slice(from === "/" ? 1 : from.length + 1) : from.slice(path === "/" ? 1 : path.length + 1)).split("/")[0];
        const next = root._known[path] || (down ? Space.inside(root.told, near) : null);
        map.turn(down, near, next);
        root.path = path;
        root.told = next;
        root.over = "";
        root._forget();
        list.contentY = 0;
        arrive.restart();
        if (!next || next.early) root.load();
    }
    function up() { if (root.path !== "/") root.go(Files.dirname(root.path) || "/"); }
    // something was moved or taken away while it is looked at
    function refresh() {
        root._known = {};
        root._forget();
        root.load();
    }
    onShownChanged: if (!shown) { Backend.cancel(root._asked); root._forget(); }
    Component.onDestruction: { Backend.cancel(root._asked); Backend.cancel(root._looking); }

    // ── files that are the same ──
    property var copies: null
    property int _looking: 0
    property real part: 0
    function _forget() {
        if (root._looking) Backend.cancel(root._looking);
        root._looking = 0;
        root.copies = null;
        root.part = 0;
    }
    function look() {
        root._forget();
        root._looking = Backend.copies(root.path, found => { root._looking = 0; root.copies = found; arrive.restart(); },
            message => { root._looking = 0; root.problem = message; }, part => root.part = part);
    }

    readonly property var rows: {
        if (!root.told) return [];
        if (tabs.currentIndex === 1) return root.told.largest.map(file => ({ form: "file", file: file }));
        if (tabs.currentIndex === 2) {
            const out = [];
            for (const group of root.copies ? root.copies.groups : []) {
                out.push({ form: "copies", group: group });
                for (const file of group.files) out.push({ form: "file", file: file });
            }
            return out;
        }
        return root.told.parts.map(part => ({ form: "part", part: part }));
    }

    // Home's inks, so films have one colour in both places
    readonly property var inks: {
        const four = [Tone.accent].concat(Files.apart(Tone.accent, [Lithic.jade, Lithic.lapis, Lithic.amber, Lithic.jasper]));
        return { media: four[0], image: four[1], archive: four[2] || four[1], document: four[3] || four[1], other: Lithic.mix(Tone.pane, Lithic.fg, 0.52) };
    }
    readonly property var names: ({ media: I18n.tr("Films, music"), image: I18n.tr("Pictures"), archive: I18n.tr("Archives"), document: I18n.tr("Documents"), other: I18n.tr("Other") })

    property real came: 1
    NumberAnimation { id: arrive; target: root; property: "came"; from: 0; to: 1; duration: Lithic.duration(420) }

    function enter() {
        list.currentIndex = -1;
        root._step(1);
    }
    // by key; here and not in the row, which is gone once its folder is
    function _into(part, file) {
        if (file) return root.pointed(file.path);
        if (part) root.press(part.name, part.kind);
        else root.up();
        if (!part || part.kind === "dir") Qt.callLater(root.enter);
    }
    function _step(by) {
        let to = list.currentIndex + by;
        while (root.rows[to] && root.rows[to].form === "copies") to += by;
        if (!root.rows[to]) return;
        list.currentIndex = to;
        if (list.currentItem) list.currentItem.forceActiveFocus(Qt.TabFocusReason);
    }
    function _percent(size) {
        const share = root.size > 0 ? size / root.size * 100 : 0;
        return share >= 1 ? Math.round(share) + "%" : share > 0 ? "<1%" : "";
    }
    // left to itself, Qt writes a million as 1e+06
    function _whole(number) { return number.toLocaleString(Qt.locale(), "f", 0); }
    function _count(files) { return files === 1 ? I18n.tr("1 file") : I18n.tr("%1 files").arg(root._whole(files)); }

    DrawerHead {
        id: head
        width: parent.width
        glyph: "space"
        title: root.path === "" ? "" : I18n.tr("What fills %1").arg(root.title)
        caption: !root.told ? root.problem === "" ? I18n.tr("Adding up") : ""
            : Files.formatSize(root.told.size) + "  ·  " + root._count(root.told.files)
        expandable: true
        expanded: root.expanded
        onExpandWanted: root.expandWanted()
        onCloseWanted: root.closeWanted()
        PaneTool {
            objectName: "spaceOpen"
            glyph: "folder_open"
            accessibleName: I18n.tr("Open this folder")
            onClicked: root.opened(root.path)
        }
        PaneTool {
            objectName: "spaceAgain"
            glyph: "refresh"
            accessibleName: I18n.tr("Add up again")
            onClicked: root.refresh()
        }
    }

    WayDown {
        id: way
        anchors.top: head.bottom
        x: 10
        width: parent.width - 20
        height: steps.length > 1 ? 36 : 0
        steps: root.path === "" ? [] : Folio.above(root.path, root.roots).slice(-3).concat([{ path: root.path, title: root.title }])
        onWent: path => root.go(path)
    }

    // ── the map ──
    component Layer: Item {
        // not "layer": every Item has a property of that name
        id: chart
        property var told: null
        readonly property var cells: Space.plan(chart.told, width, height)
        // where it is while it turns into the other one: a rectangle of the map
        property rect place: Qt.rect(0, 0, width, height)
        width: map.width
        height: map.height
        visible: opacity > 0
        transform: [
            Scale { xScale: chart.width > 0 ? chart.place.width / chart.width : 1; yScale: chart.height > 0 ? chart.place.height / chart.height : 1 },
            Translate { x: chart.place.x; y: chart.place.y }
        ]
        Repeater {
            // counted, so the fields stay while the drawer gets another width
            model: chart.cells.length
            CutRect {
                id: cell
                required property int index
                readonly property var it: chart.cells[index] || ({ name: "", x: 0, y: 0, w: 0, h: 0, group: "other", top: true, index: 0 })
                readonly property color ink: root.inks[it.group]
                readonly property bool lit: it.top && root.over !== "" && root.over === it.name
                readonly property real risen: Math.max(0, Math.min(1, root.came * 2 - Math.min(it.index, 12) * 0.08))
                objectName: it.top ? "field-" + it.name : ""
                x: I18n.rtl ? chart.width - it.x - it.w : it.x
                y: it.y
                width: it.w
                height: it.h
                // a small field stays a field, and a round one leaves room for the name in its corner
                cut: Math.min(Lithic.partCorner("row", width, height), Math.min(width, height) * 0.2, it.top ? 13 : 10)
                fill: Lithic.mix(Tone.pane, ink, (it.open ? 0.13 : it.rest ? 0.2 : 0.36) + (lit ? 0.12 : 0))
                Behavior on fill { ColorAnimation { duration: Tone.quick } }
                strokeWidth: it.top ? 1.2 : 0
                strokeColor: Lithic.alpha(ink, lit ? 0.9 : it.open ? 0.35 : 0)
                opacity: map.turning ? 1 : risen
                scale: map.turning ? 1 : 0.94 + 0.06 * risen
                Label {
                    id: word
                    x: I18n.rtl ? parent.width - width - 8 : 8
                    y: cell.it.open ? 4 : 6
                    // they would be stretched
                    opacity: map.turning ? 0 : 1
                    Behavior on opacity { NumberAnimation { duration: Tone.quick } }
                    width: Math.max(0, parent.width - 14 - (much.beside ? much.width + 8 : 0))
                    visible: cell.width > 46 && cell.height > 24
                    horizontalAlignment: Text.AlignLeft
                    text: cell.it.rest ? I18n.tr("%1 more").arg(root._whole(cell.it.rest)) : cell.it.name
                    textFormat: Text.PlainText
                    typeRole: "caption"
                    font.pixelSize: cell.it.top ? 12 : 11
                    font.weight: cell.it.top ? Font.DemiBold : Font.Normal
                    ink: Lithic.fg
                    elide: Text.ElideRight
                }
                Label {
                    id: much
                    readonly property bool beside: visible && cell.it.open
                    x: beside && !I18n.rtl || !beside && I18n.rtl ? parent.width - width - 8 : 8
                    y: cell.it.open ? 5 : 22
                    opacity: word.opacity
                    visible: cell.it.top && cell.width > (cell.it.open ? 128 : 62) && (cell.it.open || cell.height > 44)
                    text: Files.formatSize(cell.it.size)
                    typeRole: "monoSm"
                    font.pixelSize: 11
                    numeric: true
                    ink: Lithic.fg2
                }
            }
        }
    }
    Item {
        id: map
        objectName: "spaceMap"
        anchors.top: way.bottom
        anchors.topMargin: way.visible ? 0 : 10
        x: I18n.rtl && root.expanded ? parent.width - width - 14 : 14
        width: root.expanded ? parent.width - 28 - side.width : parent.width - 28
        height: root.expanded ? parent.height - y - 46 : Math.max(150, Math.round((parent.height - y) * 0.46))
        clip: true

        property bool second: false
        readonly property Layer front: second ? b : a
        readonly property Layer behind: second ? a : b
        property bool turning: false
        // 0 is the folder above, 1 the one in it
        property real deep: 1
        property bool down: true
        property rect hole
        Layer { id: a }
        Layer { id: b; opacity: 0 }
        Binding { target: map.front; property: "told"; value: root.told; when: !map.held; restoreMode: Binding.RestoreNone }
        property bool held: false

        // The field that was pressed grows until it is the map, and going up the
        // map shrinks back into its field.
        function turn(down, name, next) {
            map.held = true;
            map.behind.told = next;
            map.second = !map.second;
            map.down = down;
            const above = down ? map.behind : map.front;
            const field = above.cells.find(cell => cell.top && cell.name === name);
            const x = !field ? 0 : I18n.rtl ? map.width - field.x - field.w : field.x;
            map.hole = field ? Qt.rect(x, field.y, field.w, field.h) : Qt.rect(map.width * 0.2, map.height * 0.2, map.width * 0.6, map.height * 0.6);
            map.held = false;
            map.turning = true;
            zoom.from = down ? 0 : 1;
            zoom.to = down ? 1 : 0;
            zoom.restart();
        }
        NumberAnimation { id: zoom; target: map; property: "deep"; duration: Lithic.duration(300); easing.type: Easing.InOutCubic; onStopped: map.settle() }
        onDeepChanged: if (turning) _lay()
        function _lay() {
            const t = map.deep, r = map.hole, w = map.width, h = map.height;
            const above = map.down ? map.behind : map.front, within = map.down ? map.front : map.behind;
            const sx = 1 + (w / Math.max(1, r.width) - 1) * t, sy = 1 + (h / Math.max(1, r.height) - 1) * t;
            above.place = Qt.rect(-r.x * sx * t, -r.y * sy * t, w * sx, h * sy);
            within.place = Qt.rect(r.x * (1 - t), r.y * (1 - t), r.width + (w - r.width) * t, r.height + (h - r.height) * t);
            above.opacity = 1 - t;
            within.opacity = t;
        }
        function settle() {
            map.turning = false;
            map.front.place = Qt.binding(() => Qt.rect(0, 0, map.width, map.height));
            map.front.opacity = 1;
            map.behind.opacity = 0;
        }

        // while it is added up: the outline of a map that is not there yet
        Repeater {
            model: root.told === null && root.problem === "" ? Space.squares([9, 6, 5, 3, 2, 2, 1], 0, 0, map.width + 3, map.height + 3) : []
            CutRect {
                id: ghost
                required property var modelData
                required property int index
                x: modelData.x
                y: modelData.y
                width: Math.max(1, modelData.w - 3)
                height: Math.max(1, modelData.h - 3)
                part: "row"
                fill: Tone.raised
                opacity: 0.35
                SequentialAnimation on opacity {
                    running: root.shown && Lithic.duration(100) > 0
                    loops: Animation.Infinite
                    PauseAnimation { duration: ghost.index * 90 }
                    NumberAnimation { to: 0.9; duration: 520; easing.type: Easing.InOutSine }
                    NumberAnimation { to: 0.35; duration: 520; easing.type: Easing.InOutSine }
                    PauseAnimation { duration: 700 - ghost.index * 90 }
                }
            }
        }

        MouseArea {
            anchors.fill: parent
            hoverEnabled: true
            enabled: !map.turning
            property var at: null
            cursorShape: at && !at.rest ? Qt.PointingHandCursor : Qt.ArrowCursor
            function find(x, y) { return Space.at(map.front.cells, I18n.rtl ? width - x : x, y); }
            onPositionChanged: event => { at = find(event.x, event.y); root.over = at ? at.name : ""; }
            onExited: { at = null; root.over = ""; }
            onClicked: event => {
                const field = find(event.x, event.y);
                if (field && !field.rest) root.press(field.name, field.kind);
            }
        }
        Label {
            anchors.centerIn: parent
            width: parent.width - 60
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.Wrap
            elide: Text.ElideNone
            inkRole: "fg2"
            text: root.problem !== "" ? I18n.tr(root.problem) : root.told && !root.counting && root.told.size === 0 ? I18n.tr("Nothing in here takes any room") : ""
        }
    }
    function press(name, kind) {
        if (kind === "dir") root.go(root._join(name));
        else root.pointed(root._join(name));
    }

    // ── what the colours mean, or what the pointer is on ──
    Item {
        id: key
        x: map.x
        anchors.top: map.bottom
        width: map.width
        height: 32
        clip: true
        readonly property var on: root.over !== "" && root.told ? root.told.parts.find(part => part.name === root.over) || null : null
        Row {
            anchors.verticalCenter: parent.verticalCenter
            width: parent.width
            spacing: 13
            opacity: key.on ? 0 : 1
            Behavior on opacity { NumberAnimation { duration: Tone.quick } }
            Repeater {
                model: Space.groups.filter(group => map.front.cells.some(cell => cell.group === group))
                Row {
                    required property string modelData
                    spacing: 6
                    CutRect { anchors.verticalCenter: parent.verticalCenter; width: 9; height: 9; cut: 2.5; fill: root.inks[parent.modelData] }
                    Label { text: root.names[parent.modelData]; typeRole: "caption"; inkRole: "fg2" }
                }
            }
        }
        Label {
            objectName: "spaceSays"
            anchors.verticalCenter: parent.verticalCenter
            width: parent.width
            horizontalAlignment: Text.AlignLeft
            text: !key.on ? "" : key.on.name + "  ·  " + Files.formatSize(key.on.size) + "  ·  " + root._percent(key.on.size) + (key.on.kind === "dir" ? "  ·  " + root._count(key.on.files) : "")
            textFormat: Text.PlainText
            typeRole: "caption"
            inkRole: "fg"
            elide: Text.ElideMiddle
        }
    }

    // ── the lists ──
    Item {
        id: side
        width: root.expanded ? Math.min(400, Math.round(root.width * 0.36)) : root.width
        x: root.expanded && !I18n.rtl ? root.width - width : 0
        y: root.expanded ? map.y - 6 : key.y + key.height
        height: root.height - y
        Rectangle { visible: !root.expanded; x: 12; width: parent.width - 24; height: 1; color: Tone.line }

        Segmented {
            id: tabs
            objectName: "spaceTabs"
            x: 14
            y: root.expanded ? 6 : 10
            width: parent.width - 28
            model: [I18n.tr("In here"), I18n.tr("Largest"), I18n.tr("Copies")]
            accessibleName: I18n.tr("Show")
            onActivated: { list.contentY = 0; arrive.restart(); }
        }
        Item {
            id: rail
            z: 1
            anchors.right: parent.right
            anchors.top: list.top
            anchors.bottom: list.bottom
            width: 14
            visible: list.contentHeight > list.height
        }
        ListView {
            id: list
            objectName: "spaceList"
            anchors.top: tabs.bottom
            anchors.topMargin: 6
            anchors.bottom: parent.bottom
            width: parent.width
            clip: true
            model: root.rows
            currentIndex: -1
            boundsBehavior: Flickable.StopAtBounds
            reuseItems: true
            bottomMargin: 8
            PadScroll {}
            T.ScrollBar.vertical: FileScrollBar { parent: rail; view: list }
            delegate: T.AbstractButton {
                id: row
                required property var modelData
                required property int index
                readonly property var part: modelData.part || null
                readonly property var file: modelData.file || null
                readonly property var group: modelData.group || null
                readonly property string within: file ? file.path.slice(root.path === "/" ? 1 : root.path.length + 1).split("/")[0] : ""
                readonly property bool lit: hovered || part !== null && root.over === part.name
                readonly property real risen: index > 14 ? 1 : Math.max(0, Math.min(1, root.came * 2.2 - index * 0.08))
                objectName: "space-" + (part ? part.name : file ? file.name : "")
                width: list.width
                height: part ? 40 : 46
                opacity: risen
                transform: Translate { y: (1 - row.risen) * 10 }
                hoverEnabled: true
                focusPolicy: group ? Qt.NoFocus : Qt.TabFocus
                Accessible.name: part ? part.name : file ? file.name : ""
                onHoveredChanged: {
                    const name = part ? part.name : row.within;
                    if (hovered) root.over = name;
                    else if (root.over === name) root.over = "";
                }
                onClicked: if (part) root.press(part.name, part.kind); else if (file) root.pointed(file.path)
                onActiveFocusChanged: if (activeFocus) { list.currentIndex = index; root.over = part ? part.name : row.within; }
                Keys.onUpPressed: root._step(-1)
                Keys.onDownPressed: root._step(1)
                Keys.onReturnPressed: root._into(part, file)
                Keys.onDeletePressed: root.trashWanted([file ? file.path : root._join(part.name)])
                Keys.onEscapePressed: root.exited()
                Keys.onPressed: event => {
                    if (event.key !== Qt.Key_Backspace) return;
                    event.accepted = true;
                    root._into(null, null);
                }
                background: Item {
                    CutRect {
                        id: plate
                        anchors.fill: parent
                        anchors.leftMargin: 7
                        anchors.rightMargin: 7
                        anchors.topMargin: 1
                        anchors.bottomMargin: 1
                        part: "row"
                        fill: row.lit && !row.group ? Tone.warmed : "transparent"
                        Behavior on fill { ColorAnimation { duration: Tone.quick } }
                    }
                    FocusRing { anchors.fill: plate; anchors.margins: -outset; keyboardFocusVisible: row.visualFocus; part: "row" }
                }
                contentItem: Item {
                    // a thing in this folder, with its share as a line
                    Glyph {
                        id: sign
                        visible: row.part !== null
                        anchors.left: parent.left
                        anchors.leftMargin: 18
                        y: 8
                        name: !row.part || row.part.kind === "dir" ? "folder" : Files.glyphFor(row.part.kind)
                        size: 17
                        ink: row.part ? root.inks[Space.groupOf(row.part)] : "transparent"
                    }
                    Rectangle {
                        visible: row.part !== null
                        x: I18n.rtl ? parent.width - width - 47 : 47
                        y: 32
                        width: row.part && root.size > 0 ? Math.max(2, (parent.width - 47 - 20) * row.part.size / root.size * row.risen) : 0
                        height: 2
                        radius: 1
                        color: row.part ? Lithic.alpha(root.inks[Space.groupOf(row.part)], row.lit ? 1 : 0.7) : "transparent"
                    }
                    // a file, wherever it lies
                    FilePreview {
                        id: art
                        visible: row.file !== null
                        anchors.left: parent.left
                        anchors.leftMargin: 16
                        anchors.verticalCenter: parent.verticalCenter
                        modelData: row.file
                        iconName: row.file ? Files.iconName(row.file) : ""
                        imageSize: 30
                        nearViewport: root.shown && row.file !== null
                    }
                    Column {
                        anchors.left: parent.left
                        anchors.leftMargin: row.part ? 47 : row.file ? 58 : 18
                        anchors.right: facts.left
                        anchors.rightMargin: 10
                        y: row.part ? 7 : (parent.height - height) / 2
                        Label {
                            width: parent.width
                            horizontalAlignment: Text.AlignLeft
                            text: row.part ? row.part.name : row.file ? row.file.name
                                : row.group ? row.group.files.length === 2 ? I18n.tr("Twice %1").arg(Files.formatSize(row.group.size)) : I18n.tr("%1 times %2").arg(row.group.files.length).arg(Files.formatSize(row.group.size)) : ""
                            textFormat: Text.PlainText
                            typeRole: "detail"
                            font.pixelSize: 13
                            font.weight: row.group ? Font.DemiBold : Font.Normal
                            elide: Text.ElideMiddle
                            Label {
                                objectName: "spacePurpose"
                                readonly property real start: parent.implicitWidth + 10
                                readonly property string purpose: row.part ? Space.purpose(root.path, row.part.name) : ""
                                visible: purpose !== "" && start + 50 < parent.width
                                x: I18n.rtl ? 0 : start
                                width: parent.width - start
                                anchors.baseline: parent.baseline
                                horizontalAlignment: Text.AlignLeft
                                text: visible ? I18n.tr(purpose) : ""
                                typeRole: "caption"
                                inkRole: "fg3"
                            }
                        }
                        Label {
                            width: parent.width
                            visible: row.file !== null
                            horizontalAlignment: Text.AlignLeft
                            // from here on, so what tells copies apart is seen
                            text: !row.file ? "" : Files.dirname(row.file.path).slice(root.path === "/" ? 1 : root.path.length + 1).split("/").join(" › ") || root.title
                            textFormat: Text.PlainText
                            typeRole: "caption"
                            inkRole: "fg3"
                            elide: Text.ElideMiddle
                        }
                    }
                    Row {
                        id: facts
                        anchors.right: parent.right
                        anchors.rightMargin: 20
                        y: row.part ? 6 : 0
                        height: row.part ? 20 : parent.height
                        spacing: 10
                        Label {
                            anchors.verticalCenter: parent.verticalCenter
                            visible: row.part !== null
                            text: row.part ? root._percent(row.part.size) : ""
                            typeRole: "monoSm"; font.pixelSize: 11; inkRole: "fg3"; numeric: true
                        }
                        Label {
                            anchors.verticalCenter: parent.verticalCenter
                            visible: row.group === null && !bin.visible
                            text: Files.formatSize(row.part ? row.part.size : row.file ? row.file.size : 0)
                            typeRole: "monoSm"; font.pixelSize: 11; inkRole: "fg2"; numeric: true
                        }
                        PaneTool {
                            id: bin
                            objectName: "spaceTrash"
                            anchors.verticalCenter: parent.verticalCenter
                            width: 28
                            height: 28
                            visible: row.file !== null && (row.hovered || row.visualFocus || activeFocus)
                            glyph: "delete"
                            accessibleName: I18n.tr("Move to Trash")
                            onClicked: root.trashWanted([row.file.path])
                        }
                        PaneButton {
                            objectName: "keepOne"
                            anchors.verticalCenter: parent.verticalCenter
                            visible: row.group !== null
                            tall: 28
                            text: I18n.tr("Keep the oldest")
                            onClicked: root.trashWanted(row.group.files.slice(1).map(file => file.path))
                        }
                    }
                }
            }
            footer: Item {
                width: list.width
                height: notes.text === "" ? 0 : notes.implicitHeight + 18
                Label {
                    id: notes
                    x: 20
                    y: 9
                    width: parent.width - 40
                    horizontalAlignment: Text.AlignLeft
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                    typeRole: "caption"
                    inkRole: "fg3"
                    text: {
                        const told = root.told, said = [];
                        if (!told || tabs.currentIndex !== 0) return "";
                        if (told.count > told.parts.length && !told.early) said.push(I18n.tr("%1 smaller things are not listed.").arg(root._whole(told.count - told.parts.length)));
                        if (told.unread) said.push(told.unread === 1 ? I18n.tr("1 folder could not be read.") : I18n.tr("%1 folders could not be read.").arg(told.unread));
                        if (told.apart) said.push(told.apart === 1 ? I18n.tr("1 other disk in here is not counted.") : I18n.tr("%1 other disks in here are not counted.").arg(told.apart));
                        if (root._used > 0 && told.size > root._used * 1.02) said.push(I18n.tr("This disk packs files and shares what is the same, so they take %1 in all.").arg(Files.formatSize(root._used)));
                        return said.join(" ");
                    }
                }
            }
        }

        // ── files that are there twice ──
        Column {
            anchors.centerIn: list
            width: list.width - 60
            spacing: 14
            visible: tabs.currentIndex === 2 && root.rows.length === 0 && root.told !== null
            Label {
                width: parent.width
                horizontalAlignment: Text.AlignHCenter
                wrapMode: Text.Wrap
                elide: Text.ElideNone
                typeRole: "caption"
                inkRole: "fg2"
                text: root._looking ? I18n.tr("Comparing them, byte for byte") : root.copies ? I18n.tr("No large file is here twice")
                    : I18n.tr("Finds files of 1 MB and more with the same content, whatever they are called. Hidden folders are left out.")
            }
            Item {
                anchors.horizontalCenter: parent.horizontalCenter
                visible: root._looking !== 0
                width: Math.min(220, parent.width)
                height: 4
                Rectangle { anchors.fill: parent; radius: 2; color: Tone.raised }
                Rectangle {
                    x: I18n.rtl ? parent.width - width : 0
                    height: 4
                    radius: 2
                    color: Tone.accent
                    width: Math.max(4, parent.width * root.part)
                    Behavior on width { NumberAnimation { duration: Tone.move } }
                }
            }
            PaneButton {
                objectName: "lookForCopies"
                anchors.horizontalCenter: parent.horizontalCenter
                main: root._looking === 0
                visible: root.copies === null
                text: root._looking ? I18n.tr("Stop") : I18n.tr("Look for them")
                onClicked: root._looking ? root._forget() : root.look()
            }
        }
    }
}
