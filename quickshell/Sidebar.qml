// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The places as bare icons. A name shows on hover, a right click has the rest,
// and files can be dropped on every one that is a folder.
import QtQuick
import QtQuick.Templates as T
import Quickshell
import Lithic
import Ryoku.Ui as Ui
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/places.js" as Places
import "lib/protocol.js" as Protocol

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
        { label: I18n.tr("Recent"), glyph: "history", hue: 3, path: "", recent: "7d" },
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
    readonly property var groups: [sidebar.places, sidebar.pins, sidebar.drives].filter(group => group.length > 0)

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
    }

    function closeMenus() {
        placeMenu.close();
        deviceMenu.close();
    }

    // Whether an icon stands for what the window shows now.
    function isOpen(place) {
        if (sidebar.recent && sidebar.recent !== "any") return !!place.recent;
        return !!place.path && sidebar.resolved(place.path) === sidebar.currentPath;
    }
    readonly property bool anyOpen: sidebar.groups.some(group => group.some(sidebar.isOpen))

    function step(from, by) {
        let next = from;
        do next = next.nextItemInFocusChain(by > 0);
        while (next && next !== from && !next.railButton);
        if (next) next.forceActiveFocus(Qt.TabFocusReason);
    }

    component RailButton: T.AbstractButton {
        id: button
        readonly property bool railButton: true
        property var place: ({})
        property string glyph: place.glyph || ""
        property string name: place.label || ""
        property bool open: sidebar.isOpen(place)
        property string note: ""
        signal contextRequested(real x, real y)

        width: 38
        height: 38
        hoverEnabled: true
        focusPolicy: Qt.TabFocus
        Accessible.name: name
        opacity: place.device && place.device.mounted === false ? 0.55 : 1
        Keys.onUpPressed: sidebar.step(button, -1)
        Keys.onDownPressed: sidebar.step(button, 1)

        background: Item {
            CutRect {
                anchors.fill: parent
                part: "iconButton"
                fill: Lithic.stateFill("transparent", Lithic.fg, button.hovered || button.visualFocus, button.down, button.visualFocus)
                pressSource: button
                pressInk: Lithic.fg
                ChiselColorBehavior on fill { duration: button.hovered ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut }
            }
            FocusRing { anchors.fill: parent; anchors.margins: -outset; keyboardFocusVisible: button.visualFocus; part: "iconButton" }
        }
        contentItem: Item {
            scale: button.down ? 0.86 : button.hovered ? 1.1 : 1
            Behavior on scale { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutBack } }
            Sign {
                scale: button.nod
                anchors.centerIn: parent
                visible: button.glyph !== ""
                name: button.glyph
                size: 20
                ink: button.open ? Tone.accent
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
                ink: button.open ? Tone.accent : button.hovered ? Lithic.fg : Lithic.fg3
            }
        }
        // the place that opens gives a short nod
        property real nod: 1
        readonly property string _nod: Clock.name()
        onOpenChanged: if (open) Clock.run(_nod, Clock.small, v => button.nod = 0.7 + 0.3 * v)
        Component.onDestruction: Clock.stop(_nod)
        Tooltip {
            parent: sidebar.stage
            anchorItem: button
            text: button.note ? button.name + "  ·  " + button.note : button.name
            visible: button.hovered && sidebar.transfer.enabled && !placeMenu.visible && !deviceMenu.visible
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

    // One list of the rail. Each keeps its own rows: a drive whose free space changes
    // must not build the places anew under the pointer.
    component RailGroup: Column {
        id: group
        property var rows: []
        visible: rows.length > 0
        spacing: 6
        topPadding: 12
        Repeater {
            model: group.rows
            RailButton {
                id: item
                required property var modelData
                readonly property var device: modelData.device || null
                place: modelData
                objectName: device ? "deviceRow" : "place-" + modelData.path
                note: !device ? "" : device.mounted === false ? I18n.tr("not mounted")
                    : device.free ? I18n.tr("%1 free").arg(device.free) : device.size || ""
                FileDropArea {
                    anchors.fill: parent
                    transfer: sidebar.transfer
                    folder: item.modelData.path && (!item.device || item.device.mounted !== false)
                        ? sidebar.resolved(item.modelData.path) : ""
                }
                onClicked: {
                    if (device && device.mounted === false && device.device) sidebar.mountPromptRequested(device);
                    else if (modelData.path) sidebar.navigate(modelData.path);
                    else if (modelData.recent) sidebar.recentRequested(modelData.recent);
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
                    if (!modelData.path) return;
                    sidebar.contextMenuOpened();
                    sidebar.openMenuAt(item, x, y);
                    sidebar.menuPath = modelData.path;
                    sidebar.menuCustom = !!modelData.custom;
                    if (placeMenu.opened) placeMenu.placeAtAnchor();
                    placeMenu.open();
                }
            }
        }
    }

    Flickable {
        id: list
        anchors.top: parent.top
        anchors.bottom: foot.top
        anchors.bottomMargin: 8
        width: parent.width
        contentHeight: icons.height
        clip: contentHeight > height
        interactive: contentHeight > height
        boundsBehavior: Flickable.StopAtBounds

        Ui.WheelScroll { acceptedDevices: PointerDevice.Mouse }
        PadScroll {}

        Column {
            id: icons
            anchors.horizontalCenter: parent.horizontalCenter
            spacing: 6
            RailGroup { rows: sidebar.places; topPadding: 0 }
            RailGroup { rows: sidebar.pins }
            RailGroup { rows: sidebar.drives }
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
        anchors.horizontalCenter: parent.horizontalCenter
        anchors.bottom: parent.bottom
        spacing: 6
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
