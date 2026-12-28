// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The fixed header and the list share the width left by the column chooser.
pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/details.js" as Details

Item {
    id: details
    required property FileDrag transfer
    required property Item scrollTrack
    required property var entries
    // the entries come in their order by name
    property bool named: false
    property var ahead: ({})
    required property var highlighted
    required property var cutPaths
    property var signs: ({})
    required property bool ascending
    // another view may need its own order, and the facts of the files it shows
    property string order: Config.sortKey
    property bool factsWanted: false
    property int factsFrom: 0
    property int factsCount: 0
    readonly property int newFacts: metadata.revision
    function lookup(path) { return metadata.stats[path]; }
    // Another folder: what fits in 7 ms is drawn with it, the other rows a few in each
    // frame after. All of them are there at once for the pointer and the keys.
    property int room: 7
    property bool filling: false
    property var _waiting: []
    property real _began: 0
    // how long the rows of one turn may take, in ms
    property int _turn: 4
    function land(turn = 4) {
        details._turn = turn;
        details._waiting = [];
        details._began = 0;
        details.filling = true;
        filler.restart();
    }
    function enter(row) {
        const now = Date.now();
        if (!details._began) details._began = now;
        // a very big folder stands far longer than that for itself, so more rows come with it
        if (details.filling && now - details._began >= details.room * (details.entries.length > 5000 ? 3 : 1)) details._waiting.push(row);
        else row.drawn = true;
    }
    function leave(row) { if (details._waiting.length) details._waiting = details._waiting.filter(one => one !== row); }
    Timer {
        id: filler
        objectName: "rowFiller"
        interval: 6
        repeat: true
        onTriggered: {
            const began = Date.now();
            while (details._waiting.length) {
                if (Date.now() - began > details._turn) return;
                details._waiting.shift().drawn = true;
            }
            details.filling = false;
            filler.stop();
        }
    }

    function dateOf(entry) { return metadata.dateOf(entry); }
    property real footRoom: 0
    signal reverseOrder()
    signal picked(string path, int modifiers)
    signal opened(string path)
    signal contextRequested(string path, var source, real x, real y)
    signal clearSelection()
    signal unavailable(string message)

    readonly property alias rows: list
    readonly property var ordered: metadata.ordered
    readonly property string sortKey: metadata.sortKey
    readonly property bool sorting: metadata.sorting
    readonly property bool columnsOpen: chooser.visible
    readonly property int inset: Tone.treeInset + LithicTokens.space.s2
    // One size ladder drives all three views. Details reads its own rung so
    // the preview, row and type grow with the same step as List and Grid.
    readonly property var metrics: Config.detailMetrics
    readonly property int iconSize: metrics.iconSize
    readonly property int rowHeight: metrics.rowHeight
    readonly property int firstRow: Math.max(0, Math.floor((list.contentY - list.originY) / rowHeight))
    readonly property var titles: ({
        name: I18n.tr("Name"), type: I18n.tr("Type"), size: I18n.tr("Size"),
        modified: I18n.tr("Modified"), owner: I18n.tr("Owner"), permissions: I18n.tr("Permissions")
    })
    readonly property var chosenKeys: Details.columns(Config.layout.detailColumns)
    // held while a divider is moved: a column that comes or goes takes the grip out of the hand
    property var heldKeys: null
    readonly property var columnKeys: heldKeys || Details.fitting(chosenKeys, Details.readWidths(Config.layout.detailWidths), availableWidth, iconSize, dateWidth)
    readonly property int availableWidth: Math.max(0, Math.floor(width - chooseButton.width))
    property var draftWidths: null
    readonly property var sizes: Details.layout(columnKeys,
        draftWidths || Details.readWidths(Config.layout.detailWidths), availableWidth, iconSize, dateWidth)
    readonly property int dateWidth: inset + dates.room + LithicTokens.space.s2
    DateRoom {
        id: dates
        typeRole: "detail"
        font.pixelSize: details.metrics.detailSize
        words: Array.from("0123456789", digit => "0000-00-00 ".replace(/0/g, digit))
    }

    function reveal(index) {
        list.positionViewAtIndex(index, ListView.Beginning);
    }

    function sortBy(key) {
        if (metadata.sortKey === key || !ascending) reverseOrder();
        Config.layout.sortKey = key;
    }

    function chooseColumns() {
        chooser.open();
    }

    function closeColumns() {
        chooser.close();
    }

    function toggleColumn(key) {
        if (!key) {
            Config.layout.detailWidths = "{}";
            Config.layout.detailColumns = Details.defaults.join(",");
        } else {
            const keys = chosenKeys.includes(key) ? chosenKeys.filter(k => k !== key)
                                                 : chosenKeys.concat(key);
            Config.layout.detailColumns = keys.join(",");
        }
        if (!chosenKeys.includes(metadata.sortKey)) Config.layout.sortKey = "name";
    }

    DetailsModel {
        id: metadata
        entries: details.entries
        named: details.named
        ahead: details.ahead
        sortKey: details.order
        firstRow: details.factsWanted ? details.factsFrom : details.firstRow
        visibleRows: details.factsWanted ? details.factsCount : Math.max(0, Math.ceil(list.height / details.rowHeight))
        ascending: details.ascending
        showMetadata: details.factsWanted || details.visible && details.columnKeys.some(key => Details.needsStat(key))
        onUnavailable: message => details.unavailable(message)
    }

    MouseArea {
        anchors.fill: parent
        acceptedButtons: Qt.RightButton
        onClicked: mouse => {
            if (mouse.y < columnHeader.height) {
                details.chooseColumns();
                return;
            }
            details.clearSelection();
            details.contextRequested("", this, mouse.x, mouse.y);
        }
    }

    DetailsHeader {
        id: columnHeader
        table: details
        anchors.left: parent.left
        width: details.availableWidth
        height: chooseButton.height
    }
    ListView {
        id: list
        anchors.top: columnHeader.bottom
        anchors.bottom: parent.bottom
        width: parent.width
        clip: true
        boundsBehavior: Flickable.StopAtBounds
        footer: Item { width: 1; height: details.footRoom }
        T.ScrollBar.vertical: FileScrollBar {
            parent: details.scrollTrack
            view: list
            files: metadata.ordered
            facts: details
            order: details.sortKey
            placeOf: index => index * details.rowHeight
        }
        PadScroll {}
        // List and Grid borrow the order, not the rows
        model: details.visible ? metadata.ordered : []
        delegate: DetailsRow {
            table: details
            stat: metadata.lookup(modelData.path)
        }
    }

    Plaque {
        part: "iconButton"
        id: chooseButton
        anchors.right: parent.right
        width: FrameMetrics.fieldHeight
        height: width
        kind: "quiet"
        glyph: "view_column"
        accessibleName: I18n.tr("Choose columns")
        focusPolicy: Qt.TabFocus
        onClicked: chooser.visible ? chooser.close() : chooser.open()
        Popover {
            id: chooser
            parent: chooseButton
            anchorItem: chooseButton
            keysOpened: chooseButton.visualFocus
            closePolicy: T.Popup.CloseOnEscape | T.Popup.CloseOnPressOutsideParent
            Menu {
                items: Details.optional.map(key => ({
                    key: key, label: details.titles[key], checked: details.chosenKeys.includes(key)
                })).concat([{ divider: true }, { label: I18n.tr("Reset columns"), glyph: "restart_alt" }])
                onTriggered: index => details.toggleColumn(items[index].key)
            }
        }
    }
    Rectangle {
        width: parent.width
        y: chooseButton.height - height
        height: LithicTokens.size.hairline
        color: Tone.guide
    }
}
