// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Ryofiles' navigation rail: the Hub's project-tree language with our own
// places and devices. It has a head for the compact drawer, a tree with one
// travelling selection wash, a scroll rail and a quiet foot.
import QtQuick
import QtQuick.Templates as T
import Quickshell
import Lithic
import Ryoku.Ui as Ui
import Ryoku.Ui.Singletons
import "Singletons"
import "nav"
import "lib/files.js" as Files
import "lib/places.js" as Places
import "lib/protocol.js" as Protocol

Rectangle {
    id: sidebar
    objectName: "ryofilesSidebar"

    required property FileDrag transfer
    property string currentPath: ""
    // The date a Recent row shows while its results are on screen.
    property string recent: ""
    onRecentChanged: markSync.restart()
    property var devices: []
    // Compact hides the toolbar brand, so the drawer head owns it there.
    property bool showBrand: false
    signal navigate(string path)
    signal newTabRequested(string path)
    signal recentRequested(string date)
    signal contextMenuOpened()
    signal dismissTask(int id)
    signal clearCompleted()
    signal mountRequested(var device)
    signal mountPromptRequested(var device)
    signal unmountRequested(var device)
    signal ejectRequested(var device)
    property var tasks: []

    color: Tone.side
    clip: true

    readonly property string homePath: Quickshell.env("HOME") || ""
    property var expandedFolders: ({ "01": true, "02": true, "03": true, "04": true })
    property string menuPath: ""
    property bool menuCustom: false
    property var menuDevice: null

    function openMenuAt(row, x, y) {
        const point = row.mapToItem(sidebar, x, y);
        menuCursor.x = point.x;
        menuCursor.y = point.y;
    }

    Component.onCompleted: syncMark()

    readonly property var places: [
        { num: "01", hue: 8, label: I18n.tr("Places"), gloss: "場", folder: true, children: [
            { label: I18n.tr("Home"), icon: "home", path: "~" },
            { label: I18n.tr("Documents"), icon: "folder_documents", path: "~/Documents" },
            { label: I18n.tr("Pictures"), icon: "image", path: "~/Pictures" },
            { label: I18n.tr("Videos"), icon: "video", path: "~/Videos" },
            { label: I18n.tr("Downloads"), icon: "download", path: "~/Downloads" },
            { label: I18n.tr("Trash"), icon: "delete", path: Protocol.trashLocation }
        ] },
        { num: "02", hue: 1, label: I18n.tr("Remote"), gloss: "網", folder: true, children: [
            { label: I18n.tr("Network"), icon: "public", path: "/mnt" }
        ] },
        { num: "03", hue: 3, label: I18n.tr("Recent"), gloss: "近", folder: true, children: [
            { label: I18n.tr("Modified Today"), icon: "today", path: "", recent: "today" },
            { label: I18n.tr("Modified This Week"), icon: "history", path: "", recent: "7d" }
        ] },
        { num: "04", hue: 4, label: I18n.tr("Devices"), gloss: "装", folder: true, children: [] }
    ]

    function resolved(path) {
        if (!path) return "";
        return path === "~" ? homePath
            : (path.charAt(0) === "~" ? homePath + path.slice(1) : path);
    }

    function childrenOf(place) {
        if (place.num === "04" && sidebar.devices.length > 0) {
            // The partition holding the running system always leads the list.
            var devices = sidebar.devices;
            var main = -1;
            for (var i = 0; i < devices.length; i++) {
                if (devices[i].path === "/" || devices[i].mount === "/") {
                    main = i;
                    break;
                }
            }
            if (main <= 0) return devices;
            var ordered = [devices[main]];
            for (var j = 0; j < devices.length; j++) {
                if (j !== main) ordered.push(devices[j]);
            }
            return ordered;
        }
        if (place.num !== "01")
            return place.children || [];
        // Pinned folders sit beside the built-ins, with Trash last.
        var builtins = place.children || [];
        var rows = [];
        var trash = null;
        for (var i = 0; i < builtins.length; i++) {
            if (builtins[i].path === Protocol.trashLocation) trash = builtins[i];
            else rows.push(builtins[i]);
        }
        var pinned = Config.pinnedPlaces;
        for (var j = 0; j < pinned.length; j++) {
            rows.push({ label: Places.label(pinned[j]), icon: "folder",
                        path: pinned[j], custom: true });
        }
        if (trash) rows.push(trash);
        return rows;
    }

    // A folder already reachable from the tree, built-in or pinned, is not
    // added again, so the same folder never shows twice.
    function hasPlace(path) {
        if (!path) return false;
        for (var i = 0; i < sidebar.places.length; i++) {
            var rows = sidebar.childrenOf(sidebar.places[i]);
            for (var j = 0; j < rows.length; j++) {
                if (rows[j].path && sidebar.resolved(rows[j].path) === path)
                    return true;
            }
        }
        return false;
    }

    // The pane context menu hands a folder here. Only absolute paths are
    // real folders, and a folder already in Places is not added twice.
    function pin(path) {
        if (!path || path.charAt(0) !== "/" || sidebar.hasPlace(path)) return;
        Config.pinPlace(path);
        var next = Object.assign({}, sidebar.expandedFolders);
        next["01"] = true;
        sidebar.expandedFolders = next;
    }

    function closeMenus() {
        placeMenu.close();
        deviceMenu.close();
    }

    function removePlace(path) {
        Config.unpinPlace(path);
    }

    function toggleFolder(num) {
        var next = Object.assign({}, sidebar.expandedFolders);
        next[num] = !next[num];
        sidebar.expandedFolders = next;
    }

    function closeAll() {
        sidebar.expandedFolders = ({});
    }

    function stepRow(row, direction) {
        var live = sidebar.rows.filter(item => item.row && item.row.visible
            && typeof item.row.forceActiveFocus === "function");
        var at = -1;
        for (var i = 0; i < live.length; i++) {
            if (live[i].row === row) {
                at = i;
                break;
            }
        }
        if (at >= 0 && live[at + direction])
            live[at + direction].row.forceActiveFocus();
    }

    function iconFor(item) {
        return item.icon || Files.iconFor(item.kind || "folder");
    }

    // Device rows offer mount for an unmounted filesystem, unmount for a
    // mounted user filesystem and eject for a removable drive. Old backends
    // lack these fields, so no menu opens.
    function deviceMenuItems(device) {
        if (!device || !device.device) return [];
        var list = [];
        if (device.mounted !== false && device.path)
            list.push({ label: I18n.tr("Open in New Tab"), glyph: "add", action: "openInNewTab" });
        if (device.mounted === false)
            list.push({ label: I18n.tr("Mount"), glyph: "login", action: "mount" });
        else if (device.unmountable)
            list.push({ label: I18n.tr("Unmount"), glyph: "logout", action: "unmount" });
        if (device.removable)
            list.push({ label: I18n.tr("Eject"), glyph: "eject", action: "eject" });
        return list;
    }

    // The nav line draws a Material Symbols ligature, while places and devices
    // name freedesktop icons. Only the names this tree shows need a symbol.
    readonly property var symbols: ({
        "folder": "folder",
        "folder_documents": "description",
        "folder-open": "folder_open",
        "folder_open": "folder_open",
        "home": "home",
        "image": "image",
        "image-x-generic": "image",
        "video": "movie",
        "video-x-generic": "movie",
        "audio-x-generic": "audio_file",
        "download": "download",
        "delete": "delete",
        "public": "public",
        "today": "today",
        "history": "history",
        "computer": "computer",
        "storage": "storage",
        "hard_drive": "hard_drive",
        "drive-harddisk": "hard_drive",
        "emblem-symbolic-link": "link",
        "text-x-generic": "description",
        "package-x-generic": "folder_zip",
        "application-pdf": "picture_as_pdf"
    })

    readonly property var deviceSymbols: ({
        "partition": "storage",
        "ssd": "hard_drive",
        "hdd": "hard_drive",
        "drive": "hard_drive",
        "computer": "computer"
    })

    function symbolFor(item) {
        if (item.kind && sidebar.deviceSymbols[item.kind])
            return item.path === "/" ? "computer" : sidebar.deviceSymbols[item.kind];
        return sidebar.symbols[sidebar.iconFor(item)] || "folder";
    }

    // the one travelling wash, as in the Hub's tree
    property real markY: 0
    property real markH: 0
    property real markInset: 4
    // the wash takes its first place at once and travels from then on
    property bool markPlaced: false
    property var rows: []

    // OB-023: resync after layout so the mark follows the visible row.
    Timer {
        id: markSync
        interval: 1
        repeat: false
        onTriggered: syncMark()
    }

    // Whether a row stands for what the window shows now.
    function isOpen(place) {
        if (sidebar.recent && sidebar.recent !== "any") return place.recent === sidebar.recent;
        return !!place.path && sidebar.resolved(place.path) === sidebar.currentPath;
    }

    function registerRow(row, path, depth, recent) {
        sidebar.rows.push({ row: row, path: path, depth: depth, recent: recent || "" });
        markSync.restart();
    }

    function unregisterRow(row) {
        sidebar.rows = sidebar.rows.filter(item => item.row !== row);
    }

    function syncMark() {
        var chosen = null;
        for (var i = 0; i < sidebar.rows.length; i++) {
            var item = sidebar.rows[i];
            if (sidebar.isOpen(item)) {
                chosen = item;
                break;
            }
        }
        // a folder that is not in the tree lights no row
        if (!chosen || !chosen.row || typeof chosen.row.mapToItem !== "function") {
            sidebar.markH = 0;
            sidebar.markPlaced = false;
            return;
        }
        var y = chosen.row.mapToItem(tree.contentItem, 0, 0).y;
        sidebar.markY = y;
        sidebar.markH = chosen.row.height;
        // The engraved style's wash starts past the branch; a round design's
        // chosen line spans the row's own plane.
        sidebar.markInset = Tone.engraved ? 26 : Tone.navEdge;
        Qt.callLater(() => sidebar.markPlaced = true);
    }

    onCurrentPathChanged: markSync.restart()
    onExpandedFoldersChanged: markSync.restart()
    Connections {
        target: Tone
        function onDesignChanged() { markSync.restart(); }
    }

    RailHead {
        id: head
        x: I18n.rtl ? 8 : 12
        // Centre on the toolbar's field: windowPadding + fieldHeight/2 - headHeight/2
        y: 8 + 18 - 20
        width: Math.max(0, parent.width - 20)
        visible: sidebar.showBrand && width > 0
        anyOpen: Object.keys(sidebar.expandedFolders).some(k => sidebar.expandedFolders[k])
        onCollapseAll: sidebar.closeAll()
    }

    Flickable {
        id: tree
        anchors.top: sidebar.showBrand ? head.bottom : parent.top
        anchors.topMargin: sidebar.showBrand ? 10 : 8
        anchors.bottom: workArea.top
        anchors.bottomMargin: 4
        anchors.left: parent.left
        anchors.leftMargin: 4
        anchors.right: parent.right
        anchors.rightMargin: 4
        contentWidth: width
        contentHeight: treeColumn.implicitHeight + 8
        clip: true
        boundsBehavior: Flickable.StopAtBounds

        Ui.WheelScroll { }

        CutRect {
            id: mark
            anchors.left: parent.left
            anchors.leftMargin: sidebar.markInset
            anchors.right: parent.right
            anchors.rightMargin: Tone.engraved ? 4 : Tone.navEdge
            y: sidebar.markY
            height: sidebar.markH
            part: "nav"
            fill: Tone.select
            opacity: sidebar.markH > 0 ? 1 : 0
            Behavior on y { enabled: sidebar.markPlaced; NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
            Behavior on height { enabled: sidebar.markPlaced; NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
            Behavior on anchors.leftMargin { enabled: sidebar.markPlaced; NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
        }

        Column {
            id: treeColumn
            width: tree.width
            spacing: 2

            Repeater {
                model: sidebar.places

                Column {
                    id: place
                    required property var modelData
                    required property int index
                    width: treeColumn.width
                    spacing: 2

                    Item {
                        visible: !Tone.engraved && place.index > 0
                        width: place.width
                        height: 10
                        Rectangle {
                            anchors.left: parent.left
                            anchors.leftMargin: Tone.navEdge + Tone.navInset
                            anchors.right: parent.right
                            anchors.rightMargin: Tone.navEdge + Tone.navInset
                            anchors.verticalCenter: parent.verticalCenter
                            height: 1
                            color: Tone.line
                        }
                    }

                    TreeRow {
                        id: groupRow
                        width: place.width
                        numeral: place.modelData.num
                        text: place.modelData.label
                        gloss: place.modelData.gloss || ""
                        // Headers stay icon-free so they never duplicate the items inside them.
                        glyph: ""
                        folder: true
                        expanded: !!sidebar.expandedFolders[place.modelData.num]
                        selected: false
                        wash: false
                        FileDropArea {
                            anchors.fill: parent
                            transfer: sidebar.transfer
                            pin: place.modelData.num === "01"
                            onPinRequested: path => sidebar.pin(path)
                        }
                        Component.onCompleted: sidebar.registerRow(groupRow, "", 0)
                        Component.onDestruction: sidebar.unregisterRow(groupRow)
                        onClicked: sidebar.toggleFolder(place.modelData.num)
                        onStepped: dir => sidebar.stepRow(groupRow, dir)
                        onFolded: open => {
                            var next = Object.assign({}, sidebar.expandedFolders);
                            next[place.modelData.num] = open;
                            sidebar.expandedFolders = next;
                        }
                    }

                    Repeater {
                        model: sidebar.childrenOf(place.modelData)

                        TreeRow {
                            id: placeRow
                            required property var modelData
                            width: place.width
                            depth: 1
                            hue: place.modelData.hue
                            tooltipParent: sidebar
                            objectName: place.modelData.num === "04" && !!modelData.device ? "deviceRow" : ""
                            glyph: Tone.engraved ? "" : sidebar.symbolFor(modelData)
                            text: modelData.label || modelData.name || ""
                            trailing: modelData.free ? I18n.tr("%1 free").arg(modelData.free) : modelData.size || ""
                            mountable: place.modelData.num === "04" && !!modelData.device && modelData.mounted === false
                            unmountable: place.modelData.num === "04" && !!modelData.device && modelData.mounted !== false && !!modelData.unmountable
                            ejectable: place.modelData.num === "04" && !!modelData.device && !!modelData.removable
                            // OB-023: keep the open page visible when its folder is folded.
                            selected: sidebar.isOpen(modelData)
                            visible: !!sidebar.expandedFolders[place.modelData.num] || selected
                            wash: false
                            FileDropArea {
                                anchors.fill: parent
                                transfer: sidebar.transfer
                                folder: place.modelData.num === "01" && placeRow.modelData.path !== Protocol.trashLocation
                                    ? sidebar.resolved(placeRow.modelData.path) : ""
                            }
                            Component.onCompleted: sidebar.registerRow(this, modelData.path, 1, modelData.recent)
                            Component.onDestruction: sidebar.unregisterRow(this)
                            onClicked: {
                                if (place.modelData.num === "04" && modelData.mounted === false
                                    && modelData.device) {
                                    sidebar.mountPromptRequested(modelData);
                                } else if (modelData.path) {
                                    sidebar.navigate(modelData.path);
                                } else if (modelData.recent) {
                                    sidebar.recentRequested(modelData.recent);
                                }
                            }
                            onContextRequested: (x, y) => {
                                if (place.modelData.num === "04" && modelData.device) {
                                    if (sidebar.deviceMenuItems(modelData).length === 0) return;
                                    sidebar.contextMenuOpened();
                                    sidebar.openMenuAt(placeRow, x, y);
                                    sidebar.menuDevice = modelData;
                                    if (deviceMenu.opened) deviceMenu.placeAtAnchor();
                                    deviceMenu.open();
                                    return;
                                }
                                if (!modelData.path) return;
                                sidebar.contextMenuOpened();
                                sidebar.openMenuAt(placeRow, x, y);
                                sidebar.menuPath = modelData.path;
                                sidebar.menuCustom = !!modelData.custom;
                                if (placeMenu.opened) placeMenu.placeAtAnchor();
                                placeMenu.open();
                            }
                            onMountClicked: sidebar.mountRequested(modelData)
                            onUnmountClicked: sidebar.unmountRequested(modelData)
                            onEjectClicked: sidebar.ejectRequested(modelData)
                            onStepped: dir => sidebar.stepRow(this, dir)
                            onFolded: open => {
                                if (!open) {
                                    var next = Object.assign({}, sidebar.expandedFolders);
                                    next[place.modelData.num] = false;
                                    sidebar.expandedFolders = next;
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    ScrollRail {
        flickable: tree
        anchors.top: tree.top
        anchors.bottom: tree.bottom
        anchors.right: tree.right
        anchors.rightMargin: -3
    }

    Item {
        id: workArea
        anchors.left: parent.left
        anchors.leftMargin: 12
        anchors.right: parent.right
        anchors.rightMargin: 12
        anchors.bottom: foot.top
        anchors.bottomMargin: 4
        height: workProgress.implicitHeight

        OperationProgress {
            id: workProgress
            anchors.fill: parent
            tasks: sidebar.tasks
            onDismiss: id => sidebar.dismissTask(id)
            onClearCompleted: sidebar.clearCompleted()
        }
    }

    Item {
        id: foot
        anchors.left: parent.left
        anchors.leftMargin: 12
        anchors.right: parent.right
        anchors.rightMargin: 12
        anchors.bottom: parent.bottom
        anchors.bottomMargin: 8
        visible: Tone.engraved
        height: visible ? 22 : 0
        Rectangle {
            anchors.top: parent.top
            width: parent.width
            height: 1
            color: Tone.line
        }
        Label {
            anchors.left: parent.left
            anchors.verticalCenter: parent.verticalCenter
            text: I18n.tr("Folders")
            typeRole: "caption"
            inkRole: "fg3"
        }
        Label {
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            text: sidebar.places.length + " · " + sidebar.devices.length
            typeRole: "caption"
            inkRole: "fg3"
        }
    }

    Item {
        id: menuCursor
        width: 0
        height: 0
    }

    Popover {
        id: placeMenu
        objectName: "placeMenu"
        anchorItem: menuCursor
        closePolicy: T.Popup.CloseOnEscape | T.Popup.CloseOnPressOutside

        Menu {
            id: placeMenuList
            objectName: "placeMenuItems"
            items: {
                var list = [];
                if (sidebar.menuPath)
                    list.push({
                        label: I18n.tr("Open in New Tab"),
                        glyph: "add",
                        action: "openInNewTab"
                    });
                if (sidebar.menuCustom)
                    list.push({
                        label: I18n.tr("Remove from Places"),
                        glyph: "remove",
                        action: "removePlace"
                    });
                return list;
            }
            onTriggered: index => {
                const entry = placeMenuList.items[index];
                const path = sidebar.menuPath;
                placeMenu.close();
                if (!entry) return;
                if (entry.action === "openInNewTab") sidebar.newTabRequested(path);
                else if (entry.action === "removePlace") sidebar.removePlace(path);
            }
        }
    }

    Popover {
        id: deviceMenu
        objectName: "deviceMenu"
        anchorItem: menuCursor
        closePolicy: T.Popup.CloseOnEscape | T.Popup.CloseOnPressOutside

        Menu {
            id: deviceMenuList
            objectName: "deviceMenuItems"
            items: sidebar.deviceMenuItems(sidebar.menuDevice)
            onTriggered: index => {
                const entry = deviceMenuList.items[index];
                const device = sidebar.menuDevice;
                deviceMenu.close();
                if (!entry || !device) return;
                if (entry.action === "openInNewTab") sidebar.newTabRequested(device.path);
                else if (entry.action === "mount") sidebar.mountRequested(device);
                else if (entry.action === "unmount") sidebar.unmountRequested(device);
                else if (entry.action === "eject") sidebar.ejectRequested(device);
            }
        }
    }
}
