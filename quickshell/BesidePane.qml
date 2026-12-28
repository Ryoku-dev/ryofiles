// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A second folder beside the open one. It has its own way, its own files and
// its own choice; the foot puts what is chosen on one side into the other.
import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/beside.js" as Beside
import "lib/details.js" as Details
import "lib/files.js" as Files
import "lib/folio.js" as Folio
import "lib/search.js" as FileSearch
import "lib/selection.js" as Selection

FocusScope {
    id: root
    objectName: "besidePane"

    required property FileDrag transfer
    property bool shown: false
    // the keyboard was here last, so keys and menus are meant for this side
    property bool leads: false
    property bool showHidden: false
    property var cut: new Set()
    property real windowWidth: 0
    // where a chain of folders can begin: { path, title }
    property var roots: []
    // the open folder, its files and what is chosen there
    property string other: ""
    property var others: []
    property var otherChosen: []
    property bool otherTakes: true
    signal closeWanted()
    signal swapWanted()
    signal opened(string path)
    signal contextRequested(string path, var source, real x, real y)
    signal across(string command, var paths, string target)
    signal missingWanted(var paths)
    signal unavailable(string message)

    property string path: ""
    property var files: []
    property string problem: ""
    property bool read: false
    // what to choose once the folder was read
    property var arrival: ""
    property var chosen: []
    property string _anchor: ""
    property string _cursor: ""
    readonly property var kept: FileSearch.matches(root.files, "", root.showHidden)
    readonly property var rows: facts.ordered
    readonly property string title: _titled(root.path)
    readonly property bool same: root.path === root.other

    function _titled(path) {
        const known = root.roots.find(place => place.path === path);
        return known ? known.title : Files.basename(path) || "/";
    }
    function find(path) { return root.rows.find(entry => entry.path === path) || null; }

    // ── the folder ──
    function go(path) {
        if (path === root.path) return root.load();
        root.files = [];
        root.chosen = [];
        root._anchor = root._cursor = root.problem = "";
        root.arrival = "";
        root.read = false;
        board.contentY = 0;
        root.path = path;
        root.load();
    }
    function up() {
        const here = root.path;
        if (here === "/") return;
        root.go(Files.dirname(here) || "/");
        root.arrival = here;
    }
    // From below, the one that leads back here is chosen.
    function _climb(path) {
        const here = root.path, base = path === "/" ? "" : path;
        root.go(path);
        root.arrival = base + "/" + here.slice(base.length + 1).split("/")[0];
    }
    property int _turn: 0
    function load() {
        if (!root.shown || root.path === "") return;
        const turn = ++root._turn;
        Backend.listDir(root.path, (path, entries, stamp) => {
            if (turn !== root._turn) return;
            root.path = path;
            root.problem = "";
            root._stamp = stamp;
            root.read = true;
            root.files = Files.decorate(entries);
            const wanted = {};
            [].concat(root.arrival || []).forEach(path => wanted[path] = true);
            root.arrival = "";
            const found = root.rows.filter(entry => wanted[entry.path]).map(entry => entry.path);
            if (!found.length) return;
            root._anchor = root._cursor = found[0];
            // files that wait on the other side stay what is carried
            if (!root.otherChosen.length) root.chosen = found;
            Qt.callLater(() => root._reveal(found[0]));
        }, message => {
            if (turn !== root._turn) return;
            root.files = [];
            root.read = true;
            root.problem = message;
        }, facts.sortKey === "modified");
    }
    onShownChanged: if (shown) root.load()
    onRowsChanged: {
        const paths = root.rows.map(entry => entry.path), left = Selection.visibleOnly(root.chosen, paths);
        if (left.length !== root.chosen.length) root.chosen = left;
    }

    readonly property string _watched: root.shown && root.read ? root.path : ""
    property string _stamp: "" // of the listing that is shown
    on_WatchedChanged: Backend.watchBeside(root._watched, root._stamp)
    Connections {
        target: Backend
        enabled: root.shown
        function onStarted() { Backend.watchBeside(root._watched, root._stamp); }
        function onDirChanged(path, names) {
            if (path !== root.path) return;
            for (const name of names || []) Backend.noteWritten((path === "/" ? "" : path) + "/" + name);
            // not longer than a second, or a running copy would hold it back
            if (!later.running) later.since = Date.now();
            if (Date.now() - later.since < 1000) later.restart();
        }
    }
    Timer {
        id: later
        property real since: 0
        interval: 150
        onTriggered: root.transfer.active ? restart() : root.load()
    }

    // ── what is chosen ──
    function pick(path, modifiers) {
        const shift = !!(modifiers & Qt.ShiftModifier);
        root.chosen = Selection.pick(root.chosen, path, !!(modifiers & Qt.ControlModifier), shift, root.rows.map(entry => entry.path), root._anchor);
        if (!shift || !root._anchor) root._anchor = path;
        root._cursor = path;
        root.forceActiveFocus();
    }
    function chooseAll() { root.chosen = Selection.all(root.rows.map(entry => entry.path)); }
    function _reveal(path) { board.positionViewAtIndex(board.indexOf(path), GridView.Contain); }
    function step(move, extend) {
        const next = board.step(root.rows.findIndex(entry => entry.path === root._cursor), move);
        if (next < 0) return;
        root.pick(root.rows[next].path, extend ? Qt.ShiftModifier : Qt.NoModifier);
        root._reveal(root._cursor);
    }
    // the first name that begins with it, true if there is one
    function type(text) {
        const at = Selection.typed(root.rows.map(entry => entry.name), text, root.rows.findIndex(entry => entry.path === root._cursor));
        if (at < 0) return false;
        root.pick(root.rows[at].path, Qt.NoModifier);
        root._reveal(root._cursor);
        return true;
    }
    function open(path) {
        const entry = root.find(path);
        if (!entry) return;
        if (entry.kind === "dir" || entry.linkKind === "dir") root.go(path);
        else root.opened(path);
    }
    function dragged(path) {
        if (!root.chosen.includes(path)) root.pick(path, Qt.NoModifier);
        return root.chosen;
    }
    function tileOf(path) { return board.itemAtIndex(board.indexOf(path)); }

    // ── from one side to the other ──
    // What is chosen here goes out when this side leads, or the other has nothing.
    readonly property bool out: chosen.length > 0 && (leads || otherChosen.length === 0)
    readonly property var carried: out ? chosen : otherChosen
    readonly property string towards: out ? other : path
    readonly property bool canPut: carried.length > 0 && !same && problem === "" && (!out || otherTakes)
    // files the backend is still at work on are not sent twice
    function _put(command) {
        const paths = root.carried, target = root.towards;
        root.chosen = [];
        root.across(command, paths, target);
    }

    // ── what differs ──
    property bool comparing: false
    property var verdict: null
    // the last word stands until the new one is known
    Binding on verdict {
        when: !root.comparing || !twins.sorting
        restoreMode: Binding.RestoreNone
        value: !root.comparing || !root.shown || root.same || !root.read ? null : Beside.compare(root.kept, root.others, path => twins.lookup(path), root._alike)
    }
    // what size and time leave open is read, and nothing is called missing before
    property var _alike: []
    property int _reading: 0
    readonly property var _unsure: !root.comparing || !root.shown || root.same || !root.read || twins.sorting ? [] : Beside.unsure(root.kept, root.others, path => twins.lookup(path))
    on_UnsureChanged: {
        Backend.cancel(root._reading);
        root._reading = 0;
        if (!root._unsure.length) { if (!twins.sorting) root._alike = []; return; }
        root._reading = Backend.alike(root._unsure, result => { root._reading = 0; root._alike = result.groups; }, () => root._reading = 0);
    }
    Component.onDestruction: Backend.cancel(root._reading)
    readonly property string judged: !verdict ? ""
        : [[verdict.onlyHere.length, I18n.tr("%1 only here")], [verdict.onlyThere.length, I18n.tr("%1 only there")],
            [verdict.differ, verdict.differ === 1 ? I18n.tr("%1 differs") : I18n.tr("%1 differ")], [verdict.renamed, I18n.tr("%1 under another name")]]
            .filter(part => part[0]).map(part => part[1].arg(part[0])).join(", ") || I18n.tr("Both have the same files")
    // it asks for the facts of every file it is given, whatever is on screen
    DetailsModel {
        id: twins
        entries: root.comparing && root.shown && !root.same ? Beside.asked(root.kept, root.others) : []
        sortKey: "modified"
        ascending: true
        firstRow: 0
        visibleRows: 0
        showMetadata: false
    }

    DetailsModel {
        id: facts
        entries: root.kept
        ascending: Config.sortAscending
        firstRow: board.firstIndex
        visibleRows: Math.max(0, board.lastIndex - board.firstIndex + 1)
        showMetadata: board.layout === Config.listLayout
        onUnavailable: message => root.unavailable(message)
    }

    DrawerHead {
        id: head
        width: parent.width
        glyph: "beside"
        title: root.title
        caption: !root.read || root.problem !== "" ? "" : root.chosen.length > 1 ? I18n.tr("%1 selected").arg(root.chosen.length)
            : root.rows.length === 1 ? I18n.tr("1 item") : I18n.tr("%1 items").arg(root.rows.length)
        onCloseWanted: root.closeWanted()
        PaneTool {
            objectName: "besideCompare"
            enabled: !root.same
            kind: root.comparing && enabled ? "tonal" : "quiet"
            glyph: "compare"
            accessibleName: root.comparing ? I18n.tr("Stop comparing") : I18n.tr("Compare the two folders")
            onClicked: root.comparing = !root.comparing
        }
        PaneTool {
            objectName: "besideSwap"
            enabled: !root.same && root.otherTakes
            glyph: "swap_horiz"
            accessibleName: I18n.tr("Swap the two folders")
            onClicked: root.swapWanted()
        }
    }
    WayDown {
        id: way
        objectName: "besideWay"
        anchors.top: head.bottom
        x: 10
        width: parent.width - 20
        height: steps.length > 1 ? 36 : 0
        transfer: root.transfer
        steps: Folio.above(root.path, root.roots).slice(-3).concat([{ path: root.path, title: root.title }])
        onWent: path => root._climb(path)
    }

    // ── what the two have in common, while they are compared ──
    Item {
        id: words
        anchors.top: way.bottom
        width: parent.width
        height: root.verdict ? 40 : 0
        visible: height > 0
        clip: true
        Behavior on height { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutCubic } }
        readonly property var lacking: !root.verdict ? [] : root.verdict.onlyThere.length ? root.verdict.onlyThere : root.verdict.onlyHere
        Label {
            objectName: "besideJudged"
            anchors.left: parent.left
            anchors.leftMargin: 17
            anchors.right: lack.visible ? lack.left : parent.right
            anchors.rightMargin: 12
            anchors.verticalCenter: parent.verticalCenter
            horizontalAlignment: Text.AlignLeft
            text: root._reading ? I18n.tr("Reading files that look alike") : root.judged
            typeRole: "caption"
            inkRole: "fg2"
            wrapMode: Text.Wrap
            maximumLineCount: 2
            elide: Text.ElideRight
        }
        PaneButton {
            id: lack
            objectName: "besideMissing"
            anchors.right: parent.right
            anchors.rightMargin: 14
            anchors.verticalCenter: parent.verticalCenter
            tall: 28
            visible: words.lacking.length > 0 && !root._reading
            text: I18n.tr("Choose the missing")
            onClicked: {
                if (root.verdict.onlyThere.length) root.missingWanted(root.verdict.onlyThere);
                else root.chosen = root.verdict.onlyHere;
            }
        }
    }

    Item {
        id: sheet
        anchors.top: words.bottom
        anchors.bottom: foot.top
        width: parent.width
        clip: true
        MouseArea {
            anchors.fill: parent
            acceptedButtons: Qt.RightButton
            onClicked: mouse => root.contextRequested("", this, mouse.x, mouse.y)
        }
        FileDropArea {
            id: drop
            anchors.fill: parent
            transfer: root.transfer
            folder: root.path
            bare: true
        }
        Item {
            id: rail
            anchors.right: parent.right
            width: 14
            height: parent.height
            visible: board.contentHeight > board.height + 1
            z: 2
        }
        Board {
            id: board
            objectName: "besideBoard"
            anchors.fill: parent
            transfer: root.transfer
            live: root.shown
            entries: root.rows
            marked: box.dragging ? box.preview : Selection.among(root.chosen)
            cut: root.verdict ? Selection.among(root.verdict.same) : root.cut
            signs: root.verdict ? root.verdict.here : ({})
            // a drawer has no room for the table
            layout: Config.currentLayout === Config.tilesLayout ? Config.tilesLayout : Config.listLayout
            facts: facts
            newFacts: facts.revision
            windowWidth: root.windowWidth
            footRoom: 8
            T.ScrollBar.vertical: FileScrollBar { parent: rail; view: board }
            onOpened: path => root.open(path)
            onPicked: (path, modifiers) => root.pick(path, modifiers)
            onContextRequested: (path, source, x, y) => root.contextRequested(path, source, x, y)
        }
        SelectionBox {
            id: box
            width: parent.width - (rail.visible ? 16 : 0)
            x: I18n.rtl && rail.visible ? 16 : 0
            height: parent.height
            view: board
            entries: root.rows
            selectedPaths: root.chosen
            onFinished: paths => {
                root.chosen = paths;
                root._anchor = root._cursor = paths.length ? paths[0] : "";
                root.forceActiveFocus();
            }
        }
        Label {
            anchors.centerIn: parent
            width: parent.width - 60
            visible: root.problem !== "" || root.read && !root.rows.length
            horizontalAlignment: Text.AlignHCenter
            text: root.problem !== "" ? I18n.tr(root.problem) : I18n.tr("Nothing in here yet")
            inkRole: root.problem !== "" ? "jasper" : "fg3"
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
        CutRect {
            anchors.fill: parent
            anchors.margins: 5
            part: "pane"
            fill: Tone.hoverWash
            strokeWidth: 1.5
            strokeColor: Tone.accent
            visible: opacity > 0
            opacity: drop.containsDrag ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: Tone.quick } }
        }
    }

    Item {
        id: foot
        anchors.bottom: parent.bottom
        width: parent.width
        height: 58
        Rectangle { x: 12; width: parent.width - 24; height: 1; color: Tone.line }
        Row {
            id: buttons
            x: I18n.rtl ? parent.width - width - 14 : 14
            anchors.verticalCenter: parent.verticalCenter
            spacing: 8
            // the one that takes nothing away comes first
            PaneButton {
                objectName: "besideCopy"
                main: true
                enabled: root.canPut
                opacity: enabled ? 1 : 0.5
                text: I18n.tr("Copy")
                onClicked: root._put("copy")
            }
            PaneButton {
                objectName: "besideMove"
                enabled: root.canPut
                opacity: enabled ? 1 : 0.5
                text: I18n.tr("Move")
                onClicked: root._put("move")
            }
        }
        Glyph {
            id: arrow
            visible: root.canPut
            x: I18n.rtl ? buttons.x - width - 14 : buttons.x + buttons.width + 14
            anchors.verticalCenter: parent.verticalCenter
            // it points to the side they go to, and turns with it
            name: "arrow_forward"
            size: 18
            ink: Tone.accent
            rotation: root.out === I18n.rtl ? 0 : 180
            Behavior on rotation { NumberAnimation { duration: Tone.move; easing.type: Easing.OutBack } }
        }
        Column {
            readonly property real start: arrow.visible ? 42 : 14
            anchors.verticalCenter: parent.verticalCenter
            x: I18n.rtl ? 16 : buttons.x + buttons.width + start
            width: parent.width - buttons.width - 14 - start - 16
            Label {
                objectName: "besideSays"
                width: parent.width
                horizontalAlignment: Text.AlignLeft
                text: root.canPut ? root._titled(root.towards)
                    : root.same ? I18n.tr("Both sides show the same folder")
                    : I18n.tr("Choose files on either side")
                textFormat: Text.PlainText
                typeRole: root.canPut ? "detail" : "caption"
                font.weight: root.canPut ? Font.DemiBold : Font.Normal
                inkRole: root.canPut ? "fg" : "fg3"
                wrapMode: root.canPut ? Text.NoWrap : Text.Wrap
                maximumLineCount: 2
                elide: root.canPut ? Text.ElideMiddle : Text.ElideRight
            }
            Label {
                width: parent.width
                visible: root.canPut
                horizontalAlignment: Text.AlignLeft
                text: root.carried.length === 1 ? Files.basename(root.carried[0]) : I18n.tr("%1 items").arg(root.carried.length)
                textFormat: Text.PlainText
                typeRole: "caption"
                inkRole: "fg3"
                elide: Text.ElideMiddle
            }
        }
    }
}
