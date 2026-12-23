// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

pragma Singleton
import QtQuick
import QtCore
import Lithic
import "../lib/viewsize.js" as ViewSize
import "../lib/places.js" as Places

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
    readonly property bool autoUpdate: layout.autoUpdate
    readonly property string searchScope: layout.searchScope === "everywhere"
        ? "everywhere" : "here"
    // Material's sidebar icon discs: wallpaper accent or fixed category hues
    readonly property string sidebarIconColours: layout.sidebarIconColours === "category"
        ? "category" : "wallpaper"

    // Store only the requested layout. The visible count can change as the
    // pane resizes or the icon grows. Grid and Details keep the last List choice.
    readonly property Settings layout: Settings {
        location: StandardPaths.writableLocation(StandardPaths.GenericConfigLocation)
            + "/ryofiles/view.ini"
        property int listColumns: 2
        property bool gridView: true
        property bool detailsView: false
        property string viewSize: "large"
        property bool sortAscending: true
        property string sortKey: "name"
        property bool showHidden: false
        // named anew, so that everyone meets the details panel once
        property bool showDetails: true
        property bool openHere: true
        property bool autoUpdate: true
        property string searchScope: "here"
        property string sidebarIconColours: "wallpaper"
        property string detailColumns: "name,type,size,modified"
        property string detailWidths: "{}"
        property string customPlaces: "[]"
    }
    readonly property var pinnedPlaces: Places.parse(layout.customPlaces)
    readonly property int listColumns: ViewSize.listColumnCount(layout.listColumns)
    readonly property int detailsLayout: -1
    readonly property int currentLayout: layout.detailsView ? detailsLayout
        : layout.gridView ? 0 : listColumns
    readonly property int nextLayout: currentLayout === detailsLayout ? listColumns
        : currentLayout === 0 ? detailsLayout : 0

    function layoutGlyph(value) {
        return value === detailsLayout ? "table_rows" : value === 0 ? "grid_view" : "view_list";
    }

    function chooseLayout(value) {
        if (value > 0) layout.listColumns = value;
        layout.gridView = value === 0;
        layout.detailsView = value === detailsLayout;
    }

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

    function gridMetrics(width, itemCount, places) {
        return ViewSize.gridMetrics(width, viewSize, viewBase, itemCount, places);
    }

    function listMetrics(width) {
        return ViewSize.listMetrics(width, viewSize, viewBase, listColumns);
    }

    function setSizeStep(step) {
        layout.viewSize = ViewSize.modeForStep(step);
    }

    function setListColumns(columns) {
        layout.listColumns = ViewSize.listColumnCount(columns);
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
