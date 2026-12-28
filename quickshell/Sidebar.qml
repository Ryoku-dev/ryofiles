// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The places as bare icons, with their names on hover. Opened, the same icons lead
// the rows of the side bar: groups that fold, free space and the buttons of a drive.
// Files can be dropped on every one that is a folder, and a right click has the rest.
import QtQuick
import QtQuick.Templates as T
import Quickshell
import Lithic
import Ryoku.Ui as Ui
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/places.js" as Places
import "lib/protocol.js" as Protocol
import "lib/side.js" as Side

Item {
    id: sidebar
    objectName: "ryofilesSidebar"

    required property FileDrag transfer
    property string currentPath: ""
    // The date a Recent row shows while its results are on screen.
    property string recent: ""
    property var devices: []
    // what names and menus may cover
    required property Item stage
    signal navigate(string path)
    signal newTabRequested(string path)
    signal recentRequested(string date)
    signal contextMenuOpened()
    signal mountRequested(var device)
    signal mountPromptRequested(var device)
    signal unmountRequested(var device)
    signal ejectRequested(var device)
    signal toggled()

    // Open or bare icons, and how far it is on its way: 0 for the icons, 1 for the rows.
    property bool open: false
    property real fold: open ? 1 : 0
    readonly property real near: Math.max(0, Math.min(1, fold))
    // the names come when there is room for them
    readonly property real named: Math.max(0, Math.min(1, near * 1.6 - 0.6))
    // it lies over the files, on a plane of its own
    property bool over: false
    readonly property real full: FrameMetrics.sideWidth
    clip: near > 0 && near < 1 && !over
    function mix(a, b) { return a + (b - a) * sidebar.fold; }

    readonly property string homePath: Quickshell.env("HOME") || ""
    property string menuPath: ""
    property bool menuCustom: false
    property var menuDevice: null

    function openMenuAt(row, x, y) {
        const point = row.mapToItem(sidebar, x, y);
        menuCursor.x = point.x;
        menuCursor.y = point.y;
    }

    readonly property var places: [
        { label: I18n.tr("Home"), glyph: "home", hue: 8, path: "~" },
        { label: I18n.tr("Recent"), row: I18n.tr("Modified This Week"), glyph: "history", hue: 3, path: "", recent: "7d" },
        { label: I18n.tr("Downloads"), glyph: "download", hue: 4, path: sidebar.standard("Downloads") },
        { label: I18n.tr("Pictures"), glyph: "image", hue: 1, path: sidebar.standard("Pictures") },
        { label: I18n.tr("Documents"), glyph: "description", hue: 6, path: sidebar.standard("Documents") },
        { label: I18n.tr("Videos"), glyph: "movie", hue: 2, path: sidebar.standard("Videos") }
    ]
    function standard(name) {
        const path = Backend.folders[name];
        return path.startsWith(sidebar.homePath + "/") ? "~" + path.slice(sidebar.homePath.length) : path;
    }
    // one that was pinned while the place above led elsewhere is not shown twice
    readonly property var pins: Config.pinnedPlaces.filter(path => !sidebar.places.some(place => sidebar.resolved(place.path) === path)).map(path => ({ label: Places.label(path), path: path, custom: true }))
    // the partition holding the running system leads the list
    readonly property var drives: sidebar.devices.filter(device => sidebar.isSystem(device))
        .concat(sidebar.devices.filter(device => !sidebar.isSystem(device)))
        .map(device => ({
            label: device.name || device.label || device.device, path: device.path || "", device: device,
            glyph: sidebar.isSystem(device) ? "computer" : device.removable ? "usb" : "hard_drive"
        }))
        .concat([{ label: I18n.tr("Network"), glyph: "lan", path: "/mnt" }])
    // The rows of the drives are made for these and look the rest up: what is free changes all
    // through a copy, and a row made anew loses the keys. A text, so the same drives are no change.
    // Another stick under the same name, or one that was mounted or let go, is a new row: a press
    // that is held on the old one ends in nothing.
    readonly property string driveIds: JSON.stringify(sidebar.drives.map(sidebar.rowOf))
    function rowOf(place) { return place.device ? Side.driveRow(place.device) : place.path; }
    // a row that is about to go finds nothing
    function driveOf(id) { return sidebar.drives.find(place => sidebar.rowOf(place) === id) || { label: "", glyph: "lan", path: "" }; }
    readonly property var today: [{ label: I18n.tr("Modified Today"), glyph: "today", hue: 3, path: "", recent: "today" }]
    readonly property var groups: [sidebar.places, sidebar.pins, sidebar.drives].filter(group => group.length > 0)

    // Where every icon stands, bare and as a row.
    function idOf(place) {
        return place.recent ? "recent:" + place.recent : place.custom ? "pin:" + place.path
            : place.device ? "drive:" + (place.device.device || place.path) : place.path;
    }
    readonly property var bare: Side.icons([sidebar.places, sidebar.pins, sidebar.drives].map(list => list.map(sidebar.idOf)), 38, 6, 12)
    readonly property var headings: [
        { id: "places", label: I18n.tr("Places") }, { id: "remote", label: I18n.tr("Remote") },
        { id: "recent", label: I18n.tr("Recent") }, { id: "devices", label: I18n.tr("Devices") }
    ]
    readonly property var parts: [
        { id: "places", rows: sidebar.places.filter(place => !place.recent).concat(sidebar.pins).map(sidebar.idOf) },
        { id: "remote", rows: sidebar.drives.filter(place => !place.device).map(sidebar.idOf) },
        { id: "recent", rows: ["recent:today", "recent:7d"] },
        { id: "devices", rows: sidebar.drives.filter(place => place.device).map(sidebar.idOf) }
    ]
    readonly property string openId: {
        for (const place of sidebar.places.concat(sidebar.today, sidebar.pins, sidebar.drives))
            if (sidebar.isOpen(place)) return sidebar.idOf(place);
        return "";
    }
    // a drive's row carries its free space under the name, so it stands higher
    readonly property int deepRoom: 8
    // the bar stands in the ten pixels the rows leave at the edge, so every plate
    // of the list stops there too and the bar lies on none of them
    readonly property real railKeep: sideRail.visible ? sideRail.width : 0
    function deepRow(id) { return id.startsWith("drive:"); }
    readonly property var listed: Side.rows(sidebar.parts, Config.sideShut, id => id === sidebar.openId,
        { row: id => Tone.navRow + (sidebar.deepRow(id) ? sidebar.deepRoom : 0), head: 30, gap: 2, apart: 8 })

    function isSystem(device) { return device.path === "/" || device.mount === "/"; }

    function resolved(path) {
        if (!path) return "";
        return path === "~" ? homePath
            : (path.charAt(0) === "~" ? homePath + path.slice(1) : path);
    }

    // A folder already on the rail, built-in or pinned, is not added again.
    function hasPlace(path) {
        return !!path && sidebar.groups.some(group => group.some(place => place.path && sidebar.resolved(place.path) === path));
    }

    // The pane context menu hands a folder here. Only absolute paths are
    // real folders, and a folder already in Places is not added twice.
    function pin(path) {
        if (!path || path.charAt(0) !== "/" || sidebar.hasPlace(path)) return;
        Config.pinPlace(path);
        Config.setSideShut("places", false);
    }

    function closeMenus() {
        placeMenu.close();
        deviceMenu.close();
    }

    // Whether an icon stands for what the window shows now.
    function isOpen(place) {
        if (sidebar.recent && sidebar.recent !== "any") return !!place.recent && (!sidebar.open || place.recent === sidebar.recent);
        return !!place.path && sidebar.resolved(place.path) === sidebar.currentPath;
    }
    readonly property bool anyOpen: sidebar.groups.some(group => group.some(sidebar.isOpen))

    // Up, Down and Tab go by what the eye sees, whatever order the parts were built in.
    function stops() {
        const live = item => item.railButton && item.visible && item.enabled;
        return Array.from(icons.children).filter(live).sort((a, b) => a.y - b.y).concat(Array.from(foot.children).filter(live));
    }
    function step(from, by, ends) {
        const all = sidebar.stops(), to = all.indexOf(from) + by;
        if (ends && (to < 0 || to >= all.length)) return false;
        const next = all[(to + all.length) % all.length];
        next.forceActiveFocus(by > 0 ? Qt.TabFocusReason : Qt.BacktabFocusReason);
        if (next.parent === icons) list.contentY = Math.max(0, Math.min(Math.max(next.y + next.height - list.height, list.contentY), next.y));
        return true;
    }
    // Right unfolds a group and Left folds it, from any of its rows
    function turn(from, group, out) {
        Config.setSideShut(group, !out);
        if (!out) for (const stop of sidebar.stops()) if (stop.heads === group) stop.forceActiveFocus(Qt.BacktabFocusReason);
    }
    function sideKey(event, from, group) {
        const out = event.key === (I18n.rtl ? Qt.Key_Left : Qt.Key_Right);
        event.accepted = sidebar.open && group !== "" && (out || event.key === (I18n.rtl ? Qt.Key_Right : Qt.Key_Left));
        if (event.accepted) sidebar.turn(from, group, out);
    }

    component RailButton: T.AbstractButton {
        id: button
        readonly property bool railButton: true
        property var place: ({})
        property string glyph: place.glyph || ""
        property string name: place.label || ""
        property bool open: sidebar.isOpen(place)
        property string note: ""
        // what stands under the name, in the caption role
        property string second: ""
        // the same line with its first part left out, for when it has no room
        property string brief: ""
        // the row of a drive: higher than the rest, also when it has nothing to say
        property bool deep: false
        // the group it folds with
        property string group: ""
        property bool wash: false
        // how far the bar eats into this row's plate: ten pixels in the list, none below it
        property real plateKeep: 0
        default property alias tools: tail.data
        signal contextRequested(real x, real y)

        width: sidebar.width
        height: sidebar.mix(38, Tone.navRow + (button.deep ? sidebar.deepRoom : 0))
        hoverEnabled: true
        focusPolicy: Qt.TabFocus
        Accessible.name: button.second === "" ? name : name + ", " + button.second
        opacity: place.device && place.device.mounted === false ? 0.55 + 0.45 * sidebar.near : 1
        Keys.onUpPressed: sidebar.step(button, -1)
        Keys.onDownPressed: sidebar.step(button, 1)
        Keys.onTabPressed: event => event.accepted = sidebar.open && sidebar.step(button, 1, true)
        Keys.onBacktabPressed: event => event.accepted = sidebar.open && sidebar.step(button, -1, true)
        Keys.onLeftPressed: event => sidebar.sideKey(event, button, button.group)
        Keys.onRightPressed: event => sidebar.sideKey(event, button, button.group)

        readonly property string shape: sidebar.near > 0 ? "nav" : "iconButton"
        readonly property bool lit: button.hovered || button.visualFocus
        background: Item {
            Item {
                objectName: "rowPlate"
                x: I18n.rtl ? button.plateKeep : 0
                width: parent.width - button.plateKeep
                height: parent.height
                CutRect {
                    anchors.fill: parent
                    visible: button.wash && opacity > 0
                    part: button.shape
                    fill: Tone.select
                    opacity: button.open ? sidebar.near : 0
                }
                CutRect {
                    anchors.fill: parent
                    part: button.shape
                    fill: Lithic.stateFill("transparent", Lithic.fg, button.hovered || button.visualFocus, button.down, button.visualFocus)
                    pressSource: button
                    pressInk: Lithic.fg
                    ChiselColorBehavior on fill { duration: button.hovered ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut }
                }
                FocusRing { anchors.fill: parent; anchors.margins: -outset; keyboardFocusVisible: button.visualFocus; part: button.shape }
            }
        }
        // an icon keeps its place at the edge, so a name appears beside it and nothing slides
        contentItem: Item {
          Item {
            id: mark
            anchors.left: parent.left
            width: 38
            height: parent.height
            scale: button.down ? 0.86 : button.hovered ? 1.1 : 1
            Behavior on scale { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutBack } }
            Sign {
                scale: button.nod
                anchors.centerIn: parent
                visible: button.glyph !== ""
                name: button.glyph
                size: 20
                ink: button.open ? button.chosenInk
                    : button.place.hue !== undefined && Config.sidebarIconColours === "category" ? Tone.categoryTone(button.place.hue).fill
                    : button.hovered ? Lithic.fg : Lithic.fg3
                Behavior on ink { ColorAnimation { duration: Tone.quick } }
            }
            // pinned folders all look alike, so each wears its first letters
            Label {
                anchors.centerIn: parent
                visible: button.glyph === ""
                text: button.name.slice(0, 2)
                typeRole: "label"
                font.weight: Font.DemiBold
                ink: button.open ? button.chosenInk : button.hovered ? Lithic.fg : Lithic.fg3
            }
          }
          // laid out at the width it is going to have, so no word is cut on the way
          Column {
            id: pair
            anchors.left: mark.right
            anchors.leftMargin: 6
            anchors.verticalCenter: parent.verticalCenter
            width: Math.max(0, sidebar.full - 38 - 6 - tail.width - 10)
            visible: opacity > 0
            opacity: sidebar.named
            Label {
                id: words
                objectName: "rowName"
                width: pair.width
                text: button.place.row || button.name
                horizontalAlignment: Text.AlignLeft
                typeRole: "label"
                ink: button.open ? Tone.selectInk : button.lit ? Lithic.fg : Tone.engraved ? Lithic.fg2 : Tone.navInk
            }
            // its own line, so the name keeps the whole width up to the buttons
            Label {
                id: under
                objectName: "rowNote"
                visible: button.shown !== ""
                Accessible.ignored: true
                width: pair.width
                text: button.shown
                horizontalAlignment: Text.AlignLeft
                typeRole: "caption"
                ink: button.open ? Tone.selectInk : Lithic.fg3
            }
          }
          Row {
            id: tail
            x: I18n.rtl ? parent.width - sidebar.full + 10 : sidebar.full - width - 10
            height: parent.height
            visible: opacity > 0
            opacity: sidebar.named
            spacing: 2
            layoutDirection: Qt.RightToLeft
          }
        }
        readonly property color chosenInk: sidebar.near > 0.5 ? Tone.selectInk : Tone.accent
        // The line is measured against the room it stands in, not against a list of
        // languages. Its width comes from the buttons, so the words it holds cannot
        // move it and the choice cannot feed on itself.
        readonly property string shown: brief !== "" && letters.implicitWidth > under.width ? brief : second
        // it says less than the row knows, so the hover keeps the rest
        readonly property bool shortened: words.truncated || under.truncated || second !== shown
        readonly property string whole: second === "" ? note : second
        // the whole line, measured at the font of the row, never shown: it holds what
        // could stand there, not what does, so the choice below cannot feed on itself
        Text {
            id: letters
            visible: false
            font: under.font
            text: button.second
        }
        // the place that opens gives a short nod
        property real nod: 1
        readonly property string _nod: Clock.name()
        onOpenChanged: if (open) Clock.run(_nod, Clock.small, v => button.nod = 0.7 + 0.3 * v)
        Component.onDestruction: Clock.stop(_nod)
        Tooltip {
            parent: sidebar.stage
            anchorItem: button
            text: button.whole === "" ? button.name : button.name + "  ·  " + button.whole
            visible: button.hovered && (!sidebar.open || button.shortened) && sidebar.transfer.enabled && !placeMenu.visible && !deviceMenu.visible
            // beside the rail, never over the next icon
            function calculatePlacement() {
                const at = button.mapToItem(parent, 0, 0);
                return { x: I18n.rtl ? at.x - width - 8 : at.x + button.width + 8, y: at.y + (button.height - height) / 2, above: false };
            }
        }
        TapHandler {
            acceptedButtons: Qt.RightButton
            onTapped: point => button.contextRequested(point.position.x, point.position.y)
        }
        TapHandler {
            acceptedButtons: Qt.MiddleButton
            onTapped: if (button.place.path) sidebar.newTabRequested(button.place.path)
        }
        Keys.onMenuPressed: button.contextRequested(width, height / 2)
    }

    // A small button at the end of a row.
    component RowTool: T.AbstractButton {
        id: tool
        property string glyph: ""
        width: 24
        height: parent ? parent.height : 24
        hoverEnabled: true
        focusPolicy: Qt.NoFocus
        Accessible.name: text
        background: Item {
            CutRect {
                anchors.centerIn: parent
                width: 24
                height: 24
                part: "iconButton"
                fill: Lithic.stateFill("transparent", Lithic.fg, tool.hovered, tool.down, false)
                pressSource: tool
                pressInk: Lithic.fg
            }
        }
        contentItem: Item { Glyph { anchors.centerIn: parent; name: tool.glyph; size: 16; ink: tool.hovered ? Lithic.fg : Lithic.fg3 } }
        Tooltip { parent: sidebar.stage; anchorItem: tool; text: tool.text; visible: tool.hovered && sidebar.open }
    }

    component RailItem: RailButton {
        id: item
        required property var modelData
        // a drive is known by its text
        readonly property var spot: typeof modelData === "string" ? sidebar.driveOf(modelData) : modelData
        readonly property var device: spot.device || null
        readonly property string key: sidebar.idOf(spot)
        readonly property bool listed: !!sidebar.listed.shown[key]
        readonly property bool bare: sidebar.bare.y[key] !== undefined
        place: spot
        group: (sidebar.parts.find(part => part.rows.includes(item.key)) || {}).id || ""
        objectName: device ? "deviceRow" : spot.recent === "today" ? "place-today" : "place-" + spot.path
        note: !device ? "" : device.mounted === false ? I18n.tr("not mounted")
            : device.free ? I18n.tr("%1 free").arg(device.free) : device.size || ""
        // under the name: what is left on it, or its size and that nothing is mounted
        second: !device ? "" : device.mounted === false && device.size
            ? device.size + "  ·  " + item.note : item.note
        // the words matter more than the number, so an unmounted drive can give its size up
        brief: device && device.mounted === false ? item.note : ""
        deep: sidebar.deepRow(item.key)
        plateKeep: sidebar.railKeep

        // both places are known at all times; it stands between them
        // A new one is in its place at once, or it would cross the others under a press.
        property bool placed: false
        Component.onCompleted: Qt.callLater(() => item.placed = true)
        property real rowY: sidebar.listed.y[key] || 0
        Behavior on rowY { enabled: item.placed && sidebar.fold === 1; NumberAnimation { duration: Tone.unfold; easing.type: Easing.OutCubic } }
        property real there: listed ? 1 : 0
        Behavior on there { enabled: sidebar.fold === 1; NumberAnimation { duration: Tone.unfold; easing.type: Easing.OutCubic } }
        // Some stand elsewhere in the order of the rows. They go here and come there, for
        // on the way they would cross the names of others.
        readonly property bool swaps: !!spot.recent || key === "/mnt"
        y: swaps ? (bare && sidebar.fold < 0.5 ? sidebar.bare.y[key] : rowY) : sidebar.mix(bare ? sidebar.bare.y[key] : rowY, rowY)
        readonly property real sight: ((bare ? 1 - sidebar.near : 0) + there * sidebar.near)
            * (swaps ? Math.max(0, Math.abs(2 * sidebar.near - 1) * 1.6 - 0.6) : 1)
        opacity: (device && device.mounted === false ? 0.55 + 0.45 * sidebar.near : 1) * sight
        visible: sight > 0.01
        enabled: sidebar.open ? listed : bare

        FileDropArea {
            parent: item
            anchors.fill: parent
            transfer: sidebar.transfer
            folder: item.spot.path && (!item.device || item.device.mounted !== false)
                ? sidebar.resolved(item.spot.path) : ""
        }
        RowTool {
            visible: !!item.device && !!item.device.removable
            objectName: visible ? "deviceEject" : ""
            glyph: "eject"
            text: I18n.tr("Eject")
            onClicked: sidebar.ejectRequested(item.device)
        }
        RowTool {
            visible: !!item.device && !!item.device.device && (item.device.mounted === false || !!item.device.unmountable)
            readonly property bool out: visible && item.device.mounted !== false
            objectName: !visible ? "" : out ? "deviceUnmount" : "deviceMount"
            glyph: out ? "logout" : "login"
            text: out ? I18n.tr("Unmount") : I18n.tr("Mount")
            onClicked: out ? sidebar.unmountRequested(item.device) : sidebar.mountRequested(item.device)
        }
        onClicked: {
            if (device && device.mounted === false && device.device) sidebar.mountPromptRequested(device);
            else if (spot.path) sidebar.navigate(spot.path);
            else if (spot.recent) sidebar.recentRequested(spot.recent);
        }
        onContextRequested: (x, y) => {
            if (device && sidebar.deviceMenuItems(device).length > 0) {
                sidebar.contextMenuOpened();
                sidebar.openMenuAt(item, x, y);
                sidebar.menuDevice = device;
                if (deviceMenu.opened) deviceMenu.placeAtAnchor();
                deviceMenu.open();
                return;
            }
            if (!spot.path) return;
            sidebar.contextMenuOpened();
            sidebar.openMenuAt(item, x, y);
            sidebar.menuPath = spot.path;
            sidebar.menuCustom = !!spot.custom;
            if (placeMenu.opened) placeMenu.placeAtAnchor();
            placeMenu.open();
        }
    }

    // The heading of a group. A press folds it.
    component GroupHead: T.AbstractButton {
        id: head
        required property var modelData
        readonly property bool railButton: true
        readonly property string heads: modelData.id
        readonly property bool shut: Config.sideShut.includes(heads)
        objectName: "group-" + heads
        width: sidebar.width
        height: 30
        property real rowY: sidebar.listed.heads[heads] || 0
        // it comes along with the first of its rows
        readonly property string first: sidebar.parts.find(part => part.id === head.heads).rows[0] || ""
        y: rowY + (1 - sidebar.fold) * (sidebar.bare.y[first] === undefined || first === "/mnt" ? 0 : sidebar.bare.y[first] - sidebar.listed.y[first])
        Behavior on rowY { enabled: sidebar.fold === 1; NumberAnimation { duration: Tone.unfold; easing.type: Easing.OutCubic } }
        opacity: sidebar.named
        visible: sidebar.near > 0
        enabled: sidebar.open
        hoverEnabled: true
        focusPolicy: Qt.TabFocus
        text: modelData.label
        Accessible.role: Accessible.ButtonDropDown
        Accessible.name: text
        onClicked: Config.setSideShut(heads, !shut)
        Keys.onUpPressed: sidebar.step(head, -1)
        Keys.onDownPressed: sidebar.step(head, 1)
        Keys.onTabPressed: event => event.accepted = sidebar.step(head, 1, true)
        Keys.onBacktabPressed: event => event.accepted = sidebar.step(head, -1, true)
        Keys.onLeftPressed: event => sidebar.sideKey(event, head, heads)
        Keys.onRightPressed: event => sidebar.sideKey(event, head, heads)
        background: Item {
            Item {
                objectName: "headPlate"
                x: I18n.rtl ? sidebar.railKeep : 0
                width: parent.width - sidebar.railKeep
                height: parent.height
                CutRect {
                    anchors.fill: parent
                    part: "nav"
                    fill: Lithic.stateFill("transparent", Lithic.fg, head.hovered || head.visualFocus, head.down, head.visualFocus)
                    pressSource: head
                    pressInk: Lithic.fg
                    ChiselColorBehavior on fill { duration: head.hovered ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut }
                }
                FocusRing { anchors.fill: parent; anchors.margins: -outset; keyboardFocusVisible: head.visualFocus; part: "nav" }
            }
        }
        contentItem: Item {
            Label {
                anchors.left: parent.left
                anchors.leftMargin: 10
                anchors.verticalCenter: parent.verticalCenter
                width: sidebar.full - 44
                text: head.text
                horizontalAlignment: Text.AlignLeft
                typeRole: "caption"
                font.weight: Font.DemiBold
                ink: head.hovered || head.visualFocus ? Lithic.fg : Lithic.fg3
            }
            Glyph {
                x: I18n.rtl ? parent.width - sidebar.full + 10 : sidebar.full - width - 10
                anchors.verticalCenter: parent.verticalCenter
                name: "expand_more"
                size: 18
                ink: head.hovered || head.visualFocus ? Lithic.fg : Lithic.fg3
                rotation: head.shut ? (I18n.rtl ? 90 : -90) : 0
                Behavior on rotation { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
            }
        }
        FileDropArea {
            anchors.fill: parent
            transfer: sidebar.transfer
            pin: true
            enabled: head.heads === "places" && transfer.enabled && transfer.active && transfer.canPin
            onPinRequested: path => sidebar.pin(path)
        }
    }

    // Over the files it lies on a sheet of its own, which lets no press through.
    CutRect {
        anchors.fill: parent
        anchors.margins: -6
        visible: sidebar.over && sidebar.near > 0
        opacity: Math.min(1, sidebar.near * 4)
        part: "pane"
        fill: Tone.side
        strokeWidth: 1.1
        strokeColor: Lithic.mix(Tone.side, Lithic.fg, 0.13)
        shadow: "dialog"
        MouseArea { anchors.fill: parent; acceptedButtons: Qt.AllButtons; hoverEnabled: true; onWheel: event => event.accepted = true }
    }

    // The rows leave ten pixels outside the buttons of a drive. The bar takes
    // them, so it says that the list runs past the edge and lies on nothing.
    Item {
        id: sideRail
        objectName: "sideRail"
        z: 1
        anchors.right: list.right
        anchors.top: list.top
        anchors.bottom: list.bottom
        width: 10
        // the narrow rail has no such room: the icons would be under it
        visible: sidebar.near > 0.99 && list.contentHeight > list.height
    }

    Flickable {
        id: list
        anchors.top: parent.top
        anchors.bottom: foot.top
        anchors.bottomMargin: 8
        width: parent.width
        contentWidth: width
        contentHeight: icons.height
        clip: contentHeight > height
        interactive: contentHeight > height
        boundsBehavior: Flickable.StopAtBounds

        Ui.WheelScroll { acceptedDevices: PointerDevice.Mouse }
        PadScroll {}
        T.ScrollBar.vertical: FileScrollBar {
            parent: sideRail
            objectName: "sideBar"
            view: list
            // ten pixels hold the thumb of any style, never a whole column
            padding: Math.max(0, (sideRail.width - Tone.scrollThumb) / 2)
        }

        Item {
            id: icons
            width: sidebar.width
            height: sidebar.mix(sidebar.bare.height, sidebar.listed.height)

            // The keys of a drive that is gone stay here and do nothing, until an arrow or Tab goes on
            // from where it stood.
            property real gap: 0
            function back(drive, reason) {
                const row = icons.activeFocus && Array.from(icons.children).find(item => typeof item.modelData === "string" && item.visible && Side.sameDrive(item.modelData, drive));
                if (row) row.forceActiveFocus(reason);
            }
            function leave(by) {
                const all = sidebar.stops(), next = all.findIndex(item => item.parent !== icons || item.y >= icons.gap);
                all[Math.max(0, by > 0 ? next : next - 1)].forceActiveFocus(by > 0 ? Qt.TabFocusReason : Qt.BacktabFocusReason);
            }
            Keys.onPressed: event => {
                const by = { [Qt.Key_Down]: 1, [Qt.Key_Tab]: 1, [Qt.Key_Up]: -1, [Qt.Key_Backtab]: -1 }[event.key];
                // no key may go on to the files: Return would open the one that is chosen there
                event.accepted = icons.activeFocus;
                if (event.accepted && by) icons.leave(by);
            }

            // the open place, on the one wash that travels
            CutRect {
                id: wash
                objectName: "sideWash"
                readonly property bool on: sidebar.openId !== "" && sidebar.listed.y[sidebar.openId] !== undefined
                property bool placed: false
                onOnChanged: Qt.callLater(() => wash.placed = wash.on)
                Component.onCompleted: placed = on
                // it stops where the bar stands, so the bar never lies on it
                x: I18n.rtl ? sidebar.railKeep : 0
                width: parent.width - sidebar.railKeep
                // it takes the height of the row it stands under, and back
                property real deep: sidebar.deepRow(sidebar.openId) ? sidebar.deepRoom : 0
                Behavior on deep { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
                height: Tone.navRow + wash.deep
                property real rowY: 0
                Binding { target: wash; property: "rowY"; when: wash.on; restoreMode: Binding.RestoreNone; value: sidebar.listed.y[sidebar.openId] || 0 }
                Behavior on rowY { enabled: wash.placed && sidebar.fold === 1; NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
                y: sidebar.mix(sidebar.bare.y[sidebar.openId] ?? rowY, rowY)
                visible: opacity > 0
                opacity: on ? sidebar.near : 0
                part: "nav"
                fill: Tone.select
                Rectangle {
                    visible: Tone.navBar > 0
                    anchors.left: parent.left
                    anchors.verticalCenter: parent.verticalCenter
                    width: Tone.navBar
                    height: 16
                    radius: width / 2
                    color: Tone.accent
                }
            }

            // Each list keeps its own parts: a drive whose free space changes
            // must not build the places anew under the pointer.
            Repeater { model: sidebar.places; RailItem {} }
            Repeater { model: sidebar.today; RailItem {} }
            Repeater { model: sidebar.pins; RailItem {} }
            Repeater {
                model: JSON.parse(sidebar.driveIds)
                RailItem {}
                // the rows are new when a drive comes, goes or is mounted: the keys go along with theirs
                onItemRemoved: (index, item) => {
                    if (!item.activeFocus) return;
                    icons.gap = item.y;
                    icons.forceActiveFocus(item.focusReason);
                    Qt.callLater(icons.back, item.modelData, item.focusReason);
                }
            }
            Repeater { model: sidebar.headings; GroupHead {} }
        }
    }

    // A folder held over the rail can stay on it.
    FileDropArea {
        objectName: "pinArea"
        anchors.top: list.top
        anchors.topMargin: Math.min(list.height, icons.height)
        anchors.bottom: list.bottom
        width: parent.width
        transfer: sidebar.transfer
        pin: true
        onPinRequested: path => sidebar.pin(path)
    }

    Column {
        id: foot
        anchors.left: parent.left
        anchors.bottom: parent.bottom
        spacing: sidebar.mix(6, 2)
        RailButton {
            id: opener
            objectName: "sideToggle"
            glyph: "side"
            name: sidebar.open ? I18n.tr("Close side bar") : I18n.tr("Expand side bar")
            note: "F9"
            open: false
            onClicked: sidebar.toggled()
            // the small side bar in its sign fills as the real one opens
            Rectangle {
                parent: opener
                x: I18n.rtl ? parent.width - 13 - width : 13
                anchors.verticalCenter: parent.verticalCenter
                width: 4
                height: 11
                color: opener.hovered ? Lithic.fg : Lithic.fg3
                opacity: sidebar.near
            }
        }
        RailButton {
            objectName: "newTabButton"
            glyph: "add"
            name: I18n.tr("New Tab")
            note: "Ctrl+T"
            open: false
            onClicked: sidebar.newTabRequested("")
        }
        RailButton {
            objectName: "trashPlace"
            place: ({ label: I18n.tr("Trash"), glyph: "delete", path: Protocol.trashLocation })
            wash: true
            onClicked: sidebar.navigate(Protocol.trashLocation)
        }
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
                else if (entry.action === "removePlace") Config.unpinPlace(path);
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
