// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

pragma Singleton
import QtQuick
import QtCore
import Quickshell
import Lithic
import "../lib/viewsize.js" as ViewSize
import "../lib/places.js" as Places
import "../lib/side.js" as Side

QtObject {
    readonly property string version: "0.36.1"

    readonly property string viewSize: ViewSize.modes.indexOf(layout.viewSize) >= 0
        ? layout.viewSize : "large"
    readonly property int sizeStep: ViewSize.indexOf(viewSize) + 1
    readonly property int sizeCount: ViewSize.modes.length
    readonly property string sizeSummary: sizeStep + " / " + sizeCount
    readonly property bool sortAscending: layout.sortAscending
    readonly property string sortKey: ["type", "size", "modified", "owner", "permissions"].includes(layout.sortKey)
        ? layout.sortKey : "name"
    readonly property bool showHidden: layout.showHidden
    readonly property bool showPreview: layout.showDetails
    // pictures and text open in Ryofiles itself, not in their app
    readonly property bool openHere: layout.openHere
    readonly property real drawerShare: Math.max(0.3, Math.min(0.8, layout.drawerShare || 0.5))
    readonly property bool autoUpdate: layout.autoUpdate
    readonly property string searchScope: layout.searchScope === "everywhere"
        ? "everywhere" : "here"
    // Material's sidebar icon discs: wallpaper accent or fixed category hues
    readonly property string sidebarIconColours: layout.sidebarIconColours === "category"
        ? "category" : "wallpaper"

    id: config

    readonly property QtObject layout: QtObject {
        property bool gridView: true
        property bool detailsView: false
        property bool daysView: false
        property bool homeOverview: true
        property string viewSize: "large"
        property bool sortAscending: true
        property string sortKey: "name"
        property bool showHidden: false
        // named anew, so that everyone meets the details panel once
        property bool showDetails: true
        property bool openHere: true
        // how much of the window a drawer takes
        property real drawerShare: 0.5
        property bool autoUpdate: true
        property string searchScope: "here"
        property string sidebarIconColours: "wallpaper"
        property bool sideOpen: false
        property string sideShut: "[]"
        property string detailColumns: "name,type,size,modified"
        property string detailWidths: "{}"
        property string customPlaces: "[]"
        property string leftOff: "{}"
        property string trusted: "[]"
        property string shelf: "[]"
        property string beside: ""
    }

    // Kept in view.json. Qt's own Settings waits for the disk in the thread that draws,
    // up to a second at a time, so it only reads what an older Ryofiles left in view.ini.
    readonly property string _folder: (Quickshell.env("XDG_CONFIG_HOME") || (Quickshell.env("HOME") + "/.config")) + "/ryofiles/"
    readonly property var _names: Object.keys(layout).filter(name => name !== "objectName" && typeof layout[name] !== "function")
    readonly property Store _store: Store { path: config._folder + "view.json" }
    readonly property Timer _soon: Timer { interval: 300; onTriggered: config._save() }
    readonly property Component _older: Component { Settings { location: "file://" + encodeURI(config._folder) + "view.ini" } }
    function _save() {
        const all = {};
        for (const name of config._names) all[name] = layout[name];
        config._store.keep(JSON.stringify(all));
    }
    // before the window goes
    function settle() {
        if (config._soon.running) {
            config._soon.stop();
            config._save();
        }
        config._store.settle();
    }
    Component.onCompleted: {
        let saved = null;
        try {
            saved = JSON.parse(config._store.text());
        } catch (error) {
            const older = config._older.createObject(config);
            saved = {};
            for (const name of config._names) {
                const value = older.value(name), kind = typeof layout[name];
                if (value !== undefined && value !== null) saved[name] = kind === "boolean" ? String(value) === "true" : kind === "number" ? Number(value) : String(value);
            }
            older.destroy();
        }
        for (const name of config._names) {
            if (saved && typeof saved[name] === typeof layout[name] && saved[name] === saved[name]) layout[name] = saved[name];
            layout[name + "Changed"].connect(config._soon.restart);
        }
    }
    // the side bar: open or bare icons, and its groups that are folded
    readonly property bool sideOpen: layout.sideOpen
    readonly property var sideShut: Side.shut(layout.sideShut)
    function setSideOpen(open) { layout.sideOpen = !!open; }
    function setSideShut(group, shut) { layout.sideShut = Side.toggled(layout.sideShut, group, shut); }
    readonly property var pinnedPlaces: Places.parse(layout.customPlaces)
    // the ways to look at a folder
    readonly property int tilesLayout: 0
    readonly property int listLayout: 1
    readonly property int detailsLayout: -1
    readonly property int daysLayout: -2
    readonly property int currentLayout: layout.detailsView ? detailsLayout
        : layout.daysView ? daysLayout : layout.gridView ? tilesLayout : listLayout

    function layoutGlyph(value) {
        return value === detailsLayout ? "table_rows" : value === daysLayout ? "calendar_month"
            : value === tilesLayout ? "grid_view" : "view_list";
    }

    function chooseLayout(value) {
        layout.gridView = value !== listLayout;
        layout.daysView = value === daysLayout;
        layout.detailsView = value === detailsLayout;
    }

    // Home opens on what the reader did last, unless they want its files
    readonly property bool homeOverview: layout.homeOverview
    function setHomeOverview(on) {
        layout.homeOverview = !!on;
    }

    // the last folder the reader was in, and what they looked at there:
    // { path, file, kind, at }, kind of the file, at in seconds
    readonly property var leftOff: {
        try {
            const last = JSON.parse(layout.leftOff);
            return last && Places.valid(last.path) ? last : ({});
        } catch (error) {
            return ({});
        }
    }
    function setLeftOff(path, file, kind, at) {
        layout.leftOff = JSON.stringify({ path: path, file: file, kind: kind, at: at });
    }

    // repositories that may run their own programs when the reader commits
    readonly property var trusted: {
        try {
            const list = JSON.parse(layout.trusted);
            return Array.isArray(list) ? list.filter(Places.valid) : [];
        } catch (error) {
            return [];
        }
    }
    function trust(root) {
        if (!trusted.includes(root)) layout.trusted = JSON.stringify(trusted.concat([root]).slice(-100));
    }

    // the paths that lie on the shelf
    readonly property var shelf: {
        try {
            const list = JSON.parse(layout.shelf);
            return Array.isArray(list) ? list.filter(Places.valid) : [];
        } catch (error) {
            return [];
        }
    }
    function setShelf(paths) {
        layout.shelf = JSON.stringify(paths);
    }

    // the second folder, while one stands beside the first
    readonly property string beside: Places.valid(layout.beside) ? layout.beside : ""
    function setBeside(path) { layout.beside = path; }

    function pinPlace(path) {
        const next = Places.add(pinnedPlaces, path);
        if (next.length !== pinnedPlaces.length)
            layout.customPlaces = Places.serialize(next);
    }

    function unpinPlace(path) {
        layout.customPlaces = Places.serialize(Places.remove(pinnedPlaces, path));
    }

    // One owner for the token-derived base. The size module owns the ladder
    // and derives every dimension from these values.
    readonly property var viewBase: ({
        padding: 10,
        gap: LithicTokens.space.s2,
        label: LithicTokens.type.row.size,
        caption: LithicTokens.type.caption.size,
        detail: LithicTokens.type.detail.size,
        menuIcon: LithicTokens.size.menuIcon,
        rowGap: LithicTokens.space.s1,
        labelLine: LithicTokens.type.row.line,
        captionLine: LithicTokens.type.caption.line
    })

    readonly property var viewMetrics: ViewSize.metrics(viewSize, viewBase)
    readonly property var detailMetrics: ViewSize.detailsMetrics(viewSize, viewBase)

    function setSizeStep(step) {
        layout.viewSize = ViewSize.modeForStep(step);
    }

    function setSortAscending(ascending) {
        layout.sortAscending = !!ascending;
    }

    function setShowHidden(visible) {
        layout.showHidden = !!visible;
    }

    function setShowPreview(visible) {
        layout.showDetails = !!visible;
    }

    function setOpenHere(here) {
        layout.openHere = !!here;
    }

    function setDrawerShare(share) {
        layout.drawerShare = Math.max(0.3, Math.min(0.8, share));
    }

    function setAutoUpdate(enabled) {
        layout.autoUpdate = !!enabled;
    }

    function setSearchScope(scope) {
        layout.searchScope = scope === "everywhere" ? "everywhere" : "here";
    }

    function setSidebarIconColours(value) {
        layout.sidebarIconColours = value === "category" ? "category" : "wallpaper";
    }
}
