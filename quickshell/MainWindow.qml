// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Ryofiles main window. Top: toolbar (rail toggle, back, forward, path, search, menu).
// Below: Places rail on the left, file list on the right.
// Draws in the shell's live design.

import QtQuick
import QtQuick.Templates as T
import Quickshell
import Quickshell.Io
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "nav"
import "lib/files.js" as Files
import "lib/details.js" as Details
import "lib/search.js" as FileSearch
import "lib/clipboard.js" as Clipboard
import "lib/history.js" as History
import "lib/conflict.js" as Conflict
import "lib/selection.js" as Selection
import "lib/operations.js" as Operations
import "lib/progress.js" as Progress
import "lib/properties.js" as Properties
import "lib/protocol.js" as Protocol
import "lib/prefetch.js" as Prefetch
import "lib/reader.js" as Reader
import "lib/session.js" as Session

DesignScope {
    id: window

    // Arabic, Persian and Hebrew read right to left. The shell already owns
    // the language, so we only inherit its direction and let Qt mirror anchors
    // and rows. Hover and selection washes span the full row, so they stay
    // under the text in either direction.
    LayoutMirroring.enabled: I18n.rtl
    LayoutMirroring.childrenInherit: true

    // ── SPACING: change these numbers to change the gaps ───────────────
    readonly property real windowPadding: FrameMetrics.windowPadding
    readonly property real toolbarGap: FrameMetrics.toolbarGap
    readonly property real sidebarGap: FrameMetrics.sidebarGap
    readonly property real fieldGap: FrameMetrics.fieldGap
    readonly property real toolbarGroupGap: FrameMetrics.toolbarGroupGap
    readonly property int fieldHeight: Tone.fieldHeight
    readonly property bool gridView: Config.currentLayout === 0
    readonly property bool detailsView: Config.currentLayout === Config.detailsLayout
    readonly property Item activeListing: detailsView ? fileDetails : gridView ? fileGrid : fileList
    readonly property bool sortAscending: Config.sortAscending
    // Leaving Compact closes the drawer that belongs to it.
    onIsCompactChanged: if (!window.isCompact) nav.drawerOpen = false

    readonly property real sidebarExpandedWidth: FrameMetrics.sidebarTreeWidth
    readonly property int headInset: LithicTokens.size.headerSide
    // One text style for every piece of text in the file header, the Hub
    // masthead's role: small mono, uppercase, tracked.
    readonly property string headerTextRole: "monoSm"
    readonly property real headerTextTracking: 1.4
    readonly property int headerTextLine: LithicTokens.type.monoSm.line
    // Title line, an 8px gap, then the ruler: the Hub's tick-ruler spacing.
    // Outside the engraved style the file header is the Hub's plain bar.
    readonly property real fileHeaderHeight: Tone.engraved
        ? LithicTokens.size.headerTop + headerTextLine + LithicTokens.space.s2 + 7 + 2
        : Tone.topBarHeight

    // ── responsive frame classes ────────────────────────────────────────
    // Ryotunes 2.0.0 (look/geometry.go): Compact < 760, Medium 760–1099,
    // Expanded >= 1100 dp. Compact uses an overlay drawer; Wide and Medium
    // share the same tree, which the toggle closes fully.
    readonly property bool isCompact: width < FrameMetrics.compactMax
    readonly property bool isMedium: width >= FrameMetrics.compactMax && width < FrameMetrics.mediumMax
    readonly property bool isExpanded: width >= FrameMetrics.mediumMax
    readonly property int contentInset: isExpanded ? FrameMetrics.contentInsetExpanded
        : (isMedium ? FrameMetrics.contentInsetMedium : FrameMetrics.contentInsetCompact)

    // ── sidebar state ───────────────────────────────────────────────────
    // Wide and Medium close the sidebar fully; Compact uses the overlay
    // drawer. One object owns the state and every value derived from it.
    QtObject {
        id: nav
        property bool collapsed: false
        property bool drawerOpen: false
        property real fold: 0
        onCollapsedChanged: nav.fold = nav.collapsed ? 1 : 0
        Behavior on fold { NumberAnimation { duration: Tone.unfold; easing.type: Easing.OutCubic } }
        readonly property bool hidden: window.isCompact || nav.collapsed
        readonly property real width: window.isCompact ? 0
            : FrameMetrics.sidebarTreeWidth * (1 - nav.fold)
        readonly property real expandedLeft: FrameMetrics.sidebarTreeWidth + window.windowPadding
        readonly property real collapsedLeft: window.contentInset + FrameMetrics.toolbarBrandRoom
        readonly property real toolbarLeft: window.isCompact ? window.contentInset
            : expandedLeft + (collapsedLeft - expandedLeft) * nav.fold
    }
    readonly property var roles: { Lithic.source; Lithic.mode; Lithic.contrast; Lithic.tint; return Lithic.rolesFor(lithicDesign); }
    readonly property var planes: Lithic.planes(lithicDesign, roles)

    // A design fixture, no longer rendered. A failed read leaves the pane
    // empty with a notice, so sample rows can never be mistaken for files.
    // The block stays because a backend test guards these sentinel paths.
    readonly property var staticFiles: [
        // Display only. The NUL path keeps these rows from ever becoming a
        // usable operation target; the backend rejects NUL paths outright.
        { name: "Documents", detail: "Folder", icon: "folder-documents", path: "\u0000fallback" },
        { name: "Pictures", detail: "Folder", icon: "folder-images", path: "\u0000fallback" },
        { name: "Music", detail: "Folder", icon: "folder-music", path: "\u0000fallback" },
        { name: "roadmap.md", detail: "Text file", icon: "text-x-generic", path: "\u0000fallback" },
        { name: "photo.png", detail: "Image", icon: "image-x-generic", path: "\u0000fallback" },
        { name: "archive.zip", detail: "Archive", icon: "package-x-generic", path: "\u0000fallback" }
    ]
    property var files: []
    property var devices: []
    property bool devicesBusy: false
    property var ejectTarget: null
    property var mountTarget: null
    readonly property bool windowActive: Window.window ? Window.window.active : false
    // The attached Window.window only resolves on Items, so keep the root's
    // window here for the closing handler below.
    readonly property var appWindow: Window.window
    readonly property string folderId: {
        const parts = String(window.currentPath).split("/").filter(p => p !== "");
        const raw = (parts.length > 0 ? parts[parts.length - 1] : "ryofiles").toUpperCase();
        // Code 39 only draws this set, and a long name would overrun the
        // colophon, so keep the id to a short barcode-safe form.
        const safe = raw.replace(/[^0-9A-Z\-. ]/g, "").slice(0, 24);
        return safe !== "" ? safe : "RYOFILES";
    }
    // The plain title bar names the open folder the way the Hub's bar names
    // the page.
    readonly property string folderTitle: {
        if (window.currentPath === Protocol.trashLocation) return I18n.tr("Trash");
        const parts = String(window.currentPath).split("/").filter(p => p !== "");
        return parts.length > 0 ? parts[parts.length - 1] : "Ryofiles";
    }
    property string currentPath: "~"
    readonly property bool atTrash: window.currentPath === Protocol.trashLocation
    // Each tab keeps its own folder, history, listing, filter and selection.
    // The live properties above are the active tab's copy; _syncActiveTab
    // writes them back whenever they change.
    property var tabs: [{
        id: 1, title: "Home", path: "~",
        history: ["~"], historyIndex: 0, files: [],
        searchText: "", searchBarOpen: false, selectedPaths: [], selectionAnchor: "",
        searchActive: false, searchResults: [], searchRoot: "",
        searchTruncated: false, searchContentSkipped: 0, searchPending: false,
        searchFilters: { type: "any", minSize: "", maxSize: "", date: "any", content: "" }
    }]
    property int activeTabId: 1
    property int nextTabId: 2
    readonly property string homePath: Quickshell.env("HOME") || "~"
    readonly property string sessionPath: (Quickshell.env("XDG_CONFIG_HOME")
        || (Quickshell.env("HOME") + "/.config")) + "/ryofiles/session.json"
    property bool _sessionReady: false
    property bool _savingSession: false
    property bool _restoredSession: false
    property var _restoreSearchPending: ({})
    property var _listingOwners: ({})
    property var _tabListingPending: ({})
    property bool _switchingTab: false
    // Recursive search state belongs to the active tab too. The folder
    // listing stays in `files`; search results replace what is shown.
    property bool searchActive: false
    property bool searchBarOpen: false
    property var searchResults: []
    property string searchRoot: ""
    property bool searchTruncated: false
    property int searchContentSkipped: 0
    property bool searchPending: false
    property var searchFilters: ({ type: "any", minSize: "", maxSize: "", date: "any", content: "" })
    readonly property string searchScope: Config.searchScope
    // Tests point this at a scratch folder so Everywhere never walks the real
    // filesystem; the app searches from the root, as Dolphin's Everywhere does.
    property string everywhereRoot: "/"
    property var _searchOwners: ({})
    property var _tabSearchPending: ({})
    Timer {
        id: searchDebounce
        interval: 500
        repeat: false
        onTriggered: window.commitSearch()
    }
    // Live refresh: one inotify watch on the active folder. A change triggers
    // a debounced listing refresh and drops cached previews for touched files.
    property string watchedPath: ""
    property bool watchUnsupported: false
    property bool liveRefreshPending: false
    property bool liveSelectedChanged: false
    readonly property bool tabBarVisible: window.tabs.length > 1
    readonly property real tabBarHeight: window.tabBarVisible ? Tone.tabsHeight : 0
    readonly property real tabBarTop: window.fieldHeight + window.toolbarGap
    readonly property real panesTop: window.tabBarTop
        + (window.tabBarVisible ? window.tabBarHeight + window.toolbarGap : 0)
    onCurrentPathChanged: {
        window.typedName = "";
        window._syncActiveTab();
    }
    onHistoryChanged: window._syncActiveTab()
    onHistoryIndexChanged: window._syncActiveTab()
    onSearchTextChanged: window._syncActiveTab()
    onFilesChanged: window._syncActiveTab()
    onSelectionAnchorChanged: window._syncActiveTab()
    onSearchActiveChanged: window._syncActiveTab()
    onSearchResultsChanged: window._syncActiveTab()
    onSearchRootChanged: window._syncActiveTab()
    onSearchTruncatedChanged: window._syncActiveTab()
    onSearchContentSkippedChanged: window._syncActiveTab()
    onSearchPendingChanged: window._syncActiveTab()
    onSearchFiltersChanged: window._syncActiveTab()
    onSearchBarOpenChanged: window._syncActiveTab()
    property bool usingBackend: false
    property string notice: ""
    property bool noticeIsError: false
    property var tasks: []
    // An update waits for running operations to finish before applying, so
    // the shell reload it triggers never interrupts a copy in flight.
    property bool updatePending: false
    readonly property bool updateBusy: createDialog.busy || window.tasks.some(task => !task.finished)
    property int nextTaskId: 1
    property real nowMs: Date.now()
    property string operationKind: ""
    property string operationPath: ""
    property var selectedPaths: []
    // the item the arrow keys move from
    property string cursorPath: ""
    // what to do once a folder that was asked for has arrived
    property var arrival: null
    readonly property var highlighted: selectionBox.dragging ? selectionBox.preview : new Set(window.selectedPaths)
    // cut files fade until they are pasted
    readonly property var cutPaths: new Set(window.clipboard && window.clipboard.mode === "cut" ? window.clipboard.paths : [])
    readonly property string selectedPath: window.selectedPaths.length
        ? window.selectedPaths[window.selectedPaths.length - 1] : ""
    readonly property var selectedEntry: {
        if (window.selectedPaths.length !== 1) return null;
        return window.findEntry(window.selectedPaths[0]);
    }
    function findEntry(path) {
        const source = window.searchActive ? window.searchResults : window.files;
        for (let i = 0; i < source.length; i++) {
            if (source[i].path === path) return source[i];
        }
        return null;
    }
    readonly property bool previewPaneVisible: Config.showPreview && !window.isCompact
    property int previewRefresh: 0
    property string selectionAnchor: ""
    property var pendingPaths: []
    property var _conflictQueue: []
    property var _conflictActive: null
    property var selectedStats: null
    property var selectedFolderSize: null
    property bool propertiesPending: false
    // A note, not a security decision. The backend validates every path again
    // when the paste command arrives, so QML only remembers what to ask for.
    property var clipboard: null
    property bool desktopClipboardFiles: false
    property bool desktopClipboardOwn: false
    // Session-only undo/redo stack for renames, same-filesystem moves,
    // Trash actions, creations, copies, links and permission changes.
    property var operationHistory: History.make()
    property bool undoBusy: false
    readonly property bool canUndo: !window.undoBusy && History.canUndo(window.operationHistory)
    readonly property bool canRedo: !window.undoBusy && History.canRedo(window.operationHistory)
    function historyLabel(undo, entry) {
        if (!entry) return undo ? I18n.tr("Undo") : I18n.tr("Redo");
        if (entry.kind === "rename")
            return undo ? I18n.tr("Undo Rename") : I18n.tr("Redo Rename");
        if (entry.kind === "move")
            return undo ? I18n.tr("Undo Move") : I18n.tr("Redo Move");
        if (entry.kind === "trash")
            return undo ? I18n.tr("Undo Trash") : I18n.tr("Redo Trash");
        if (entry.kind === "restore")
            return undo ? I18n.tr("Undo Restore") : I18n.tr("Redo Restore");
        if (entry.kind === "create")
            return undo ? I18n.tr("Undo Create") : I18n.tr("Redo Create");
        if (entry.kind === "copy")
            return undo ? I18n.tr("Undo Copy") : I18n.tr("Redo Copy");
        if (entry.kind === "link")
            return undo ? I18n.tr("Undo Link") : I18n.tr("Redo Link");
        if (entry.kind === "permissions")
            return undo ? I18n.tr("Undo Permissions") : I18n.tr("Redo Permissions");
        return undo ? I18n.tr("Undo") : I18n.tr("Redo");
    }
    readonly property string undoLabel: window.historyLabel(true, History.peekUndo(window.operationHistory))
    readonly property string redoLabel: window.historyLabel(false, History.peekRedo(window.operationHistory))
    readonly property real statusBarHeight: LithicTokens.size.headerTop

    function refreshSelectedStats() {
        window.selectedFolderSize = null;
        window.selectedStats = null;
        const paths = window.selectedPaths;
        if (paths.length !== 1) return;
        const expected = paths[0];
        Backend.stat([expected], function (stats) {
            if (window.selectedPaths.length !== 1 || window.selectedPaths[0] !== expected) return;
            const stat = stats[0] || null;
            window.selectedStats = stat;
            if (!stat || stat.error || stat.kind !== "dir") return;
            Backend.folderSize([expected], function (sizes) {
                if (window.selectedPaths.length !== 1 || window.selectedPaths[0] !== expected) return;
                window.selectedFolderSize = sizes[0] || null;
            });
        });
    }

    onSelectedPathsChanged: {
        window._syncActiveTab();
        if (fileDrag.active) fileDrag.cancel();
        window.refreshSelectedStats();
    }

    readonly property string statusText: {
        if (window.searchActive) {
            if (window.searchPending) return I18n.tr("Searching...");
            const count = window.searchResults.length;
            let text = count === 1 ? I18n.tr("1 result") : I18n.tr("%1 results").arg(count);
            if (window.searchTruncated) text += "    " + I18n.tr("Results are incomplete");
            if (window.searchContentSkipped > 0)
                text += "    " + I18n.tr("Skipped %1 large files for content").arg(window.searchContentSkipped);
            return text;
        }
        const count = window.shownFiles.length;
        const hidden = window.files.length - count;
        const text = count === 1 ? I18n.tr("1 item") : I18n.tr("%1 items").arg(count);
        return hidden > 0 && !window.showHidden ? text + "    " + I18n.tr("%1 hidden").arg(hidden) : text;
    }

    readonly property string selectionStatus: {
        if (selectionBox.dragging)
            return I18n.tr("%1 selected").arg(selectionBox.preview.size);
        if (window.notice.length > 0)
            return window.notice;
        if (window.propertiesPending)
            return I18n.tr("Calculating...");
        if (window.selectedPaths.length > 1)
            return I18n.tr("%1 selected").arg(window.selectedPaths.length);
        if (window.selectedPaths.length !== 1) {
            if (window.activeListing === fileList && fileList.sizing.columns < Config.listColumns)
                return I18n.tr("Showing %1 of %2 columns")
                    .arg(fileList.sizing.columns).arg(Config.listColumns);
            return "";
        }
        const stat = window.selectedStats;
        if (!window.selectedPath || !stat || stat.error) return "";
        const name = Files.basename(stat.path);
        const folder = stat.kind === "dir";
        let size = stat.size;
        if (folder && window.selectedFolderSize && !window.selectedFolderSize.error)
            size = window.selectedFolderSize.size;
        const label = folder && !window.selectedFolderSize
            ? I18n.tr("Calculating...") : Files.formatSize(size);
        return name + "    " + label + "    " + Files.formatDate(stat.modified);
    }

    function refreshListing(path) {
        return window._requestListing(path || window.currentPath, window.activeTabId);
    }

    function emptySearchFilters() {
        return FileSearch.emptyFilters();
    }

    function searchRootFor(scope) {
        return scope === "everywhere" ? (window.everywhereRoot || "/") : window.currentPath;
    }

    function _stopSearchDebounce() {
        searchDebounce.stop();
    }

    function openSearchBar(selectAll) {
        if (window.atTrash) {
            window.setNotice(I18n.tr("Search works in local folders"), true);
            return;
        }
        if (!window.searchBarOpen) {
            window.searchBarOpen = true;
            window._syncActiveTab();
        }
        Qt.callLater(() => searchBar.focusField(!!selectAll));
    }

    function commitSearch() {
        if (window.atTrash) return;
        const query = window.searchText || "";
        const filters = window.searchFilters || window.emptySearchFilters();
        if (String(query).trim() === "" && !FileSearch.hasFilters(filters)) {
            if (window.searchActive) {
                window._cancelSearchForTab(window.activeTabId);
                window.searchActive = false;
                window.searchResults = [];
                window.searchRoot = "";
                window.searchTruncated = false;
                window.searchContentSkipped = 0;
                window.searchPending = false;
                window._syncActiveTab();
                window.refreshListing();
            }
            return;
        }
        window.runSearch(query, filters, false);
    }

    function runSearch(query, filters, keepSelection) {
        if (window.atTrash) return;
        const root = window.searchRootFor(window.searchScope);
        if (!root || root.charAt(0) !== "/") {
            window.setNotice(I18n.tr("Search works in local folders"), true);
            return;
        }
        const activeFilters = filters ? Object.assign({}, filters) : window.emptySearchFilters();
        const fields = FileSearch.request(query, activeFilters, window.showHidden, Date.now());
        if (!fields) {
            window.setNotice(I18n.tr("Enter a search term or choose a filter"), true);
            return;
        }
        const owner = window.activeTabId;
        const hadResults = window.searchActive && keepSelection;
        window._cancelSearchForTab(owner);
        if (!keepSelection) window.clearSelection();
        Backend.cancelThumbnails();
        Backend.resetThumbnails();
        window.previewRefresh++;
        window.searchText = query || "";
        window.searchFilters = activeFilters;
        window.searchRoot = root;
        window.searchActive = true;
        window.searchBarOpen = true;
        window.searchPending = true;
        if (!hadResults) {
            window.searchResults = [];
            window.searchTruncated = false;
            window.searchContentSkipped = 0;
        }
        let requestId = 0;
        let syncFailure = "";
        let syncCode = "";
        requestId = Backend.search(root, fields, result => window._applySearch(owner, requestId, result),
            (message, code) => {
                if (requestId === 0) {
                    syncFailure = message || "";
                    syncCode = code || "";
                    return;
                }
                window._failSearch(owner, requestId, message, code);
            });
        if (syncFailure !== "" || syncCode !== "") {
            window.searchPending = false;
            window.searchActive = false;
            window.searchResults = [];
            window.searchRoot = "";
            window.setNotice(syncFailure || I18n.tr("Search failed"), true);
            window._syncActiveTab();
            return;
        }
        window._searchOwners[requestId] = owner;
        window._tabSearchPending[owner] = requestId;
        window._syncActiveTab();
    }

    // Enter or Down in the search field goes to the first result.
    property bool _pickFirst: false

    function _applySearch(ownerId, id, result) {
        delete window._searchOwners[id];
        if (window._tabSearchPending[ownerId] !== id) return;
        delete window._tabSearchPending[ownerId];
        const decorated = Files.decorate(result.entries || []);
        const state = {
            searchActive: true, searchPending: false, searchResults: decorated,
            searchRoot: result.path || window.searchRoot,
            searchTruncated: !!result.truncated,
            searchContentSkipped: result.contentSkipped || 0
        };
        if (ownerId === window.activeTabId) {
            window.searchPending = false;
            window.searchResults = decorated;
            window.searchRoot = state.searchRoot;
            window.searchTruncated = state.searchTruncated;
            window.searchContentSkipped = state.searchContentSkipped;
            window.searchActive = true;
            if (window._pickFirst) window.moveCursor("home", false);
            window._pickFirst = false;
            window._syncActiveTab();
            return;
        }
        window.tabs = window.tabs.map(tab => tab.id === ownerId
            ? Object.assign({}, tab, state) : tab);
    }

    function _failSearch(ownerId, id, message, code) {
        delete window._searchOwners[id];
        if (window._tabSearchPending[ownerId] !== id) return;
        delete window._tabSearchPending[ownerId];
        const state = {
            searchActive: false, searchPending: false, searchResults: [],
            searchRoot: "", searchTruncated: false, searchContentSkipped: 0
        };
        if (ownerId === window.activeTabId) {
            window.searchActive = false;
            window.searchPending = false;
            window.searchResults = [];
            window.searchRoot = "";
            window.searchTruncated = false;
            window.searchContentSkipped = 0;
            if (code !== "cancelled") window.setNotice(message || I18n.tr("Search failed"), true);
            window._syncActiveTab();
            return;
        }
        window.tabs = window.tabs.map(tab => tab.id === ownerId
            ? Object.assign({}, tab, state) : tab);
    }

    function _cancelSearchForTab(tabId) {
        const id = window._tabSearchPending[tabId];
        if (id === undefined) return;
        delete window._tabSearchPending[tabId];
        delete window._searchOwners[id];
        Backend.cancel(id);
        if (tabId === window.activeTabId) window.searchPending = false;
    }

    function clearSearch() {
        window._stopSearchDebounce();
        window._cancelSearchForTab(window.activeTabId);
        window.searchActive = false;
        window.searchResults = [];
        window.searchRoot = "";
        window.searchTruncated = false;
        window.searchContentSkipped = 0;
        window.searchPending = false;
        window.searchFilters = window.emptySearchFilters();
        window.searchText = "";
        window.searchBarOpen = false;
        searchBar.closeFilterPopup();
        if (searchBar.searchField.activeFocus) fileListPane.forceActiveFocus();
        window.clearSelection();
        window._syncActiveTab();
        window.refreshListing();
    }

    function _resetSearchState() {
        window._stopSearchDebounce();
        window._cancelSearchForTab(window.activeTabId);
        window.searchActive = false;
        window.searchResults = [];
        window.searchRoot = "";
        window.searchTruncated = false;
        window.searchContentSkipped = 0;
        window.searchPending = false;
        window.searchFilters = window.emptySearchFilters();
        window.searchBarOpen = false;
        searchBar.closeFilterPopup();
        if (searchBar.searchField.activeFocus) fileListPane.forceActiveFocus();
        window._syncActiveTab();
    }

    // Operations refresh whichever view is showing: the folder listing or the
    // active recursive search.
    function refreshCurrentView(keepSelection = false) {
        if (window.searchActive) {
            window.runSearch(window.searchText, window.searchFilters, keepSelection);
            return -1;
        }
        return window.refreshListing();
    }

    function _stopLiveRefresh() {
        liveRefreshTimer.stop();
        window.liveRefreshPending = false;
        window.liveSelectedChanged = false;
    }

    function syncWatch() {
        const path = window.currentPath;
        const canWatch = !window.atTrash && typeof path === "string" && path.charAt(0) === "/";
        if (!canWatch || window.watchedPath !== path) window._stopLiveRefresh();
        if (!canWatch) {
            if (window.watchedPath !== "") {
                window.watchedPath = "";
                Backend.unwatchDir();
            }
            return;
        }
        if (window.watchUnsupported || window.watchedPath === path) return;
        window.watchedPath = path;
        Backend.watchDir(path, result => {
            if (window.watchedPath !== path) return;
            if (!result || !result.watching) window.watchedPath = "";
        }, (message, code) => {
            if (window.watchedPath !== path) return;
            window.watchedPath = "";
            if (code === "unknown_command") window.watchUnsupported = true;
        });
    }

    function applyLiveRefresh() {
        if (!window.liveRefreshPending) return;
        window.liveRefreshPending = false;
        if (window.liveSelectedChanged) {
            window.liveSelectedChanged = false;
            window.previewRefresh++;
            window.refreshSelectedStats();
        }
        const id = window.refreshCurrentView(true);
        if (id) window.partialRefresh = id;
    }

    // Record which tab owns a listing request so an older or background reply
    // can never overwrite the wrong tab. The newest request for a tab wins.
    function _requestListing(path, tabId) {
        const target = path || window.currentPath;
        const owner = tabId || window.activeTabId;
        const id = target === Protocol.trashLocation ? Backend.listTrash() : Backend.listDir(target);
        window._listingOwners[id] = owner;
        window._tabListingPending[owner] = id;
        return id;
    }

    function tabTitle(path) {
        if (path === Protocol.trashLocation) return I18n.tr("Trash");
        if (!path) return I18n.tr("New Tab");
        const parts = String(path).split("/").filter(part => part !== "");
        return parts.length > 0 ? parts[parts.length - 1] : "/";
    }

    function _syncActiveTab() {
        if (window._switchingTab) return;
        const next = [];
        for (let i = 0; i < window.tabs.length; i++) {
            const tab = window.tabs[i];
            if (tab.id !== window.activeTabId) {
                next.push(tab);
                continue;
            }
            next.push(Object.assign({}, tab, {
                title: window.tabTitle(window.currentPath),
                path: window.currentPath,
                history: window.history.slice(),
                historyIndex: window.historyIndex,
                files: window.files,
                searchText: window.searchText,
                searchBarOpen: window.searchBarOpen,
                selectedPaths: window.selectedPaths.slice(),
                selectionAnchor: window.selectionAnchor,
                searchActive: window.searchActive,
                searchResults: window.searchResults.slice(),
                searchRoot: window.searchRoot,
                searchTruncated: window.searchTruncated,
                searchContentSkipped: window.searchContentSkipped,
                searchPending: window.searchPending,
                searchFilters: Object.assign({}, window.searchFilters)
            }));
        }
        window.tabs = next;
        if (!window._savingSession) window.scheduleSessionSave();
    }

    function _loadTab(tab) {
        window._stopSearchDebounce();
        searchBar.closeFilterPopup();
        window._switchingTab = true;
        window.activeTabId = tab.id;
        window.currentPath = tab.path;
        window.history = (tab.history && tab.history.length ? tab.history : [tab.path]).slice();
        window.historyIndex = Math.max(0, Math.min(tab.historyIndex || 0, window.history.length - 1));
        window.files = tab.files || [];
        window.searchText = tab.searchText || "";
        window.searchBarOpen = !!tab.searchBarOpen;
        window.searchActive = !!tab.searchActive;
        window.searchResults = (tab.searchResults || []).slice();
        window.searchRoot = tab.searchRoot || "";
        window.searchTruncated = !!tab.searchTruncated;
        window.searchContentSkipped = tab.searchContentSkipped || 0;
        window.searchPending = !!tab.searchPending;
        window.searchFilters = Object.assign({}, tab.searchFilters || window.emptySearchFilters());
        // Restore selection after the search state, so the visibility prune
        // does not see the previous tab's results against the new selection.
        window.selectedPaths = (tab.selectedPaths || []).slice();
        window.selectionAnchor = tab.selectionAnchor || "";
        window._switchingTab = false;
        if (!window.searchBarOpen && searchBar.searchField.activeFocus)
            fileListPane.forceActiveFocus();
        window._stopLiveRefresh();
        Backend.cancelThumbnails();
        Backend.resetThumbnails();
        window.previewRefresh++;
        window.refreshListing(tab.path);
        if (window._restoreSearchPending[tab.id]) {
            delete window._restoreSearchPending[tab.id];
            if (tab.path !== Protocol.trashLocation
                && (String(tab.searchText || "").trim() !== ""
                    || FileSearch.hasFilters(tab.searchFilters)))
                window.runSearch(tab.searchText, tab.searchFilters, true);
        }
    }

    function newTab(path) {
        const dest = path || window.currentPath;
        const seed = dest === window.currentPath ? window.files : [];
        window._syncActiveTab();
        const id = window.nextTabId++;
        const tab = {
            id: id, title: window.tabTitle(dest), path: dest,
            history: [dest], historyIndex: 0, files: seed,
            searchText: "", searchBarOpen: false, selectedPaths: [], selectionAnchor: "",
            searchActive: false, searchResults: [], searchRoot: "",
            searchTruncated: false, searchContentSkipped: 0, searchPending: false,
            searchFilters: window.emptySearchFilters()
        };
        window.tabs = window.tabs.concat([tab]);
        window._loadTab(tab);
        return id;
    }

    function selectTab(id) {
        if (id === window.activeTabId) return;
        let target = null;
        for (let i = 0; i < window.tabs.length; i++) {
            if (window.tabs[i].id === id) target = window.tabs[i];
        }
        if (!target) return;
        window._syncActiveTab();
        window._loadTab(target);
    }

    function stepTab(direction) {
        if (window.tabs.length < 2) return;
        const index = window.tabs.findIndex(tab => tab.id === window.activeTabId);
        if (index < 0) return;
        const next = (index + direction + window.tabs.length) % window.tabs.length;
        window.selectTab(window.tabs[next].id);
    }

    function closeTab(id) {
        if (window.tabs.length <= 1) return;
        const index = window.tabs.findIndex(tab => tab.id === id);
        if (index < 0) return;
        window._syncActiveTab();
        const wasActive = id === window.activeTabId;
        window._cancelSearchForTab(id);
        const remaining = window.tabs.filter(tab => tab.id !== id);
        window.tabs = remaining;
        if (!wasActive) return;
        window._loadTab(remaining[Math.min(index, remaining.length - 1)]);
    }

    function moveTab(id, toIndex) {
        window._syncActiveTab();
        const from = window.tabs.findIndex(tab => tab.id === id);
        if (from < 0) return;
        const target = Math.max(0, Math.min(toIndex, window.tabs.length - 1));
        if (target === from) return;
        const next = window.tabs.slice();
        const moved = next.splice(from, 1)[0];
        next.splice(target, 0, moved);
        window.tabs = next;
        window.scheduleSessionSave();
    }

    function chooseLayout(columns) {
        fileListPane.forceActiveFocus();
        if (columns === Config.currentLayout) return;
        const source = window.activeListing;
        const first = source === fileDetails ? fileDetails.firstRow
            : Math.max(0, Math.floor((source.contentY - source.originY) / source.cellHeight))
                * source.sizing.columns;
        const entry = window.shownFiles[first];
        const files = window.filteredFiles;
        Config.chooseLayout(columns);
        const target = window.activeListing;

        // A different sort key can move the first visible file to another row.
        Qt.callLater(() => {
            if (!entry || !target.visible || files !== window.filteredFiles) return;
            const index = window.shownFiles.indexOf(entry);
            if (index < 0) return;
            if (target === fileDetails) fileDetails.reveal(index);
            else target.positionViewAtIndex(index, GridView.Beginning);
        });
    }

    function setNotice(text, isError) {
        window.notice = text || "";
        window.noticeIsError = !!isError;
    }

    function startTask(kind, label, total) {
        const id = window.nextTaskId++;
        window.tasks = Progress.start(window.tasks, id, kind, label, total, Date.now());
        return id;
    }

    function advanceTask(id, amount) {
        window.tasks = Progress.advance(window.tasks, id, amount);
    }

    function finishTask(id, ok) {
        window.tasks = Progress.finish(window.tasks, id, ok, Date.now());
    }

    // How to stop each running task, by task id.
    property var _taskStops: ({})

    // Closing a task that still runs stops it; a finished one just goes.
    function dismissTask(id) {
        if (window._taskStops[id]) {
            window._taskStops[id]();
            return;
        }
        window.tasks = Progress.remove(window.tasks, id);
    }

    function clearCompletedTasks() {
        window.tasks = Progress.clearCompleted(window.tasks);
    }

    function operationLabel(command) {
        if (command === "copy") return I18n.tr("Copying");
        if (command === "move") return I18n.tr("Moving");
        if (command === "link") return I18n.tr("Creating links");
        if (command === "trash") return I18n.tr("Moving to Trash");
        if (command === "restoreTrashItem") return I18n.tr("Restoring");
        if (command === "setPermissions") return I18n.tr("Changing permissions");
        if (command === "createFile" || command === "createFolder" || command === "createDocument")
            return I18n.tr("Creating");
        return I18n.tr("Working");
    }

    function finishOperation(ok, message, success, keepNotice = false) {
        if (!ok) {
            window.setNotice(message || I18n.tr("Operation failed"), true);
            return;
        }
        window.setNotice(success, false);
        window.clearSelection();
        const id = window.refreshCurrentView();
        if (keepNotice && id) window.partialRefresh = id;
    }

    function clearSelection() {
        window.selectedPaths = [];
        window.selectionAnchor = "";
    }

    function askConflict(fields, command, onChoice, failure = "", initialName = "") {
        window._conflictQueue.push({
            fields: fields, command: command, onChoice: onChoice,
            failure: failure || "", initialName: initialName || ""
        });
        window.pumpConflicts();
    }

    function pumpConflicts() {
        Qt.callLater(() => {
            if (window._conflictActive || !window._conflictQueue.length) return;
            const item = window._conflictQueue.shift();
            window._conflictActive = item;
            const names = item.fields.target === window.currentPath
                ? window.files.map(file => file.name) : [];
            const suggestion = Conflict.suggestName(Files.basename(item.fields.path), names);
            const initial = item.initialName ? item.initialName : suggestion;
            conflictDialog.openFor(item.fields.path, item.fields.target, item.command,
                initial, item.failure);
        });
    }

    function finishConflict(action, name) {
        const item = window._conflictActive;
        window._conflictActive = null;
        if (item && item.onChoice)
            item.onChoice(action, name || "", () => window.pumpConflicts());
        else
            window.pumpConflicts();
    }

    function runOperations(command, requests, success, onSuccess, recordHistory = true) {
        const fieldsList = requests.slice();
        const tracked = Progress.tracked(command);
        const taskId = tracked ? window.startTask(command, window.operationLabel(command), fieldsList.length) : 0;
        const moved = [];
        const recorded = [];
        const conflicts = [];
        let completed = 0;
        let skipped = 0;
        let failedText = "";
        let finished = false;
        let stopped = false;
        const running = {};

        // One request, remembered while it runs so a stop can reach it.
        function send(fields, callback) {
            const id = Backend.operation(command, fields, (ok, code, ...rest) => {
                delete running[id];
                callback(ok, code, ...rest);
            });
            running[id] = true;
        }

        if (tracked) window._taskStops[taskId] = () => {
            stopped = true;
            // What has not started never will.
            fieldsList.length = 0;
            for (const id in running) Backend.stop(Number(id));
        };

        function noteSuccess(fields, result, crossDevice, source) {
            completed++;
            if (command === "move") moved.push(fields.path);
            if (recordHistory && command === "rename") {
                const dir = Files.dirname(fields.path);
                const fallback = (dir === "/" ? "" : dir) + "/" + fields.name;
                const to = (typeof result === "string" && result) ? result : fallback;
                recorded.push({ from: fields.path, to: to });
            } else if (recordHistory && command === "move" && !crossDevice) {
                const from = (typeof source === "string" && source) ? source : fields.path;
                const destDir = fields.target === "/" ? "" : fields.target;
                const fallback = destDir + "/" + Files.basename(fields.path);
                const to = (typeof result === "string" && result) ? result : fallback;
                recorded.push({ from: from, to: to });
            } else if (recordHistory && (command === "trash" || command === "restoreTrashItem")
                && typeof result === "string" && result) {
                recorded.push({ from: fields.path, to: result });
            } else if (recordHistory && (command === "copy" || command === "link")
                && typeof result === "string" && result) {
                recorded.push({ from: fields.path, to: result });
            }
        }

        function finish(ok, failed) {
            if (finished) return;
            finished = true;
            delete window._taskStops[taskId];
            if (stopped) window.dismissTask(taskId);
            else if (tracked) window.finishTask(taskId, ok);
            if (recordHistory && recorded.length) {
                const historyKind = command === "restoreTrashItem" ? "restore" : command;
                window.record({ kind: historyKind, items: recorded });
            }
            let shown = success;
            if (stopped) {
                shown = completed === 0 ? I18n.tr("Stopped")
                    : completed === 1 ? I18n.tr("Stopped after 1 item")
                    : I18n.tr("Stopped after %1 items").arg(completed);
            } else if (ok && skipped > 0) {
                const skippedText = skipped === 1
                    ? I18n.tr("Skipped 1 item")
                    : I18n.tr("Skipped %1 items").arg(skipped);
                let base = success;
                if (command === "copy" || command === "move") {
                    if (completed === 0) base = "";
                    else if (command === "copy")
                        base = completed === 1 ? I18n.tr("Copied 1 item")
                            : I18n.tr("Copied %1 items").arg(completed);
                    else
                        base = completed === 1 ? I18n.tr("Moved 1 item")
                            : I18n.tr("Moved %1 items").arg(completed);
                }
                shown = base ? I18n.tr("%1; %2").arg(base).arg(skippedText) : skippedText;
            }
            // Opening a file changes nothing here: the selection and the place stay.
            if (ok && command === "open") {
                window.setNotice(shown, false);
                return;
            }
            window.finishOperation(ok, failed, shown, ok && (stopped || skipped > 0));
            // What just landed in this folder is what you want to act on next.
            if (ok && !window.searchActive && ["copy", "move", "link"].includes(command))
                window.arrival = { select: recorded.map(item => item.to) };
            // A sibling can succeed even when one item fails. Refresh both
            // the listing and the selection without losing the cause.
            if (!ok && completed) {
                if (window.searchActive) window.refreshCurrentView(true);
                else if (window.atTrash || ["move", "copy", "link"].includes(command))
                    window.partialRefresh = window._requestListing(window.currentPath);
            }
            if (ok && !stopped && onSuccess) onSuccess({ skipped: skipped, completed: completed });
            if (moved.length) window.pruneClipboard(moved);
        }

        function resolveConflicts(batchOk) {
            let index = 0;
            let conflictFailed = false;

            function handleConflict(fields, initialName = "", failure = "") {
                window.askConflict(fields, command, (action, name, done) => {
                    function advance() {
                        if (tracked) window.advanceTask(taskId, 1);
                    }
                    if (action === "skip") {
                        skipped++;
                        advance();
                        done();
                        next();
                        return;
                    }
                    const choice = Conflict.fieldFor(action);
                    if (!choice) {
                        skipped++;
                        advance();
                        done();
                        next();
                        return;
                    }
                    const retry = Object.assign({}, fields, { conflict: choice });
                    if (choice === "keep-both" && name) retry.name = name;
                    send(retry,
                        (ok, code, message, result, crossDevice, source) => {
                            if (ok) {
                                advance();
                                noteSuccess(fields, result, crossDevice, source);
                                done();
                                next();
                                return;
                            }
                            if (stopped && code === "cancelled") {
                                done();
                                next();
                                return;
                            }
                            if (choice === "keep-both"
                                && (code === "exists" || code === "bad_name")) {
                                // Keep the same clash open so the name can be fixed.
                                handleConflict(fields, name,
                                    message || I18n.tr("Operation failed"));
                                done();
                                return;
                            }
                            advance();
                            conflictFailed = true;
                            const text = message || I18n.tr("Operation failed");
                            if (!failedText) failedText = text;
                            window.setNotice(text, true);
                            done();
                            next();
                        });
                }, failure, initialName);
            }

            function next() {
                if (stopped || index >= conflicts.length) {
                    finish(batchOk && !conflictFailed, failedText);
                    return;
                }
                handleConflict(conflicts[index++]);
            }
            next();
        }

        // RF-004: one request per file overflowed the 256-slot backend queue.
        Operations.runBatched(fieldsList, 4,
            (fields, callback) => send(fields, (ok, code, message, result, crossDevice, source) => {
                if (stopped && code === "cancelled") {
                    callback(true, "", "");
                    return;
                }
                if (!ok && Conflict.isConflict(command, code)) {
                    // A name clash waits for the conflict dialog instead of
                    // failing the batch. The slot is released so siblings run.
                    conflicts.push(fields);
                    callback(true, "", "");
                    return;
                }
                if (ok) {
                    noteSuccess(fields, result, crossDevice, source);
                } else if (!failedText) {
                    failedText = message || I18n.tr("Operation failed");
                }
                if (tracked) window.advanceTask(taskId, 1);
                if (command === "link" && code === "unknown_command")
                    message = I18n.tr("Update the Ryofiles backend to create links");
                if (command === "restoreTrashItem" && code === "unknown_command")
                    message = I18n.tr("Update the Ryofiles backend to restore from Trash");
                callback(ok, code, message);
            }),
            // A name clash can arrive while other files are still in flight.
            // Keep the task active until the final callback.
            text => {
                if (!failedText) failedText = text;
                window.setNotice(text, true);
            },
            (ok, failed) => {
                if (!failedText && failed) failedText = failed;
                if (conflicts.length) {
                    resolveConflicts(ok);
                    return;
                }
                finish(ok, failedText);
            });
    }

    // An undo rewrites the top of the history when it ends, so work that
    // finishes meanwhile waits its turn or it would be taken for the undone one.
    property var _lateHistory: []
    function record(entry) {
        if (window.undoBusy)
            window._lateHistory.push(entry);
        else
            window.operationHistory = History.push(window.operationHistory, entry);
    }

    function applyHistory(direction) {
        if (window.undoBusy) return;
        const entry = direction === "undo"
            ? History.peekUndo(window.operationHistory)
            : History.peekRedo(window.operationHistory);
        const plan = History.stepsFor(entry, direction);
        if (!plan || !plan.steps.length) return;

        window.undoBusy = true;
        const command = plan.command;
        const tracked = Progress.tracked(command);
        const taskId = tracked ? window.startTask(command, window.operationLabel(command), plan.steps.length) : 0;
        const succeeded = [];
        const pruned = [];
        let completed = 0;

        Operations.runBatched(plan.steps, 4,
            (step, callback) => Backend.operation(command, step.fields, (ok, code, message, result) => {
                if (ok) {
                    completed++;
                    if (step.record) {
                        succeeded.push(Object.assign({}, step.record));
                    } else {
                        let itemFrom = step.from;
                        let itemTo = step.to;
                        if (command === "trash" && typeof result === "string" && result) {
                            // A fresh trash action creates a new Trash path, so
                            // keep the endpoint current for the next undo/redo.
                            if (plan.kind === "trash" && direction === "redo") itemTo = result;
                            else if (plan.kind === "restore" && direction === "undo") itemFrom = result;
                        }
                        succeeded.push({ from: itemFrom, to: itemTo });
                    }
                    if (step.prune !== undefined) {
                        if (step.prune) pruned.push(step.prune);
                    } else {
                        pruned.push(step.source);
                    }
                }
                if (tracked) window.advanceTask(taskId, 1);
                callback(ok, code, message);
            }),
            text => window.setNotice(text, true),
            (ok, failed) => {
                window.undoBusy = false;
                if (tracked) window.finishTask(taskId, ok);
                window.operationHistory = History.applyResult(window.operationHistory, direction, succeeded);
                window._lateHistory.splice(0).forEach(window.record);
                if (pruned.length) window.pruneClipboard(pruned);

                let success = "";
                if (ok) {
                    if (plan.kind === "rename") {
                        const targetName = Files.basename(plan.steps[0].dest);
                        success = direction === "undo"
                            ? I18n.tr("Undid rename to %1").arg(targetName)
                            : I18n.tr("Redid rename to %1").arg(targetName);
                    } else if (plan.kind === "trash" || plan.kind === "restore") {
                        const restoring = (plan.kind === "trash") === (direction === "undo");
                        if (restoring) {
                            success = succeeded.length === 1
                                ? I18n.tr("Restored 1 item")
                                : I18n.tr("Restored %1 items").arg(succeeded.length);
                        } else {
                            success = succeeded.length === 1
                                ? I18n.tr("Moved 1 item to trash")
                                : I18n.tr("Moved %1 items to trash").arg(succeeded.length);
                        }
                    } else if (plan.kind === "copy") {
                        if (succeeded.length === 1) {
                            success = direction === "undo"
                                ? I18n.tr("Undid copy of 1 item")
                                : I18n.tr("Redid copy of 1 item");
                        } else {
                            success = direction === "undo"
                                ? I18n.tr("Undid copy of %1 items").arg(succeeded.length)
                                : I18n.tr("Redid copy of %1 items").arg(succeeded.length);
                        }
                    } else if (plan.kind === "link") {
                        if (succeeded.length === 1) {
                            success = direction === "undo"
                                ? I18n.tr("Undid link of 1 item")
                                : I18n.tr("Redid link of 1 item");
                        } else {
                            success = direction === "undo"
                                ? I18n.tr("Undid link of %1 items").arg(succeeded.length)
                                : I18n.tr("Redid link of %1 items").arg(succeeded.length);
                        }
                    } else if (plan.kind === "create") {
                        success = direction === "undo"
                            ? I18n.tr("Undid create")
                            : I18n.tr("Redid create");
                    } else if (plan.kind === "permissions") {
                        success = direction === "undo"
                            ? I18n.tr("Restored previous permissions")
                            : I18n.tr("Reapplied permissions");
                    } else if (succeeded.length === 1) {
                        success = direction === "undo"
                            ? I18n.tr("Undid move of 1 item")
                            : I18n.tr("Redid move of 1 item");
                    } else {
                        success = direction === "undo"
                            ? I18n.tr("Undid move of %1 items").arg(succeeded.length)
                            : I18n.tr("Redid move of %1 items").arg(succeeded.length);
                    }
                }
                window.finishOperation(ok, failed, success);
                if (ok && !window.searchActive && plan.kind === "trash" && direction === "undo")
                    window.arrival = { select: succeeded.map(item => item.from) };
                if (!ok && completed) {
                    if (window.searchActive) window.refreshCurrentView(true);
                    else window.partialRefresh = window._requestListing(window.currentPath);
                }
            });
    }

    function undo() {
        window.applyHistory("undo");
    }

    function redo() {
        window.applyHistory("redo");
    }

    function runOperation(command, fields, success, onSuccess) {
        window.runOperations(command, [fields], success, onSuccess);
    }

    function hasClipboard() {
        return window.clipboard !== null || window.desktopClipboardFiles;
    }

    function publishClipboard() {
        if (window.clipboard) {
            Backend.setClipboard(window.clipboard.mode, window.clipboard.paths, res => {
                window.desktopClipboardOwn = !!(res && res.available);
                window.desktopClipboardFiles = window.desktopClipboardOwn;
            });
        } else if (window.desktopClipboardOwn) {
            window.desktopClipboardOwn = false;
            window.desktopClipboardFiles = false;
            Backend.clearClipboard();
        }
    }

    function pruneClipboard(consumed) {
        const next = consumed === null ? null : Clipboard.prune(window.clipboard, consumed);
        if (next !== window.clipboard) {
            window.clipboard = next;
            window.publishClipboard();
        }
    }

    function syncDesktopClipboard(onDone) {
        Backend.getClipboard(res => {
            if (!res || !res.available) {
                window.desktopClipboardOwn = false;
                window.desktopClipboardFiles = false;
            } else if (res.own) {
                window.desktopClipboardOwn = true;
                window.desktopClipboardFiles = window.clipboard !== null;
            } else {
                window.desktopClipboardOwn = false;
                window.clipboard = null;
                window.desktopClipboardFiles = !!res.hasFiles;
            }
            if (onDone) onDone(res);
        }, () => {
            if (onDone) onDone(null);
        });
    }

    function setClipboard(mode, paths) {
        window.clipboard = Clipboard.make(mode, paths);
        window.publishClipboard();
        if (window.clipboard)
            window.setNotice(I18n.tr(window.clipboard.paths.length === 1
                    ? (mode === "copy" ? "Copied 1 item" : "Cut 1 item")
                    : mode === "copy" ? "Copied %1 items" : "Cut %1 items")
                .arg(window.clipboard.paths.length), false);
    }

    function dragPaths(path) {
        if (window.atTrash || window.visiblePaths().indexOf(path) < 0) return [];
        if (!window.isSelectedPath(path)) window.pickFile(path, Qt.NoModifier);
        return window.operationPaths(path);
    }

    function pasteLocal() {
        const item = window.clipboard;
        if (!item || !item.paths.length) {
            window.setNotice(I18n.tr("Nothing to paste"), true);
            return;
        }
        const command = Clipboard.commandFor(item);
        const wasCut = item.mode === "cut";
        const target = window.currentPath;
        // Cutting into the folder the items already live in is a no-op that
        // the destination's exists-check would report as a name clash. Say
        // the real thing instead.
        let paths = item.paths;
        if (wasCut) {
            paths = paths.filter(path => Files.dirname(path) !== target);
            if (!paths.length) {
                window.setNotice(I18n.tr("Those items are already in this folder"), true);
                return;
            }
        }
        window.transferFiles(command, paths, target, outcome => {
            if (wasCut && window.clipboard === item && (!outcome || outcome.skipped === 0)) {
                window.clipboard = null;
                window.publishClipboard();
            }
        });
    }

    function paste() {
        // Pasting into the Trash would place items there with no trash
        // record, showing up as entries that cannot be trashed or restored.
        if (window.atTrash) {
            window.setNotice(I18n.tr("You cannot paste into the Trash"), true);
            return;
        }
        const target = window.currentPath;
        window.syncDesktopClipboard(res => {
            if (!res || !res.available || res.own) {
                window.pasteLocal();
                return;
            }
            if (!res.hasFiles) {
                window.setNotice(res.error || I18n.tr("Nothing to paste"), true);
                return;
            }
            let paths = res.paths;
            if (res.mode === "cut") {
                paths = paths.filter(path => Files.dirname(path) !== target);
                if (!paths.length) {
                    window.setNotice(I18n.tr("Those items are already in this folder"), true);
                    return;
                }
            }
            transferDialog.openFor(paths, target, res.mode || "copy");
        });
    }

    function transferFiles(command, paths, target, onSuccess) {
        const fieldsList = window.pathFields(paths, { target: target });
        const success = command === "link"
            ? (paths.length === 1 ? I18n.tr("Created 1 link") : I18n.tr("Created %1 links").arg(paths.length))
            : paths.length === 1
                ? I18n.tr(command === "copy" ? "Copied 1 item" : "Moved 1 item")
                : I18n.tr(command === "copy" ? "Copied %1 items" : "Moved %1 items").arg(paths.length);
        window.runOperations(command, fieldsList, success, onSuccess);
    }

    // Every action reads its paths here. Only selected rows that are on
    // screen count, so a search filter cannot hide part of what a delete,
    // trash, copy or move will touch.
    function operationPaths(path) {
        // OB-026: a filter must not hide part of what an action will touch.
        const shown = Selection.visibleOnly(window.selectedPaths, window.visiblePaths());
        return shown.length ? shown : (path ? [path] : []);
    }

    function visiblePaths() {
        return window.shownFiles.map(entry => entry.path);
    }

    function onlyPath(paths) {
        return paths.length === 1 ? paths[0] : "";
    }

    function pathFields(paths, extra) {
        return paths.map(path => Object.assign({ path: path }, extra || {}));
    }

    function isSelectedPath(path) {
        return window.selectedPaths.indexOf(path) >= 0;
    }

    // Picking other files ends the last success message, so the count shows.
    function dropNotice() {
        if (!window.noticeIsError) window.setNotice("", false);
    }

    function pickFile(path, modifiers) {
        window.dropNotice();
        const visible = window.visiblePaths();
        const ctrlHeld = !!(modifiers & Qt.ControlModifier);
        const shiftHeld = !!(modifiers & Qt.ShiftModifier);
        window.selectedPaths = Selection.pick(window.selectedPaths, path,
            ctrlHeld, shiftHeld, visible, window.selectionAnchor);
        if (!shiftHeld || !window.selectionAnchor) window.selectionAnchor = path;
        window.cursorPath = path;
        // the arrow keys belong to the files after a click on one
        fileListPane.forceActiveFocus();
    }

    function revealIndex(index) {
        const view = window.detailsView ? fileDetails.rows : window.activeListing;
        view.positionViewAtIndex(index, GridView.Contain);
    }

    // The menu key and Shift+F10 open the menu on the current item, or on the
    // folder when nothing is selected.
    function openMenuFromKeys() {
        const path = window.isSelectedPath(window.cursorPath) ? window.cursorPath : window.selectedPath;
        const index = path ? window.shownFiles.findIndex(entry => entry.path === path) : -1;
        const view = window.detailsView ? fileDetails.rows : window.activeListing;
        if (index >= 0) view.positionViewAtIndex(index, GridView.Contain);
        const item = index >= 0 ? view.itemAtIndex(index) : null;
        if (item) window.showContextMenu(path, item, item.width / 2, item.height / 2);
        else window.showContextMenu("", fileListPane, 24, 24);
    }

    function cursorIndex() {
        return window.shownFiles.findIndex(entry => entry.path === window.cursorPath);
    }

    function moveCursor(move, extend) {
        window.typedName = "";
        const view = window.detailsView ? fileDetails.rows : window.activeListing;
        const rowHeight = window.detailsView ? fileDetails.rowHeight : view.cellHeight;
        const columns = window.detailsView ? 1 : view.sizing.columns;
        const next = Selection.step(window.shownFiles.length, window.cursorIndex(), columns, move,
            Math.max(1, Math.floor(view.height / rowHeight)));
        if (next < 0) return;
        window.pickFile(window.shownFiles[next].path, extend ? Qt.ShiftModifier : Qt.NoModifier);
        window.revealIndex(next);
    }

    // The folder you came out of stays selected, so you see where you were.
    function goUp() {
        const here = window.currentPath;
        if (window.atTrash || here === "/" || here.charAt(0) !== "/") return;
        window.navigate(here.slice(0, here.lastIndexOf("/")) || "/");
        window.arrival = { select: here };
    }

    // A folder another program asked for gets its own tab; a file is shown
    // selected in its folder.
    property string askedPath: Quickshell.env("RYOFILES_OPEN") || ""
    function openFromOutside(path) {
        if (path.charAt(0) !== "/") return;
        Backend.stat([path], stats => {
            const folder = stats[0] && (stats[0].kind === "dir" || stats[0].targetKind === "dir");
            const place = folder ? path : Files.dirname(path);
            if (place !== window.currentPath || window.searchActive) window.newTab(place);
            else if (!folder) window.refreshListing();
            window.arrival = { select: folder ? "" : path };
        });
    }

    function showRecent(date) {
        const filters = Object.assign(window.emptySearchFilters(), { date: date });
        Config.setSearchScope("here");
        if (window.currentPath === window.homePath) {
            window.runSearch("", filters, false);
            return;
        }
        window.navigate("~");
        window.arrival = { filters: filters };
    }

    property string typedName: ""
    Timer {
        id: typedNameTimer
        interval: 1000
        onTriggered: window.typedName = ""
    }

    // Keys reach here only when the focused control did not want them.
    function fileKey(event) {
        if (!window.fileShortcutsEnabled) return;
        const ctrl = event.modifiers & (Qt.ControlModifier | Qt.MetaModifier);
        const alt = event.modifiers & Qt.AltModifier;
        const moves = {
            [Qt.Key_Left]: "left", [Qt.Key_Right]: "right", [Qt.Key_Up]: "up", [Qt.Key_Down]: "down",
            [Qt.Key_Home]: "home", [Qt.Key_End]: "end", [Qt.Key_PageUp]: "pageup", [Qt.Key_PageDown]: "pagedown"
        };
        if (ctrl) return;
        if (alt) {
            if (event.key !== Qt.Key_Up) return;
            window.goUp();
        } else if (moves[event.key]) {
            window.moveCursor(moves[event.key], !!(event.modifiers & Qt.ShiftModifier));
        } else if (event.key === Qt.Key_Menu || (event.key === Qt.Key_F10 && (event.modifiers & Qt.ShiftModifier))) {
            window.openMenuFromKeys();
        } else if (event.key === Qt.Key_Space && !window.typedName) {
            if (window.selectedPaths.length === 1) window.lookAt(window.selectedPath);
        } else if (event.key === Qt.Key_Backspace) {
            window.goUp();
        } else if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter) {
            if (window.selectedPaths.length !== 1) return;
            window.activateEntry(window.selectedPath);
        } else if (event.text.length === 1 && event.text >= (window.typedName ? " " : "!")
            && event.key !== Qt.Key_Delete) {
            window.typedName += event.text;
            typedNameTimer.restart();
            const at = Selection.typed(window.shownFiles.map(entry => entry.name), window.typedName, window.cursorIndex());
            if (at >= 0) {
                window.pickFile(window.shownFiles[at].path, Qt.NoModifier);
                window.revealIndex(at);
            }
        } else {
            return;
        }
        event.accepted = true;
    }
    Keys.onPressed: event => window.fileKey(event)

    function selectAll() {
        window.dropNotice();
        window.selectedPaths = Selection.all(window.visiblePaths());
        window.selectionAnchor = window.selectedPaths.length ? window.selectedPaths[0] : "";
    }

    function confirmDestructive(title, label, undoable) {
        operationDialog.undoable = !!undoable;
        operationDialog.openFor(title, label, "", title, false);
    }

    function startTrash(paths) {
        if (!paths.length) return;
        const label = paths.length > 1
            ? I18n.tr("Move %1 items to the trash?").arg(paths.length)
            : I18n.tr("Move %1 to the trash?").arg(Files.basename(paths[0]));
        window.confirmDestructive(I18n.tr("Move to Trash"), label, true);
    }

    function startTrashDelete(paths) {
        if (!paths.length) return;
        const label = paths.length > 1
            ? I18n.tr("Permanently delete %1 items from Trash? This cannot be undone.").arg(paths.length)
            : I18n.tr("Permanently delete %1 from Trash? This cannot be undone.")
                .arg(Files.basename(paths[0]));
        window.confirmDestructive(I18n.tr("Delete permanently"), label);
    }

    function startRename(paths) {
        const sole = window.onlyPath(paths);
        if (!sole) return;
        const name = Files.basename(sole);
        operationDialog.taken = window.searchActive ? [] : window.files.map(file => file.name);
        operationDialog.openFor(I18n.tr("Rename"), I18n.tr("New name for %1").arg(name),
            name, I18n.tr("Rename"), true, "",
            window.selectedEntry && window.selectedEntry.kind !== "dir" && name.lastIndexOf(".") > 0
                ? name.lastIndexOf(".") : name.length);
    }

    property var _propertiesFolderSizes: []

    function openProperties(paths) {
        const list = paths && paths.length ? paths.slice()
            : (window.selectedPath ? [window.selectedPath] : []);
        if (!list.length) return;
        const entry = list.length === 1 ? window.findEntry(list[0]) : null;
        const opts = { atTrash: window.atTrash, originalPath: entry ? entry.originalPath : "" };
        Backend.stat(list, function (stats) {
            const dirs = stats.filter(stat => stat && !stat.error && stat.kind === "dir")
                .map(stat => stat.path);
            if (!dirs.length) {
                window._propertiesFolderSizes = [];
                propertiesDialog.openFor(Properties.summarize(list, stats, opts));
                return;
            }
            window.propertiesPending = true;
            Backend.folderSize(dirs, function (sizes) {
                window.propertiesPending = false;
                window._propertiesFolderSizes = sizes || [];
                propertiesDialog.openFor(Properties.summarize(list,
                    Properties.mergeSizes(stats, sizes), opts));
            });
        });
    }

    function setPermissions(paths, mode) {
        if (!paths || !paths.length || propertiesDialog.permissionsBusy) return;
        const previousMode = propertiesDialog.summary && propertiesDialog.summary.permissions
            ? propertiesDialog.summary.permissions.mode : -1;
        const recordHistory = !window.atTrash && previousMode >= 0 && previousMode <= 0o777
            && previousMode !== mode;
        propertiesDialog.permissionsBusy = true;
        propertiesDialog.permissionsError = "";
        const targetPaths = paths.slice();
        const fieldsList = window.pathFields(targetPaths, { perm: mode });
        const updated = [];
        let firstError = "";

        Operations.runBatched(fieldsList, 4,
            (fields, callback) => Backend.operation("setPermissions", fields, (ok, code, message, result) => {
                if (ok) {
                    const parsed = Protocol.validatePermissionsResult(result);
                    if (parsed) updated.push({
                        path: fields.path,
                        mode: parsed.mode,
                        permissions: parsed.permissions
                    });
                } else if (!firstError) {
                    firstError = code === "unknown_command"
                        ? I18n.tr("Update the Ryofiles backend to edit permissions")
                        : (message || I18n.tr("Operation failed"));
                }
                callback(ok, code, message);
            }),
            () => {},
            () => {
                if (recordHistory && updated.length) {
                    const items = updated
                        .filter(item => item.mode !== previousMode)
                        .map(item => ({ path: item.path, from: previousMode, to: item.mode }));
                    if (items.length)
                        window.record({ kind: "permissions", items: items });
                }
                const finish = () => {
                    propertiesDialog.permissionsBusy = false;
                    propertiesDialog.permissionsError = firstError;
                    if (updated.length) window.refreshCurrentView(true);
                };
                if (targetPaths.length === 1 && !firstError && updated.length === 1) {
                    propertiesDialog.updateSummary(Properties.applyPermissionUpdate(
                        propertiesDialog.summary, updated[0].mode, updated[0].permissions));
                    finish();
                    return;
                }
                Backend.stat(targetPaths, stats => {
                    const merged = window._propertiesFolderSizes.length
                        ? Properties.mergeSizes(stats, window._propertiesFolderSizes) : stats;
                    propertiesDialog.updateSummary(Properties.summarize(targetPaths, merged,
                        { atTrash: window.atTrash }));
                    finish();
                }, () => finish());
            });
    }

    function startOperation(kind, path, extension = "") {
        if (kind === "createFolder" || kind === "createFile") {
            // A blank-space menu or shortcut always targets this listing,
            // even with files selected. Never infer a target from selection.
            if (!window.canCreate || window.actionsBlocked) return;
            if (path && !window.shownFiles.some(file => file.path === path && file.kind === "dir")) return;
            fileMenu.visible = false;
            createDialog.openFor(path || window.currentPath, kind === "createFolder", extension);
            return;
        }
        // Pinning is a view action, not a file operation, so it never reaches
        // the confirmation flow. The rail owns the settings write.
        if (kind === "selectAll") {
            window.selectAll();
            return;
        }
        if (kind === "pin" || kind === "pinCurrent") {
            const target = kind === "pin" ? path : window.currentPath;
            (drawerLoader.item || placesSidebar).pin(target);
            return;
        }
        if (kind === "openInNewTab") {
            if (path) window.newTab(path);
            return;
        }
        if (kind === "reveal") {
            window.navigate(Files.dirname(path));
            window.arrival = { select: path };
            return;
        }
        if (kind === "undo") {
            window.undo();
            return;
        }
        if (kind === "redo") {
            window.redo();
            return;
        }
        window.operationKind = kind;
        window.operationPath = path;

        if (kind === "emptyTrash") {
            window.confirmDestructive(I18n.tr("Empty Trash"),
                I18n.tr("Permanently delete everything in Trash? This cannot be undone."));
            return;
        }
        const paths = window.operationPaths(path);
        if (kind === "copy" || kind === "cut") {
            if (paths.length) window.setClipboard(kind, paths);
            return;
        }
        if (kind === "paste") {
            window.paste();
            return;
        }
        if (kind === "properties") {
            window.openProperties(paths);
            return;
        }
        if (kind === "restore") {
            if (!paths.length) return;
            const success = paths.length === 1
                ? I18n.tr("Restored 1 item")
                : I18n.tr("Restored %1 items").arg(paths.length);
            window.runOperations("restoreTrashItem", window.pathFields(paths), success, null);
            return;
        }
        window.pendingPaths = paths;
        if (kind === "open") {
            const sole = window.onlyPath(paths);
            if (!sole) return;
            runOperation("open", { path: sole }, I18n.tr("Opened %1").arg(Files.basename(sole)));
            return;
        }
        if (kind === "trash") {
            window.startTrash(paths);
            return;
        }
        if (kind === "deleteTrashItem") {
            window.startTrashDelete(paths);
            return;
        }
        if (kind === "rename") {
            window.startRename(paths);
            return;
        }
        console.warn("Unknown file operation", kind);
    }

    function operationResult(command, paths, text) {
        if (command === "deleteTrashItem") {
            return {
                fieldsList: window.pathFields(paths, {}),
                success: paths.length === 1
                    ? I18n.tr("Permanently deleted 1 item")
                    : I18n.tr("Permanently deleted %1 items").arg(paths.length)
            };
        }
        if (command === "rename") {
            const sole = window.onlyPath(paths);
            if (!sole) return { fieldsList: [], success: "" };
            return {
                fieldsList: [{ path: sole, name: text }],
                success: I18n.tr("Renamed to %1").arg(text)
            };
        }
        if (command === "trash") {
            // RF-002: dropping the display name once stopped the whole trash request.
            return {
                fieldsList: window.pathFields(paths),
                success: paths.length > 1
                    ? I18n.tr("Moved %1 items to trash").arg(paths.length)
                    : I18n.tr("Moved %1 to trash").arg(Files.basename(paths[0]))
            };
        }
        if (command === "emptyTrash")
            return { fieldsList: [{}], success: I18n.tr("Trash emptied") };
        return null;
    }

    function submitOperation(text) {
        const command = window.operationKind;
        const result = window.operationResult(command, window.pendingPaths, text);
        if (!result) {
            console.warn("Unknown confirmed operation", command);
            return;
        }
        if (!result.fieldsList.length) return;
        const consumed = window.pendingPaths.slice();
        window.runOperations(command, result.fieldsList, result.success, () => {
            // Trashed, deleted and renamed items are gone from their old
            // paths, so the clipboard must stop offering them to paste.
            if (command === "emptyTrash")
                window.pruneClipboard(null);
            else if (command === "trash" || command === "deleteTrashItem" || command === "rename")
                window.pruneClipboard(consumed);
            if (command === "rename" && !window.searchActive)
                window.arrival = { select: Files.dirname(consumed[0]).replace(/\/$/, "") + "/" + text };
        });
    }

    component BarButton: Plaque {
        id: barButton
        part: "iconButton"
        width: window.fieldHeight
        height: window.fieldHeight
        kind: "quiet"
        Tooltip {
            parent: window
            anchorItem: barButton
            text: barButton.accessibleName
            visible: barButton.hovered && !viewMenu.visible && !sizePopup.visible
        }
    }

    // Menus are exclusive: a new context menu dismisses any other open menu
    // so two popups cannot stack or hide the row being right-clicked.
    function closeOtherMenus() {
        fileMenu.visible = false;
        viewMenu.close();
        sizePopup.close();
        if (fileDetails.columnsOpen) fileDetails.closeColumns();
        if (searchBar.filterPopupVisible) searchBar.closeFilterPopup();
    }

    function closeMenusForFilter() {
        fileMenu.visible = false;
        viewMenu.close();
        sizePopup.close();
        if (fileDetails.columnsOpen) fileDetails.closeColumns();
        placesSidebar.closeMenus();
        if (drawerLoader.item) drawerLoader.item.closeMenus();
    }

    function closeAllMenus() {
        window.closeOtherMenus();
        placesSidebar.closeMenus();
        if (drawerLoader.item) drawerLoader.item.closeMenus();
    }

    function showContextMenu(path, source, x, y) {
        window.closeAllMenus();
        if (path && window.selectedPaths.indexOf(path) < 0) {
            window.selectedPaths = [path];
            window.selectionAnchor = path;
        }
        fileMenu.invocation = source.mapToItem(fileListPane, x, y);
        const entry = path ? window.findEntry(path) : null;
        const rail = drawerLoader.item || placesSidebar;
        fileMenu.filePath = path;
        fileMenu.selectionCount = window.selectedPaths.length;
        fileMenu.canPaste = window.hasClipboard() && !window.atTrash;
        fileMenu.atTrash = window.atTrash;
        fileMenu.inSearch = window.searchActive;
        const contextPaths = path ? window.operationPaths(path) : [];
        fileMenu.canRestore = window.atTrash && contextPaths.length > 0
            && contextPaths.every(p => {
                const file = window.files.find(item => item.path === p);
                return !!file && file.originalPath !== "";
            });
        // Only a real directory can be pinned; Trash item paths are virtual.
        fileMenu.isFolder = !!entry && entry.kind === "dir" && path.charAt(0) === "/";
        fileMenu.alreadyPlaced = fileMenu.isFolder && rail.hasPlace(path);
        fileMenu.canPinCurrent = window.currentPath.charAt(0) === "/"
            && !rail.hasPlace(window.currentPath);
        fileMenu.visible = true;
        if (!window.atTrash) {
            window.syncDesktopClipboard(() => {
                if (fileMenu.visible && !window.atTrash)
                    fileMenu.canPaste = window.hasClipboard();
            });
        }
    }

    // Navigation history holds exactly the paths the reader visited. A new
    // destination drops the forward part, like a browser's back stack.
    property var history: ["~"]
    property int historyIndex: 0

    // A closer look at a picture or a page to read, inside this window.
    function lookAt(path) {
        const entry = window.findEntry(path);
        if (!entry || window.atTrash || entry.kind === "dir") return;
        const view = window.detailsView ? fileDetails.rows : window.activeListing;
        const index = window.shownFiles.findIndex(file => file.path === path);
        const tile = index >= 0 ? view.itemAtIndex(index) : null;
        const from = previewPane.visible && previewPane.path === path ? previewPane.picture : tile;
        const at = from ? from.mapToItem(look, 0, 0, from.width, from.height) : null;
        look.entries = window.shownFiles.filter(file => file.path === path || Prefetch.eligible(file.kind) || file.kind === "text");
        look.show(entry, at);
    }

    // Folders, and links to one, open in place; pictures and text open here
    // too, unless the reader wants their own app for them. Anything else goes
    // through the guarded open.
    function activateEntry(path, outside) {
        const entry = window.findEntry(path);
        if (!entry) return;
        if (entry.kind === "dir") {
            window.navigate(path);
            return;
        }
        if (!outside && Config.openHere && (entry.kind === "image" || entry.kind === "text")) {
            window.lookAt(path);
            return;
        }
        const listing = window.searchActive ? window.searchResults : window.files;
        Backend.stat([path], function (stats) {
            // The click is stale if the listing changed while the stat ran.
            if ((window.searchActive ? window.searchResults : window.files) !== listing) return;
            const stat = stats[0] || null;
            if (stat && !stat.error && stat.targetKind === "dir") {
                window.navigate(path);
                return;
            }
            if (window.selectedPaths.indexOf(path) < 0) return;
            window.startOperation("open", path);
        });
    }

    // the search a folder was opened from, for Back
    property var leftSearch: null

    function navigate(path) {
        window.arrival = null;
        window.leftSearch = window.searchActive ? {
            tab: window.activeTabId, at: window.historyIndex, query: window.searchText, filters: window.searchFilters
        } : null;
        if (!path) return;
        if (path === "~" || path.startsWith("~/")) path = window.homePath + path.slice(1);
        if (path === window.currentPath) {
            if (window.searchActive || window.searchBarOpen) window.clearSearch();
            return;
        }
        window._resetSearchState();
        window.searchText = "";
        window._stopLiveRefresh();
        nav.drawerOpen = false;
        Backend.cancelThumbnails();
        Backend.resetThumbnails();
        window.history = window.history.slice(0, window.historyIndex + 1);
        window.history.push(path);
        window.historyIndex = window.history.length - 1;
        window.refreshListing(path);
    }

    function goBack() {
        if (window.historyIndex <= 0) return;
        Backend.cancelThumbnails();
        Backend.resetThumbnails();
        window.historyIndex--;
        const left = window.leftSearch;
        window.arrival = left && left.tab === window.activeTabId && left.at === window.historyIndex
            ? { query: left.query, filters: left.filters } : { select: window.currentPath };
        window._resetSearchState();
        window.searchText = "";
        window._stopLiveRefresh();
        window.refreshListing(window.history[window.historyIndex]);
    }

    function goForward() {
        if (window.historyIndex >= window.history.length - 1) return;
        Backend.cancelThumbnails();
        Backend.resetThumbnails();
        window.historyIndex++;
        window.arrival = null;
        window._resetSearchState();
        window.searchText = "";
        window._stopLiveRefresh();
        window.refreshListing(window.history[window.historyIndex]);
    }

    // Select only an entry actually returned by the matching refresh. A
    // search or hidden-file filter can legitimately exclude the new name.
    property var creationRefresh: null
    function showCreated(request) {
        window.clearSelection();
        if (request.parentPath !== window.currentPath) {
            window.setNotice(request.folder ? I18n.tr("Folder created") : I18n.tr("File created"), false);
            return;
        }
        const entry = window.shownFiles.find(file => file.name === request.name);
        if (!entry) {
            window.setNotice(I18n.tr("Created, but the item is not visible in this view"), false);
            return;
        }
        window.selectShown(entry);
    }

    function selectShown(entry) {
        window.selectedPaths = [entry.path];
        window.selectionAnchor = entry.path;
        window.cursorPath = entry.path;
        Qt.callLater(() => {
            const index = window.shownFiles.indexOf(entry);
            if (index >= 0 && window.isSelectedPath(entry.path)) window.revealIndex(index);
        });
    }

    Connections {
        target: Backend
        function onListing(id, path, entries) {
            const owner = window._listingOwners[id];
            delete window._listingOwners[id];
            const ownerId = owner !== undefined ? owner : window.activeTabId;
            if (window._tabListingPending[ownerId] !== id) return;
            let ownerTab = null;
            for (let i = 0; i < window.tabs.length; i++) {
                if (window.tabs[i].id === ownerId) ownerTab = window.tabs[i];
            }
            if (!ownerTab) return;
            const decorated = Files.decorate(entries);
            if (ownerId !== window.activeTabId) {
                window.tabs = window.tabs.map(tab => tab.id === ownerId
                    ? Object.assign({}, tab, {
                        path: path, title: window.tabTitle(path), files: decorated
                    })
                    : tab);
                if (window.creationRefresh && window.creationRefresh.id === id)
                    window.creationRefresh = null;
                return;
            }
            window.lastListingId = id;
            const samePlace = window.currentPath === path;
            if (!samePlace) fileMenu.visible = false;
            if (!samePlace && createDialog.visible && !createDialog.busy) createDialog.close();
            window.files = decorated;
            window.currentPath = path;
            window.history[window.historyIndex] = path;
            window.usingBackend = true;
            window.syncWatch();
            // A good listing retires any stale error so a notice from an
            // earlier failure cannot stick at the bottom of the pane. A
            // listing older than the protected refresh must not clear it.
            if (window.partialRefresh < 0 || id > window.partialRefresh)
                window.setNotice("", false);
            if (!samePlace) window.clearSelection();
            if (window.arrival) {
                const arrival = window.arrival;
                window.arrival = null;
                const wanted = {};
                [].concat(arrival.select || []).forEach(path => wanted[path] = true);
                const found = window.shownFiles.filter(entry => wanted[entry.path]);
                if (found.length) window.selectShown(found[0]);
                if (found.length > 1) window.selectedPaths = found.map(entry => entry.path);
                if (arrival.filters) window.runSearch(arrival.query || "", arrival.filters, false);
            }
            if (window.askedPath) {
                const asked = window.askedPath;
                window.askedPath = "";
                window.openFromOutside(asked);
            }
            if (window.creationRefresh && id >= window.creationRefresh.id) {
                if (samePlace) window.showCreated(window.creationRefresh);
                window.creationRefresh = null;
            }
            window._syncActiveTab();
        }
        function onDirChanged(path, names, listing, content) {
            if (path !== window.watchedPath) return;
            const base = path === "/" ? "/" : path + "/";
            if (content && names && names.length > 0) {
                for (let i = 0; i < names.length; i++) {
                    const full = base + names[i];
                    Backend.forgetThumbnailsForPath(full);
                    if (full === window.selectedPath) window.liveSelectedChanged = true;
                }
            }
            if (listing) {
                window.liveRefreshPending = true;
                // Wait for a quiet moment, but never longer than a second, or a
                // running download would hold the refresh back until it ends.
                if (!liveRefreshTimer.running) liveRefreshTimer.since = Date.now();
                if (Date.now() - liveRefreshTimer.since < 1000) liveRefreshTimer.restart();
            }
        }
        function onStarted() {
            window.watchedPath = "";
            if (window.usingBackend) window.syncWatch();
        }
        function onFailed(code, message, kind) {
            // No failure may put fake rows in the pane. A broken thumbnail,
            // a busy queue or a failed directory read leaves the listing as
            // it is, empty until a real one arrives, and reports only in
            // the notice.
            if (kind === "thumbnail" || kind === "stat" || kind === "mediaInfo" || kind === "readText"
                || kind === Protocol.kinds.search
                || kind === Protocol.kinds.watchDir
                || kind === Protocol.kinds.unwatchDir) return;
            console.warn("ryofiles request failed:", kind, code, message);
            // A backend older than the startPath command must not leave the
            // window dead. Fall back to the default folder and stay quiet;
            // the listing itself reports any real problem.
            if (kind === "startPath") {
                if (!window._restoredSession) {
                    window._sessionReady = true;
                    window.refreshListing(window.currentPath);
                }
                return;
            }
            // the folder never opened, so Back and Forward must not hold it
            const at = window.historyIndex;
            if (kind === Protocol.kinds.listDir && window.history[at] !== window.currentPath && window.history.length > 1) {
                window.history = window.history.filter((path, index) => index !== at);
                window.historyIndex = window.history[at] === window.currentPath ? at : Math.max(0, at - 1);
            }
            if (kind === Protocol.kinds.setClipboard
                || kind === Protocol.kinds.getClipboard
                || kind === Protocol.kinds.clearClipboard) {
                return;
            }
            window.setNotice(message || I18n.tr("Operation failed"), true);
        }
    }

    Timer {
        id: liveRefreshTimer
        property real since: 0
        interval: 150
        repeat: false
        onTriggered: window.applyLiveRefresh()
    }

    Timer {
        interval: 1000
        repeat: true
        running: true
        onTriggered: {
            window.nowMs = Date.now();
            window.tasks = Progress.prune(window.tasks, window.nowMs, 3000);
            if (window.updatePending && !window.updateBusy) {
                window.updatePending = false;
                Updater.apply();
            }
        }
    }

    property bool updateNoticed: false
    Binding {
        target: Updater
        property: "autoUpdateEnabled"
        value: Config.autoUpdate
    }

    Connections {
        target: Updater
        function onUpdateReady(version) {
            if (window.updateNoticed || Updater.applying || !Config.autoUpdate)
                return;
            window.updateNoticed = true;
            window.setNotice(version !== ""
                ? I18n.tr("Update %1 is available. Open Settings to update").arg(version)
                : I18n.tr("A new version is available. Open Settings to update"), false);
        }
        function onSettled(state, code, to) {
            if (state === "done") {
                // The swapped tree may carry a new backend, and the shell has
                // to reload to run the new QML. Bounce the backend first so
                // even a failed reload leaves the new binary in charge.
                Backend.restart();
                window.setNotice(to !== ""
                    ? I18n.tr("Updated to %1").arg(to)
                    : I18n.tr("Already up to date"), false);
                Updater.reload();
                return;
            }
            window.setNotice(window.updateNotice(code), true);
        }
        function onUnavailable(code) {
            console.warn("ryofiles auto-update unavailable:", code);
        }
    }

    function acceptUpdate() {
        if (window.updateBusy) {
            window.updatePending = true;
            window.setNotice(I18n.tr("Update ready. It applies when the running operations finish"), false);
            return;
        }
        Updater.apply();
    }

    // POLICIES.md P1: every skipped or failed update names its cause.
    function updateNotice(code) {
        if (code === "source_build") return I18n.tr("This is a source checkout, so it cannot update itself. Reinstall from the release tarball for in-app updates");
        if (code === "nixos") return I18n.tr("Auto-update is unavailable on NixOS. Rebuild the flake to update");
        if (code === "system_install") return I18n.tr("This copy belongs to the system or another account. Update it through your package manager or reinstall from the release tarball");
        if (code === "not_writable") return I18n.tr("Update failed: the install folder is not writable by your account");
        if (code === "no_runtime_dir") return I18n.tr("The update helper has no runtime directory to report through");
        if (code === "bad_install") return I18n.tr("Update failed: this install is incomplete. Reinstall from the release tarball");
        if (code === "helper_missing") return I18n.tr("The update helper is missing. Reinstall from the release tarball");
        if (code === "network") return I18n.tr("Could not reach GitHub for Ryofiles updates");
        if (code === "bad_release") return I18n.tr("Update failed: the latest release is missing its download or checksum");
        if (code === "checksum") return I18n.tr("Update failed: the download did not match its checksum. Nothing was changed");
        if (code === "unpack") return I18n.tr("Update failed: the release could not be unpacked. Nothing was changed");
        if (code === "install_failed") return I18n.tr("Update failed: the new version could not be installed. The previous version is still in place");
        if (code === "busy") return I18n.tr("An update is already running");
        if (code === "apply_timeout") return I18n.tr("The update did not report back in time");
        return I18n.tr("The update failed");
    }

    // The backend owns the start folder pick, so the hardcoded currentPath
    // is only a placeholder until that reply lands. If a sidebar click
    // already loaded a real listing during startup, the reply must not
    // yank the reader somewhere else.
    function openStartPath(path) {
        if (!path || window.usingBackend || window._restoredSession) return;
        window.currentPath = path;
        window.history = [path];
        window.historyIndex = 0;
        window._sessionReady = true;
        window.refreshListing(path);
    }

    // A saved session is a convenience, never a source of truth: the helper
    // validates every field and the backend re-checks every path on read.
    function _restoredTab(raw) {
        return {
            id: raw.id,
            title: window.tabTitle(raw.path),
            path: raw.path,
            history: raw.history.slice(),
            historyIndex: raw.historyIndex,
            files: [],
            searchText: raw.searchText,
            searchBarOpen: raw.searchBarOpen,
            selectedPaths: raw.selectedPaths.slice(),
            selectionAnchor: raw.selectionAnchor,
            searchActive: raw.searchActive,
            searchResults: [],
            searchRoot: "",
            searchTruncated: false,
            searchContentSkipped: 0,
            searchPending: false,
            searchFilters: Object.assign({}, raw.searchFilters)
        };
    }

    function restoreSession(text) {
        const saved = Session.parse(text, window.homePath);
        if (!saved) return false;
        const tabs = [];
        let maxId = 0;
        let active = null;
        for (let i = 0; i < saved.tabs.length; i++) {
            const tab = window._restoredTab(saved.tabs[i]);
            tabs.push(tab);
            if (tab.id > maxId) maxId = tab.id;
            if (tab.id === saved.activeTabId) active = tab;
        }
        if (!tabs.length) return false;
        window._restoreSearchPending = ({});
        for (let i = 0; i < tabs.length; i++) {
            if (tabs[i].searchActive) window._restoreSearchPending[tabs[i].id] = true;
        }
        window._restoredSession = true;
        window.tabs = tabs;
        window.activeTabId = saved.activeTabId;
        window.nextTabId = maxId + 1;
        window._loadTab(active || tabs[0]);
        window._sessionReady = true;
        return true;
    }

    function scheduleSessionSave() {
        if (!window._sessionReady || window._savingSession) return;
        sessionSaveTimer.restart();
    }

    function saveSession() {
        if (!window._sessionReady) return;
        sessionSaveTimer.stop();
        window._savingSession = true;
        window._syncActiveTab();
        window._savingSession = false;
        sessionSaveTimer.stop();
        sessionFile.setText(Session.serialize({
            activeTabId: window.activeTabId,
            tabs: window.tabs
        }, window.homePath));
    }

    FileView {
        id: sessionFile
        path: window.sessionPath
        blockLoading: true
        blockWrites: true
        atomicWrites: true
        printErrors: false
    }

    Timer {
        id: sessionSaveTimer
        interval: 500
        repeat: false
        onTriggered: window.saveSession()
    }

    Connections {
        target: window.appWindow
        function onClosing(close) {
            window.saveSession();
        }
    }

    Component.onCompleted: {
        if (!window.restoreSession(sessionFile.text()))
            Backend.startPath(path => window.openStartPath(path));
        window.refreshDevices();
    }
    Component.onDestruction: {
        window.saveSession();
        Backend.cancelThumbnails();
    }
    Timer {
        interval: 2000
        repeat: true
        running: window.usingBackend && window.windowActive
        onTriggered: window.refreshDevices()
    }
    property string searchText: ""
    readonly property bool showHidden: Config.showHidden
    property int partialRefresh: -1

    function toggleHiddenFiles() {
        Config.setShowHidden(!window.showHidden);
        window.setNotice(window.showHidden
            ? I18n.tr("Hidden files shown")
            : I18n.tr("Hidden files no longer shown"), false);
        if (window.searchActive) window.refreshCurrentView(true);
    }

    function togglePreviewPane() {
        Config.setShowPreview(!Config.showPreview);
    }

    function refreshFolder() {
        Backend.cancelThumbnails();
        Backend.resetThumbnails();
        window.previewRefresh++;
        if (window.searchActive) window.runSearch(window.searchText, window.searchFilters, true);
        else window.refreshListing();
    }

    // Device state is polled while the window is active and refreshed on
    // focus, so mounts and unplugs appear without restarting the app.
    function refreshDevices() {
        if (window.devicesBusy) return;
        window.devicesBusy = true;
        Backend.devices(list => {
            window.devicesBusy = false;
            if (list) window.devices = list;
        }, () => {
            window.devicesBusy = false;
        });
    }

    function mountDevice(device) {
        if (!device || !device.device || window.devicesBusy) return;
        window.devicesBusy = true;
        Backend.mountDevice(device.device, result => {
            window.devicesBusy = false;
            window.devices = result.devices;
            window.setNotice(I18n.tr("Mounted %1").arg(device.name), false);
            if (result.path) window.navigate(result.path);
        }, (message, code) => {
            window.devicesBusy = false;
            if (code === "unknown_command")
                window.setNotice(I18n.tr("Update the Ryofiles backend to mount devices"), true);
            else
                window.setNotice(message || I18n.tr("Could not mount that device"), true);
        });
    }

    function requestMountDevice(device) {
        if (!device || !device.device) return;
        window.mountTarget = device;
        mountConfirm.open();
    }

    function unmountDevice(device) {
        if (!device || !device.device || window.devicesBusy) return;
        if (window.tasks.some(task => !task.finished)) {
            window.setNotice(I18n.tr("Wait for running work to finish before unmounting"), true);
            return;
        }
        window.devicesBusy = true;
        Backend.unmountDevice(device.device, result => {
            window.devicesBusy = false;
            window.devices = result.devices;
            window.setNotice(I18n.tr("Unmounted %1").arg(device.name), false);
            const mount = device.path || "";
            if (mount && (window.currentPath === mount || window.currentPath.startsWith(mount + "/")))
                window.navigate(Quickshell.env("HOME") || "/");
        }, (message, code) => {
            window.devicesBusy = false;
            if (code === "unknown_command")
                window.setNotice(I18n.tr("Update the Ryofiles backend to unmount devices"), true);
            else
                window.setNotice(message || I18n.tr("Could not unmount that device"), true);
        });
    }

    function requestEjectDevice(device) {
        if (!device || !device.device || !device.removable) return;
        if (window.tasks.some(task => !task.finished)) {
            window.setNotice(I18n.tr("Wait for running work to finish before ejecting"), true);
            return;
        }
        window.ejectTarget = device;
        ejectConfirm.open();
    }

    function ejectDevice(device) {
        if (!device || !device.device || window.devicesBusy) return;
        window.devicesBusy = true;
        Backend.ejectDevice(device.device, result => {
            window.devicesBusy = false;
            window.devices = result.devices;
            window.setNotice(I18n.tr("Ejected %1").arg(device.name), false);
            const mount = device.path || "";
            if (mount && (window.currentPath === mount || window.currentPath.startsWith(mount + "/")))
                window.navigate(Quickshell.env("HOME") || "/");
        }, (message, code) => {
            window.devicesBusy = false;
            if (code === "unknown_command")
                window.setNotice(I18n.tr("Update the Ryofiles backend to eject devices"), true);
            else
                window.setNotice(message || I18n.tr("Could not eject that device"), true);
        });
    }
    property int lastListingId: 0
    // Drop selected rows the new filter hides, so the selection count and the
    // confirmation dialogs always describe only what is visible.
    readonly property var filteredFiles: window.searchActive
        ? window.searchResults
        : FileSearch.matches(window.files, "", window.showHidden)
    onFilteredFilesChanged: {
        if (fileDrag.active) fileDrag.cancel();
        const kept = Selection.visibleOnly(window.selectedPaths, window.filteredFiles.map(entry => entry.path));
        if (kept.length !== window.selectedPaths.length) {
            window.selectedPaths = kept;
            if (kept.indexOf(window.selectionAnchor) < 0) window.selectionAnchor = "";
        }
    }

    // What changed lately comes newest first, unless another order was chosen.
    readonly property string recentDate: window.searchActive && !window.searchText
        ? window.searchFilters.date || "" : ""
    readonly property var shownFiles: !window.detailsView && Config.sortKey === "name"
            && window.recentDate && window.recentDate !== "any" ? window.filteredFiles
        : window.detailsView || Config.sortKey !== "name" ? fileDetails.ordered
        : Details.sort(window.filteredFiles, "name", window.sortAscending, null)

    implicitWidth: 820
    implicitHeight: 560
    lithicDesign: Lithic.design

    Rectangle { anchors.fill: parent; color: window.planes.side }

    // A press outside the menu dismisses it; the event is passed on so
    // controls still receive it.
    MouseArea {
        id: outsideClickArea
        anchors.fill: parent
        z: 1000
        // This overlay only observes presses. Let the control below own the cursor.
        cursorShape: undefined
        propagateComposedEvents: true

        onPressed: mouse => {
            // A press on the menu must reach its items, so only dismiss when
            // the press is outside the menu's bounds.
            const insideMenu = fileMenu.containsPress(outsideClickArea, mouse.x, mouse.y);
            if (!insideMenu) {
                fileMenu.visible = false;
                // OB-030: a press outside a text field ends its edit. The
                // pane takes focus so a blank click does not leave a caret
                // behind in the toolbar or the sidebar.
                const fields = [pathField, searchBar.searchField];
                for (const field of fields) {
                    const fieldPos = field.mapToItem(outsideClickArea, 0, 0);
                    const insideField = mouse.x >= fieldPos.x
                        && mouse.x <= fieldPos.x + field.width
                        && mouse.y >= fieldPos.y
                        && mouse.y <= fieldPos.y + field.height;
                    if (!insideField && field.activeFocus) {
                        fileListPane.forceActiveFocus();
                        break;
                    }
                }
            }
            mouse.accepted = false;
        }
    }

    // The Compact drawer overlays both rows and needs a free-standing frame.
    Item {
        anchors.fill: parent
        anchors.topMargin: window.windowPadding
        anchors.rightMargin: window.windowPadding
        anchors.bottomMargin: window.windowPadding
        // With no sidebar the pane needs the same edge inset as the right side.
        anchors.leftMargin: nav.hidden ? window.windowPadding : 0

        // ── TOOLBAR ─────────────────────────────────────────────────────
        Item {
            width: parent.width
            height: window.fieldHeight

            RyokuBrand {
                visible: !window.isCompact
                anchors.left: parent.left
                anchors.verticalCenter: parent.verticalCenter
                showWordmark: !nav.collapsed
            }

            Row {
                x: I18n.rtl ? window.contentInset : nav.toolbarLeft
                width: Math.max(0, parent.width - x - (I18n.rtl ? nav.toolbarLeft : 0))
                anchors.verticalCenter: parent.verticalCenter
                spacing: 0

                // Nav group: the toggle is always present. It opens the
                // Compact drawer and closes the tree in Wide and Medium.
                // The hairline after it belongs to Expanded only.
                Row {
                    id: navGroup
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: window.fieldGap
                    SidebarToggle {
                        id: sidebarToggle
                        width: window.fieldHeight; height: window.fieldHeight
                        Tooltip {
                            parent: window
                            anchorItem: sidebarToggle
                            text: I18n.tr("Sidebar")
                            visible: sidebarToggle.hovered
                        }
                        open: window.isCompact ? nav.drawerOpen : !nav.collapsed
                        onClicked: {
                            if (window.isCompact)
                                nav.drawerOpen = !nav.drawerOpen;
                            else
                                nav.collapsed = !nav.collapsed;
                        }
                    }
                    Rectangle {
                        visible: window.isExpanded
                        width: LithicTokens.size.hairline; height: window.fieldHeight / 2
                        anchors.verticalCenter: parent.verticalCenter
                        color: Tone.guide
                    }
                    BarButton {
                        glyph: "arrow_back"; accessibleName: I18n.tr("Back")
                        focusPolicy: Qt.NoFocus
                        enabled: window.historyIndex > 0
                        onClicked: window.goBack()
                    }
                    BarButton {
                        glyph: "arrow_forward"; accessibleName: I18n.tr("Forward")
                        focusPolicy: Qt.NoFocus
                        enabled: window.historyIndex < window.history.length - 1
                        onClicked: window.goForward()
                    }
                }

                Item { width: window.toolbarGroupGap; height: 1 }

                // One field: the folder path. Search lives in the sidebar head.
                Row {
                    id: fieldGroup
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.max(0, parent.width - navGroup.width - actionGroup.width - window.toolbarGroupGap * 2)

                    Search {
                        id: pathField
                        objectName: "pathField"
                        width: parent.width
                        height: window.fieldHeight
                        text: window.currentPath
                        glyph: "folder"
                        placeholderText: I18n.tr("Path")
                        Keys.onReturnPressed: {
                            const typed = pathField.text;
                            window.navigate(typed);
                            fileListPane.forceActiveFocus();
                        }
                        // An abandoned edit must not break the path binding or
                        // leave a half-typed path in the bar.
                        onActiveFocusChanged: {
                            if (!activeFocus)
                                pathField.text = Qt.binding(() => window.currentPath);
                        }
                    }
                }

                Item { width: window.toolbarGroupGap; height: 1 }

                // Action group: search, view layout, menu.
                Row {
                    id: actionGroup
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: window.fieldGap
                    // First, so the others keep their place when Trash opens.
                    BarButton {
                        id: emptyTrashButton
                        glyph: "delete_forever"
                        accessibleName: I18n.tr("Empty Trash")
                        visible: window.atTrash
                        focusPolicy: Qt.NoFocus
                        onClicked: window.startOperation("emptyTrash", "")
                    }
                    BarButton {
                        id: searchButton
                        objectName: "searchButton"
                        kind: window.searchBarOpen ? "gold" : "quiet"
                        glyph: "search"
                        accessibleName: I18n.tr("Search files")
                        focusPolicy: Qt.NoFocus
                        onClicked: window.openSearchBar()
                    }
                    BarButton {
                        glyph: Config.layoutGlyph(Config.nextLayout)
                        accessibleName: Config.nextLayout === Config.detailsLayout ? I18n.tr("Details view")
                            : Config.nextLayout === 0 ? I18n.tr("Grid view") : I18n.tr("List view")
                        focusPolicy: Qt.NoFocus
                        onClicked: window.chooseLayout(Config.nextLayout)
                    }
                    BarButton {
                        id: sizeButton
                        glyph: "text_fields"
                        accessibleName: I18n.tr("View size: %1").arg(Config.sizeSummary)
                        focusPolicy: Qt.TabFocus
                        onClicked: sizePopup.toggle()
                        ViewSizePopup {
                            id: sizePopup
                            parent: sizeButton
                            anchorItem: sizeButton
                            opener: sizeButton
                        }
                    }
                    BarButton {
                        id: menuButton
                        objectName: "menuButton"
                        glyph: "more_vert"
                        accessibleName: I18n.tr("Menu")
                        focusPolicy: Qt.TabFocus
                        onClicked: viewMenu.visible ? viewMenu.close() : viewMenu.open()
                        ViewMenu {
                            id: viewMenu
                            parent: menuButton
                            sortAscending: window.sortAscending
                            showHidden: window.showHidden
                            showPreview: Config.showPreview
                            canUndo: window.canUndo
                            canRedo: window.canRedo
                            undoLabel: window.undoLabel
                            redoLabel: window.redoLabel
                            onChosen: columns => window.chooseLayout(columns)
                            onChooseColumns: fileDetails.chooseColumns()
                            // the biggest and the newest are what those two are for
                            onSortBy: key => {
                                Config.layout.sortKey = key;
                                Config.setSortAscending(key !== "size" && key !== "modified");
                            }
                            onSortOrder: ascending => Config.setSortAscending(ascending)
                            onToggleHidden: window.toggleHiddenFiles()
                            onTogglePreview: window.togglePreviewPane()
                            onRefresh: window.refreshFolder()
                            onUndo: window.undo()
                            onRedo: window.redo()
                            onVisibleChanged: if (visible) settingsLoader.loading = true
                            onShowShortcuts: window.openSettings(3)
                            onShowSettings: window.openSettings(0)
                            onShowAbout: aboutDialog.open()
                            onNewTab: window.newTab()
                            onSearch: window.openSearchBar()
                        }
                    }
                }
            }
        }

        TabBar {
            id: tabBar
            visible: window.tabBarVisible
            x: fileColumn.x
            width: fileColumn.width
            y: window.tabBarTop
            height: window.tabBarHeight
            transfer: fileDrag
            tabs: window.tabs
            activeTabId: window.activeTabId
            onTabSelected: id => window.selectTab(id)
            onTabClosed: id => window.closeTab(id)
            onNewTabRequested: window.newTab()
            onTabMoved: (id, toIndex) => window.moveTab(id, toIndex)
        }

        // ── PANES: Places rail | file list ─────────────────────────────
        // The rail starts under the toolbar even when the tab strip is open;
        // only the file column moves down for the tabs.
        Row {
            y: window.tabBarTop
            width: parent.width
            height: Math.max(0, parent.height - y)
            spacing: window.sidebarGap

            // One place for the rail bindings, so the inline and drawer
            // copies cannot drift apart.
            component PlacesRail: Sidebar {
                transfer: fileDrag
                property bool closeOnNavigate: false
                currentPath: window.currentPath
                recent: window.recentDate
                devices: window.devices
                tasks: window.tasks
                onNavigate: path => {
                    window.navigate(path);
                    if (closeOnNavigate) nav.drawerOpen = false;
                }
                onNewTabRequested: path => {
                    window.newTab(path);
                    if (closeOnNavigate) nav.drawerOpen = false;
                }
                onRecentRequested: date => {
                    window.showRecent(date);
                    if (closeOnNavigate) nav.drawerOpen = false;
                }
                onContextMenuOpened: window.closeOtherMenus()
                onDismissTask: id => window.dismissTask(id)
                onClearCompleted: window.clearCompletedTasks()
                onMountRequested: device => window.mountDevice(device)
                onMountPromptRequested: device => window.requestMountDevice(device)
                onUnmountRequested: device => window.unmountDevice(device)
                onEjectRequested: device => window.requestEjectDevice(device)
            }

            Item {
                width: nav.width
                height: parent.height
                clip: true

                PlacesRail {
                    id: placesSidebar
                    anchors.fill: parent
                }
            }

            Item {
                id: fileColumn
                // Follow the rail's animated width directly. A second
                // animation here would lag and push the right edge past the window.
                y: window.tabBarVisible ? window.tabBarHeight + window.toolbarGap : 0
                width: Math.max(0, parent.width - nav.width - window.sidebarGap)
                height: Math.max(0, parent.height - y)

                SearchBar {
                    id: searchBar
                    visible: window.searchBarOpen
                    width: parent.width
                    height: window.searchBarOpen ? implicitHeight : 0
                    query: window.searchText
                    filters: window.searchFilters
                    scope: window.searchScope
                    onQueryEdited: text => {
                        window.searchText = text;
                        window._pickFirst = false;
                        searchDebounce.restart();
                    }
                    onSubmitted: {
                        searchDebounce.stop();
                        window.commitSearch();
                        fileListPane.forceActiveFocus();
                        window._pickFirst = true;
                    }
                    onCloseRequested: window.clearSearch()
                    onScopeRequested: scope => {
                        if (scope === window.searchScope) return;
                        Config.setSearchScope(scope);
                        searchDebounce.stop();
                        window.commitSearch();
                    }
                    onFiltersEdited: filters => {
                        searchDebounce.stop();
                        window.searchFilters = filters;
                        window.commitSearch();
                    }
                    onFilterOpened: window.closeMenusForFilter()
                }

                CutRect {
                    id: fileListPane
                    objectName: "fileListPane"
                    width: parent.width
                    height: Math.max(0, parent.height - y)
                    y: window.searchBarOpen ? searchBar.height + window.toolbarGap : 0
                    // Native frame cuts: larger at the head, smaller at the foot.
                    part: "pane"
                    fill: window.planes.pane
                    strokeWidth: 1
                    strokeColor: window.planes.paneStroke
                    focus: true

                // Tab stops at the files. It marks the first one, so the reader
                // sees where the arrow keys start.
                Item {
                    activeFocusOnTab: !fileListPane.activeFocus && window.shownFiles.length > 0
                    onActiveFocusChanged: {
                        if (!activeFocus) return;
                        fileListPane.forceActiveFocus();
                        if (!window.selectedPaths.length) window.moveCursor("home", false);
                    }
                }

                // Ctrl changes a live in-window drag to a copy. File shortcuts
                // are window-level so they keep working after a menu or dialog
                // closes and focus is no longer on the pane.
                Keys.onReleased: event => {
                    if (fileDrag.active && event.key === Qt.Key_Control) fileDrag.copy = false;
                }
                Keys.onPressed: event => {
                    if (fileDrag.active && event.key === Qt.Key_Control) fileDrag.copy = true;
                }

                // Registration paper under everything, as on the Hub's sheet.
                RegSheet { visible: Tone.engraved; anchors.fill: parent }

                Column {
                    anchors.fill: parent

                    // Masthead: number, place, gloss, fact and tick ruler.
                    Item {
                        width: parent.width
                        height: window.fileHeaderHeight
                        FileMasthead {
                            readonly property int lead: Tone.engraved
                                ? (window.isCompact ? FrameMetrics.mastheadCompactInset : FrameMetrics.mastheadInset)
                                : 16
                            x: I18n.rtl ? 10 : lead
                            y: Tone.engraved ? 4 : 0
                            width: parent.width - lead - 10
                            number: String(window.historyIndex + 1).padStart(2, "0")
                            place: window.folderId
                            title: window.folderTitle
                        }
                    }

                    Item {
                        id: listingPane
                        width: previewPane.visible
                            ? Math.max(0, parent.width - previewPane.width - window.sidebarGap)
                            : parent.width
                        height: parent.height - window.fileHeaderHeight
                            - window.statusBarHeight - LithicTokens.space.s2
                        clip: true
                        readonly property real filesWidth: Math.max(0, width - scrollRail.width)
                        property real sizeWheelRemainder: 0

                        function applySizeWheelDelta(delta, threshold) {
                            const direction = delta > 0 ? 1 : -1;
                            if (sizeWheelRemainder !== 0
                                    && Math.sign(sizeWheelRemainder) !== direction)
                                sizeWheelRemainder = 0;
                            sizeWheelRemainder += delta;
                            const steps = Math.floor(Math.abs(sizeWheelRemainder) / threshold);
                            if (steps < 1) return;
                            sizeWheelRemainder -= direction * steps * threshold;
                            Config.setSizeStep(Config.sizeStep + direction * steps);
                        }

                        WheelHandler {
                            target: null
                            enabled: window.fileShortcutsEnabled
                            acceptedDevices: PointerDevice.Mouse | PointerDevice.TouchPad
                            acceptedModifiers: Qt.ControlModifier
                            onEnabledChanged: if (!enabled) listingPane.sizeWheelRemainder = 0
                            onWheel: event => {
                                const angle = event.angleDelta.y;
                                const delta = angle !== 0 ? angle : event.pixelDelta.y;
                                if (delta === 0) return;
                                listingPane.applySizeWheelDelta(delta, angle !== 0 ? 120 : 48);
                                event.accepted = true;
                            }
                        }

                        // Measure with the whole pane first. Reserving the bar can
                        // itself wrap a row, which must not keep the bar visible.
                        Item {
                            id: scrollRail
                            objectName: "fileScrollRail"
                            readonly property bool needed: {
                                const count = window.shownFiles.length;
                                if (window.detailsView) return count * fileDetails.rowHeight > fileDetails.rows.height;
                                const full = window.gridView ? Config.gridMetrics(listingPane.width, count)
                                                             : Config.listMetrics(listingPane.width);
                                return Math.ceil(count / full.columns) * full.cellHeight > window.activeListing.height;
                            }
                            width: needed ? 2 * LithicTokens.space.s2 : 0
                            visible: needed
                            x: parent.width - width
                            y: selectionBox.y
                            height: selectionBox.height
                            z: 1
                        }

                        // Right-click on blank space opens the same menu, so
                        // Paste is reachable even when no file is selected.
                        MouseArea {
                            anchors.fill: parent
                            z: -1
                            acceptedButtons: Qt.RightButton
                            onClicked: mouse => window.showContextMenu("", this, mouse.x, mouse.y)
                        }

                        // External files can also land in the open directory.
                        // The item targets above this surface get first choice.
                        FileDropArea {
                            anchors.fill: parent
                            transfer: fileDrag
                            folder: window.usingBackend ? window.currentPath : ""
                        }

                        // An empty pane says why. A failed read shows the
                        // error in the pane itself instead of only in the
                        // thin status strip, and a folder that really is
                        // empty says so, so blank space is never a guess.
                        Label {
                            anchors.centerIn: parent
                            width: parent.width - 2 * LithicTokens.space.s4
                            horizontalAlignment: Text.AlignHCenter
                            wrapMode: Text.Wrap
                            visible: (window.searchActive ? window.shownFiles.length === 0
                                    : window.files.length === 0)
                                && (window.usingBackend || window.notice !== "")
                            text: window.noticeIsError && window.notice !== ""
                                ? window.notice
                                : window.searchActive
                                    ? (window.searchPending ? I18n.tr("Searching...") : I18n.tr("No matches"))
                                    : I18n.tr("This folder is empty")
                            typeRole: "body"
                            inkRole: window.noticeIsError ? "jasper" : "fg3"
                        }

                        // Both views share their frame and model here, so a
                        // metric change cannot leave one behind. cacheBuffer
                        // keeps one screen of tiles alive above and below the
                        // viewport, so scrolling back does not rebuild every
                        // delegate and re-request every preview.
                        component FileListing: GridView {
                            id: listing
                            required property var sizing
                            readonly property real inset: Config.viewMetrics.itemGap / 2
                            y: inset
                            height: Math.max(0, parent.height - 2 * inset)
                            width: Math.max(0, listingPane.filesWidth - 2 * x)
                            T.ScrollBar.vertical: FileScrollBar {
                                parent: scrollRail
                                view: listing
                            }
                            clip: true
                            cacheBuffer: Math.max(0, height * 2)
                            cellWidth: sizing.cellWidth
                            cellHeight: sizing.cellHeight
                            // the hidden layout holds no rows, so it builds and draws none
                            model: window.activeListing === listing ? window.shownFiles : []

                            // View-driven prefetch. The delegate asks only for
                            // what it renders; this warms the rows a fast
                            // scroll is about to reach so the user never
                            // catches up with an empty tile.
                            property int prefetchDirection: 1
                            property real prefetchLastY: 0
                            property bool prefetchDirty: true
                            // Change triggers only: runPrefetch does not read
                            // these; the handlers below react to them.
                            property string prefetchFolder: window.currentPath
                            property string prefetchSize: Config.viewSize
                            property bool prefetchActive: window.usingBackend

                            readonly property int prefetchColumns: sizing.columns

                            function schedulePrefetch(immediate) {
                                if (immediate) {
                                    prefetchDirty = false;
                                    runPrefetch();
                                } else {
                                    prefetchDirty = true;
                                }
                            }

                            // Let the view settle its contentY and count before
                            // the window is measured. A folder change resets
                            // the scroll position in the same turn.
                            function schedulePrefetchSoon() {
                                Qt.callLater(function () {
                                    prefetchLastY = contentY;
                                    schedulePrefetch(true);
                                });
                            }

                            function resetPrefetch() {
                                prefetchDirection = 1;
                                schedulePrefetchSoon();
                            }

                            function warmRow(row, range, files, size) {
                                const columns = prefetchColumns;
                                const first = Math.max(range.start, row * columns);
                                const last = Math.min(range.end, files.length - 1,
                                    (row + 1) * columns - 1);
                                for (let i = first; i <= last; i++) {
                                    const entry = files[i];
                                    if (!entry || !Prefetch.eligible(entry.kind)) continue;
                                    if (Backend.thumbnailReady(entry.path, size)
                                        || Backend.thumbnailPending(entry.path, size)) continue;
                                    const onScreen = row >= range.firstVisible
                                        && row <= range.lastVisible;
                                    Backend.thumbnail(entry.path, size, onScreen ? 0 : 1, null);
                                }
                            }

                            function runPrefetch() {
                                if (!visible || !window.usingBackend) return;
                                const files = window.shownFiles;
                                if (!files || files.length === 0) return;
                                const range = Prefetch.rowWindow({
                                    count: files.length,
                                    columns: prefetchColumns,
                                    cellHeight: cellHeight,
                                    contentY: contentY,
                                    viewHeight: height,
                                    direction: prefetchDirection
                                });
                                if (range.end < range.start) return;
                                const size = sizing.imageSize;
                                // Nearest rows first: the row just past the
                                // viewport, then the rows just above it, so a
                                // fast scroll finds its next tiles already warm.
                                for (let row = range.lastVisible + 1; row <= range.lastRow; row++)
                                    warmRow(row, range, files, size);
                                for (let row = range.firstVisible - 1; row >= range.firstRow; row--)
                                    warmRow(row, range, files, size);
                            }

                            // A short throttle, not a debounce: a flick keeps
                            // warming rows while it moves instead of waiting
                            // for the scroll to stop.
                            Timer {
                                interval: 100
                                repeat: true
                                running: listing.visible
                                onTriggered: {
                                    if (!listing.prefetchDirty) return;
                                    listing.prefetchDirty = false;
                                    listing.runPrefetch();
                                }
                            }

                            onContentYChanged: {
                                prefetchDirection = Prefetch.direction(
                                    prefetchLastY, contentY, prefetchDirection);
                                prefetchLastY = contentY;
                                prefetchDirty = true;
                            }
                            onVisibleChanged: {
                                if (visible) schedulePrefetchSoon();
                            }
                            onCountChanged: schedulePrefetchSoon()
                            onModelChanged: schedulePrefetchSoon()
                            onWidthChanged: schedulePrefetchSoon()
                            onHeightChanged: schedulePrefetchSoon()
                            onPrefetchFolderChanged: resetPrefetch()
                            onPrefetchSizeChanged: resetPrefetch()
                            onPrefetchColumnsChanged: schedulePrefetchSoon()
                            onPrefetchActiveChanged: {
                                if (prefetchActive) schedulePrefetchSoon();
                            }
                            Component.onCompleted: {
                                prefetchLastY = contentY;
                                prefetchDirection = 1;
                            }
                        }

                        FileListing {
                            id: fileList
                            visible: window.activeListing === fileList
                            x: inset
                            sizing: Config.listMetrics(listingPane.filesWidth)
                            delegate: FileListItem {
                                transfer: fileDrag
                                width: fileList.cellWidth
                                rowHeight: fileList.cellHeight
                                imageSize: fileList.sizing.imageSize
                                isSelected: window.highlighted.has(modelData.path)
                                opacity: window.cutPaths.has(modelData.path) ? 0.5 : 1
                                onPicked: (path, modifiers) => window.pickFile(path, modifiers)
                                onOpened: path => window.activateEntry(path)
                                onContextRequested: (path, source, x, y) => window.showContextMenu(path, source, x, y)
                            }
                        }

                        FileListing {
                            id: fileGrid
                            visible: window.gridView
                            sizing: Config.gridMetrics(width, count)
                            delegate: FileGridItem {
                                transfer: fileDrag
                                tileWidth: fileGrid.sizing.tileWidth
                                nameLines: fileGrid.sizing.nameLines
                                isSelected: window.highlighted.has(modelData.path)
                                opacity: window.cutPaths.has(modelData.path) ? 0.5 : 1
                                onPicked: (path, modifiers) => window.pickFile(path, modifiers)
                                onOpened: path => window.activateEntry(path)
                                onContextRequested: (path, source, x, y) => window.showContextMenu(path, source, x, y)
                            }
                        }

                        DetailsView {
                            transfer: fileDrag
                            scrollTrack: scrollRail
                            id: fileDetails
                            width: listingPane.filesWidth
                            height: parent.height
                            visible: window.detailsView
                            entries: window.detailsView || Config.sortKey !== "name" ? window.filteredFiles : []
                            highlighted: window.highlighted
                            cutPaths: window.cutPaths
                            ascending: window.sortAscending
                            onReverseOrder: Config.setSortAscending(!window.sortAscending)
                            onPicked: (path, modifiers) => window.pickFile(path, modifiers)
                            onOpened: path => window.activateEntry(path)
                            onClearSelection: window.clearSelection()
                            onContextRequested: (path, source, x, y) => window.showContextMenu(path, source, x, y)
                            onUnavailable: message => window.setNotice(message, true)
                        }

                        SelectionBox {
                            id: selectionBox
                            objectName: "selectionBox"
                            width: listingPane.filesWidth
                            y: window.detailsView ? fileDetails.rows.y : 0
                            height: parent.height - y
                            view: window.detailsView ? fileDetails.rows : window.activeListing
                            entries: window.shownFiles
                            selectedPaths: window.selectedPaths
                            onFinished: paths => {
                                window.dropNotice();
                                window.selectedPaths = paths;
                                window.selectionAnchor = paths.length ? paths[0] : "";
                            }
                        }
                    }

                    // Details at the left, the sheet's colophon at the right.
                    Item {
                        width: parent.width
                        height: window.statusBarHeight
                        Rectangle {
                            anchors.top: parent.top
                            width: parent.width
                            height: LithicTokens.size.hairline
                            visible: Tone.hasDivider
                            color: Tone.divider
                        }
                        Label {
                            id: statusLabel
                            anchors.left: parent.left
                            anchors.leftMargin: Tone.engraved
                                ? (window.isCompact ? FrameMetrics.mastheadCompactInset : FrameMetrics.mastheadInset)
                                : 16
                            anchors.verticalCenter: parent.verticalCenter
                            text: window.statusText
                            typeRole: "caption"
                            inkRole: window.noticeIsError ? "jasper" : "fg3"
                        }
                        Label {
                            anchors.left: statusLabel.right
                            anchors.leftMargin: LithicTokens.space.s4
                            anchors.right: parent.right
                            anchors.rightMargin: LithicTokens.space.s4
                                + (colophon.visible ? colophon.width + colophon.anchors.rightMargin : 0)
                            anchors.verticalCenter: parent.verticalCenter
                            text: window.selectionStatus
                            typeRole: "caption"
                            inkRole: window.noticeIsError ? "jasper" : "fg3"
                            elide: Text.ElideRight
                            visible: text !== ""
                        }
                        FileColophon {
                            id: colophon
                            anchors.right: parent.right
                            anchors.rightMargin: 20
                            anchors.verticalCenter: parent.verticalCenter
                            // Leave room for the selection or an error in a narrow pane.
                            // The barcode is an engraved ornament.
                            visible: Tone.engraved && width + anchors.rightMargin < parent.width / 2
                            folderId: window.folderId
                        }
                    }
                }

                PreviewPane {
                    id: previewPane
                    objectName: "previewPane"
                    visible: window.previewPaneVisible
                    anchors.right: parent.right
                    anchors.top: parent.top
                    anchors.topMargin: window.fileHeaderHeight
                    width: 264
                    height: listingPane.height
                    // a hidden pane decodes and reads nothing
                    path: window.previewPaneVisible ? window.selectedPath : ""
                    entry: window.selectedEntry
                    stat: window.selectedStats
                    folderSize: window.selectedFolderSize
                    selectedCount: window.selectedPaths.length
                    refreshTick: window.previewRefresh
                    folderTitle: window.folderTitle
                    files: visible ? window.shownFiles : []
                    atTrash: window.atTrash
                    chosen: visible && window.selectedPaths.length > 1
                        ? window.selectedPaths.slice(0, 3).map(window.findEntry).filter(entry => entry) : []
                    onActed: kind => {
                        if (kind === "open") window.activateEntry(window.selectedPath, true);
                        else window.startOperation(kind, window.selectedPath);
                    }
                    onLooked: window.lookAt(window.selectedPath)
                }

                FileContextMenu {
                    id: fileMenu
                    objectName: "fileMenu"
                    property point invocation
                    readonly property bool offersCreation: items.some(item => item.submenu)
                    width: offersCreation ? createMenu.outerWidth : implicitWidth
                    height: parent ? Math.min(implicitHeight, parent.height) : implicitHeight
                    x: offersCreation ? createMenu.positionHost(invocation.x)
                        : Math.max(0, Math.min(invocation.x, parent.width - width))
                    y: Math.max(0, Math.min(invocation.y, parent.height - height))
                    canCreate: window.canCreate
                    canUndo: window.canUndo
                    canRedo: window.canRedo
                    undoLabel: window.undoLabel
                    redoLabel: window.redoLabel
                    visible: false
                    z: 10
                    onAction: (name, path) => window.startOperation(name, path)
                    onReleased: fileListPane.forceActiveFocus()
                    submenu: CreateNewMenu {
                        id: createMenu
                        host: fileMenu
                        onChosen: (command, extension) => window.startOperation(command, fileMenu.filePath, extension)
                    }
                }
                }
            }
        }

        // Compact: the rail slides over the pane, it does not push it away.
        Rectangle {
            id: compactScrim
            anchors.fill: parent
            z: 40
            visible: window.isCompact
            color: Lithic.alpha(Lithic.scrim, Lithic.dark ? 0.42 : 0.3)
            opacity: nav.drawerOpen ? 1 : 0
            enabled: nav.drawerOpen
            Behavior on opacity { NumberAnimation { duration: Tone.move } }
            MouseArea {
                anchors.fill: parent
                onClicked: nav.drawerOpen = false
            }
        }

        Item {
            id: compactDrawer
            anchors.top: parent.top
            anchors.bottom: parent.bottom
            width: window.sidebarExpandedWidth
            x: I18n.rtl
                ? (nav.drawerOpen ? parent.width - width : parent.width)
                : (nav.drawerOpen ? 0 : -width)
            z: 41
            visible: window.isCompact
            clip: true
            Behavior on x {
                NumberAnimation {
                    duration: Tone.move
                    easing.type: Easing.OutCubic
                }
            }
            // A second rail costs as much as the first, so only a narrow
            // window builds one.
            Loader {
                id: drawerLoader
                anchors.fill: parent
                active: window.isCompact
                sourceComponent: PlacesRail {
                    showBrand: true
                    closeOnNavigate: true
                }
            }
        }

    }

    readonly property bool canCreate: window.usingBackend && !window.atTrash
    readonly property bool actionsBlocked: selectionBox.tracking || fileDrag.active || dropMenu.visible
        || dialogVisible || searchBar.filterPopupVisible
    readonly property bool dialogVisible: look.open || transferDialog.visible || createDialog.visible
        || operationDialog.visible || propertiesDialog.visible || aboutDialog.visible
        || conflictDialog.visible
    readonly property bool textInputActive: pathField.activeFocus
        || searchBar.searchField.activeFocus
    readonly property bool fileShortcutsEnabled: !window.actionsBlocked && !window.textInputActive
        && !viewMenu.visible && !sizePopup.visible && !fileDetails.columnsOpen
        && !fileMenu.visible && !nav.drawerOpen
    Shortcut {
        sequence: "Ctrl+C"
        context: Qt.WindowShortcut
        enabled: window.fileShortcutsEnabled && window.selectedPaths.length > 0
        onActivated: window.setClipboard("copy", window.operationPaths(""))
    }
    Shortcut {
        sequence: "Ctrl+X"
        context: Qt.WindowShortcut
        enabled: window.fileShortcutsEnabled && window.selectedPaths.length > 0
        onActivated: window.setClipboard("cut", window.operationPaths(""))
    }
    Shortcut {
        sequence: "Ctrl+V"
        context: Qt.WindowShortcut
        enabled: window.fileShortcutsEnabled
        onActivated: window.paste()
    }
    Shortcut {
        sequence: "Ctrl+A"
        context: Qt.WindowShortcut
        enabled: window.fileShortcutsEnabled && window.shownFiles.length > 0
        onActivated: window.selectAll()
    }
    Shortcut {
        sequences: [StandardKey.ZoomIn, "Ctrl+="]
        enabled: window.fileShortcutsEnabled
        onActivated: Config.setSizeStep(Config.sizeStep + 1)
    }

    Shortcut {
        sequences: [StandardKey.ZoomOut]
        enabled: window.fileShortcutsEnabled
        onActivated: Config.setSizeStep(Config.sizeStep - 1)
    }

    Shortcut {
        sequence: "Ctrl+H"
        context: Qt.WindowShortcut
        enabled: window.fileShortcutsEnabled
        onActivated: window.toggleHiddenFiles()
    }
    Shortcut {
        sequence: "Ctrl+I"
        context: Qt.WindowShortcut
        enabled: window.fileShortcutsEnabled
        onActivated: window.togglePreviewPane()
    }
    Shortcut {
        sequence: "Ctrl+Z"
        context: Qt.WindowShortcut
        enabled: window.canUndo && !window.actionsBlocked && !window.textInputActive
            && !viewMenu.visible && !sizePopup.visible && !fileDetails.columnsOpen
            && !fileMenu.visible && !nav.drawerOpen
        onActivated: window.undo()
    }
    Shortcut {
        sequence: "Ctrl+Shift+Z"
        context: Qt.WindowShortcut
        enabled: window.canRedo && !window.actionsBlocked && !window.textInputActive
            && !viewMenu.visible && !sizePopup.visible && !fileDetails.columnsOpen
            && !fileMenu.visible && !nav.drawerOpen
        onActivated: window.redo()
    }
    Shortcut {
        sequence: "F5"
        context: Qt.WindowShortcut
        enabled: !window.actionsBlocked && !viewMenu.visible && !sizePopup.visible
            && !fileDetails.columnsOpen && !fileMenu.visible && !nav.drawerOpen
        onActivated: window.refreshFolder()
    }
    Shortcut {
        sequence: "Ctrl+R"
        context: Qt.WindowShortcut
        enabled: !window.actionsBlocked && !window.textInputActive && !viewMenu.visible
            && !sizePopup.visible && !fileDetails.columnsOpen && !fileMenu.visible && !nav.drawerOpen
        onActivated: window.refreshFolder()
    }
    Shortcut {
        sequence: "Ctrl+,"
        context: Qt.WindowShortcut
        enabled: !window.actionsBlocked && !window.textInputActive && !viewMenu.visible
            && !sizePopup.visible && !fileDetails.columnsOpen && !fileMenu.visible && !nav.drawerOpen
        onActivated: window.openSettings(0)
    }
    Shortcut {
        sequence: "Ctrl+/"
        context: Qt.WindowShortcut
        enabled: !window.actionsBlocked && !window.textInputActive && !viewMenu.visible
            && !sizePopup.visible && !fileDetails.columnsOpen && !fileMenu.visible && !nav.drawerOpen
        onActivated: window.openSettings(3)
    }
    Shortcut {
        sequence: "Ctrl+Shift+N"
        context: Qt.WindowShortcut
        enabled: window.canCreate && !window.actionsBlocked && !viewMenu.visible
            && !sizePopup.visible && !fileDetails.columnsOpen && !nav.drawerOpen
        onActivated: window.startOperation("createFolder", "")
    }
    Shortcut {
        sequence: "Ctrl+T"
        context: Qt.WindowShortcut
        enabled: !window.actionsBlocked && !window.textInputActive && !viewMenu.visible
            && !sizePopup.visible && !fileDetails.columnsOpen && !fileMenu.visible && !nav.drawerOpen
        onActivated: window.newTab()
    }
    Shortcut {
        sequence: "Ctrl+W"
        context: Qt.WindowShortcut
        enabled: window.tabs.length > 1 && !window.actionsBlocked && !window.textInputActive
            && !viewMenu.visible && !sizePopup.visible && !fileDetails.columnsOpen
            && !fileMenu.visible && !nav.drawerOpen
        onActivated: window.closeTab(window.activeTabId)
    }
    Shortcut {
        sequence: "Ctrl+Tab"
        context: Qt.WindowShortcut
        enabled: window.tabs.length > 1 && window.fileShortcutsEnabled
        onActivated: window.stepTab(1)
    }
    Shortcut {
        sequence: "Ctrl+Shift+Tab"
        context: Qt.WindowShortcut
        enabled: window.tabs.length > 1 && window.fileShortcutsEnabled
        onActivated: window.stepTab(-1)
    }
    Shortcut {
        sequence: "Ctrl+L"
        enabled: !window.actionsBlocked
        context: Qt.WindowShortcut
        onActivated: {
            pathField.forceActiveFocus();
            pathField.selectAll();
        }
    }
    Shortcut {
        sequence: "Ctrl+F"
        enabled: !window.actionsBlocked
        context: Qt.WindowShortcut
        onActivated: window.openSearchBar(true)
    }
    Shortcut {
        sequence: "Ctrl+Shift+F"
        context: Qt.WindowShortcut
        enabled: !window.actionsBlocked
        onActivated: window.openSearchBar(true)
    }
    Shortcut {
        sequence: "Alt+Left"
        context: Qt.WindowShortcut
        enabled: !window.actionsBlocked && window.historyIndex > 0
        onActivated: window.goBack()
    }
    Shortcut {
        sequence: "Alt+Right"
        context: Qt.WindowShortcut
        enabled: !window.actionsBlocked && window.historyIndex < window.history.length - 1
        onActivated: window.goForward()
    }
    Shortcut {
        sequence: "F2"
        context: Qt.WindowShortcut
        enabled: window.fileShortcutsEnabled && window.selectedPaths.length === 1
        onActivated: window.startOperation("rename", window.selectedPath)
    }
    Shortcut {
        sequence: "Alt+Return"
        context: Qt.WindowShortcut
        enabled: window.fileShortcutsEnabled && window.selectedPaths.length > 0
        onActivated: window.startOperation("properties", window.selectedPath)
    }
    Shortcut {
        sequence: "Delete"
        context: Qt.WindowShortcut
        enabled: window.fileShortcutsEnabled
            && (window.selectedPaths.length > 0 || (window.atTrash && window.files.length > 0))
        onActivated: {
            if (!window.atTrash) {
                window.startOperation("trash", window.selectedPath);
                return;
            }
            if (window.selectedPaths.length > 0)
                window.startOperation("deleteTrashItem", window.selectedPath);
            else
                window.startOperation("emptyTrash", "");
        }
    }
    Shortcut {
        sequence: "Escape"
        context: Qt.WindowShortcut
        enabled: !viewMenu.visible && !sizePopup.visible && !fileDetails.columnsOpen
            && !dropMenu.visible && !dialogVisible && !createMenu.visible
            && !searchBar.filterPopupVisible
        onActivated: {
            if (selectionBox.tracking) {
                selectionBox.cancel();
                return;
            }
            if (fileDrag.active) {
                fileDrag.cancel();
                return;
            }
            if (searchBar.searchField.activeFocus) {
                if (searchBar.searchField.text.length > 0) {
                    searchBar.searchField.clear();
                } else {
                    window.clearSearch();
                }
                return;
            }
            if (window.textInputActive) {
                fileListPane.forceActiveFocus();
                return;
            }
            // one step at a time: what is open goes first, the selection last
            if (fileMenu.visible || nav.drawerOpen) {
                fileMenu.visible = false;
                nav.drawerOpen = false;
                return;
            }
            window.clearSelection();
        }
    }

    Look {
        id: look
        anchors.fill: parent
        z: 60
        onMoved: path => {
            window.selectedPaths = [path];
            window.selectionAnchor = window.cursorPath = path;
            window.revealIndex(window.shownFiles.findIndex(file => file.path === path));
        }
        onOpened: path => {
            look.close();
            window.activateEntry(path, true);
        }
        onClosed: fileListPane.forceActiveFocus()
    }

    FileDrag {
        id: fileDrag
        z: 1001
        enabled: !window.atTrash && !dropMenu.visible && !window.dialogVisible
        currentPath: window.currentPath
        pathsFor: window.dragPaths
        onRefused: message => window.setNotice(message, true)
        onImported: (paths, folder, position) => dropMenu.openFor(paths, folder, position, true)
        onRequested: (paths, folder, copy, position) => {
            if (copy) window.transferFiles("copy", paths, folder);
            else dropMenu.openFor(paths, folder, position);
        }
    }

    FileDropMenu {
        id: dropMenu
        parent: window
        onChosen: (command, paths, folder) => {
            if (dropMenu.external) {
                // Paths from another app are untrusted MIME data. Confirm them
                // in the same dialog as pasted files before running the action.
                transferDialog.openFor(paths, folder, command === "move" ? "cut" : command, "drop");
                return;
            }
            const selected = window.operationPaths("");
            if (window.atTrash || selected.length !== paths.length
                || paths.some((path, i) => path !== selected[i])) {
                window.setNotice(I18n.tr("The selection changed. Drag the items again."), true);
                return;
            }
            window.transferFiles(command, paths, folder);
        }
    }

    AboutDialog {
        id: aboutDialog
        opener: menuButton
    }

    Confirm {
        id: mountConfirm
        objectName: "mountConfirm"
        overlayParent: window
        title: window.mountTarget
            ? I18n.tr("Mount %1?").arg(window.mountTarget.name)
            : I18n.tr("Mount device?")
        text: I18n.tr("This device is not mounted. Mount it to open its files.")
        actionText: I18n.tr("Mount")
        cancelText: I18n.tr("Cancel")
        destructive: false
        onConfirmed: {
            const device = window.mountTarget;
            window.mountTarget = null;
            window.mountDevice(device);
        }
        onCancelled: window.mountTarget = null
        onOpenedChanged: if (!opened) window.mountTarget = null
    }

    Confirm {
        id: ejectConfirm
        objectName: "ejectConfirm"
        overlayParent: window
        title: window.ejectTarget
            ? I18n.tr("Eject %1?").arg(window.ejectTarget.name)
            : I18n.tr("Eject device?")
        text: I18n.tr("Unmount this device and power it off? Make sure no files are open from it.")
        actionText: I18n.tr("Eject")
        cancelText: I18n.tr("Cancel")
        destructive: true
        onConfirmed: {
            const device = window.ejectTarget;
            window.ejectTarget = null;
            window.ejectDevice(device);
        }
        onCancelled: window.ejectTarget = null
        onOpenedChanged: if (!opened) window.ejectTarget = null
    }

    Window.onActiveChanged: if (window.windowActive) {
        window.syncDesktopClipboard();
        window.refreshDevices();
    }

    Connections {
        target: Quickshell
        function onClipboardTextChanged() {
            window.syncDesktopClipboard();
        }
    }

    TransferDialog {
        id: transferDialog
        onConfirmed: transferMode => {
            const command = transferMode === "cut" ? "move" : transferMode;
            const consumedClipboard = transferMode === "cut" && transferDialog.origin === "clipboard";
            window.transferFiles(command, sources, destination, outcome => {
                if (consumedClipboard && (!outcome || outcome.skipped === 0)) {
                    window.desktopClipboardFiles = false;
                    Backend.clearClipboard();
                }
            });
        }
    }

    ConflictDialog {
        id: conflictDialog
        onResolved: (action, name) => window.finishConflict(action, name)
    }

    CreateDialog {
        id: createDialog
        onCreated: (parentPath, name, command, createdPath) => {
            if (window.atTrash) return;
            if (createdPath && command)
                window.record({ kind: "create", items: [{ path: createdPath, command: command }] });
            window.creationRefresh = {
                id: window._requestListing(window.currentPath), name: name,
                parentPath: parentPath, folder: createDialog.folder
            };
        }
    }

    OperationDialog {
        id: operationDialog
        objectName: "operationDialog"
        onConfirmed: text => window.submitOperation(text)
    }

    PropertiesDialog {
        id: propertiesDialog
        onPermissionsRequested: (paths, mode) => window.setPermissions(paths, mode)
    }

    // Settings is a whole second window. Opening the menu starts building it,
    // so it is ready by the time its row is clicked and never slows the launch.
    LazyLoader {
        id: settingsLoader
        SettingsWindow {
            selectedPath: window.selectedPath
            selectedCount: window.selectedPaths.length
            updateNoticeFor: window.updateNotice
            onRefreshRequested: window.refreshListing()
            onToggleDetailColumn: key => fileDetails.toggleColumn(key)
            onApplyUpdateRequested: window.acceptUpdate()
        }
    }
    readonly property var settingsWindow: settingsLoader.item
    function openSettings(tab) {
        settingsLoader.active = true;
        settingsLoader.item.openTab(tab);
    }
}
