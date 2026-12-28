// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Ryofiles main window, the Folio: places as icons, one long line that holds the
// folders above and the other tabs, the open folder as a sheet with its name on
// a tab, details beside it, and one slim bar at the foot.
// Draws in the shell's live design.

import QtQuick
import QtQuick.Templates as T
import Quickshell
import Quickshell.Io
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/files.js" as Files
import "lib/folio.js" as Folio
import "lib/details.js" as Details
import "lib/drop.js" as Drop
import "lib/ask.js" as Ask
import "lib/search.js" as FileSearch
import "lib/clipboard.js" as Clipboard
import "lib/history.js" as History
import "lib/job.js" as Job
import "lib/git.js" as Git
import "lib/conflict.js" as Conflict
import "lib/corner.js" as Corner
import "lib/selection.js" as Selection
import "lib/operations.js" as Operations
import "lib/progress.js" as Progress
import "lib/archive.js" as Archive
import "lib/properties.js" as Properties
import "lib/protocol.js" as Protocol
import "lib/places.js" as Places
import "lib/prefetch.js" as Prefetch
import "lib/reader.js" as Reader
import "lib/session.js" as Session
import "lib/side.js" as Side
import "lib/recipe.js" as Recipe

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
    readonly property real gap: FrameMetrics.gap
    readonly property int railWidth: FrameMetrics.railWidth
    readonly property int spineWidth: FrameMetrics.spineWidth
    readonly property int panelWidth: FrameMetrics.panelWidth(width)
    // the sheet's tab, and the strip beside it that holds the view buttons
    readonly property int lid: FrameMetrics.lid
    // files scroll under the bay, so the last row needs this much below it
    readonly property int footRoom: findBar.line + FrameMetrics.bayRoom + 22
    Binding { target: Backend; property: "pixelRatio"; value: window.QsWindow.window?.devicePixelRatio ?? 1 }

    readonly property bool overview: Config.homeOverview && window.currentPath === window.homePath && !window.showsResults && window.usingBackend
    readonly property bool detailsView: Config.currentLayout === Config.detailsLayout && !window.overview
    readonly property bool daysView: Config.currentLayout === Config.daysLayout
    readonly property Item activeListing: detailsView ? fileDetails : stage.board
    readonly property bool sortAscending: Config.sortAscending
    // ── responsive frame classes ────────────────────────────────────────
    // Below this the details panel gives its room to the files.
    readonly property bool isCompact: width < FrameMetrics.compactMax

    // The side bar. In a narrow window it lies over the files for one pick, and
    // that is never taken for the reader's choice.
    property bool sideOver: false
    onIsCompactChanged: window.sideOver = false
    readonly property bool sideOpen: window.isCompact ? window.sideOver : Config.sideOpen
    function toggleSide() {
        if (window.isCompact) window.sideOver = !window.sideOver;
        else Config.setSideOpen(!Config.sideOpen);
    }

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
    // the desktop's own title bar has its X already
    readonly property bool titled: desktopFile.item !== null && desktopFile.item.titled
    readonly property string session: Quickshell.env("UMBRIEL_SOCKET") ? "umbriel" : Quickshell.env("HYPRLAND_INSTANCE_SIGNATURE") ? "hyprland" : ""
    Loader {
        id: desktopFile
        active: window.session !== ""
        sourceComponent: FileView {
            property bool titled: false
            path: (Quickshell.env("XDG_CONFIG_HOME") || Quickshell.env("HOME") + "/.config") + "/ryoku/desktop.json"
            blockLoading: true
            watchChanges: true
            printErrors: false
            onFileChanged: reload()
            onLoaded: try { titled = Corner.hasBar(window.session, JSON.parse(text())); } catch (error) { titled = false; }
            onLoadFailed: titled = false
        }
    }
    // what the X takes of the strip above the sheet
    readonly property real cornerWidth: window.titled ? 0 : closeWindow.width + 2
    readonly property string folderTitle: {
        return window.placeTitle(window.currentPath);
    }
    // where a chain of folders starts, and what its first one is called
    readonly property var roots: [{ path: "/", title: I18n.tr("Computer") }, { path: window.homePath, title: I18n.tr("Home") }]
        .concat(window.devices.filter(device => device.path && device.path !== "/" && device.mounted !== false)
            .map(device => ({ path: device.path, title: device.name || window.tabTitle(device.path) })))
    readonly property var foldersAbove: Folio.above(window.currentPath, window.roots)
    readonly property var folderUp: window.foldersAbove.length ? window.foldersAbove[window.foldersAbove.length - 1]
        : window.currentPath === window.homePath ? window.roots[0] : window.roots[1]
    // The way to the open folder, and on to where the reader was before going up.
    property string trail: ""
    function _onTrail(path) { return window.trail === path || window.trail.startsWith(path === "/" ? "/" : path + "/"); }
    readonly property var pathSteps: {
        const here = window.currentPath;
        if (here.charAt(0) !== "/") return [];
        const steps = window.foldersAbove.concat([{ path: here, title: window.folderTitle }]);
        if (window._onTrail(here)) {
            let at = here === "/" ? "" : here;
            for (const name of window.trail.slice(at.length + 1).split("/")) if (name) steps.push({ path: at += "/" + name, title: name });
        }
        return steps;
    }
    function placeTitle(path) {
        const root = window.roots.find(root => root.path === path || (path === "~" && root.path === window.homePath));
        return root ? root.title : window.tabTitle(path);
    }
    // the disk that is open, when it can be let go
    readonly property var openDisk: window.devices.find(device => device.path === window.currentPath && device.mounted !== false
        && (device.removable || device.unmountable)) || null
    // how many files each folder held when it was last open
    property var folderCounts: ({})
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
    // a listing asked of a folder that is shown already, after a search or a tab change
    property int _quiet: 0
    // the search was run again in place of the listing under it
    property bool _behind: false
    // The folder is read again after the find bar has closed only when its listing
    // may be old, and late: the walk through a big one holds up frames.
    function _readIfBehind() {
        if (window._behind || window.watchedPath !== window.currentPath) reread.restart();
        // what went wrong in the search goes with it, as a read would have it
        else if (window.noticeIsError && !window._holdError) window.setNotice("", false);
    }
    Timer { id: reread; interval: 500; onTriggered: window._quiet = window.refreshListing() }
    property bool _switchingTab: false
    // Recursive search state belongs to the active tab too. The folder
    // listing stays in `files`; search results replace what is shown.
    property bool searchActive: false
    property bool searchBarOpen: false
    // The answer is up over the files. Only when it is asked for all of them do
    // the results take the sheet.
    property bool asking: false
    readonly property bool showsResults: window.searchActive && !window.asking
    // what the line in the bar says, and the words in it that are only a name
    property var askedNames: []
    readonly property var askedPlaces: {
        const list = window.files.filter(file => file.kind === "dir").map(file => ({ name: file.name, path: file.path }));
        // by their English names too, whatever they are called here
        for (const name of ["Downloads", "Pictures", "Documents", "Videos", "Music", "Desktop"])
            for (const said of new Set([Files.basename(Backend.folders[name]), name])) list.push({ name: said, path: Backend.folders[name] });
        for (const path of Config.pinnedPlaces.concat(Object.keys(window.folderCounts))) list.push({ name: Files.basename(path), path: path });
        return list.filter(place => place.name && place.path.charAt(0) === "/");
    }
    readonly property var asked: Ask.parse(window.searchText, window.askedPlaces, window.askedNames)
    property var searchResults: []
    property string searchRoot: ""
    property bool searchTruncated: false
    property int searchContentSkipped: 0
    property bool searchPending: false
    property var searchFilters: ({ type: "any", minSize: "", maxSize: "", date: "any", content: "" })
    readonly property string searchScope: Config.searchScope
    // A kept search looks in a place of its own, { scope, root }, whatever the
    // scope is set to and whichever folder is open. It belongs to the tab and
    // goes when the search does.
    property var searchPlace: null
    readonly property string shownScope: window.searchPlace ? window.searchPlace.scope : window.searchScope
    // the folder a search is asked in
    readonly property string askedIn: window.searchPlace ? window.searchPlace.root : window.currentPath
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
    property string _stamp: "" // of the listing that is shown
    property bool watchUnsupported: false
    property bool liveRefreshPending: false
    property bool liveSelectedChanged: false
    // Home opens on the folder the reader was in last.
    function _noteLeftOff() {
        const path = window.currentPath;
        if (!window.usingBackend || path === window.homePath || path.charAt(0) !== "/" || path === "/") return;
        const entry = window.selectedPaths.length === 1 && Files.dirname(window.selectedPaths[0]) === path ? window.findEntry(window.selectedPaths[0]) : null;
        const known = Config.leftOff;
        const file = entry && entry.kind !== "dir" ? entry : known.path === path && known.file ? { path: known.file, kind: known.kind || "" } : { path: "", kind: "" };
        Config.setLeftOff(path, file.path, file.kind, Math.floor(Date.now() / 1000));
    }
    onCurrentPathChanged: {
        if (!window._onTrail(window.currentPath)) window.trail = window.currentPath;
        window._noteLeftOff();
        window.typedName = "";
        window._syncActiveTab();
        if (window._landing && window._landing.folder !== window.currentPath) {
            window._undraw(window._landing.id);
            window._landing = null;
        }
        // a drawer over the files would hide the folder that was just opened
        if (window.drawerOver && window.drawer !== "beside" && !textPane.dirty) window._drawBack();
        else if (window.drawer === "beside" && !window.atBeside) Qt.callLater(window._shareRoom);
        // the files that were to be renamed stay behind
        if (window.drawer === "names") window._drawBack();
        // nothing can be put into the Trash from the side
        if (window.drawer === "beside" && window.currentPath === Protocol.trashLocation) window._draw("");
    }
    onHistoryChanged: window._syncActiveTab()
    onHistoryIndexChanged: window._syncActiveTab()
    onSearchTextChanged: window._syncActiveTab()
    onFilesChanged: window._syncActiveTab()
    onSelectionAnchorChanged: window._syncActiveTab()
    onSearchActiveChanged: {
        if (!window.searchActive) window.searchPlace = null;
        window._syncActiveTab();
    }
    onSearchPlaceChanged: window._syncActiveTab()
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
    // the folder on the sheet could not be read
    property bool unread: false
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
    // the folder that is selected because the reader came out of it
    property string cameFrom: ""
    readonly property var highlighted: selectionBox.dragging ? selectionBox.preview : Selection.among(window.selectedPaths)
    // cut files fade until they are pasted
    readonly property var cutPaths: Selection.among(window.clipboard && window.clipboard.mode === "cut" ? window.clipboard.paths : [])
    // and so do those that are the same in both folders while they are compared
    readonly property var fadedPaths: besidePane.verdict ? Selection.among(besidePane.verdict.same) : window.cutPaths
    readonly property string selectedPath: window.selectedPaths.length
        ? window.selectedPaths[window.selectedPaths.length - 1] : ""
    readonly property var selectedEntry: {
        if (window.selectedPaths.length !== 1) return null;
        return window.findEntry(window.selectedPaths[0]);
    }
    function findEntry(path) {
        const source = window.showsResults ? window.searchResults : window.files;
        for (let i = 0; i < source.length; i++) {
            if (source[i].path === path) return source[i];
        }
        return null;
    }
    // The panel stands beside every folder of a wide window, so choosing a file
    // moves nothing. Without a chosen file it tells about the open folder.
    readonly property bool previewPaneVisible: Config.showPreview && !window.isCompact && !window.overview
    // ── the drawer: what grows out of the panel to show more ──
    // "" is the panel itself; read shows the chosen file, changes what git says,
    // beside is a second folder, names renames many files at once, space maps
    // what fills a folder
    property string drawer: ""
    property bool drawerExpanded: false
    readonly property bool panelShown: window.previewPaneVisible || window.drawer !== ""
    // a small window and Home have no room beside, so it lies over them
    readonly property bool drawerOver: window.drawer !== "" && (window.drawer === "beside" ? window.crowded : window.overview || window.isCompact)
    // but two folders share it as long as they can
    readonly property bool crowded: window.overview || window.isCompact && frame.width - frame.start < 520
    readonly property real drawerWidth: {
        const room = frame.width - frame.start;
        // the shelf takes the place of the panel, so the files stay where they are
        if (window.drawer === "" || window.drawer === "shelf" && !window.drawerOver) return window.panelWidth;
        if (window.drawer === "shelf") return Math.min(room, 320);
        if (window.drawerOver) return Math.min(room, 560);
        return Math.round(Math.max(window.drawer === "beside" ? 250 : 400, Math.min(room - 250, room * Config.drawerShare)));
    }
    // What was opened over the second folder gives its place back to it.
    property bool _back: false
    function _draw(kind) {
        window._back = kind !== "" && kind !== "beside" && (window._back || window.drawer === "beside");
        window.drawerExpanded = false;
        window.drawer = kind;
    }
    function _drawBack() {
        const back = window._back;
        window._draw(back && !window.crowded ? "beside" : "");
        if (back && window.crowded) window.besideWaits = true;
    }

    function openDrawer(kind) {
        if (window.drawer === kind) return;
        textPane.leave(() => window._draw(kind));
    }
    function closeDrawer() {
        textPane.leave(() => {
            window._drawBack();
            fileListPane.forceActiveFocus();
        });
    }
    // Closing the window does not throw words away either.
    Connections {
        target: window.Window.window
        function onClosing(event) {
            if (!textPane.dirty) return;
            event.accepted = false;
            textPane.leave(() => Backend.quit());
        }
    }
    // The reading drawer goes along with the chosen file. Words that are not
    // saved yet keep it where it is.
    function _follow() {
        const entry = window.selectedEntry;
        if (window.drawer !== "read" || !entry || textPane.dirty || textPane.within && textPane.within.path === entry.path) return;
        if (Reader.mayRead(entry.kind)) textPane.show(entry);
        else textPane.clear();
    }
    onSelectedEntryChanged: { window._follow(); window.tellPane(); }

    readonly property var openFolder: {
        if (!window.panelShown || window.selectedPaths.length || window.showsResults) return null;
        return { path: window.currentPath, title: window.folderTitle, counts: window._kinds, count: window._orderedFiles.length };
    }
    readonly property var _kinds: {
        const counts = {};
        for (const file of window._orderedFiles) counts[file.kind] = (counts[file.kind] || 0) + 1;
        return counts;
    }
    onOpenFolderChanged: window.tellPane()
    // The panel is told of the folder, the choice in it and the picked files in one
    // word, in the order that never leaves it without a picture to draw. A landing
    // holds the word until it is through, so the panel is dressed once.
    property bool paneHeld: false
    function tellPane() {
        if (!window.panelShown || window.paneHeld) return;
        previewPane.entry = window.selectedEntry;
        previewPane.stat = window.selectedStats;
        previewPane.folderSize = window.selectedFolderSize;
        previewPane.selectedCount = window.selectedPaths.length;
        previewPane.path = window.selectedPath;
        const marks = window.selectedPaths.length > 1
            ? window.selectedPaths.slice(0, 3).map(window.findEntry).filter(entry => entry) : [];
        const held = previewPane.chosen;
        if (held.length !== marks.length || marks.some((entry, at) => held[at] !== entry)) previewPane.chosen = marks;
        previewPane.place = window.openFolder;
    }
    onPanelShownChanged: window.tellPane()
    onSelectedPathChanged: window.tellPane()
    onSelectedStatsChanged: window.tellPane()
    onSelectedFolderSizeChanged: window.tellPane()
    // A landing is told in the frame after it: the files, the choice and the way
    // stand together by then, so the panel is dressed once for the whole folder.
    FrameAnimation {
        id: paneTurn
        onTriggered: { paneTurn.running = false; window.paneHeld = false; window.tellPane(); }
    }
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
        if (entry.kind === "extract")
            return undo ? I18n.tr("Undo Extract") : I18n.tr("Redo Extract");
        if (entry.kind === "compress")
            return undo ? I18n.tr("Undo Compress") : I18n.tr("Redo Compress");
        if (entry.kind === "recipe")
            return (undo ? I18n.tr("Undo %1") : I18n.tr("Redo %1")).arg(entry.name || I18n.tr("Recipe"));
        if (entry.kind === "job") {
            if (entry.what === "rename") return undo ? I18n.tr("Undo Rename") : I18n.tr("Redo Rename");
            if (entry.what === "move") return undo ? I18n.tr("Undo Move") : I18n.tr("Redo Move");
            if (entry.what === "trash") return undo ? I18n.tr("Undo Trash") : I18n.tr("Redo Trash");
            return undo ? I18n.tr("Undo Smaller copies") : I18n.tr("Redo Smaller copies");
        }
        if (entry.kind === "commit")
            return undo ? I18n.tr("Undo Commit") : I18n.tr("Redo Commit");
        if (entry.kind === "branch")
            return undo ? I18n.tr("Back to %1").arg(entry.items[0].fields.name) : I18n.tr("Go to %1 again").arg(entry.items[0].to);
        return undo ? I18n.tr("Undo") : I18n.tr("Redo");
    }
    readonly property string undoLabel: window.historyLabel(true, History.peekUndo(window.operationHistory))
    readonly property string redoLabel: window.historyLabel(false, History.peekRedo(window.operationHistory))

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
        if (window.selectedPaths[0] !== window.cameFrom || window.selectedPaths.length > 1) window.cameFrom = "";
        window._syncActiveTab();
        window._recipeChosen();
        if (fileDrag.active) fileDrag.cancel();
        window.refreshSelectedStats();
        window._noteLeftOff();
        window.tellPane();
    }

    readonly property string statusText: {
        if (window.showsResults) {
            if (window.searchPending) return I18n.tr("Searching...");
            const count = window.searchResults.length;
            let text = count === 1 ? I18n.tr("1 result") : I18n.tr("%1 results").arg(count);
            if (window.searchTruncated) text += "    " + I18n.tr("Results are incomplete");
            if (window.searchContentSkipped > 0)
                text += "    " + I18n.tr("Skipped %1 large files for content").arg(window.searchContentSkipped);
            return text;
        }
        const count = window._orderedFiles.length;
        const hidden = window.files.length - count;
        const text = count === 1 ? I18n.tr("1 item") : I18n.tr("%1 items").arg(count);
        return hidden > 0 && !window.showHidden ? text + "    " + I18n.tr("%1 hidden").arg(hidden) : text;
    }

    readonly property string selectionStatus: {
        if (selectionBox.dragging)
            return I18n.tr("%1 selected").arg(selectionBox.preview.size);
        if (window.opening !== "")
            return I18n.tr("Opening %1...").arg(window.placeTitle(window.opening));
        if (window.notice.length > 0)
            return window.notice;
        if (window.propertiesPending)
            return I18n.tr("Calculating...");
        if (window.selectedPaths.length > 1)
            return I18n.tr("%1 selected").arg(window.selectedPaths.length);
        if (window.selectedPaths.length !== 1) {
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
        return scope === "everywhere" ? (window.everywhereRoot || "/") : window.askedIn;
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
        Qt.callLater(() => findBar.focusField(!!selectAll));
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
                window._readIfBehind();
            }
            return;
        }
        window.runSearch(query, filters, false);
    }

    function runSearch(query, filters, keepSelection) {
        if (window.atTrash) return;
        const asked = Ask.parse(query, window.askedPlaces, window.askedNames);
        const root = asked.root || window.searchRootFor(window.shownScope);
        if (!root || root.charAt(0) !== "/") {
            window.setNotice(I18n.tr("Search works in local folders"), true);
            return;
        }
        const activeFilters = filters ? Object.assign({}, filters) : window.emptySearchFilters();
        const fields = FileSearch.request(asked.text, Object.assign({}, activeFilters, asked.filters), window.showHidden, Date.now());
        if (!fields) {
            window.setNotice(I18n.tr("Enter a search term or choose a filter"), true);
            return;
        }
        const owner = window.activeTabId;
        const hadResults = window.searchActive && keepSelection;
        const waiting = window.searchPending;
        window._cancelSearchForTab(owner);
        if (!window.asking) {
            if (!keepSelection) window.clearSelection();
            Backend.cancelTileReads();
            Backend.resetThumbnails();
            window.previewRefresh++;
        }
        window.searchText = query || "";
        window.searchFilters = activeFilters;
        window.searchRoot = root;
        window.searchActive = true;
        window.searchBarOpen = true;
        // what is shown stays while it is asked again: no flicker, no lost choice
        window.searchPending = waiting || !(hadResults && window.searchResults.length > 0);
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
            },
            // a part of the list must not stand in for the whole one it replaces
            hadResults && window.searchResults.length ? undefined : result => window._showFound(owner, requestId, result));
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

    // Down in the search field goes to the first result, Enter opens it.
    property bool _pickFirst: false
    property bool _openFirst: false
    // A folder opens; a file is shown where it lies, with what is known of it.
    function openHit(entry) {
        if (!entry) return;
        if (entry.kind === "dir" && entry.path !== window.currentPath) return window.navigate(entry.path);
        window.clearSearch();
        window.showFile(entry.path);
    }
    // a file in its own folder, chosen
    function showFile(path) {
        const place = Files.dirname(path), here = place === window.currentPath;
        if (window.overview && here) Config.setHomeOverview(false);
        if (!here) window.navigate(place);
        window.arrival = { select: path, byHand: true };
        if (here) window.refreshListing();
    }
    function showAll() {
        if (searchDebounce.running || !window.searchActive) {
            searchDebounce.stop();
            window.commitSearch();
        }
        window.asking = false;
        fileListPane.forceActiveFocus();
        if (window.searchPending && !window.searchResults.length) window._pickFirst = true;
        else if (window.searchActive) window.moveCursor("home", false);
        else window.searchBarOpen = false;
    }
    // The answer goes when the reader turns to something else.
    readonly property Item _focused: Window.activeFocusItem
    on_FocusedChanged: if (window.asking) Qt.callLater(window._askOver)
    function _askOver() {
        if (!window.asking || findBar.searchField.activeFocus || findBar.filterPopupVisible || !window.windowActive) return;
        for (let item = window._focused; item; item = item.parent) if (item === answer) return;
        window.clearSearch();
    }

    // ── what the reader keeps under a name: searches, workspaces, recipes ──
    readonly property var keptShown: (window.searchText.trim() === "" ? Kept.list : Kept.meant(window.searchText)).map(Kept.card)
    // a name begun in the field, by at least two letters, is what Enter opens
    readonly property int keptMeant: {
        const line = window.searchText.trim().toLowerCase();
        const first = line.length < 2 ? null : window.keptShown.find(item => item.name.toLowerCase().startsWith(line));
        return first ? first.id : -1;
    }
    // The workspace this window stands on. It is remembered with the tabs.
    property int workspaceId: 0
    readonly property var workspaceItem: window.workspaceId > 0 ? Kept.find(window.workspaceId) : null
    onWorkspaceIdChanged: window.scheduleSessionSave()
    // all the tabs, the second folder and the shelf, as a workspace holds them
    function _workspaceView() {
        return Session.workspace({ activeTabId: window.activeTabId, tabs: window.tabs }, window._besideNow, Config.shelf, window.homePath);
    }
    readonly property var keptOffers: {
        const list = [], open = window.workspaceItem, tabs = window.tabs.length;
        if (open && !Session.sameWorkspace(open.data, window._workspaceView(), window.homePath))
            list.push({ key: "update", kind: "workspace", name: I18n.tr("Update %1").arg(open.name),
                hint: tabs === 1 ? I18n.tr("With this tab") : I18n.tr("With these %1 tabs").arg(tabs) });
        list.push({ key: "workspace", kind: "workspace", name: tabs === 1 ? I18n.tr("Keep this window") : I18n.tr("Keep these %1 tabs").arg(tabs), hint: I18n.tr("As it is right now") });
        list.push({ key: "recipe", kind: "recipe", name: I18n.tr("New recipe"), hint: I18n.tr("Steps for chosen files"), signs: ["edit", "image", "folder_zip"] });
        return list;
    }
    function openKept(id) {
        const item = Kept.find(id);
        if (!item) return;
        window.clearSearch();
        if (item.kind === "search") window.openKeptSearch(item);
        else if (item.kind === "workspace") window.openWorkspace(item);
        else window.openRecipe(item);
    }
    function editKept(id) {
        window.clearSearch();
        window.editRecipe(Kept.find(id));
    }
    function forgetKept(id) {
        const was = window.workspaceId === id;
        const item = Kept.forget(id);
        if (!item) return;
        if (was) window.workspaceId = 0;
        window.setNotice(I18n.tr("Forgot %1").arg(item.name), false, () => { if (Kept.putBack() && was) window.workspaceId = id; });
    }
    function keepNew(key) {
        if (key === "workspace") return window.keepWorkspace();
        if (key === "update") return window.updateWorkspace();
        window.clearSearch();
        window.editRecipe(null);
    }
    // what stops the reader from keeping one more, said where the sheet can show it
    property string keepNote: ""
    Timer { id: keepNoteTimer; interval: 4000; onTriggered: window.keepNote = "" }
    function _full(text) {
        window.keepNote = text;
        keepNoteTimer.restart();
        window.setNotice(text, true);
    }

    // ── a search kept ──
    readonly property bool searchSaid: window.searchText.trim() !== "" || FileSearch.hasFilters(window.searchFilters)
    readonly property var searchNow: FileSearch.keptSearch({ line: window.searchText, names: window.askedNames, filters: window.searchFilters,
        type: window.asked.filters.type || "", scope: window.shownScope, root: window.askedIn })
    // the kept search that is this very one
    readonly property var keptNow: window.searchSaid ? Kept.searches.find(item => FileSearch.sameSearch(item.data, window.searchNow)) || null : null
    // a second press forgets it again
    function keepSearch() {
        const found = window.keptNow;
        if (found) return window.forgetKept(found.id);
        const item = Kept.add("search", FileSearch.searchName(window.searchText, findBar.chips.map(chip => chip.label)), window.searchNow);
        if (!item) return window._full(I18n.tr("Only %1 searches can be kept. Forget one first.").arg(Kept.most));
        if (!window.asking) window.setNotice(I18n.tr("Kept as %1").arg(item.name), false, () => Kept.forget(item.id));
    }
    // Its live results, over the files at once, and its line in the bar to change.
    function openKeptSearch(item) {
        const data = FileSearch.keptSearch(item.data);
        if (FileSearch.keptEmpty(data)) return window.openSearchBar(true);
        const run = () => {
            window.searchPlace = { scope: data.scope, root: data.root || window.currentPath };
            window.askedNames = data.names.slice();
            window.runSearch(data.line, data.filters, false);
            window.showAll();
        };
        const gone = () => window._cannotOpen(I18n.tr("The folder of this search is not there any more"));
        if (data.scope === "everywhere" || !data.root) return run();
        Backend.stat([data.root], stats => stats[0] && !stats[0].error && (stats[0].kind === "dir" || stats[0].targetKind === "dir") ? run() : gone(), run);
    }
    // a search that is shown asks again when the window comes back or its tab does
    function _askAgain() {
        if (window.searchPlace && window.searchActive && !window.asking && !window.searchPending)
            window.runSearch(window.searchText, window.searchFilters, true);
    }

    // ── a workspace kept ──
    function keepWorkspace() {
        window._landTabs();
        window._syncActiveTab();
        const item = Kept.add("workspace", window.folderTitle, window._workspaceView());
        if (!item) return window._full(I18n.tr("Only %1 workspaces can be kept. Forget one first.").arg(Kept.most));
        window.workspaceId = item.id;
        // the sheet stays, and the name is for the reader to change
        answer.renameKept(item.id);
    }
    function updateWorkspace() {
        const item = window.workspaceItem;
        if (!item) return;
        window._landTabs();
        window._syncActiveTab();
        const before = item.data;
        if (!Kept.change(item.id, { data: window._workspaceView() })) return window._full(I18n.tr("This workspace is too large to keep"));
        window.clearSearch();
        window.setNotice(I18n.tr("Updated %1").arg(item.name), false, () => Kept.change(item.id, { data: before }));
    }

    // what the window shows of itself, to bring back with Undo
    function _windowNow() {
        window._landTabs();
        window._syncActiveTab();
        return { tabs: window.tabs, active: window.activeTabId, beside: window._besideNow, shelf: Config.shelf, workspace: window.workspaceId };
    }
    // All of it at once: the sheet turns to the new tab as it does between tabs,
    // and the other tabs come in one after another. Work that runs goes on.
    function _setWindow(state) {
        window._landTabs();
        for (const tab of window.tabs) window._cancelSearchForTab(tab.id);
        const tabs = state.tabs.map(tab => tab.searchPending ? Object.assign({}, tab, { searchPending: false }) : tab);
        const active = tabs.find(tab => tab.id === state.active) || tabs[0];
        window._restoreSearchPending = ({});
        for (const tab of tabs) if (tab.searchActive) window._restoreSearchPending[tab.id] = true;
        window.nextTabId = Math.max(window.nextTabId, tabs.reduce((top, tab) => Math.max(top, tab.id), 0) + 1);
        window._planned = tabs.map(tab => tab.id);
        window._coming = tabs.filter(tab => tab !== active);
        window.tabs = [active];
        window._loadTab(active);
        if (Clock.still) window._landTabs();
        else if (window._coming.length) arrival.restart();
        Config.setShelf(state.shelf);
        if (state.beside) window._bringBeside(state.beside);
        else {
            window.besideWaits = false;
            if (window.drawer === "beside" || window._back) window._draw("");
        }
        window.workspaceId = state.workspace;
    }
    // the tabs still to come, in the order they were kept in
    property var _planned: []
    property var _coming: []
    function _arrive() {
        const next = window._coming.shift();
        if (!next) return arrival.stop();
        const at = window.tabs.filter(tab => window._planned.indexOf(tab.id) < window._planned.indexOf(next.id)).length;
        const list = window.tabs.slice();
        list.splice(at, 0, next);
        window.tabs = list;
        if (!window._coming.length) arrival.stop();
    }
    function _landTabs() {
        while (window._coming.length) window._arrive();
        arrival.stop();
    }
    Timer {
        id: arrival
        interval: Math.max(40, Math.min(90, Math.round(700 / Math.max(1, window._coming.length))))
        repeat: true
        onTriggered: window._arrive()
    }

    function openWorkspace(item) {
        const data = Session.readWorkspace(item.data, window.homePath);
        const none = () => window._cannotOpen(I18n.tr("Nothing in this workspace can be opened"));
        if (!data.session) return none();
        textPane.leave(() => {
            const paths = data.session.tabs.map(tab => tab.path).concat(data.beside ? [data.beside] : [])
                .filter((path, at, all) => path.charAt(0) === "/" && all.indexOf(path) === at);
            const enter = missing => window._enterWorkspace(item, data, missing);
            // an older backend cannot say, and then the folders say it themselves
            if (!paths.length) enter([]);
            else Backend.stat(paths, stats => enter(paths.filter((path, i) => !stats[i] || stats[i].error || stats[i].kind !== "dir" && stats[i].targetKind !== "dir")), () => enter([]));
        });
    }
    function _enterWorkspace(item, data, missing) {
        const tabs = data.session.tabs.filter(tab => missing.indexOf(tab.path) < 0);
        const lost = data.session.tabs.length - tabs.length + (data.beside && missing.indexOf(data.beside) >= 0 ? 1 : 0);
        const tell = lost === 1 ? I18n.tr("1 folder is not there any more") : I18n.tr("%1 folders are not there any more").arg(lost);
        if (!tabs.length) return window._cannotOpen(data.session.tabs.length === 1 ? I18n.tr("The folder of this workspace is not there any more") : I18n.tr("None of the folders of this workspace are there any more"));
        const was = window._windowNow();
        const made = tabs.map(raw => Object.assign(window._restoredTab(raw), { id: window.nextTabId++ }));
        const first = made[Math.max(0, tabs.findIndex(raw => raw.id === data.session.activeTabId))];
        window._setWindow({ tabs: made, active: first.id, beside: missing.indexOf(data.beside) >= 0 ? "" : data.beside, shelf: data.shelf, workspace: item.id });
        window.setNotice(I18n.tr("%1 is open").arg(item.name) + (lost > 0 ? "    " + tell : ""), false, () => window._setWindow(was));
    }
    // ── recipes: steps for chosen files, kept under a name ──
    // the draft the drawer shows; each step has an id of its own for the drawer
    property var recipeSteps: []
    property string recipeName: ""
    property int recipeKeptId: 0
    property int recipeDropped: 0
    property int recipeFresh: -1
    property int _recipeIds: 0
    property int _recipeTask: 0
    // files chosen in the second folder, or the ones a run holds on to
    property var _recipeFor: null
    property bool _recipeHold: false
    readonly property var recipePane: recipeLoader.item
    readonly property var recipeFiles: {
        if (window.drawer !== "recipe") return [];
        if (window._recipeFor) return window._recipeFor;
        if (window.recipeSpent) return [];
        const chosen = {};
        window.selectedPaths.forEach(path => chosen[path] = true);
        return window.shownFiles.filter(file => chosen[file.path]);
    }
    // A run chooses what it made. That is no choice of the reader's, so the recipe
    // waits for one: a second press would run it on its own results.
    property bool recipeSpent: false
    property var _recipeMade: null
    function _recipeChosen() {
        if (!window.recipeSpent) return;
        const now = window.selectedPaths, made = window._recipeMade;
        if (made && (now.length === 0 || now.length === made.length && now.every(path => made.includes(path)))) {
            if (now.length) window._recipeMade = null;
        } else window.recipeSpent = false;
    }
    readonly property bool recipeWhole: Recipe.clean(window.recipeSteps).length === window.recipeSteps.length
    readonly property bool recipeKept: {
        const item = window.recipeKeptId ? Kept.find(window.recipeKeptId) : null;
        return !!item && window.recipeWhole && (window.recipeName === "" || window.recipeName === item.name) && Recipe.same(window.recipeSteps, item.data.steps || []);
    }
    onDrawerChanged: {
        if (window.drawer === "beside") window.besideWaits = false;
        if (window.drawer !== "recipe") window.recipeSpent = false;
        if (window.drawer === "recipe") window._recipeHold = true;
        else if (window._recipeHold) recipeHold.restart();
    }
    Timer { id: recipeHold; interval: 420; onTriggered: window._recipeHold = false }

    function _recipeWithIds(steps) { return steps.map(step => Object.assign({}, step, { id: ++window._recipeIds })); }
    function _recipeShow(focus) {
        if (!window.usingBackend) return false;
        if (window.atTrash) { window.setNotice(I18n.tr("Recipes do not run in the Trash"), true); return false; }
        if (window.drawer !== "recipe") window._recipeFor = window.atBeside ? besidePane.rows.filter(file => besidePane.chosen.includes(file.path)) : null;
        window.openDrawer("recipe");
        if (window.drawer === "recipe") Qt.callLater(() => { if (window.recipePane) focus(window.recipePane); });
        return true;
    }
    function _recipeLoad(item) {
        const read = item ? Recipe.read(item.data) : { steps: [], dropped: 0 };
        window.recipeSteps = window._recipeWithIds(read.steps);
        window.recipeName = item ? item.name : "";
        window.recipeKeptId = item ? item.id : 0;
        window.recipeDropped = read.dropped;
        window.recipeFresh = -1;
        recipeRunner.ended = "";
    }
    // the first page again; steps that are not kept come back with Undo
    function recipeNew() {
        const was = { steps: window.recipeSteps, name: window.recipeName, id: window.recipeKeptId }, lost = !window.recipeKept && was.steps.length > 0;
        window.editRecipe(null);
        if (lost) window.setNotice(I18n.tr("Began a new recipe"), false, () => {
            window.recipeSteps = was.steps;
            window.recipeName = was.name;
            window.recipeKeptId = was.id;
        });
    }
    // a kept one shows its steps closed and its preview, ready to run
    function openRecipe(item) {
        if (recipeRunner.running) return;
        if (window.drawer !== "recipe" || window.recipeKeptId !== (item ? item.id : 0)) window._recipeLoad(item);
        window._recipeShow(pane => pane.enter());
    }
    // null begins a new one
    function editRecipe(item) {
        if (recipeRunner.running) return;
        window._recipeLoad(item);
        window._recipeShow(pane => pane.enterEdit());
    }
    // from the chosen files: what is being built goes on, and what is kept can be picked again
    function openRecipes() {
        if (recipeRunner.running) return;
        if (window.drawer !== "recipe" && (window.recipeKept || window.recipeSteps.length === 0)) window._recipeLoad(null);
        window._recipeShow(pane => pane.enterEdit());
    }
    function recipeAdd(kind) {
        if (window.recipeSteps.length >= Recipe.most) return;
        const step = Recipe.fresh(kind, Config.beside || "./" + I18n.tr("New folder"));
        if (!step) return;
        const made = window._recipeWithIds([step])[0];
        // told first, so that its plate knows it is new when it is made
        window.recipeFresh = made.id;
        window.recipeSteps = window.recipeSteps.concat([made]);
        Qt.callLater(() => window.recipeFresh = -1);
    }
    function recipeChange(index, step) {
        if (!window.recipeSteps[index]) return;
        const next = window.recipeSteps.slice();
        next[index] = Object.assign({}, step, { id: window.recipeSteps[index].id });
        window.recipeSteps = next;
    }
    function recipeRemove(index) {
        window.recipeSteps = window.recipeSteps.filter((step, at) => at !== index);
    }
    function recipeMove(from, to) {
        if (from === to || !window.recipeSteps[from] || !window.recipeSteps[to]) return;
        const next = window.recipeSteps.slice();
        next.splice(to, 0, next.splice(from, 1)[0]);
        window.recipeSteps = next;
    }
    function recipeStart(key) {
        const one = Recipe.starters(I18n.tr("Small")).find(item => item.key === key);
        if (!one) return;
        window.recipeFresh = 0;
        window.recipeSteps = window._recipeWithIds(one.steps);
        if (window.recipeName === "") window.recipeName = ({ small: I18n.tr("Smaller pictures"), pack: I18n.tr("Pack and tidy"), month: I18n.tr("Sort by month") })[key] || "";
        Qt.callLater(() => window.recipeFresh = -1);
    }
    function recipeKeep() {
        const data = { steps: Recipe.clean(window.recipeSteps) };
        if (!data.steps.length || !window.recipeWhole) return;
        const name = window.recipeName.trim() || I18n.tr("Recipe");
        let item = window.recipeKeptId ? Kept.find(window.recipeKeptId) : null;
        if (item) item = Kept.change(item.id, { name: name, data: data }) ? item : null;
        else item = Kept.add("recipe", name, data);
        if (!item) return window.setNotice(I18n.tr("There is no room for another recipe"), true);
        window.recipeKeptId = item.id;
        window.recipeName = Kept.find(item.id).name;
        window.setNotice(I18n.tr("Kept %1").arg(window.recipeName), false);
    }

    // run it: one step after the other, the way the window does each by itself
    function runRecipe() {
        const pane = window.recipePane;
        if (!pane || !pane.ready || recipeRunner.running || window.undoBusy) return;
        const steps = Recipe.clean(window.recipeSteps);
        window._recipeFor = window.recipeFiles;
        window._recipeTask = window.startTask("recipe", window.recipeName || I18n.tr("Recipe"), 1);
        window._taskStops[window._recipeTask] = () => recipeRunner.stop();
        recipeRunner.start(steps, pane.sources.map(file => Object.assign({}, file, { mod: file.mod || 0 })));
    }
    function _recipeEnded(report) {
        const id = window._recipeTask, name = window.recipeName || I18n.tr("Recipe");
        delete window._taskStops[id];
        window._recipeFor = null;
        if (report.stopped) window.dismissTask(id); else window.finishTask(id, report.ok);
        if (report.parts.length) {
            window.record({ kind: "recipe", name: name, items: report.parts });
            window._recipeTold(report.parts);
        }
        besidePane.load();
        window.clearSelection();
        window._recipeMade = report.finals;
        window.recipeSpent = window.drawer === "recipe";
        const listing = window.refreshCurrentView();
        if (!window.searchActive && report.finals.length) window.arrival = { select: report.finals };
        if (report.ok) {
            window.setNotice(report.count === 1 ? I18n.tr("%1: 1 file done").arg(name) : I18n.tr("%1: %2 files done").arg(name).arg(report.count), false);
        } else {
            const at = window.recipeSteps[report.failed] ? report.failed + 1 : 0;
            window.setNotice(report.stopped ? I18n.tr("Stopped at step %1").arg(at) : I18n.tr("Step %1 stopped: %2").arg(at).arg(report.message || I18n.tr("Operation failed")), !report.stopped);
            // what was done can still be taken back
            window.noticeUndo = report.parts.length > 0;
            if (report.parts.length && listing) window.partialRefresh = listing;
        }
    }
    // the shelf and the clipboard hear of what moved, as they do for each step alone
    function _recipeTold(parts) {
        for (const part of parts) {
            if (part.kind === "rename" || part.kind === "move") shelf.follow(part.items.map(item => ({ from: item.from, to: item.to })));
            if (part.kind === "rename" || part.kind === "move") window.pruneCarried(part.items.map(item => item.from));
            else if (part.kind === "trash") window.pruneClipboard(part.items.map(item => item.from));
        }
    }
    RecipeRun {
        id: recipeRunner
        onAllChanged: if (running) window.tasks = Progress.share(window.tasks, window._recipeTask, all)
        onFinished: report => window._recipeEnded(report)
    }

    // What the backend has found so far stands on the screen while the search
    // still runs. Only the active tab draws it, and searchPending stays: the
    // answer comes after and is the last word, so the kept lists are not touched.
    function _showFound(ownerId, id, result) {
        if (window._tabSearchPending[ownerId] !== id || ownerId !== window.activeTabId) return;
        if (window.handBusy) return void (window._whenFree = () => window._showFound(ownerId, id, result));
        window.searchResults = Files.decorate(result.entries || []);
        // chosen now: at the end of the search the reader may have chosen another
        if (window._pickFirst && !window.asking && window.searchResults.length) {
            window._pickFirst = false;
            window.moveCursor("home", false);
        }
    }

    // A frame that is drawn and files that are carried end when the list changes,
    // so what a search brings waits for the hand. The newest is all it needs.
    readonly property bool handBusy: selectionBox.tracking || fileDrag.active
    property var _whenFree: null
    onHandBusyChanged: {
        if (window.handBusy || !window._whenFree) return;
        Qt.callLater(window._whenFree);
        window._whenFree = null;
    }

    function _applySearch(ownerId, id, result) {
        if (window.handBusy && ownerId === window.activeTabId && window._tabSearchPending[ownerId] === id)
            return void (window._whenFree = () => window._applySearch(ownerId, id, result));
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
            if (window._pickFirst && !window.asking) window.moveCursor("home", false);
            window._pickFirst = false;
            if (window._openFirst && window.asking) Qt.callLater(window.openHit, decorated[0]);
            window._openFirst = false;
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
        const asked = window.asking;
        // the search goes first: with the sheet down and a search still on, the
        // view would lay all its results out for one step, over the folder
        window.searchActive = false;
        window.asking = false;
        window.askedNames = [];
        window._pickFirst = window._openFirst = false;
        window._stopSearchDebounce();
        window._cancelSearchForTab(window.activeTabId);
        window.searchResults = [];
        window.searchRoot = "";
        window.searchTruncated = false;
        window.searchContentSkipped = 0;
        window.searchPending = false;
        window.searchFilters = window.emptySearchFilters();
        window.searchText = "";
        window.searchBarOpen = false;
        findBar.closeFilterPopup();
        if (findBar.searchField.activeFocus) fileListPane.forceActiveFocus();
        if (!asked) window.clearSelection();
        window._syncActiveTab();
        window._readIfBehind();
    }

    function _resetSearchState() {
        window.asking = false;
        window.askedNames = [];
        window._pickFirst = window._openFirst = false;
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
        findBar.closeFilterPopup();
        if (findBar.searchField.activeFocus) fileListPane.forceActiveFocus();
        window._syncActiveTab();
    }

    // Operations refresh whichever view is showing: the folder listing or the
    // active recursive search.
    function refreshCurrentView(keepSelection = false) {
        repository.refresh();
        if (window.searchActive) {
            window._behind = true;
            window.runSearch(window.searchText, window.searchFilters, keepSelection || window.searchPlace !== null);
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
        Backend.watchDir(path, window._stamp, result => {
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
        // any read makes the one owed to the closed find bar needless
        reread.stop();
        window._behind = false;
        const target = path || window.currentPath;
        const owner = tabId || window.activeTabId;
        const id = target === Protocol.trashLocation ? Backend.listTrash()
            : Backend.listDir(target, null, (message, code) => window._unlisted = {
                path: target, gone: code === Protocol.codes.noFolder,
                late: owner !== window.activeTabId || window._tabListingPending[owner] !== id
            }, window.daysView || Config.sortKey === "modified");
        window._listingOwners[id] = owner;
        // The open folder is read again while the next one is on its way. That is
        // no wish to stay, so the next one still opens.
        if (owner === window.activeTabId && target === window.currentPath && window.history[window.historyIndex] !== target) {
            window._reread = id;
            return id;
        }
        window._tabListingPending[owner] = id;
        if (owner === window.activeTabId) window._opens(target === window.currentPath ? "" : target);
        return id;
    }
    property int _reread: -1
    // The place that is long in opening, a full Trash on a slow stick. What was
    // open stays open till then, and every other folder still opens.
    property string opening: ""
    onActiveTabIdChanged: window._opens("")
    function _opens(path) {
        window.opening = "";
        slowly.path = path;
        path ? slowly.restart() : slowly.stop();
    }
    Timer { id: slowly; property string path: ""; interval: 300; onTriggered: window.opening = path }
    // the listing that failed last, for onFailed
    property var _unlisted: null
    // The open folder was taken away, by an undo or by another program: the nearest
    // one above it that is still there opens in its place, also in the way back.
    property string _above: ""
    property string _gone: ""
    function _stepUp(gone) {
        if (!window._above) window._gone = gone;
        const above = Files.dirname(gone), at = window.historyIndex, history = window.history.slice();
        // an empty mount point is no place to be
        window._above = history[at] = /^\/(run\/)?media(\/[^/]*)?$/.test(above) ? window.homePath : above;
        if (history[at - 1] === window._above) {
            history.splice(at, 1);
            window.historyIndex = at - 1;
        }
        window.history = history;
        window.arrival = null;
        window.trail = "";
        window.refreshListing(window._above);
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
                title: window.placeTitle(window.currentPath),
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
                searchFilters: Object.assign({}, window.searchFilters),
                searchPlace: window.searchPlace
            }));
        }
        window.tabs = next;
        if (!window._savingSession) window.scheduleSessionSave();
    }

    function _loadTab(tab) {
        // longer turns: a tab has no motion that a long one would hold up
        window._heldLanding(tab.path !== window.currentPath, () => window._openTab(tab), 9);
    }
    function _openTab(tab) {
        window.asking = false;
        window._stopSearchDebounce();
        findBar.closeFilterPopup();
        window._switchingTab = true;
        stage.turn(window.currentPath, tab.path, true);
        window.activeTabId = tab.id;
        window.currentPath = tab.path;
        window.history = (tab.history && tab.history.length ? tab.history : [tab.path]).slice();
        window.historyIndex = Math.max(0, Math.min(tab.historyIndex || 0, window.history.length - 1));
        // two tabs on one folder have one list between them: the change to it tells nobody
        const twin = window.files === tab.files;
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
        window.searchPlace = tab.searchActive && tab.searchPlace ? tab.searchPlace : null;
        // Restore selection after the search state, so the visibility prune
        // does not see the previous tab's results against the new selection.
        window.selectedPaths = (tab.selectedPaths || []).slice();
        window.selectionAnchor = tab.selectionAnchor || "";
        // the arrows go on from this tab's choice, not from the other's
        window.cursorPath = window.selectedPaths.length === 1 ? window.selectedPaths[0] : window.selectionAnchor;
        window._switchingTab = false;
        stage.land();
        if (!window.searchBarOpen && findBar.searchField.activeFocus)
            fileListPane.forceActiveFocus();
        window._stopLiveRefresh();
        Backend.cancelTileReads();
        Backend.resetThumbnails();
        window.previewRefresh++;
        window._quiet = window.refreshListing(tab.path);
        if (twin) window._quiet = 0;
        if (window._restoreSearchPending[tab.id]) {
            delete window._restoreSearchPending[tab.id];
            if (tab.path !== Protocol.trashLocation
                && (String(tab.searchText || "").trim() !== ""
                    || FileSearch.hasFilters(tab.searchFilters)))
                window.runSearch(tab.searchText, tab.searchFilters, true);
        } else if (window.searchPlace) window._askAgain();
    }

    function newTab(path) {
        window._landTabs();
        const dest = path || window.currentPath;
        const seed = dest === window.currentPath ? window.files : [];
        window._syncActiveTab();
        const id = window.nextTabId++;
        const tab = {
            id: id, title: window.placeTitle(dest), path: dest,
            history: [dest], historyIndex: 0, files: seed,
            searchText: "", searchBarOpen: false, selectedPaths: [], selectionAnchor: "",
            searchActive: false, searchResults: [], searchRoot: "",
            searchTruncated: false, searchContentSkipped: 0, searchPending: false,
            searchFilters: window.emptySearchFilters(), searchPlace: null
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
        window._landTabs();
        if (window.tabs.length < 2) return;
        const index = window.tabs.findIndex(tab => tab.id === window.activeTabId);
        if (index < 0) return;
        const next = (index + direction + window.tabs.length) % window.tabs.length;
        window.selectTab(window.tabs[next].id);
    }

    function closeTab(id) {
        window._landTabs();
        if (window.tabs.length <= 1) return;
        const index = window.tabs.findIndex(tab => tab.id === id);
        if (index < 0) return;
        window._syncActiveTab();
        const wasActive = id === window.activeTabId;
        window._cancelSearchForTab(id);
        const remaining = window.tabs.filter(tab => tab.id !== id);
        const gone = window.tabs[index].files;
        window.tabs = remaining;
        if (!remaining.some(tab => tab.files === gone)) Details.forget(gone);
        if (!wasActive) return;
        window._loadTab(remaining[Math.min(index, remaining.length - 1)]);
    }

    function moveTab(id, toIndex) {
        window._landTabs();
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
        // Enter on a button of the switch leaves the keys there
        if (!window._heldButton()) fileListPane.forceActiveFocus();
        if (columns === Config.currentLayout) return;
        const entry = window.shownFiles[window.detailsView ? fileDetails.firstRow : stage.board.firstIndex];
        const files = window.filteredFiles;
        const atTop = !window.detailsView && stage.board.contentY < 4;
        const held = window.detailsView ? "" : stage.board.held;
        // the rows of the details come in turns, as with another tab
        if (columns === Config.detailsLayout) fileDetails.land(9);
        Config.chooseLayout(columns);
        // another order can move the file that was on top; keep it in sight,
        // and the chosen one before that
        Qt.callLater(() => {
            if (!entry || files !== window.filteredFiles) return;
            const chosen = held ? window.shownFiles.findIndex(file => file.path === held) : -1;
            if (atTop) return chosen < 0 ? undefined : window.revealIndex(chosen);
            const index = window.shownFiles.indexOf(entry);
            if (index < 0) return;
            if (window.detailsView) fileDetails.reveal(index);
            else stage.board.positionViewAtIndex(index, GridView.Beginning);
            if (chosen >= 0) window.revealIndex(chosen);
        });
    }
    function chooseView(value) {
        if (value === "overview") return Config.setHomeOverview(true);
        if (window.currentPath === window.homePath) Config.setHomeOverview(false);
        window.chooseLayout(value);
    }

    // takeBack: what Undo does as long as these words stand there
    property var _takeBack: null
    function setNotice(text, isError, takeBack) {
        window.notice = text || "";
        window._takeBack = takeBack || null;
        window.noticeIsError = !!isError;
        window._holdError = false;
        window._keepWords = false;
        // Undo stands beside the words that tell of the work it takes back
        window.noticeUndo = window._recorded && !isError;
        window._recorded = false;
    }
    property bool noticeUndo: false
    property bool _recorded: false
    // words of a loss stay when other files are picked, until the next work or their X
    property bool _keepWords: false
    // a word about what could not be opened stays when the folder in view is listed again
    property bool _holdError: false
    function _cannotOpen(text) {
        window.setNotice(text, true);
        window._holdError = true;
    }

    // A button of the work panel may go while it has the keys: they go back to the files.
    function setTasks(next) {
        const had = findBar.workHasKeys;
        window.tasks = next;
        if (had) Qt.callLater(() => {
            if (!findBar.workHasKeys && !window.textInputActive) window.atBeside ? besidePane.forceActiveFocus() : fileListPane.forceActiveFocus();
        });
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
        window.setTasks(Progress.finish(window.tasks, id, ok, Date.now()));
    }

    // How to stop each running task, by task id, and how to pause it or go on.
    property var _taskStops: ({})
    property var _taskPauses: ({})

    function pauseTask(id, on) {
        const hold = window._taskPauses[id];
        if (hold) hold(on);
    }

    // one press for all that can be held; the ones that cannot are not asked
    function pauseAll(on) {
        for (const task of window.tasks)
            if (Progress.pausable(task) && task.paused !== on) window.pauseTask(task.id, on);
    }

    // Closing a task that still runs stops it; a finished one just goes.
    function dismissTask(id) {
        if (window._taskStops[id]) {
            window._taskStops[id]();
            return;
        }
        window.setTasks(Progress.remove(window.tasks, id));
    }

    function clearCompletedTasks() {
        window.setTasks(Progress.clearCompleted(window.tasks));
    }

    function operationLabel(command) {
        if (command === "copy") return I18n.tr("Copying");
        if (command === "move") return I18n.tr("Moving");
        if (command === "link") return I18n.tr("Creating links");
        if (command === "trash") return I18n.tr("Moving to Trash");
        if (command === "restoreTrashItem") return I18n.tr("Restoring");
        if (command === "setPermissions") return I18n.tr("Changing permissions");
        if (command === "extract") return I18n.tr("Extracting");
        if (command === "compress") return I18n.tr("Compressing");
        if (command === "shrink") return I18n.tr("Making smaller");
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
        besidePane.load();
        const id = window.refreshCurrentView();
        if (keepNotice && id) window.partialRefresh = id;
    }

    function clearSelection() {
        window.selectedPaths = [];
        window.selectionAnchor = "";
    }

    function askConflict(fields, command, onChoice, failure = "", initialName = "", more = 0) {
        window._conflictQueue.push({
            fields: fields, command: command, onChoice: onChoice,
            failure: failure || "", initialName: initialName || "", more: more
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
                initial, item.failure, item.more);
        });
    }

    function finishConflict(action, name, forAll) {
        const item = window._conflictActive;
        window._conflictActive = null;
        if (item && item.onChoice)
            item.onChoice(action, name || "", () => window.pumpConflicts(), forAll);
        else
            window.pumpConflicts();
    }

    function restoredWords(back) {
        const words = back.length === 1 ? I18n.tr("Restored 1 item") : I18n.tr("Restored %1 items").arg(back.length);
        const other = back.filter(item => item.was && Files.basename(item.was) !== Files.basename(item.is));
        return !other.length ? words : I18n.tr("%1; %2").arg(words).arg(other.length === 1
            ? I18n.tr("Renamed to %1").arg(Files.basename(other[0].is)) : I18n.tr("Renamed %1 items").arg(other.length));
    }
    function lossTold(words) { return I18n.tr("%1; %2").arg(words).arg(I18n.tr("tags and notes were not kept, this drive cannot hold them")); }

    function runOperations(command, requests, success, onSuccess, recordHistory = true) {
        const fieldsList = requests.slice();
        const tracked = Progress.tracked(command);
        const taskId = tracked ? window.startTask(command, window.operationLabel(command), fieldsList.length) : 0;
        const moved = [];
        const recorded = [];
        // the same by the paths of the folder on screen: a folder that is a shortcut answers with its real one
        const landed = [];
        const conflicts = [];
        let completed = 0;
        let skipped = 0;
        // a drive that keeps no attributes loses the tags and notes of what moves to it
        let notesLost = false;
        let failedText = "";
        let finished = false;
        let stopped = false;
        // the archive that waits for its password
        let locked = null;
        // how far each request is that runs now
        const running = {};
        // and in bytes: those that run, what the finished ones moved, how many began
        const sizes = {};
        const wholeCount = fieldsList.length;
        let movedBefore = 0;
        let sizedBefore = 0;
        let begun = 0;
        // while held, nothing new is sent: it waits here for the go-on
        let paused = false;
        const waiting = [];

        // One request, remembered while it runs so a stop can reach it.
        function send(fields, callback) {
            if (paused) {
                waiting.push({ fields: fields, callback: callback });
                return;
            }
            begun++;
            const id = Backend.operation(command, fields, (ok, code, ...rest) => {
                if (sizes[id]) {
                    movedBefore += ok ? sizes[id].total : sizes[id].done;
                    sizedBefore += sizes[id].total;
                    delete sizes[id];
                }
                delete running[id];
                if (tracked) share();
                callback(ok, code, ...rest);
            }, (part, done, total) => {
                running[id] = part;
                sizes[id] = { done: done || 0, total: total || 0 };
                if (tracked) share();
            });
            running[id] = 0;
        }
        function share() {
            let moved = movedBefore;
            let size = sizedBefore;
            for (const id in sizes) {
                moved += sizes[id].done;
                size += sizes[id].total;
            }
            const parts = Object.values(running).reduce((sum, part) => sum + part, 0);
            window.tasks = Progress.bytes(Progress.share(window.tasks, taskId, parts), taskId, moved, size, begun >= wholeCount, Date.now());
        }

        // Pausing holds what runs and sends nothing new; going on sends what waited.
        function hold(on) {
            if (finished || stopped || paused === on) return;
            paused = on;
            const now = Date.now();
            window.tasks = on ? Progress.pause(window.tasks, taskId, now) : Progress.resume(window.tasks, taskId, now);
            for (const id in running) {
                if (on) Backend.pause(Number(id), ok => { if (!ok && !Backend.canPause) hold(false); });
                else Backend.resume(Number(id));
            }
            if (!on) waiting.splice(0).forEach(item => send(item.fields, item.callback));
        }

        if (tracked) window._taskStops[taskId] = () => {
            stopped = true;
            // What has not started never will.
            fieldsList.length = 0;
            for (const id in running) Backend.stop(Number(id));
            paused = false;
            waiting.splice(0).forEach(item => item.callback(false, "cancelled", ""));
        };
        if (Progress.pausableCommand(command)) window._taskPauses[taskId] = hold;

        function noteSuccess(fields, result, crossDevice, source, lost) {
            completed++;
            if (lost) notesLost = true;
            if (typeof result === "string" && result) {
                const at = fields.target || Files.dirname(fields.path || result);
                landed.push((at === "/" ? "" : at) + "/" + Files.basename(result));
            }
            if (command === "move") moved.push(fields.path);
            if (recordHistory && command === "rename") {
                const dir = Files.dirname(fields.path);
                const fallback = (dir === "/" ? "" : dir) + "/" + fields.name;
                const to = (typeof result === "string" && result) ? result : fallback;
                shelf.follow([{ from: fields.path, to: to }]);
                recorded.push({ from: fields.path, to: to });
            } else if (recordHistory && command === "move") {
                const from = (typeof source === "string" && source) ? source : fields.path;
                const destDir = fields.target === "/" ? "" : fields.target;
                const fallback = destDir + "/" + Files.basename(fields.path);
                const to = (typeof result === "string" && result) ? result : fallback;
                recorded.push({ from: from, to: to, across: !!crossDevice });
            } else if (recordHistory && (command === "trash" || command === "restoreTrashItem")
                && typeof result === "string" && result) {
                recorded.push({ from: fields.path, to: result });
            } else if (recordHistory && (command === "copy" || command === "link")
                && typeof result === "string" && result) {
                recorded.push({ from: fields.path, to: result });
            } else if ((command === "extract" || command === "compress") && typeof result === "string" && result) {
                // a password is not kept
                recorded.push({ from: fields.path || fields.paths[0], to: result, fields: Object.assign({}, fields, { text: undefined }) });
            }
        }

        function finish(ok, failed) {
            if (finished) return;
            finished = true;
            delete window._taskStops[taskId];
            delete window._taskPauses[taskId];
            if (locked) {
                window.dismissTask(taskId);
                window.askPassword(locked.fields, success, locked.message);
                return;
            }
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
            if (notesLost) {
                shown = window.lossTold(shown);
                failed = window.lossTold(failed || I18n.tr("Operation failed"));
            }
            window.finishOperation(ok, failed, typeof shown === "function" ? shown(recorded) : shown, ok && (stopped || skipped > 0 || notesLost));
            window._keepWords = ok && notesLost;
            // What just landed in this folder is what you want to act on next.
            if (ok && !window.searchActive && ["copy", "move", "link", "extract", "compress"].includes(command))
                window.arrival = { select: landed };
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
            // one answer the reader gave for the rest of them
            let answer = "";

            function handleConflict(fields, initialName = "", failure = "") {
                const settle = (action, name, done, forAll) => {
                    if (forAll) answer = action;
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
                        (ok, code, message, result, crossDevice, source, lost) => {
                            if (ok) {
                                advance();
                                noteSuccess(fields, result, crossDevice, source, lost);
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
                };
                if (answer && !failure) settle(answer, "", () => {}, false);
                else window.askConflict(fields, command, settle, failure, initialName, conflicts.length - index);
            }

            function next() {
                if (answer === "skip" && !stopped) {
                    const rest = conflicts.length - index;
                    index += rest;
                    skipped += rest;
                    if (tracked && rest) window.advanceTask(taskId, rest);
                }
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
            (fields, callback) => send(fields, (ok, code, message, result, crossDevice, source, lost) => {
                if (stopped && code === "cancelled") {
                    callback(true, "", "");
                    return;
                }
                if (!ok && code === Protocol.codes.password) {
                    locked = { fields: fields, message: message };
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
                    noteSuccess(fields, result, crossDevice, source, lost);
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
        window._recorded = true;
        Qt.callLater(() => window._recorded = false);
    }

    // What one undone or redone step leaves for the history: the items that
    // went through. The shelf and the clipboard hear of what moved.
    function _stepDone(plan, direction, step, result, pruned) {
        let items;
        if (step.items) {
            items = step.items.slice();
        } else if (step.record) {
            const record = Object.assign({}, step.record);
            // made again, it may have got another free name
            if (step.record.fields && plan.command === plan.kind && typeof result === "string" && result) record.to = result;
            items = [record];
        } else {
            let itemFrom = step.from;
            let itemTo = step.to;
            if (plan.command === "trash" && typeof result === "string" && result) {
                // A fresh trash action creates a new Trash path, so
                // keep the endpoint current for the next undo/redo.
                if (plan.kind === "trash" && direction === "redo") itemTo = result;
                else if (plan.kind === "restore" && direction === "undo") itemFrom = result;
            } else if (plan.command === "restoreTrashItem" && typeof result === "string" && result) {
                // its name may have been taken, and it has another one now
                if (plan.kind === "trash") itemFrom = result;
                else itemTo = result;
            }
            items = [{ from: itemFrom, to: itemTo, across: !!step.across }];
        }
        if (plan.kind === "rename") shelf.follow(step.renamed || [{ from: step.source, to: step.dest }]);
        if (step.renamed) {
            window.pruneCarried(step.fields.paths);
        } else if (step.prune !== undefined) {
            if (step.prune) pruned.push(step.prune);
        } else {
            pruned.push(step.source);
        }
        return items;
    }

    function applyHistory(direction) {
        if (window.undoBusy) return;
        const entry = direction === "undo"
            ? History.peekUndo(window.operationHistory)
            : History.peekRedo(window.operationHistory);
        if (entry && (entry.kind === "commit" || entry.kind === "branch")) return window._applyGit(direction, entry.kind, entry.items[0]);
        if (entry && entry.kind === "recipe") return window._applyRecipe(direction, entry);
        if (entry && entry.kind === "job") return window._applyJob(direction, entry);
        const plan = History.stepsFor(entry, direction);
        if (!plan || !plan.steps.length) return;

        window.undoBusy = true;
        const command = plan.command;
        // an older helper refuses a name here, and without one the file still comes back
        if (Backend.outdated && (command === "move" || command === "copy")) plan.steps.forEach(step => delete step.fields.name);
        const tracked = Progress.tracked(command);
        const taskId = tracked ? window.startTask(command, window.operationLabel(command), plan.steps.length) : 0;
        const succeeded = [];
        const pruned = [];
        const back = [];
        let completed = 0;
        let notesLost = false;
        // the request of each step that runs now, and how far it is: over two disks one can take minutes
        const running = new Map();
        const share = () => { if (tracked) window.tasks = Progress.share(window.tasks, taskId, Array.from(running.values()).reduce((sum, one) => sum + one.part, 0)); };
        // while held, nothing new is sent: it waits here for the go-on
        const waiting = [];
        const gone = new Set();
        const steps = plan.steps.slice();
        let paused = false;
        let stopped = false;
        const hold = on => {
            if (stopped || paused === on || !window._taskPauses[taskId]) return;
            paused = on;
            window.tasks = on ? Progress.pause(window.tasks, taskId, Date.now()) : Progress.resume(window.tasks, taskId, Date.now());
            for (const one of running.values()) {
                if (on) Backend.pause(one.id, ok => { if (!ok && !Backend.canPause) hold(false); });
                else Backend.resume(one.id);
            }
            if (!on) waiting.splice(0).forEach(item => send(item.step, item.callback));
        };
        if (tracked) window._taskStops[taskId] = () => {
            stopped = true;
            steps.length = 0;
            for (const one of running.values()) Backend.stop(one.id);
            waiting.splice(0).forEach(item => item.callback(true, "", ""));
        };
        if (Progress.pausableCommand(command)) window._taskPauses[taskId] = hold;

        function send(step, callback) {
            if (paused) {
                waiting.push({ step: step, callback: callback });
                return;
            }
            const one = { id: 0, part: 0 };
            running.set(step, one);
            one.id = Backend.operation(command, step.fields, (ok, code, message, result, crossDevice, source, lost) => {
                if (ok) {
                    completed++;
                    gone.add(step);
                    if (lost) notesLost = true;
                    succeeded.push(...window._stepDone(plan, direction, step, result, pruned));
                    if (command === "restoreTrashItem" && result) back.push({ was: step.dest, is: result });
                }
                running.delete(step);
                share();
                if (tracked) window.advanceTask(taskId, 1);
                callback(ok || stopped && code === "cancelled", code, message);
            }, part => { one.part = part; share(); });
        }

        Operations.runBatched(steps, 4, send,
            text => window.setNotice(text, true),
            (ok, failed) => {
                window.undoBusy = false;
                delete window._taskStops[taskId];
                delete window._taskPauses[taskId];
                if (stopped) window.dismissTask(taskId);
                else if (tracked) window.finishTask(taskId, ok);
                // what a stop left where it was can still be taken back, or done again
                const left = stopped ? plan.steps.filter(step => !gone.has(step)) : [];
                window.operationHistory = History.applyResult(window.operationHistory, direction, succeeded,
                    left.map(step => step.record || { from: step.from, to: step.to, across: !!step.across }));
                window._lateHistory.splice(0).forEach(window.record);
                if (pruned.length) window.pruneClipboard(pruned);

                let success = "";
                if (ok && left.length) {
                    success = completed === 0 ? I18n.tr("Stopped")
                        : completed === 1 ? I18n.tr("Stopped after 1 item")
                        : I18n.tr("Stopped after %1 items").arg(completed);
                } else if (ok) {
                    if (command === "renameAll") {
                        success = direction === "undo"
                            ? I18n.tr("Undid the new names of %1 items").arg(succeeded.length)
                            : I18n.tr("Renamed %1 items").arg(succeeded.length);
                    } else if (plan.kind === "rename") {
                        const targetName = Files.basename(plan.steps[0].dest);
                        success = direction === "undo"
                            ? I18n.tr("Undid rename to %1").arg(targetName)
                            : I18n.tr("Redid rename to %1").arg(targetName);
                    } else if (plan.kind === "trash" || plan.kind === "restore") {
                        const restoring = (plan.kind === "trash") === (direction === "undo");
                        if (restoring) {
                            success = window.restoredWords(back);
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
                    } else if (plan.kind === "extract" || plan.kind === "compress") {
                        success = direction === "undo" ? I18n.tr("Moved %1 to trash").arg(Files.basename(succeeded[0].to))
                            : I18n.tr("Made %1 again").arg(Files.basename(succeeded[0].to));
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
                window.finishOperation(ok, failed, notesLost ? window.lossTold(success) : success, notesLost || left.length > 0);
                window._keepWords = ok && notesLost;
                if (ok && !window.searchActive && command === "renameAll")
                    window.arrival = { select: plan.steps[0].renamed.map(item => item.to) };
                if (ok && !window.searchActive && plan.kind === "trash" && direction === "undo")
                    window.arrival = { select: succeeded.map(item => item.from) };
                if (!ok && completed) {
                    if (window.searchActive) window.refreshCurrentView(true);
                    else window.partialRefresh = window._requestListing(window.currentPath);
                }
            });
    }

    // Git answers for a commit: it is the reader's work too, so one Undo takes
    // it back and leaves its files ticked.
    function _applyGit(direction, kind, item) {
        window.undoBusy = true;
        const over = (items, text) => {
            window.undoBusy = false;
            window.operationHistory = History.applyResult(window.operationHistory, direction, items);
            window._lateHistory.splice(0).forEach(window.record);
            window.setNotice(text, !items.length);
        };
        const fail = message => over([], I18n.tr(message));
        const name = direction === "undo" ? item.fields.name : item.to;
        if (kind === "branch") repository.go(item.from, name, false, () => over([item], I18n.tr("Now on %1").arg(name)), fail);
        else if (direction === "undo") repository.uncommit(item.from, item.to, () => over([item], I18n.tr("Took the commit back")), fail);
        else repository.recommit(item.from, item.fields.text, commit => over([Object.assign({}, item, { to: commit })], I18n.tr("Committed again")), fail);
    }

    // A recipe is taken back, or done again, part by part, the last part first
    // when taken back. The first part that fails stops the rest; what went
    // through stays told, and what did not stays to be done.
    function _applyRecipe(direction, entry) {
        const plan = History.stepsFor(entry, direction);
        if (!plan || !plan.parts.length) return;
        const undo = direction === "undo", name = plan.name || I18n.tr("Recipe");
        const forward = undo ? plan.parts.slice().reverse() : plan.parts;
        const outcome = forward.map(one => ({ done: [], left: one.part.items.slice() }));
        const pruned = [];
        let failed = "", slot = 0, stopped = false, request = 0;
        window.undoBusy = true;
        const taskId = window.startTask("recipe", undo ? I18n.tr("Taking back %1").arg(name) : I18n.tr("Doing %1 again").arg(name), plan.parts.length);
        window._taskStops[taskId] = () => { stopped = true; Backend.stop(request); };
        const over = () => {
            window.undoBusy = false;
            delete window._taskStops[taskId];
            if (stopped) window.dismissTask(taskId); else window.finishTask(taskId, !failed);
            const done = [], left = [];
            forward.forEach((one, at) => {
                if (outcome[at].done.length) done.push({ kind: one.part.kind, items: outcome[at].done });
                if (outcome[at].left.length) left.push({ kind: one.part.kind, items: outcome[at].left });
            });
            window.operationHistory = History.applyRecipe(window.operationHistory, direction, done, left);
            window._lateHistory.splice(0).forEach(window.record);
            if (pruned.length) window.pruneClipboard(pruned);
            if (!failed && !left.length) return window.finishOperation(true, "", undo ? I18n.tr("Took back %1").arg(name) : I18n.tr("Did %1 again").arg(name));
            besidePane.load();
            const listing = window.refreshCurrentView(true);
            window.setNotice(!failed ? I18n.tr("Stopped")
                : (undo ? I18n.tr("Stopped taking back %1: %2") : I18n.tr("Stopped doing %1 again: %2")).arg(name).arg(failed), failed !== "");
            if (listing) window.partialRefresh = listing;
        };
        const next = () => {
            if (failed || stopped || slot >= plan.parts.length) return over();
            const one = plan.parts[slot++], mine = outcome[undo ? plan.parts.length - slot : slot - 1];
            const steps = one.plan.steps;
            let at = 0;
            const send = () => {
                if (stopped && at < steps.length) return over();
                if (at >= steps.length) { window.advanceTask(taskId, 1); return next(); }
                const step = steps[at++];
                const took = items => { mine.done.push(...items); mine.left = step.items ? [] : mine.left.slice(1); send(); };
                const go = () => request = stopped ? over() : Backend.operation(one.plan.command, step.fields, (ok, code, message, result) => {
                    if (stopped && code === "cancelled") return over();
                    // a folder that is there again is what was asked for
                    if (!ok && !(code === "exists" && one.plan.kind === "create" && !undo)) { failed = message || I18n.tr("Operation failed"); return over(); }
                    took(ok ? window._stepDone(one.plan, direction, step, result, pruned) : [step.record]);
                });
                // a folder the recipe made is only taken back while nothing else is in it
                if (one.plan.kind === "create" && undo) Backend.listDir(step.fields.path, (path, entries) => entries.length ? took([step.record]) : go(), () => took([step.record]));
                else go();
            };
            send();
        };
        next();
    }

    // ── the repository of the open folder ──
    Repository {
        id: repository
        folder: window.usingBackend && !window.overview && !window.atTrash ? window.currentPath : ""
        onTroubled: text => window.setNotice(I18n.tr(text), true)
        onAsked: (root, programs, again) => {
            window.operationKind = "trust";
            window._trust = () => { Config.trust(root); again(); };
            operationDialog.openFor(I18n.tr("Let %1 run its programs?").arg(Files.basename(root)),
                I18n.tr("Git would start these for it: %1. Say yes only if you know where it comes from.").arg(programs.join(", ")), "", I18n.tr("Let them run"), false);
        }
        // the drawer goes when the reader leaves the repository for good
        onHereChanged: departed.restart()
    }

    // ── the shelf ──
    Shelf { id: shelf; shown: window.drawer === "shelf" || findBar.offers }
    function shelve(paths) {
        const put = shelf.put(paths);
        if (put.left) return window.setNotice(I18n.tr("The shelf is full. It holds %1 items.").arg(shelf.count), true);
        window.setNotice(!put.added ? I18n.tr("Already on the shelf")
            : put.added === 1 ? I18n.tr("Put 1 item on the shelf") : I18n.tr("Put %1 items on the shelf").arg(put.added), false);
    }
    function putInto(command, paths, target, after) {
        // what lies there already need not be moved
        const away = command === "move" ? paths.filter(path => Files.dirname(path) !== target) : paths;
        if (!away.length) return window.setNotice(I18n.tr("Those items are already in this folder"), true);
        window.transferFiles(command, away, target, after);
    }

    // ── a file job, drawn on the files (docs/file-jobs.md) ──
    // What jobView answered, while the job is planned or running.
    property var planView: null
    readonly property bool jobDraws: window.usingBackend && !window.overview && !window.showsResults && !window.atTrash && !window.detailsView
    readonly property var job: window.planView && window.jobDraws && window.planView.folder === window.currentPath
        ? Job.draw(window.planView, window._orderedFiles) : null
    // the one asked about last, and the one the sheet has moved to
    property string _jobWanted: ""
    property string _jobShown: ""
    // those planned or running, by id: asked for when the backend was started again
    property var _jobOpen: ({})
    // the one this window takes back or does again: its events are its own work
    property string _jobMine: ""
    // what the bubble finished meanwhile
    property var _jobLate: []
    // by job: where its files went, for them to glide back and forth
    property var _jobMoved: ({})
    property var _jobSaid: ({})
    // names that change with the next listing: { folder, moved, select }
    property var _landing: null
    onJobChanged: {
        if (!window.job || window.planView.state !== "planned" || window._jobShown === window.planView.id) return;
        window._jobShown = window.planView.id;
        Qt.callLater(() => {
            const at = window.job ? stage.board.indexOf(window.job.first) : -1;
            if (at >= 0) window.revealIndex(at);
        });
    }

    // Where the person is, as the helper is told. mode "draws": a plan can be shown here.
    function askContext() {
        const at = askButton.mapToItem(null, 0, 0);
        Backend.leaves = true; // the list of chosen files
        return {
            path: window.atTrash ? Protocol.trashLocation : window.workPath,
            paths: window.atBeside ? besidePane.chosen : Selection.visibleOnly(window.selectedPaths, window.visiblePaths()),
            name: window.placeTitle(window.workPath),
            mode: window.jobDraws && !window.atBeside ? "draws" : "",
            box: [Math.round(at.x), Math.round(at.y), Math.round(askButton.width), Math.round(askButton.height)]
        };
    }
    // question stands in the bubble's field; the person sends it
    // entered: by Enter in the find bar, which does nothing where Oni Helper is missing
    function ask(question, entered) {
        Backend.operation("jobAsk", Object.assign({ text: question || "", entered: entered === true }, window.askContext()), (ok, code, message, result) => {
            if (!ok) window.setNotice(message, true);
            else if (result && result.said) window.setNotice(result.said, true);
        });
    }
    function _viewJob(id, then) {
        Backend.operation("jobView", { name: id }, (ok, code, message, result) => {
            const view = ok ? Job.valid(result) : null;
            if (view) then(view);
            else if (window.planView && window.planView.id === id) then(window.planView);
        });
    }
    function _jobPlanned(id) {
        window._jobWanted = id;
        window._viewJob(id, view => {
            // one that is not drawn is listed in the bubble
            if (window._jobWanted !== id || view.state !== "planned" || !view.drawn) return;
            window.planView = view;
            // the bubble leaves the files to this window, so they have to be seen here
            if (window.detailsView) window.chooseView(Config.listLayout);
            if (view.folder !== window.currentPath || window.showsResults) window.navigate(view.folder);
        });
    }
    function _jobWords(view) {
        const count = view.total || view.marks.length, what = Job.kindOf(view);
        if (what === "make") return count === 1 ? I18n.tr("Made 1 smaller copy") : I18n.tr("Made %1 smaller copies").arg(count);
        if (what === "trash") return count === 1 ? I18n.tr("Moved 1 item to trash") : I18n.tr("Moved %1 items to trash").arg(count);
        if (what === "move") return count === 1 ? I18n.tr("Moved 1 item") : I18n.tr("Moved %1 items").arg(count);
        return count === 1 ? I18n.tr("Renamed 1 item") : I18n.tr("Renamed %1 items").arg(count);
    }
    // Done, by the yes in the bubble: it is the reader's own work from here on.
    function _jobDone(id) {
        const top = History.peekUndo(window.operationHistory);
        if (window._jobMine !== "") return void window._jobLate.push(id);
        if (top && top.id === id) return;
        // asked again: not every copy of a plan has to have been made
        window._viewJob(id, view => {
            const out = Job.outcome(view);
            window._jobMoved[id] = out.moved;
            const gone = view.marks.filter(mark => mark.do === "trash").map(mark => mark.path);
            const names = Object.keys(out.moved).map(from => ({ from: from, to: out.moved[from] }));
            if (names.length) shelf.follow(names);
            if (gone.length || names.length) window.pruneClipboard(gone.concat(names.map(one => one.from)));
            window.record({ kind: "job", id: id, what: Job.kindOf(view) });
            window._land(id, view.folder, out.moved, out.fresh);
            window.setNotice(window._jobWords(view), false);
            window._jobSaid = { id: id, words: window.notice };
        });
    }
    // The drawing stays until the folder is read again, so no name goes back and forth.
    // Another plan that waits for its answer stays drawn.
    function _undraw(id) { if (window.planView && window.planView.id === id) window.planView = null; }
    function _land(id, folder, moved, select) {
        besidePane.load();
        // one that still waits for its listing gives way
        if (window._landing && window._landing.id !== id) window._undraw(window._landing.id);
        if (folder !== window.currentPath || window.showsResults) {
            window._undraw(id);
            window.refreshCurrentView(true);
            return;
        }
        window._landing = { id: id, folder: folder, moved: moved, select: select };
        window.refreshCurrentView(true);
    }
    function _jobBack(id) {
        if (window._jobMine === id) return;
        window.operationHistory = History.putBack(window.operationHistory, id);
        // the bubble says that it is back; what this window said of it is not true any more
        if (window._jobSaid.id === id && window._jobSaid.words === window.notice) window.setNotice("", false);
        window._undraw(id);
        window._land(id, window.currentPath, Job.back(window._jobMoved[id] || {}), []);
    }
    function _applyJob(direction, entry) {
        const undo = direction === "undo";
        let task = 0, request = 0, part = 0, stopped = false;
        window.undoBusy = true;
        window._jobMine = entry.id;
        // a film takes its time, the rest is over before a row could be read
        jobSlow.over = () => {
            window.setNotice("", false); // what is under it is about the work before
            task = window.startTask("job", undo ? I18n.tr("Putting back") : entry.what === "make" ? I18n.tr("Making smaller copies") : I18n.tr("Working"), 1);
            window.tasks = Progress.share(window.tasks, task, part);
            window._taskStops[task] = () => { stopped = true; Backend.stop(request); };
        };
        jobSlow.restart();
        request = Backend.operation(undo ? "jobUndo" : "jobAgain", { name: entry.id }, (ok, code, message, result) => {
            jobSlow.stop();
            const good = ok && !!result && result.ok === true;
            if (task) {
                delete window._taskStops[task];
                if (stopped) window.dismissTask(task);
                else window.finishTask(task, good);
            }
            window.undoBusy = false;
            window._jobMine = "";
            const moved = window._jobMoved[entry.id] || {};
            const next = undo ? entry : { kind: "job", id: result && result.id || "", what: entry.what };
            // copies made before a stop are there, and there is a way back from them
            if (good || next.id !== entry.id && next.id !== "") {
                if (good && !undo) window._jobMoved[result.id] = moved;
                window.operationHistory = History.moveJob(window.operationHistory, direction, entry.id, next);
            } else if (result && result.code === "gone") window.operationHistory = History.moveJob(window.operationHistory, direction, entry.id, null);
            window._lateHistory.splice(0).forEach(window.record);
            // Also after a failure: part of it may have happened. A Redo is a plan of
            // its own and drawn like any other.
            window._land(next.id || entry.id, window.currentPath, good ? undo ? Job.back(moved) : moved : {}, []);
            window.setNotice(result && result.said || message, !good && !stopped);
            window._holdError = window.noticeIsError; // the folder is listed again right now
            window._jobSaid = { id: next.id, words: window.notice };
            window._jobLate.splice(0).forEach(window._jobDone);
        }, done => { part = done; if (task) window.tasks = Progress.share(window.tasks, task, done); });
    }
    Timer { id: jobSlow; property var over: null; interval: 400; onTriggered: over() }
    // One that was killed says nothing any more: what it did can still be put back.
    Timer {
        interval: 2000; repeat: true
        running: !!window.planView && window.planView.state === "running"
        onTriggered: window._viewJob(window.planView.id, view => {
            if (view.state !== "halted" || !window.planView || window.planView.id !== view.id) return;
            window.record({ kind: "job", id: view.id, what: Job.kindOf(view) });
            window._land(view.id, view.folder, {}, []);
        })
    }
    Connections {
        target: Backend
        function onJobChanged(id, state) {
            const drawn = !!window.planView && window.planView.id === id;
            if (state === "planned" || state === "running") window._jobOpen[id] = true;
            else delete window._jobOpen[id];
            if (state === "planned") return window._jobPlanned(id);
            if (window._jobWanted === id) window._jobWanted = "";
            if (state === "running" && drawn) window.planView = Object.assign({}, window.planView, { state: state });
            else if (state === "done") window._jobDone(id);
            else if (state === "back") window._jobBack(id);
            else if (state === "gone" && drawn) window.planView = null;
        }
    }

    // ── a second folder beside the first ──
    // Keys and menus are meant for the side that had the keyboard last.
    property bool besideLeads: false
    readonly property bool atBeside: window.besideLeads && window.drawer === "beside"
    readonly property var chosenPaths: window.atBeside ? besidePane.chosen : window.selectedPaths
    readonly property string chosenPath: window.chosenPaths.length ? window.chosenPaths[window.chosenPaths.length - 1] : ""
    readonly property string workPath: window.atBeside ? besidePane.path : window.currentPath
    function openBeside(path) {
        if (window.atTrash || !window.usingBackend) return;
        // the last one that stood here, or one close to the open folder
        besidePane.go(path || besidePane.path
            || (window.currentPath === window.homePath ? Config.leftOff.path : window.folderUp.path) || window.homePath);
        window.openDrawer("beside");
    }
    function toggleBeside() {
        if (window.drawer === "beside") return window.closeDrawer();
        const entry = window.selectedEntry;
        window.openBeside(entry && entry.kind === "dir" ? entry.path : "");
    }
    function swapSides() {
        const here = window.currentPath, there = besidePane.path;
        besidePane.go(here);
        window.navigate(there);
    }
    // Where there is no room for two, the second folder steps aside for the open one and
    // is there again as soon as there is. Asked for all the same, it lies over the files
    // until the next folder opens.
    property bool besideWaits: false
    onCrowdedChanged: Qt.callLater(window._shareRoom)
    function _shareRoom() {
        if (window.crowded && window.drawer === "beside") {
            window._draw("");
            window.besideWaits = true;
        } else if (!window.crowded && window.besideWaits) {
            if (window.drawer === "") window._draw("beside"); else window._back = true;
            window.besideWaits = false;
        }
    }
    function _bringBeside(path) {
        if (!window.crowded) return window.openBeside(path);
        besidePane.go(path);
        if (window.drawer === "beside" || window._back) window._draw("");
        window.besideWaits = true;
    }
    // It is there again when the window opens the next time.
    readonly property string _besideNow: window.drawer === "beside" || window._back || window.besideWaits ? besidePane.path : ""
    property bool _besideKept: false
    on_BesideNowChanged: if (window._besideKept) Config.setBeside(window._besideNow)
    onUsingBackendChanged: {
        if (window._besideKept) return;
        window._besideKept = true;
        if (Config.beside && window.drawer === "") window._bringBeside(Config.beside);
    }
    Timer { id: departed; interval: 500; onTriggered: if (!repository.here && window.drawer === "changes") window.closeDrawer() }
    property var _trust: null
    function openChanges(path) {
        if (path && window.selectedPath !== path) window.pickFile(path, Qt.NoModifier);
        window.openDrawer("changes");
    }
    function openBranches() {
        textPane.leave(() => {
            if (window.drawer !== "changes") window._draw("changes");
            changesPane.showBranches(true);
        });
    }
    // A file of the repository, wherever it lies in it.
    function lookInside(path) {
        const folder = Files.dirname(path);
        if (window.findEntry(path)) return window.activateEntry(path);
        if (folder !== window.currentPath) window.navigate(folder);
        window.arrival = { select: path, look: true };
        if (folder === window.currentPath) window.refreshListing();
    }

    function undo() {
        const back = window._takeBack;
        if (!back) return window.applyHistory("undo");
        window.setNotice("", false);
        back();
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
        if (consumed) {
            shelf.take(consumed);
            // the last one was put down
            if (window.drawer === "shelf" && !shelf.count) window.closeDrawer();
        }
        window.pruneCarried(consumed);
    }
    // what was cut or copied and is not there any more
    function pruneCarried(consumed) {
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
        // the find bar shows what is carried
        window.dropNotice();
    }

    function dragPaths(path) {
        if (window.drawer === "beside" && besidePane.find(path) && !window.visiblePaths().includes(path)) {
            fileDrag.origin = besidePane.path;
            return besidePane.dragged(path);
        }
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
        const target = window.workPath;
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
        const target = window.workPath;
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

    // Only what is still chosen on its side, or on the shelf, is touched, however
    // long the answer took.
    function moveDropped(command, paths, folder) {
        const selected = Selection.visibleOnly(window.selectedPaths, window.visiblePaths());
        if (paths.every(path => shelf.paths.includes(path))
            || window.drawer === "beside" && paths.join("/\n") === besidePane.chosen.join("/\n")) return window.transferFiles(command, paths, folder);
        if (window.atTrash || selected.length !== paths.length || paths.some((path, i) => path !== selected[i]))
            return window.setNotice(I18n.tr("The selection changed. Drag the items again."), true);
        window.transferFiles(command, paths, folder);
    }
    function transferFiles(command, paths, target, onSuccess) {
        const fieldsList = window.pathFields(paths, { target: target });
        // two folders of one name say which one it is
        const same = paths[0].split("/").slice(-2)[0] === window.tabTitle(target);
        const place = same ? target.split("/").slice(-2).join("/") : window.tabTitle(target);
        const success = command === "link"
            ? (paths.length === 1 ? I18n.tr("Created 1 link") : I18n.tr("Created %1 links").arg(paths.length))
            : paths.length === 1
                ? I18n.tr(command === "copy" ? "Copied 1 item to %1" : "Moved 1 item to %1").arg(place)
                : I18n.tr(command === "copy" ? "Copied %1 items to %2" : "Moved %1 items to %2").arg(paths.length).arg(place);
        window.runOperations(command, fieldsList, success, onSuccess);
    }

    // Every action reads its paths here. Only selected rows that are on
    // screen count, so a search filter cannot hide part of what a delete,
    // trash, copy or move will touch.
    function operationPaths(path) {
        // OB-026: a filter must not hide part of what an action will touch.
        const shown = window.atBeside ? besidePane.chosen : Selection.visibleOnly(window.selectedPaths, window.visiblePaths());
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
        if (!window.noticeIsError && !window._keepWords) window.setNotice("", false);
    }

    // Only a press that landed on a file may count as half of a double click.
    function pressFile(path, modifiers) {
        window.pickFile(path, modifiers);
        outsideClickArea.picked = Object.assign({ path: path }, outsideClickArea.press);
    }
    function pickFile(path, modifiers) {
        window.dropNotice();
        const before = window.selectedPath;
        const visible = window.visiblePaths();
        const ctrlHeld = !!(modifiers & Qt.ControlModifier);
        const shiftHeld = !!(modifiers & Qt.ShiftModifier);
        window.selectedPaths = Selection.pick(window.selectedPaths, path,
            ctrlHeld, shiftHeld, visible, window.selectionAnchor);
        if (!shiftHeld || !window.selectionAnchor) window.selectionAnchor = path;
        window.cursorPath = path;
        if (path !== before) window._carryPicture(path);
        // the arrow keys belong to the files after a click on one
        fileListPane.forceActiveFocus();
    }

    // The picture of a chosen file flies from its tile to the panel. In the
    // drawer the next one is simply there.
    property int _flown: 0
    function _carryPicture(path) {
        const flight = ++window._flown;
        previewPane.awaited = false;
        previewPane.standIn = "";
        const tile = window.detailsView || !window.previewPaneVisible || window.drawer !== "" || window.selectedPaths.length !== 1
            ? null : stage.board.itemAtIndex(stage.board.indexOf(path));
        const preview = tile ? tile.preview : null;
        if (!preview || !preview.needsGenerated || !preview.previewFile) return;
        const from = flights.rectOf(tile.pos), seat = previewPane.seat(from.w / from.h);
        previewPane.standIn = preview.previewFile;
        if (Clock.still) return;
        previewPane.awaited = true;
        flights.fly(preview.dragImage, from, {
            x: (I18n.rtl ? 0 : frame.width - window.panelWidth) + seat.x, y: window.lid + seat.y, w: seat.width, h: seat.height
        }, { landed: () => { if (window._flown === flight) previewPane.awaited = false; } });
    }

    function revealIndex(index) {
        if (!window.detailsView) return stage.board.positionViewAtIndex(index, GridView.Contain);
        const view = fileDetails.rows;
        view.positionViewAtIndex(index, ListView.Contain);
        // clear of the bar, which covers the last rows
        const item = view.itemAtIndex(index);
        if (!item) return;
        const under = item.y + item.height - (view.contentY + view.height - window.footRoom);
        if (under > 0) view.contentY = Math.min(view.contentY + under, view.originY + Math.max(0, view.contentHeight - view.height));
    }

    // The menu key and Shift+F10 open the menu on the current item, or on the
    // folder when nothing is selected.
    function openMenuFromKeys() {
        if (window.atBeside) {
            const tile = window.chosenPath ? besidePane.tileOf(window.chosenPath) : null;
            return tile ? window.showContextMenu(window.chosenPath, tile, tile.width / 2, tile.height / 2, true)
                : window.showContextMenu("", besidePane, 24, 100, true);
        }
        const path = window.isSelectedPath(window.cursorPath) ? window.cursorPath : window.selectedPath;
        const index = path ? window.shownFiles.findIndex(entry => entry.path === path) : -1;
        const view = window.detailsView ? fileDetails.rows : window.activeListing;
        if (index >= 0) window.revealIndex(index);
        const item = index >= 0 ? view.itemAtIndex(index) : null;
        if (item) window.showContextMenu(path, item, item.width / 2, item.height / 2);
        else window.showContextMenu("", fileListPane, 24, 24);
    }

    function cursorIndex() {
        return window.shownFiles.findIndex(entry => entry.path === window.cursorPath);
    }

    function moveCursor(move, extend) {
        window.typedName = "";
        const next = !window.detailsView ? stage.board.step(window.cursorIndex(), move)
            : Selection.step(window.shownFiles.length, window.cursorIndex(), 1, move,
                Math.max(1, Math.floor(fileDetails.rows.height / fileDetails.rowHeight)));
        if (next < 0) return;
        window.pickFile(window.shownFiles[next].path, extend ? Qt.ShiftModifier : Qt.NoModifier);
        window.revealIndex(next);
    }

    // The folder you came out of stays selected, so you see where you were.
    function goUp() {
        const here = window.currentPath;
        if (window.atTrash || here === "/" || here.charAt(0) !== "/") return;
        window.navigate(here.slice(0, here.lastIndexOf("/")) || "/");
        window.arrival = { select: here, out: true };
    }

    // To another folder on the way. From below, the one that leads back here
    // stays selected.
    function climbTo(path) {
        const here = window.currentPath;
        window.navigate(path);
        const base = path === "/" ? "" : path;
        if (here !== path && here.startsWith(base + "/")) window.arrival = { select: base + "/" + here.slice(base.length + 1).split("/")[0], out: true };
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
    property bool typedMiss: false
    Timer {
        id: typedNameTimer
        interval: 1000
        onTriggered: window.typedName = ""
    }

    // Keys reach here only when the focused control did not want them.
    // the button the keys are on, if they are on one
    function _heldButton() {
        const item = window.Window.activeFocusItem;
        return item && item.visualFocus && typeof item.click === "function" ? item : null;
    }
    function fileKey(event) {
        const button = window._heldButton();
        if (button && (event.key === Qt.Key_Return || event.key === Qt.Key_Enter) && !event.modifiers) {
            button.click();
            event.accepted = true;
            return;
        }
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
            window.atBeside ? besidePane.up() : window.goUp();
        } else if (moves[event.key]) {
            if (window.atBeside) besidePane.step(moves[event.key], !!(event.modifiers & Qt.ShiftModifier));
            else if (window.overview) home.step(moves[event.key]);
            else {
                // the keys are at the files again, and so is Enter
                if (button) fileListPane.forceActiveFocus();
                window.moveCursor(moves[event.key], !!(event.modifiers & Qt.ShiftModifier));
            }
        } else if (event.key === Qt.Key_Menu || (event.key === Qt.Key_F10 && (event.modifiers & Qt.ShiftModifier))) {
            window.openMenuFromKeys();
        } else if (event.key === Qt.Key_Space && !window.typedName) {
            if (window.drawer === "read") window.closeDrawer();
            else if (window.atBeside) window.lookBeside(window.chosenPath);
            else if (window.selectedPaths.length === 1) window.lookAt(window.selectedPath);
        } else if (event.key === Qt.Key_Backspace) {
            window.atBeside ? besidePane.up() : window.goUp();
        } else if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter) {
            // Enter after a name that is not here opens nothing else instead
            if (window.chosenPaths.length !== 1 || window.typedName && window.typedMiss) return;
            window.atBeside ? besidePane.open(window.chosenPath) : window.activateEntry(window.selectedPath);
        } else if (event.text.length === 1 && event.text >= (window.typedName ? " " : "!")
            && event.key !== Qt.Key_Delete) {
            if (!window.typedName && (event.text === "/" || event.text === "~")) {
                findBar.startPath(event.text);
                event.accepted = true;
                return;
            }
            window.typedName += event.text;
            typedNameTimer.restart();
            if (window.atBeside) {
                window.typedMiss = !besidePane.type(window.typedName);
                event.accepted = true;
                return;
            }
            const at = Selection.typed(window.shownFiles.map(entry => entry.name), window.typedName, window.cursorIndex());
            window.typedMiss = at < 0;
            if (button) fileListPane.forceActiveFocus();
            if (at >= 0) {
                window.pickFile(window.shownFiles[at].path, Qt.NoModifier);
                window.revealIndex(at);
                if (window.overview) home.focusFolder(window.shownFiles[at].path);
            }
        } else {
            return;
        }
        event.accepted = true;
    }
    Keys.onPressed: event => window.fileKey(event)

    function selectAll() {
        window.dropNotice();
        if (window.atBeside) return besidePane.chooseAll();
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

    // ── archives ──
    // The whole archive, or one thing in it, lands beside the archive.
    function extract(path, only = "") {
        if (!path || window.atTrash) return;
        const fields = { path: path, target: Files.dirname(path) };
        if (only) fields.name = only;
        window.runOperations("extract", [fields], I18n.tr("Extracted %1").arg(Files.basename(only || path)));
    }
    // One file of it is only looked at: a copy in the cache that nobody can
    // write in, gone with the window.
    readonly property int lookMost: 256 << 20
    function lookIntoArchive(path, file, password) {
        if (file.size > window.lookMost) return window.setNotice(I18n.tr("This one has to be extracted first"), true);
        Backend.lookInto(path, file.path, password || "", entry => {
            if (window.drawer !== "read" || window.selectedPath !== path) return;
            if (entry.kind === "image") {
                look.entries = [entry];
                look.show(entry, null);
            } else if (Reader.mayRead(entry.kind)) textPane.show(entry, { path: path, name: file.path });
            else window.openInApp(entry.path);
        }, (message, code) => {
            if (code === "password") window.askPassword({ path: path, name: file.path, text: password }, "", message, file);
            else window.setNotice(I18n.tr(message), true);
        });
    }
    property var _locked: null
    // look is the file that is only looked at
    function askPassword(fields, success, message, look = null) {
        window._locked = { fields: fields, success: success, look: look };
        window.operationKind = "extract";
        operationDialog.secret = true;
        operationDialog.openFor(I18n.tr("Extract %1").arg(Files.basename(fields.path)), I18n.tr("Password"), "", I18n.tr("Extract"), true);
        if (fields.text) operationDialog.complain(I18n.tr(message));
    }
    // One question, the name. Its end chooses the kind.
    function startCompress(paths) {
        if (!paths.length || window.atTrash) return;
        const target = Files.dirname(paths[0]);
        operationDialog.taken = window.namesIn(target);
        const name = Archive.suggest(paths, target, operationDialog.taken);
        operationDialog.openFor(paths.length === 1 ? I18n.tr("Compress %1").arg(Files.basename(paths[0])) : I18n.tr("Compress %1 items").arg(paths.length),
            I18n.tr("Name of the archive"), name, I18n.tr("Compress"), true, "", name.length - 4);
        operationDialog.help = I18n.tr("End it in .tar.gz for a tar archive instead of a zip");
    }

    // The names a folder holds, as far as one of the two sides shows it.
    function namesIn(folder) {
        const files = window.drawer === "beside" && folder === besidePane.path ? besidePane.files
            : folder === window.currentPath && !window.showsResults ? window.files : [];
        return files.map(file => file.name);
    }
    function startRename(paths) {
        if (paths.length > 1) return window.openNames(paths);
        const sole = window.onlyPath(paths);
        if (!sole) return;
        const name = Files.basename(sole);
        const entry = window.atBeside ? besidePane.find(sole) : window.selectedEntry;
        operationDialog.taken = window.namesIn(Files.dirname(sole));
        operationDialog.openFor(I18n.tr("Rename"), I18n.tr("New name for %1").arg(name),
            name, I18n.tr("Rename"), true, "",
            entry && entry.kind !== "dir" && name.lastIndexOf(".") > 0
                ? name.lastIndexOf(".") : name.length);
    }

    // ── what fills a folder ──
    function openSpace(path) {
        if (!window.usingBackend || path === "" || path === Protocol.trashLocation) return;
        textPane.leave(() => {
            if (window.drawer !== "space") window._draw("space");
            spacePane.start(path);
        });
    }

    // ── new names for many ──
    // the files in question, when they were chosen in the second folder
    property var _named: null
    readonly property var naming: {
        if (window.drawer !== "names" || window._named) return window._named || [];
        const chosen = {};
        window.selectedPaths.forEach(path => chosen[path] = true);
        return window.shownFiles.filter(file => chosen[file.path]);
    }
    function openNames(paths) {
        if (window.atTrash || !window.usingBackend) return;
        if (window.drawer !== "names") window._named = window.atBeside ? besidePane.rows.filter(file => paths.includes(file.path)) : null;
        window.openDrawer("names");
        if (window.drawer === "names") Qt.callLater(renamePane.enter);
    }
    function renameAll(paths, names) {
        const there = window._named !== null;
        renamePane.busy = true;
        Backend.operation("renameAll", { paths: paths, names: names }, (ok, code, message, result) => {
            renamePane.busy = false;
            if (!ok) return window.finishOperation(false, code === "unknown_command" ? I18n.tr("Update the Ryofiles backend to rename many files") : message);
            const items = paths.map((path, at) => ({ from: path, to: result[at] }));
            shelf.follow(items);
            window.pruneCarried(paths);
            window.record({ kind: "rename", items: items });
            if (there) besidePane.arrival = result;
            if (window.drawer === "names") window.closeDrawer();
            if (there && window.drawer === "beside") besidePane.forceActiveFocus();
            window.finishOperation(true, "", items.length === 1 ? I18n.tr("Renamed to %1").arg(names[0]) : I18n.tr("Renamed %1 items").arg(items.length));
            if (!there && !window.searchActive) window.arrival = { select: result };
        });
    }

    property var _propertiesFolderSizes: []

    function openProperties(paths) {
        const list = paths && paths.length ? paths.slice()
            : (window.selectedPath ? [window.selectedPath] : []);
        if (!list.length) return;
        const opts = { atTrash: window.atTrash, originalPath: "" };
        Backend.stat(list, function (stats) {
            if (list.length === 1 && stats[0]) opts.originalPath = stats[0].originalPath;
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
            if (path && !(window.atBeside ? besidePane.rows : window.shownFiles).some(file => file.path === path && file.kind === "dir")) return;
            fileMenu.visible = false;
            createDialog.openFor(path || window.workPath, kind === "createFolder", extension);
            return;
        }
        // Pinning is a view action, not a file operation, so it never reaches
        // the confirmation flow. The rail owns the settings write.
        if (kind === "selectAll") {
            window.selectAll();
            return;
        }
        if (kind === "pin" || kind === "pinCurrent") {
            const target = kind === "pin" ? path : window.workPath;
            placesSidebar.pin(target);
            return;
        }
        if (kind === "openBeside") {
            window.openBeside(path);
            return;
        }
        if (kind === "space") {
            window.openSpace(path || window.workPath);
            return;
        }
        if (kind === "wallpaper") {
            Backend.operation("setWallpaper", { path: path }, (ok, code, message) =>
                window.setNotice(ok ? I18n.tr("%1 is the wallpaper now").arg(Files.basename(path)) : I18n.tr(message), !ok));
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
        if (kind === "shelve") {
            if (paths.length) window.shelve(paths);
            return;
        }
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
            // where they came from, so a file that gets another name is told
            const restore = stats => {
                const was = {};
                stats.forEach(stat => was[stat.path] = stat.originalPath);
                window.runOperations("restoreTrashItem", window.pathFields(paths, { conflict: "keep-both" }),
                    done => window.restoredWords(done.map(item => ({ was: was[item.from], is: item.to }))), null);
            };
            Backend.stat(paths, restore, () => restore([]));
            return;
        }
        if (kind === "recipes") {
            if (paths.length) window.openRecipes();
            return;
        }
        window.pendingPaths = paths;
        if (kind === "open") {
            const sole = window.onlyPath(paths);
            if (!sole) return;
            // a folder opens where it is
            if (window.atBeside && besidePane.find(sole).kind === "dir") return besidePane.go(sole);
            const entry = window.atBeside ? null : window.findEntry(sole);
            if (entry && entry.kind === "dir") return window.navigate(sole);
            window.openInApp(sole);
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
        if (kind === "extract") {
            window.extract(window.onlyPath(paths));
            return;
        }
        if (kind === "compress") {
            window.startCompress(paths);
            return;
        }
        if (kind === "changes") {
            window.openChanges(window.onlyPath(paths));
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
        if (command === "extract" && window._locked.look)
            return window.lookIntoArchive(window._locked.fields.path, window._locked.look, text);
        if (command === "extract") {
            window.runOperations("extract", [Object.assign({}, window._locked.fields, { text: text })], window._locked.success);
            return;
        }
        if (command === "trust") {
            window._trust();
            return;
        }
        if (command === "compress") {
            const paths = window.pendingPaths.slice(), name = Archive.named(text);
            window.runOperations("compress", [{ paths: paths, name: name, target: Files.dirname(paths[0]) }],
                I18n.tr("Made %1").arg(name));
            return;
        }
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
            const renamed = Files.dirname(consumed[0]).replace(/\/$/, "") + "/" + text;
            if (command === "rename" && !window.searchActive) window.arrival = { select: renamed };
            if (command === "rename" && window.atBeside) besidePane.arrival = renamed;
        });
    }

    component BarButton: Plaque {
        id: barButton
        part: "iconButton"
        width: 32
        height: 32
        kind: "quiet"
        focusPolicy: Qt.NoFocus
        // what was pressed needs no name any more, until the pointer comes back
        property bool _pressed: false
        onClicked: _pressed = true
        onHoveredChanged: if (!hovered) _pressed = false
        Tooltip {
            parent: window
            anchorItem: barButton
            text: barButton.accessibleName
            visible: barButton.hovered && window.windowActive && !barButton._pressed && !viewMenu.visible && !barButton.text
        }
    }

    // Menus are exclusive: a new context menu dismisses any other open menu
    // so two popups cannot stack or hide the row being right-clicked.
    function closeOtherMenus() {
        fileMenu.visible = false;
        viewMenu.close();
        if (fileDetails.columnsOpen) fileDetails.closeColumns();
        if (findBar.filterPopupVisible) findBar.closeFilterPopup();
    }

    function closeMenusForFilter() {
        fileMenu.visible = false;
        viewMenu.close();
        if (fileDetails.columnsOpen) fileDetails.closeColumns();
        placesSidebar.closeMenus();
    }

    function closeAllMenus() {
        window.closeOtherMenus();
        placesSidebar.closeMenus();
    }

    // there: it is meant for the second folder
    function showContextMenu(path, source, x, y, there = false) {
        window.closeAllMenus();
        window.besideLeads = there;
        if (there) {
            if (path && !besidePane.chosen.includes(path)) besidePane.pick(path, Qt.NoModifier);
        } else if (path && window.selectedPaths.indexOf(path) < 0) {
            window.selectedPaths = [path];
            window.selectionAnchor = path;
        }
        fileMenu.invocation = source.mapToItem(fileMenu.parent, x, y);
        const entry = !path ? null : there ? besidePane.find(path) : window.findEntry(path);
        const rail = placesSidebar;
        fileMenu.filePath = path;
        fileMenu.selectionCount = window.chosenPaths.length;
        fileMenu.canPaste = window.hasClipboard() && !window.atTrash;
        fileMenu.atTrash = window.atTrash;
        fileMenu.inSearch = window.showsResults && !there;
        const contextPaths = path ? window.operationPaths(path) : [];
        // Where an item came from is read only now: a Trash can hold thousands.
        fileMenu.canRestore = window.atTrash && contextPaths.length > 0;
        // Of very many it is not asked, then Restore says which ones cannot go back.
        if (fileMenu.canRestore && contextPaths.length <= 100) Backend.stat(contextPaths, stats => {
            if (fileMenu.visible && fileMenu.filePath === path) fileMenu.canRestore = stats.length > 0 && stats.every(stat => stat.originalPath !== "");
        });
        // Only a real directory can be pinned; Trash item paths are virtual.
        fileMenu.isFolder = !!entry && entry.kind === "dir" && path.charAt(0) === "/";
        fileMenu.isArchive = !!entry && entry.kind === "archive";
        fileMenu.isWallpaper = !!entry && Backend.setsWallpaper && entry.kind === "image";
        fileMenu.differs = !!entry && !there && !window.showsResults && Git.markOf(repository.marks, entry.name) !== "";
        fileMenu.alreadyPlaced = fileMenu.isFolder && rail.hasPlace(path);
        fileMenu.canPinCurrent = window.workPath.charAt(0) === "/"
            && !rail.hasPlace(window.workPath);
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

    // A closer look at a file, in the drawer beside the others.
    function lookAt(path) {
        const entry = window.findEntry(path);
        if (!entry || window.atTrash || entry.kind === "dir") return;
        textPane.leave(() => {
            if (window.selectedPath !== path || window.selectedPaths.length !== 1) window.pickFile(path, Qt.NoModifier);
            window._draw("read");
            window._follow();
        });
    }
    function openInApp(path) { window.runOperation("open", { path: path }, I18n.tr("Opened %1").arg(Files.basename(path))); }
    // A picture of the second folder, looked at over the window.
    function lookBeside(path) {
        const entry = besidePane.find(path);
        if (!entry || entry.kind !== "image" || !Config.openHere) return false;
        const tile = besidePane.tileOf(path);
        look.entries = besidePane.rows.filter(file => Prefetch.eligible(file.kind));
        look.show(entry, tile ? tile.mapToItem(look, 0, 0, tile.width, tile.height) : null);
        return true;
    }
    // A picture as large as the window lets it be.
    function lookLarge(path) {
        const entry = window.findEntry(path);
        if (!entry || !Prefetch.eligible(entry.kind)) return;
        const view = window.detailsView ? fileDetails.rows : window.activeListing;
        const index = window.shownFiles.findIndex(file => file.path === path);
        const tile = index >= 0 ? view.itemAtIndex(index) : null;
        const from = previewPane.visible && previewPane.path === path ? previewPane.picture : tile;
        const at = from ? from.mapToItem(look, 0, 0, from.width, from.height) : null;
        look.entries = window.shownFiles.filter(file => Prefetch.eligible(file.kind));
        look.show(entry, at);
    }

    // Folders, and links to one, open in place; pictures and text open here
    // too, unless the reader wants their own app for them. Anything else goes
    // through the guarded open.
    property string _reading: ""
    property string _refused: ""
    function activateEntry(path, outside) {
        const entry = window.findEntry(path);
        if (!entry) return;
        if (entry.kind === "dir") {
            window.navigate(path);
            return;
        }
        if (!outside && Config.openHere && (["image", "text", "archive"].includes(entry.kind)
            // a name without an end can be a text too; what is none goes to its app
            || entry.kind === "file" && window._refused !== path)) {
            window._reading = entry.kind === "file" ? path : "";
            // a second time goes further: into the words, or the whole window
            if (window.drawer !== "read" || window.selectedPath !== path) window.lookAt(path);
            else if (entry.kind === "image") window.lookLarge(path);
            else if (entry.kind === "archive") archivePane.enter();
            else textPane.write();
            return;
        }
        const listing = window.showsResults ? window.searchResults : window.files;
        Backend.stat([path], function (stats) {
            // The click is stale if the listing changed while the stat ran.
            if ((window.showsResults ? window.searchResults : window.files) !== listing) return;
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

    // A path as it was typed: from here, from home or from the top, whichever is
    // there. A file is shown where it lies.
    function goTyped(text) {
        const paths = Places.typed(text, window.currentPath, window.homePath);
        Backend.stat(paths, stats => {
            const at = stats.findIndex(stat => stat && !stat.error);
            // "/" opened the bar and words followed, no path
            if (at < 0 && /^\/[^\/]+$/.test(text)) {
                window.searchText = text.slice(1);
                window.searchBarOpen = true;
                window.commitSearch();
                return window.showAll();
            }
            const found = at < 0 ? null : stats[at];
            if (found && found.kind !== "dir" && found.targetKind !== "dir") window.showFile(paths[at]);
            else window.navigate(paths[Math.max(0, at)]);
        }, () => window.navigate(paths[0]));
    }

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
        Backend.cancelTileReads();
        Backend.resetThumbnails();
        window.history = window.history.slice(0, window.historyIndex + 1);
        window.history.push(path);
        window.historyIndex = window.history.length - 1;
        window.refreshListing(path);
    }

    function goBack() {
        if (window.historyIndex <= 0) return;
        Backend.cancelTileReads();
        Backend.resetThumbnails();
        window.historyIndex--;
        const left = window.leftSearch;
        window.arrival = left && left.tab === window.activeTabId && left.at === window.historyIndex
            ? { query: left.query, filters: left.filters } : { select: window.currentPath, out: true };
        window._resetSearchState();
        window.searchText = "";
        window._stopLiveRefresh();
        window.refreshListing(window.history[window.historyIndex]);
    }

    function goForward() {
        if (window.historyIndex >= window.history.length - 1) return;
        Backend.cancelTileReads();
        Backend.resetThumbnails();
        window.historyIndex++;
        window.arrival = null;
        window._resetSearchState();
        window.searchText = "";
        window._stopLiveRefresh();
        window.refreshListing(window.history[window.historyIndex]);
    }

    Timer { id: patience; property var over: null; interval: 150; onTriggered: over() }
    // one more thing that is waited for: a frame, to land a big folder whole
    FrameAnimation {
        id: later
        property var go: null
        onTriggered: { later.running = false; later.go(); }
    }
    // another: the sheet shows another folder, whose rows come in turns
    function _heldLanding(another, land, turn) {
        window.paneHeld = true;
        if (another && window.detailsView) fileDetails.land(turn);
        try { land(); }
        finally {
            paneTurn.running = false;
            paneTurn.running = true;
        }
    }
    function _showListing(ownerId, id, path, entries, stamp, prepared) {
        window._heldLanding(ownerId === window.activeTabId && path !== window.currentPath && window._tabListingPending[ownerId] === id,
            () => window._listed(ownerId, id, path, entries, stamp, prepared));
    }

    // nobody asks for the order of a list that went
    function _replaceFiles(files) {
        Details.forget(window.files);
        window.files = files;
    }

    function _listed(ownerId, id, path, entries, stamp, prepared) {
        if (id === window._reread && ownerId === window.activeTabId && path === window.currentPath) {
            const decorated = Files.decorate(entries);
            if (!(id === window._quiet && Files.same(window.files, decorated))) window._replaceFiles(decorated);
            window.lastListingId = id;
            window._stamp = stamp;
            if (window.creationRefresh && window.creationRefresh.id === id) {
                window.showCreated(window.creationRefresh);
                window.creationRefresh = null;
            }
            return;
        }
        if (window._tabListingPending[ownerId] !== id) return;
        let ownerTab = null;
        for (let i = 0; i < window.tabs.length; i++) {
            if (window.tabs[i].id === ownerId) ownerTab = window.tabs[i];
        }
        if (!ownerTab) return;
        const decorated = prepared || Files.decorate(entries);
        if (ownerId !== window.activeTabId) {
            window.tabs = window.tabs.map(tab => tab.id === ownerId
                ? Object.assign({}, tab, {
                    path: path, title: window.placeTitle(path), files: decorated
                })
                : tab);
            if (window.creationRefresh && window.creationRefresh.id === id)
                window.creationRefresh = null;
            return;
        }
        window._opens("");
        window.lastListingId = id;
        const samePlace = window.currentPath === path;
        const landing = window._landing;
        if (landing && landing.folder === path) {
            window._landing = null;
            // the tiles take their new names before the files are listed under them
            if (samePlace) stage.board.became(landing.moved);
            window._undraw(landing.id);
            if (samePlace && landing.select.length) window.arrival = { select: landing.select };
        }
        // what came into a folder shows on its card
        if (samePlace) Backend.lookAgain();
        if (!samePlace) fileMenu.visible = false;
        if (!samePlace && createDialog.visible && !createDialog.busy) createDialog.close();
        if (!samePlace) stage.turn(window.usingBackend && !window.showsResults ? window.currentPath : "", path);
        window.unread = false;
        // a folder that says what it said before is not laid out anew
        const kept = id === window._quiet && samePlace && Files.same(window.files, decorated);
        if (!kept) window._replaceFiles(decorated);
        window.currentPath = path;
        window.folderCounts = Object.assign({}, window.folderCounts, { [path]: decorated.filter(file => window.showHidden || !file.hidden).length });
        window.history[window.historyIndex] = path;
        window.usingBackend = true;
        window._stamp = stamp;
        window.syncWatch();
        // A good listing retires any stale error so a notice from an
        // earlier failure cannot stick at the bottom of the pane. A
        // listing older than the protected refresh must not clear it.
        // What was done stays told, with its Undo, until the reader goes on.
        const stepped = path === window._above;
        window._above = "";
        if (stepped && (!window.notice || window.noticeIsError)) window.setNotice(I18n.tr("%1 is no longer there").arg(Files.basename(window._gone)), false);
        else if ((window.noticeIsError && !window._holdError || !samePlace && !stepped) && (window.partialRefresh < 0 || id > window.partialRefresh))
            window.setNotice("", false);
        if (!samePlace) window.clearSelection();
        if (window.arrival) {
            const arrival = window.arrival;
            window.arrival = null;
            const wanted = {};
            [].concat(arrival.select || []).forEach(path => wanted[path] = true);
            const found = window.shownFiles.filter(entry => wanted[entry.path]);
            if (!samePlace && found.length && arrival.out) window.cameFrom = found[0].path;
            if (found.length) window.selectShown(found[0]);
            if (found.length > 1) window.selectedPaths = found.map(entry => entry.path);
            if (arrival.look && found.length) window.lookAt(found[0].path);
            if (arrival.filters) window.runSearch(arrival.query || "", arrival.filters, false);
        }
        if (!kept) stage.land();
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
        function onListing(id, path, entries, stamp) {
            const owner = window._listingOwners[id];
            delete window._listingOwners[id];
            const ownerId = owner !== undefined ? owner : window.activeTabId;
            // The first pictures tell their shape before the folder opens, and an
            // order by date or size its facts, so no tile moves once it is there.
            // A slow disk is not waited for.
            // In another order than by name the first may be any of them.
            const here = ownerId === window.activeTabId, again = window.currentPath === path;
            // a big new folder is made ready in this tick and drawn in the next frame
            let prepared = null;
            if (here && !again && entries.length > 500) {
                prepared = Files.decorate(entries);
                if (!window.daysView && Config.sortKey === "name") Details.nameOrder(FileSearch.matches(prepared, "", window.showHidden), prepared,
                    window.showHidden, window.sortAscending);
            }
            const most = Backend.shapesBatch * (window.daysView || Config.sortKey !== "name" || !window.sortAscending ? 8 : 1);
            const unknown = !here || again || window.detailsView ? []
                : entries.filter(entry => entry.kind === "image" && !Backend.shapes[entry.path]).slice(0, most).map(entry => entry.path);
            const facts = {};
            let shown = false, left = 1;
            const show = () => {
                if (shown) return;
                shown = true;
                if (here) fileDetails.ahead = facts;
                window._showListing(ownerId, id, path, entries, stamp, prepared);
            };
            const come = () => { if (--left === 0) show(); };
            for (const paths of Details.batches(unknown, Backend.shapesBatch, Infinity)) {
                left++;
                Backend.pictureShapes(paths, come, true);
            }
            const told = fileDetails.order === "modified" && entries.length > 0 && entries[0].modified !== undefined;
            if (here && !told && Details.needsStat(fileDetails.order))
                for (const paths of Details.batches(entries.map(entry => entry.path), 1024, 16 * Protocol.statBatchCodeUnits - 128)) {
                    left++;
                    Backend.stat(paths, rows => { for (const row of rows) if (row) facts[row.path] = row; come(); }, come, true);
                }
            if (prepared) {
                left++;
                later.go = come;
                later.running = true;
            }
            come();
            if (shown) return;
            patience.over = show;
            // nobody waits for a folder that is open already
            patience.interval = again ? 1500 : 150;
            patience.restart();
        }
        function onDirChanged(path, names, listing, content) {
            if (path !== window.watchedPath) return;
            repository.changed();
            const base = path === "/" ? "/" : path + "/";
            if (content && names && names.length > 0) {
                for (let i = 0; i < names.length; i++) {
                    const full = base + names[i];
                    Backend.noteWritten(full);
                    if (full === window.selectedPath || full === textPane.path) window.liveSelectedChanged = true;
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
            // The reading that a job waited for ended with the last one. A folder that is
            // on its way comes instead: the last one asked for is the one that opens.
            if (window._landing && window.history[window.historyIndex] === window.currentPath) window.refreshCurrentView(true);
            // nobody said what became of the plan while there was no backend
            const done = window.operationHistory.undo.filter(entry => entry.kind === "job").map(entry => entry.id);
            for (const id of Object.keys(window._jobOpen).concat(done)) Backend.operation("jobView", { name: id }, (ok, code, message, result) => {
                const state = ok ? result.state : code === "backend_exit" ? "planned" : "gone";
                if (window._jobOpen[id] ? state !== "planned" : state === "back") Backend.jobChanged(id, state === "halted" ? "running" : state);
            });
        }
        function onFailed(code, message, kind) {
            // No failure may put fake rows in the pane. A broken thumbnail,
            // a busy queue or a failed directory read leaves the listing as
            // it is, empty until a real one arrives, and reports only in
            // the notice.
            // A look at a folder from outside, for its drawing or for Home, is
            // no action of the reader: it stays plain and quiet.
            if (kind === "thumbnail" || kind === "stat" || kind === "mediaInfo" || kind === "readText"
                || kind === Protocol.kinds.peekFolder || kind === Protocol.kinds.shapes || kind === Protocol.kinds.overview
                || kind === Protocol.kinds.search || kind === Protocol.kinds.listArchive || kind === Protocol.kinds.lookInto || kind === Protocol.kinds.alike || kind.startsWith("git")
                || kind === Protocol.kinds.watchDir
                || kind === Protocol.kinds.unwatchDir) return;
            console.warn("ryofiles request failed:", kind, code, message);
            window._opens("");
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
            const at = window.historyIndex, failed = window._unlisted;
            if (kind === Protocol.kinds.listDir && failed) {
                window._unlisted = null;
                if (failed.late) return;
                if (failed.gone && failed.path !== "/" && failed.path === window.history[at] && (failed.path === window.currentPath || failed.path === window._above)) return window._stepUp(failed.path);
            }
            // the folder never opened, so Back and Forward must not hold it
            if (kind === Protocol.kinds.listDir) window.unread = window.history[at] === window.currentPath;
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
        // New files under the hand would end a drag, so they wait for it.
        // What a recipe has half done is not shown, the folder is read when it is through.
        onTriggered: window.handBusy || dropMenu.visible || recipeRunner.running
            || window.job && window.planView.state === "running" && Job.kindOf(window.planView) !== "make" ? restart() : window.applyLiveRefresh()
    }

    Timer {
        interval: 1000
        repeat: true
        running: true
        onTriggered: {
            window.nowMs = Date.now();
            window.setTasks(Progress.prune(window.tasks, window.nowMs, 1000));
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
            title: window.placeTitle(raw.path),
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
            searchFilters: Object.assign({}, raw.searchFilters),
            searchPlace: raw.searchPlace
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
        window.workspaceId = Kept.find(saved.workspace) ? saved.workspace : 0;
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
        window._landTabs();
        sessionSaveTimer.stop();
        window._savingSession = true;
        window._syncActiveTab();
        window._savingSession = false;
        sessionSaveTimer.stop();
        sessionFile.keep(Session.serialize({
            activeTabId: window.activeTabId,
            tabs: window.tabs,
            workspace: window.workspaceId
        }, window.homePath));
    }

    Store { id: sessionFile; path: window.sessionPath }
    function _settle() {
        window.saveSession();
        for (const kept of [sessionFile, Config, Kept]) kept.settle();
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
            window._settle();
        }
    }

    Component.onCompleted: {
        const restored = window.restoreSession(sessionFile.text());
        Backend.startPath(path => { if (!restored) window.openStartPath(path); });
        window.refreshDevices();
    }
    Component.onDestruction: {
        window._settle();
        Backend.cancelTileReads();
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
        Backend.cancelTileReads();
        Backend.resetThumbnails();
        Backend.changed(null);
        window.previewRefresh++;
        besidePane.load();
        if (window.searchActive) {
            window._behind = true;
            window.runSearch(window.searchText, window.searchFilters, true);
        } else window.refreshListing();
    }

    // Device state is polled while the window is active and refreshed on
    // focus, so mounts and unplugs appear without restarting the app.
    function refreshDevices() {
        if (window.devicesBusy) return;
        window.devicesBusy = true;
        Backend.devices(list => {
            window.devicesBusy = false;
            if (list && JSON.stringify(list) !== JSON.stringify(window.devices)) window.devices = list;
        }, () => {
            window.devicesBusy = false;
        });
    }

    function mountDevice(device) {
        if (!device || !device.device || window.devicesBusy) return;
        window.devicesBusy = true;
        Backend.mountDevice(device, result => {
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
            window.setNotice(window.tasks.some(task => task.paused) ? I18n.tr("Go on with paused work or stop it before unmounting")
                : I18n.tr("Wait for running work to finish before unmounting"), true);
            return;
        }
        window.devicesBusy = true;
        Backend.unmountDevice(device, result => {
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
            window.setNotice(window.tasks.some(task => task.paused) ? I18n.tr("Go on with paused work or stop it before ejecting")
                : I18n.tr("Wait for running work to finish before ejecting"), true);
            return;
        }
        window.ejectTarget = device;
        ejectConfirm.open();
    }

    function ejectDevice(device) {
        if (!device || !device.device || window.devicesBusy) return;
        window.devicesBusy = true;
        Backend.ejectDevice(device, result => {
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
    readonly property var filteredFiles: window.showsResults
        ? window.searchResults
        : window.folderFiles
    // it outlives a search, so the way back finds the order it had (nameOrder)
    readonly property var folderFiles: FileSearch.matches(window.files, "", window.showHidden)
    // The details list by name shows this very array, which was worked out in the
    // tick of the reply, so the frame that lands the folder sorts nothing.
    readonly property var detailsOrder: window.daysView || window.showsResults || Config.sortKey !== "name"
        ? null : Details.nameOrder(window.folderFiles, window.files, window.showHidden, window.sortAscending)
    onFilteredFilesChanged: {
        // hardly ever a chosen file or a live drag: the lists have nothing to prune
        if (window.selectedPaths.length === 0
            && !(fileDrag.active && fileDrag.origin === window.currentPath)) return;
        const kept = Selection.visibleOnly(window.selectedPaths, window.filteredFiles.map(entry => entry.path));
        // what is dragged must still be there
        if (fileDrag.active && fileDrag.origin === window.currentPath && Selection.visibleOnly(fileDrag.paths, kept).length !== fileDrag.paths.length) fileDrag.cancel();
        if (kept.length !== window.selectedPaths.length) {
            window.selectedPaths = kept;
            if (kept.indexOf(window.selectionAnchor) < 0) window.selectionAnchor = "";
        }
    }

    // What changed lately comes newest first, unless another order was chosen.
    readonly property string recentDate: window.showsResults && !window.searchText
        ? window.searchFilters.date || "" : ""
    // a job that is drawn has its own order, so every view and key agrees on it
    readonly property var shownFiles: window.job ? window.job.order : window._orderedFiles
    readonly property var _orderedFiles: window.daysView ? fileDetails.ordered : !window.detailsView && Config.sortKey === "name"
            && window.recentDate && window.recentDate !== "any" ? window.filteredFiles
        : window.detailsView || Config.sortKey !== "name" ? fileDetails.ordered
        : window.showsResults ? Details.sort(window.filteredFiles, "name", window.sortAscending, null)
        : Details.nameOrder(window.folderFiles, window.files, window.showHidden, window.sortAscending)

    implicitWidth: 820
    implicitHeight: 560
    lithicDesign: Lithic.design

    Rectangle { anchors.fill: parent; color: Tone.side }
    HoverHandler {
        onHoveredChanged: Near.inside = hovered
        onPointChanged: if (hovered) Near.at = point.scenePosition
    }

    // A press outside the menu dismisses it; the event is passed on so
    // controls still receive it.
    MouseArea {
        id: outsideClickArea
        objectName: "outsideClick"
        anchors.fill: parent
        z: 1000
        // This overlay only observes presses. Let the control below own the cursor.
        cursorShape: undefined
        propagateComposedEvents: true

        // A folder that refreshes can move the files between two clicks. The
        // second one of a double click still means the file of the first.
        property var press: null
        property var picked: null
        // One click opened a folder here, so the second of a double click has
        // nothing left to do. It would open whatever lies there now.
        property var spent: null
        function spend() { spent = press; }
        function again(first, now) {
            return !!first && first.plain && now.plain && now.at - first.at < Qt.styleHints.mouseDoubleClickInterval
                && Math.abs(now.x - first.x) + Math.abs(now.y - first.y) < 10;
        }
        onClicked: mouse => mouse.accepted = true
        onDoubleClicked: mouse => mouse.accepted = true
        onPressed: mouse => {
            Clock.held();
            const now = { x: mouse.x, y: mouse.y, at: Date.now(), plain: mouse.button === Qt.LeftButton && mouse.modifiers === Qt.NoModifier };
            const first = picked;
            press = now;
            picked = null;
            const done = spent;
            spent = null;
            if (again(done, now)) return;
            if (again(first, now) && window.isSelectedPath(first.path)) {
                window.activateEntry(first.path);
                return;
            }
            // A press on the menu must reach its items, so only dismiss when
            // the press is outside the menu's bounds.
            const insideMenu = fileMenu.containsPress(outsideClickArea, mouse.x, mouse.y);
            if (!insideMenu) {
                fileMenu.visible = false;
                // OB-030: a press outside a text field ends its edit. The
                // pane takes focus so a blank click does not leave a caret
                // behind in the toolbar or the sidebar.
                const fields = [findBar.searchField];
                for (const field of fields) {
                    const on = answer.mapFromItem(outsideClickArea, mouse.x, mouse.y);
                    if (window.asking && answer.contains(on)) break;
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

    // ── THE FRAME ───────────────────────────────────────────────────────
    Item {
        id: frame
        anchors.fill: parent
        anchors.margins: window.windowPadding

        Sidebar {
            id: placesSidebar
            anchors.left: parent.left
            anchors.top: parent.top
            anchors.bottom: parent.bottom
            width: window.railWidth + (FrameMetrics.sideWidth - window.railWidth) * fold
            z: over ? 5 : 0
            open: window.sideOpen
            fold: sideAt.value / 1000
            over: window.isCompact
            stage: window
            transfer: fileDrag
            currentPath: window.currentPath
            recent: window.recentDate
            devices: window.devices
            onToggled: window.toggleSide()
            onNavigate: path => { window.sideOver = false; window.navigate(path); }
            onNewTabRequested: path => { window.sideOver = false; window.newTab(path); }
            onRecentRequested: date => { window.sideOver = false; window.showRecent(date); }
            onContextMenuOpened: window.closeOtherMenus()
            onMountRequested: device => window.mountDevice(device)
            onMountPromptRequested: device => window.requestMountDevice(device)
            onUnmountRequested: device => window.unmountDevice(device)
            onEjectRequested: device => window.requestEjectDevice(device)
        }

        Glide { id: sideAt; frame: window.width; target: window.sideOpen ? 1000 : 0 }
        // a press beside a side bar that lies over the files puts it away
        MouseArea {
            anchors.fill: parent
            anchors.margins: -window.windowPadding
            z: 4.9
            enabled: window.sideOver
            visible: enabled
            acceptedButtons: Qt.AllButtons
            hoverEnabled: true
            onPressed: window.sideOver = false
            onWheel: event => event.accepted = true
        }

        Spine {
            id: spine
            anchors.left: parent.left
            anchors.leftMargin: frame.sideRoom + window.gap
            anchors.top: parent.top
            anchors.bottom: parent.bottom
            width: window.spineWidth
            stage: window
            transfer: fileDrag
            up: window.folderUp
            tabs: window.tabs
            activeTabId: window.activeTabId
            counts: window.folderCounts
            onClimbed: path => window.climbTo(path)
            onOpened: path => window.newTab(path)
            onTabSelected: id => window.selectTab(id)
            onTabClosed: id => window.closeTab(id)
            onTabMoved: (id, toIndex) => window.moveTab(id, toIndex)
        }

        // Where the open folder lies when nothing moves. Everything that opens
        // or closes beside it changes this, and the sheet travels there.
        readonly property real start: beside(window.sideOpen && !window.isCompact ? FrameMetrics.sideWidth : window.railWidth)
        // and where it is by now, for what goes along with the side bar
        readonly property real sideRoom: window.isCompact ? window.railWidth : placesSidebar.width
        readonly property real begins: beside(sideRoom)
        function beside(side) { return side + window.gap + window.spineWidth + window.gap; }
        readonly property real panelRoom: window.panelShown && !window.drawerOver ? window.drawerWidth + window.gap : 0
        readonly property rect place: Qt.rect(I18n.rtl ? panelRoom : start, 0, Math.max(60, width - start - panelRoom), height)

        FocusScope {
            id: fileListPane
            objectName: "fileListPane"
            anchors.fill: parent
            focus: true
            onActiveFocusChanged: if (activeFocus) window.besideLeads = false

            // Ctrl changes a live in-window drag to a copy. File shortcuts
            // are window-level so they keep working after a menu or dialog
            // closes and focus is no longer on the pane.
            Keys.onReleased: event => {
                if (fileDrag.active && event.key === Qt.Key_Control) fileDrag.copy = false;
            }
            Keys.onPressed: event => {
                if (fileDrag.active && event.key === Qt.Key_Control) fileDrag.copy = true;
            }

            // Tab stops at the files. It marks the first one, so the reader
            // sees where the arrow keys start.
            Item {
                activeFocusOnTab: !fileListPane.activeFocus && !window.overview && window.shownFiles.length > 0
                onActiveFocusChanged: {
                    if (!activeFocus) return;
                    fileListPane.forceActiveFocus();
                    if (!window.selectedPaths.length) window.moveCursor("home", false);
                }
            }

            // under the files: a right click on the bare sheet has the folder's
            // menu, and files from outside can land there
            Item {
                x: frame.place.x
                y: window.lid
                width: frame.place.width
                height: frame.place.height - y
                visible: !window.overview
                MouseArea {
                    anchors.fill: parent
                    acceptedButtons: Qt.RightButton
                    onClicked: mouse => window.showContextMenu("", this, mouse.x, mouse.y)
                }
                // the sheet lies over it, so what it says is drawn above that
                FileDropArea {
                    id: sheetDrop
                    anchors.fill: parent
                    transfer: fileDrag
                    folder: window.usingBackend ? window.currentPath : ""
                    bare: true
                }
            }

            Home {
                id: home
                // It keeps its place while a sheet grows out of it. Nothing stands
                // beside it, so it has one width and is not built anew on the way back.
                Binding { target: home; when: window.overview && !stage.fromHome; restoreMode: Binding.RestoreNone; property: "x"; value: I18n.rtl ? 0 : frame.begins }
                Binding { target: home; when: window.overview && !stage.fromHome; restoreMode: Binding.RestoreNone; property: "width"; value: Math.max(60, frame.width - frame.begins) }
                height: frame.place.height
                corner: window.cornerWidth
                root: window.homePath
                entries: window.overview ? window.files : []
                transfer: fileDrag
                live: window.overview
                visible: window.overview || stage.leavingHome
                enabled: window.overview
                carried: window.clipboard && window.clipboard.mode === "cut" ? window.clipboard.paths : []
                barX: findBar.x - x
                barWidth: findBar.width
                depth: findBar.line + FrameMetrics.bayRoom
                onOpened: path => { outsideClickArea.spend(); window.navigate(path); }
                onShown: path => { outsideClickArea.spend(); window.showFile(path); }
                chosen: fileMenu.visible ? fileMenu.filePath : ""
                onMenuWanted: (path, from, x, y) => { if (window.findEntry(path)) window.showContextMenu(path, from, x, y); }
                onMapped: path => window.openSpace(path)
                onSearchOpened: id => window.openKept(id)
                onSearchRenamed: (id, name) => Kept.change(id, { name: name })
                onSearchForgotten: id => window.forgetKept(id)
            }

            Stage {
                id: stage
                home: home
                objectName: "stage"
                anchors.fill: parent
                transfer: fileDrag
                place: frame.place
                windowWidth: window.width
                overview: window.overview
                entries: window.detailsView || window.overview ? [] : window.shownFiles
                drawn: window.job
                marked: window.highlighted
                cut: window.fadedPaths
                signs: besidePane.verdict ? besidePane.verdict.there : repository.marks
                layout: Math.max(Config.daysLayout, Config.currentLayout)
                places: window.showsResults
                facts: fileDetails
                newFacts: fileDetails.newFacts
                footRoom: window.footRoom
                title: !window.showsResults ? window.folderTitle
                    : window.keptNow ? window.keptNow.name
                    : window.searchText.trim() !== "" ? "\u201c" + window.searchText.trim() + "\u201d"
                    : window.recentDate === "7d" ? I18n.tr("Recent") : window.recentDate === "today" ? I18n.tr("Today") : I18n.tr("Results")
                count: window.statusText
                closable: window.tabs.length > 1 || window.showsResults || window.currentPath !== window.homePath
                closeLabel: window.showsResults ? I18n.tr("Quit searching") : I18n.tr("Close tab")
                emptyIsError: window.noticeIsError && (window.unread || window.showsResults)
                // An empty pane says why. A failed read shows the error in the
                // pane itself, and a folder that really is empty says so.
                emptyText: !(window.showsResults ? window.shownFiles.length === 0 : window.files.length === 0)
                        || !(window.usingBackend || window.notice !== "") ? ""
                    : window.noticeIsError && window.notice !== "" && (window.unread || window.showsResults) ? window.notice
                    : window.showsResults ? (window.searchPending ? I18n.tr("Searching...") : I18n.tr("No matches"))
                    : window.atTrash ? I18n.tr("The Trash is empty")
                    : I18n.tr("Nothing in here yet. Drop files on this sheet, or right click for a new folder.")
                barX: findBar.x
                barWidth: findBar.width
                depth: findBar.height + FrameMetrics.bayRoom
                onOpened: path => window.activateEntry(path)
                onPicked: (path, modifiers) => window.pressFile(path, modifiers)
                onContextRequested: (path, source, x, y) => window.showContextMenu(path, source, x, y)
                onClosed: window.showsResults ? window.clearSearch()
                    : window.tabs.length > 1 ? window.closeTab(window.activeTabId) : window.navigate(window.homePath)
            }

            // over the files: the table, the box you draw, and the wheel
            Item {
                id: listingPane
                x: frame.place.x
                y: window.lid
                width: frame.place.width
                height: frame.place.height - y
                visible: !window.overview
                property real sizeWheelRemainder: 0

                // files from another app that hang over the open folder
                CutRect {
                    objectName: "sheetDrop"
                    anchors.fill: parent
                    anchors.margins: 4
                    visible: opacity > 0
                    opacity: sheetDrop.containsDrag ? 1 : 0
                    Behavior on opacity { NumberAnimation { duration: Tone.quick } }
                    cut: Tone.cardCut
                    fill: Tone.hoverWash
                    strokeColor: Tone.accent
                    strokeWidth: 2
                }
                // A file held near an edge moves the sheet under it.
                Timer {
                    readonly property real at: fileDrag.y - listingPane.y
                    readonly property real edge: 56
                    readonly property real step: Math.max(0, at - (listingPane.height - window.footRoom) + edge) - Math.max(0, edge - at)
                    interval: 16
                    repeat: true
                    running: fileDrag.owner !== null && !window.detailsView && !window.overview && step !== 0
                        && fileDrag.x > listingPane.x && fileDrag.x < listingPane.x + listingPane.width && at > 0
                    onTriggered: {
                        const board = stage.board;
                        board.contentY = Math.max(0, Math.min(Math.max(0, board.contentHeight - board.height), board.contentY + Math.min(22, Math.max(-22, step / 3))));
                    }
                }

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

                Item {
                    id: scrollRail
                    visible: window.detailsView && fileDetails.rows.contentHeight > fileDetails.rows.height
                    width: visible ? 16 : 0
                    x: parent.width - width - 2
                    y: fileDetails.rows.y
                    height: parent.height - y - window.footRoom
                    z: 1
                }

                DetailsView {
                    id: fileDetails
                    transfer: fileDrag
                    scrollTrack: scrollRail
                    footRoom: window.footRoom
                    x: 8
                    width: parent.width - 2 * x - scrollRail.width
                    height: parent.height
                    visible: window.detailsView
                    opacity: stage.head
                    entries: window.detailsView && window.detailsOrder !== null ? window.detailsOrder
                        : window.detailsView || window.daysView || Config.currentLayout === Config.listLayout || Config.sortKey !== "name" ? window.filteredFiles : []
                    named: window.detailsView && window.detailsOrder !== null
                    // a list shows the facts of its files
                    factsWanted: !window.overview && Config.currentLayout === Config.listLayout
                    factsFrom: stage.board.firstIndex
                    factsCount: Math.max(0, stage.board.lastIndex - stage.board.firstIndex + 1)
                    order: window.daysView ? "modified" : Config.sortKey
                    highlighted: window.highlighted
                    cutPaths: window.fadedPaths
                    signs: window.showsResults ? ({}) : besidePane.verdict ? besidePane.verdict.there : repository.marks
                    ascending: !window.daysView && window.sortAscending
                    onReverseOrder: Config.setSortAscending(!window.sortAscending)
                    onPicked: (path, modifiers) => window.pressFile(path, modifiers)
                    onOpened: path => window.activateEntry(path)
                    onClearSelection: window.clearSelection()
                    onContextRequested: (path, source, x, y) => window.showContextMenu(path, source, x, y)
                    onUnavailable: message => window.setNotice(message, true)
                }

                SelectionBox {
                    id: selectionBox
                    objectName: "selectionBox"
                    // the scroll bar has the margin at the end to itself
                    readonly property real rail: view.contentHeight > view.height + 1 ? 18 : 0
                    x: I18n.rtl ? rail : 0
                    width: parent.width - rail
                    y: window.detailsView ? fileDetails.rows.y : 0
                    height: parent.height - y
                    view: window.detailsView ? fileDetails.rows : stage.board
                    entries: window.shownFiles
                    selectedPaths: window.selectedPaths
                    onFinished: paths => {
                        window.dropNotice();
                        window.selectedPaths = paths;
                        window.selectionAnchor = paths.length ? paths[0] : "";
                    }
                }
                // Nothing found here: further up, or on the whole disk, for this search
                // alone. It stands under the words that say so.
                PaneButton {
                    objectName: "lookFurther"
                    readonly property bool inHome: window.askedIn.startsWith(window.homePath + "/")
                    anchors.horizontalCenter: parent.horizontalCenter
                    y: 190
                    visible: window.showsResults && window.shownFiles.length === 0 && !window.searchPending && !window.noticeIsError && window.shownScope === "here" && !window.asked.root
                    text: inHome ? I18n.tr("Look in all of Home") : I18n.tr("Look everywhere")
                    onClicked: {
                        window.searchPlace = { scope: inHome ? "here" : "everywhere", root: inHome ? window.homePath : window.askedIn };
                        window.commitSearch();
                        fileListPane.forceActiveFocus();
                    }
                }
            }
        }

        // ── the way to it, beside the sheet's tab ──
        PathStrip {
            id: pathStrip
            readonly property real from: frame.begins + FrameMetrics.tabWidth(window.width) + window.lid + 2
            readonly property real to: keepResults.edge - (keepResults.visible ? keepResults.width + 8 : 0)
            x: I18n.rtl ? frame.width - to : from
            width: Math.max(0, to - from)
            height: window.lid
            // too little room for the way leaves it out, instead of "... > ..."; the folder's name
            // may be cut before that, it stands whole on the tab beside it
            property real roomy: width >= 100 ? 1 : 0
            Behavior on roomy { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutCubic } }
            visible: opacity > 0
            enabled: !window.overview && roomy === 1
            opacity: stage.beside * roomy
            transfer: fileDrag
            stage: window
            steps: window.pathSteps
            current: window.foldersAbove.length
            onClimbed: path => { outsideClickArea.spend(); window.climbTo(path); }
            onOpened: path => window.newTab(path)
            onEdited: findBar.editPath()
        }

        // ── to keep what was found, in the strip of the sheet's lid ──
        KeepButton {
            id: keepResults
            objectName: "keepResults"
            readonly property real edge: frame.width - tools.width - 14 - window.cornerWidth
            property real shown: window.showsResults && window.searchSaid ? 1 : 0
            Behavior on shown { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
            x: I18n.rtl ? tools.width + 14 + window.cornerWidth : edge - width
            y: Math.round((window.lid - height) / 2)
            tall: 30
            opacity: shown * stage.beside
            visible: opacity > 0
            enabled: shown === 1
            kept: window.keptNow !== null
            onClicked: window.keepSearch()
        }

        // ── how the folder is shown ──
        Row {
            id: tools
            objectName: "viewTools"
            readonly property bool short: (window.overview ? home.foot.width : frame.width - frame.start - window.cornerWidth) < 640
            readonly property bool atHome: window.overview
            // beside the tab of a small window there is no room for the views: they are in the menu
            readonly property bool slim: !atHome && room < 240
            readonly property real room: frame.width - frame.begins - FrameMetrics.tabWidth(window.width) - window.cornerWidth - (branchChip.visible ? branchChip.width : 0)
            // the way to the folder needs its place before a word on a button does
            readonly property bool terse: short || !atHome && room < 550
            x: atHome ? home.x + home.foot.x + (I18n.rtl ? 8 : home.foot.width - width - 8)
                : I18n.rtl ? 5 + window.cornerWidth : parent.width - width - 5 - window.cornerWidth
            y: atHome ? home.foot.y + 8 : 5
            opacity: atHome ? Math.max(0, Math.min(1, home.risen * 2 - 1)) : stage.beside
            visible: opacity > 0
            spacing: 2
            // First, so the others keep their place when Trash opens.
            BarButton {
                id: emptyTrashButton
                glyph: "delete_forever"
                accessibleName: I18n.tr("Empty Trash")
                visible: window.atTrash
                onClicked: window.startOperation("emptyTrash", "")
            }
            BarButton {
                objectName: "letGoDisk"
                visible: window.openDisk !== null
                glyph: "eject"
                accessibleName: window.openDisk && window.openDisk.removable ? I18n.tr("Eject") : I18n.tr("Unmount")
                // the disk that is open can become another one under a press
                property string aim: ""
                onPressed: aim = Side.driveRow(window.openDisk)
                onClicked: if (!window.openDisk || Side.driveRow(window.openDisk) !== aim) return; else window.openDisk.removable ? window.requestEjectDevice(window.openDisk) : window.unmountDevice(window.openDisk)
            }
            BranchChip {
                id: branchChip
                repo: repository
                short: tools.short
                open: window.drawer === "changes"
                onClicked: open ? window.closeDrawer() : window.openChanges("")
                onBranchesWanted: window.openBranches()
            }
            ViewSwitch {
                id: viewSwitch
                visible: !tools.slim
                short: tools.short
                value: window.overview ? "overview" : Config.currentLayout
                choices: (window.currentPath === window.homePath && !window.showsResults
                    ? [{ value: "overview", label: I18n.tr("Overview"), glyph: "dashboard", name: "layout-overview" }] : []).concat([
                        { value: Config.tilesLayout, label: I18n.tr("Tiles"), glyph: "grid_view", name: "layout-grid" },
                        { value: Config.listLayout, label: I18n.tr("List"), glyph: "view_list", name: "layout-list" },
                        { value: Config.daysLayout, label: I18n.tr("By day"), glyph: "calendar_month", name: "layout-days" }
                    ])
                onChosen: value => window.chooseView(value)
            }
            BarButton {
                objectName: "besideButton"
                visible: !window.atTrash
                kind: window.drawer === "beside" ? "tonal" : "quiet"
                focusPolicy: Qt.TabFocus
                accessibleName: window.drawer === "beside" ? I18n.tr("Close the second folder") : I18n.tr("A second folder beside this one")
                onClicked: window.toggleBeside()
                Sign { anchors.centerIn: parent; name: "beside"; size: 18; ink: parent.ink }
            }
            BarButton {
                id: askButton
                objectName: "askButton"
                glyph: "chat_bubble"
                // the word stands there while there is room, as the names of the views do
                part: tools.terse ? "iconButton" : "button"
                text: tools.terse ? "" : I18n.tr("Ask")
                width: tools.terse ? 32 : implicitWidth
                accessibleName: I18n.tr("Ask")
                focusPolicy: Qt.TabFocus
                onClicked: window.ask()
            }
            BarButton {
                id: menuButton
                objectName: "menuButton"
                glyph: "sort"
                accessibleName: I18n.tr("Sort and view")
                focusPolicy: Qt.TabFocus
                onClicked: viewMenu.visible ? viewMenu.close() : viewMenu.open()
                ViewMenu {
                    id: viewMenu
                    parent: menuButton
                    sortAscending: window.sortAscending
                    showHidden: window.showHidden
                    showPreview: window.previewPaneVisible
                    canPreview: !window.isCompact && !window.overview
                    canUndo: window.canUndo
                    canRedo: window.canRedo
                    undoLabel: window.undoLabel
                    redoLabel: window.redoLabel
                    onChosen: columns => window.chooseView(columns)
                    onChooseColumns: fileDetails.chooseColumns()
                    // the biggest and the newest are what those two are for
                    onSortBy: key => {
                        Config.layout.sortKey = key;
                        Config.setSortAscending(key !== "size" && key !== "modified");
                    }
                    onSortOrder: ascending => Config.setSortAscending(ascending)
                    onToggleHidden: window.toggleHiddenFiles()
                    onTogglePreview: window.togglePreviewPane()
                    sideOpen: window.sideOpen
                    onToggleSide: window.toggleSide()
                    onRefresh: window.refreshFolder()
                    onUndo: window.undo()
                    onRedo: window.redo()
                    onVisibleChanged: if (visible) window.warmSettings()
                    onShowShortcuts: window.openSettings(3)
                    onShowSettings: window.openSettings(0)
                    onShowAbout: aboutDialog.open()
                    onNewTab: window.newTab()
                    onSearch: window.openSearchBar()
                }
            }
        }

        // ── the window's own X, on every page; a drawer over Home covers it with its own ──
        BarButton {
            id: closeWindow
            objectName: "closeWindow"
            x: I18n.rtl ? 5 : parent.width - width - 5
            y: 5
            z: 4.2
            visible: !window.titled
            glyph: "close"
            accessibleName: I18n.tr("Close window")
            focusPolicy: Qt.TabFocus
            // the same as when the desktop closes it: unsaved words are asked about first
            onClicked: window.appWindow.close()
        }

        // the bar stands under the middle of the sheet and goes with it
        Glide {
            id: middle
            frame: window.width
            readonly property real centre: frame.place.x + frame.place.width / 2
            // at Home it lies clear of the corner of its tile, but not of its own sheet
            readonly property real clear: 46 + findBar.implicitWidth / 2
            target: !window.overview || !home.wide || window.asking ? centre
                : I18n.rtl ? Math.min(centre, home.x + home.foot.x + home.foot.width - clear) : Math.max(centre, home.x + home.foot.x + clear)
        }
        Glide { id: panelAt; frame: window.width; target: window.panelShown ? 1000 : 0 }
        Glide {
            id: panelSize
            frame: window.width
            held: panelAt.value < 5 || grip.held
            // it goes out as wide as it was
            Binding on target { when: window.panelShown; restoreMode: Binding.RestoreNone; value: window.drawerExpanded ? frame.width - frame.start : window.drawerWidth }
        }

        Item {
            id: side
            objectName: "sidePane"
            z: window.drawerOver || window.drawerExpanded ? 4.5 : 0
            visible: panelAt.value > 5
            readonly property real away: (width + window.windowPadding + 12) * (1 - panelAt.value / 1000)
            x: I18n.rtl ? -away : parent.width - width + away
            y: window.overview ? 0 : window.lid
            width: panelSize.value
            height: parent.height - y

            CutRect {
                anchors.fill: parent
                part: "pane"
                fill: Tone.pane
                strokeWidth: 1.1
                strokeColor: side.z > 0 ? Lithic.mix(Tone.pane, Lithic.fg, 0.13) : Tone.paneStroke
                shadow: side.z > 0 ? "dialog" : ""
                MouseArea { anchors.fill: parent; acceptedButtons: Qt.AllButtons; onWheel: event => event.accepted = true }
                RimLight {}
            }

            PreviewPane {
                id: previewPane
                objectName: "previewPane"
                anchors.fill: parent
                opacity: textPane.shown || archivePane.shown || changesPane.shown || shelfPane.shown || besidePane.shown || renamePane.shown || spacePane.shown || (window.recipePane && window.recipePane.shown) ? 0 : 1
                visible: opacity > 0
                Behavior on opacity { NumberAnimation { duration: Tone.quick } }
                wide: window.drawer === "read"
                order: {
                    const at = wide ? window.shownFiles.findIndex(file => file.path === window.selectedPath) : -1;
                    return at < 0 ? "" : I18n.tr("%1 of %2").arg(at + 1).arg(window.shownFiles.length);
                }
                wideSize: Math.max(1024, Math.min(Backend.viewMost, Math.ceil(window.drawerWidth * Backend.pixelRatio / 512) * 512))
                // it keeps what it showed while it slides away, and a hidden one
                // decodes and reads nothing
                refreshTick: window.previewRefresh
                atTrash: window.atTrash
                canCreate: window.canCreate
                onActed: kind => {
                    if (kind === "open") window.activateEntry(window.selectedPath, true);
                    else window.startOperation(kind, window.selectedPath);
                }
                onLooked: wide ? window.lookLarge(window.selectedPath) : window.lookAt(window.selectedPath)
                onCloseWanted: window.closeDrawer()
                onPointed: path => { const entry = window.shownFiles.find(file => file.path === path); if (entry) window.selectShown(entry); }
                onEntered: path => window.activateEntry(path)
            }

            TextPane {
                id: textPane
                // laid out at the width it is going to have, so no line folds on the way
                width: window.drawer !== "" ? (window.drawerExpanded ? frame.width - frame.start : window.drawerWidth) : side.width
                x: I18n.rtl ? 0 : side.width - width
                height: parent.height
                readonly property bool shown: window.drawer === "read" && entry !== null
                opacity: shown ? 1 : 0
                visible: opacity > 0
                enabled: shown
                Behavior on opacity { NumberAnimation { duration: Tone.quick } }
                onVisibleChanged: if (!visible && window.drawer !== "read") clear()
                expanded: window.drawerExpanded
                refreshTick: window.previewRefresh
                onExited: fileListPane.forceActiveFocus()
                onCloseWanted: window.closeDrawer()
                onExpandWanted: window.drawerExpanded = !window.drawerExpanded
                onOpened: path => within ? window.openInApp(path) : window.activateEntry(path, true)
                onBackWanted: clear()
                onExtractWanted: { const at = within; clear(); window.extract(at.path, at.name); }
                // what is no text belongs to another app, when it was to be opened
                onRefused: path => {
                    const wanted = window._reading === path, inside = within !== null;
                    window._refused = path;
                    window._reading = "";
                    clear();
                    if (wanted) window.closeDrawer();
                    if (wanted || inside) window.openInApp(path);
                }
            }

            ArchivePane {
                id: archivePane
                width: textPane.width
                x: textPane.x
                height: parent.height
                shown: window.drawer === "read" && window.selectedEntry !== null && window.selectedEntry.kind === "archive" && !window.atTrash && !(textPane.within && textPane.shown)
                Binding { target: archivePane; when: archivePane.shown; restoreMode: Binding.RestoreNone; property: "entry"; value: window.selectedEntry }
                opacity: shown ? 1 : 0
                visible: opacity > 0
                enabled: shown
                Behavior on opacity { NumberAnimation { duration: Tone.quick } }
                expanded: window.drawerExpanded
                refreshTick: window.previewRefresh
                onCloseWanted: window.closeDrawer()
                onExpandWanted: window.drawerExpanded = !window.drawerExpanded
                onOpened: path => window.activateEntry(path, true)
                onExited: fileListPane.forceActiveFocus()
                onExtractWanted: (path, only) => window.extract(path, only)
                onLookWanted: file => window.lookIntoArchive(path, file)
            }

            ChangesPane {
                id: changesPane
                repo: repository
                width: textPane.width
                x: textPane.x
                height: parent.height
                shown: window.drawer === "changes"
                opacity: shown ? 1 : 0
                visible: opacity > 0
                enabled: shown
                Behavior on opacity { NumberAnimation { duration: Tone.quick } }
                expanded: window.drawerExpanded
                follows: {
                    const entry = window.selectedPaths.length === 1 && !window.showsResults ? window.selectedEntry : null;
                    return !entry || !repository.here ? "" : repository.inside === "" ? entry.name : repository.inside + "/" + entry.name;
                }
                onCloseWanted: window.closeDrawer()
                onExpandWanted: window.drawerExpanded = !window.drawerExpanded
                onOpened: path => window.lookInside(path)
                onExited: fileListPane.forceActiveFocus()
                onCommitted: (root, commit, words, count) => {
                    window.record({ kind: "commit", items: [{ from: root, to: commit, fields: { text: words } }] });
                    window.setNotice(count === 1 ? I18n.tr("Committed 1 file") : I18n.tr("Committed %1 files").arg(count), false);
                }
                onSwitched: (root, from, to) => {
                    if (from) window.record({ kind: "branch", items: [{ from: root, to: to, fields: { name: from } }] });
                    window.setNotice(I18n.tr("Now on %1").arg(to), false);
                }
            }

            ShelfPane {
                id: shelfPane
                shelf: shelf
                transfer: fileDrag
                width: textPane.width
                x: textPane.x
                height: parent.height
                shown: window.drawer === "shelf"
                opacity: shown ? 1 : 0
                visible: opacity > 0
                enabled: shown
                Behavior on opacity { NumberAnimation { duration: Tone.quick } }
                canPut: window.usingBackend && !window.atTrash
                onCloseWanted: window.closeDrawer()
                onExited: fileListPane.forceActiveFocus()
                onPointed: path => window.showFile(path)
                onKept: paths => window.shelve(paths)
                onPutHere: (command, paths) => window.putInto(command, paths, window.currentPath)
            }

            BesidePane {
                id: besidePane
                transfer: fileDrag
                width: textPane.width
                x: textPane.x
                height: parent.height
                shown: window.drawer === "beside"
                opacity: shown ? 1 : 0
                visible: opacity > 0
                enabled: shown
                Behavior on opacity { NumberAnimation { duration: Tone.quick } }
                leads: window.besideLeads
                onActiveFocusChanged: if (activeFocus) window.besideLeads = true
                showHidden: window.showHidden
                cut: window.cutPaths
                windowWidth: window.width
                roots: window.roots
                other: window.currentPath
                others: window.showsResults || window.atTrash ? [] : window.filteredFiles
                otherChosen: window.selectedPaths
                otherTakes: window.usingBackend && !window.atTrash
                onCloseWanted: window.closeDrawer()
                onSwapWanted: window.swapSides()
                onOpened: path => { if (!window.lookBeside(path)) window.openInApp(path); }
                onContextRequested: (path, source, x, y) => window.showContextMenu(path, source, x, y, true)
                onAcross: (command, paths, target) => {
                    window.clearSelection();
                    // chosen there, a second click would send them back
                    window.putInto(command, paths, target, () => window.arrival = null);
                }
                onMissingWanted: paths => {
                    window.selectedPaths = paths;
                    window.selectionAnchor = paths[0];
                    fileListPane.forceActiveFocus();
                }
                onUnavailable: message => window.setNotice(message, true)
            }

            RenamePane {
                id: renamePane
                width: textPane.width
                x: textPane.x
                height: parent.height
                shown: window.drawer === "names"
                opacity: shown ? 1 : 0
                visible: opacity > 0
                enabled: shown
                Behavior on opacity { NumberAnimation { duration: Tone.quick } }
                // it keeps what it showed while it slides away
                Binding { target: renamePane; when: renamePane.shown; restoreMode: Binding.RestoreNone; property: "files"; value: window.naming }
                takenIn: window.namesIn
                onCloseWanted: window.closeDrawer()
                onRenameWanted: (paths, names) => window.renameAll(paths, names)
            }

            Loader {
                id: recipeLoader
                width: textPane.width
                x: textPane.x
                height: parent.height
                // nothing of it costs anything while it is closed
                active: window.drawer === "recipe" || window._recipeHold
                sourceComponent: RecipePane {
                    shown: window.drawer === "recipe"
                    opacity: shown ? 1 : 0
                    visible: opacity > 0
                    enabled: shown
                    Behavior on opacity { NumberAnimation { duration: Tone.quick } }
                    files: window.recipeFiles
                    steps: window.recipeSteps
                    title: window.recipeName
                    kept: window.recipeKept
                    whole: window.recipeWhole
                    keptOnes: Kept.recipes
                    dropped: window.recipeDropped
                    fresh: window.recipeFresh
                    here: window.workPath
                    home: window.homePath
                    beside: Config.beside
                    pinned: Config.pinnedPlaces
                    expandable: !window.drawerOver
                    expanded: window.drawerExpanded
                    allowed: window.usingBackend && !window.atTrash
                    outdated: Backend.outdated
                    running: recipeRunner.running
                    runStep: recipeRunner.step
                    runDone: recipeRunner.done
                    runPart: recipeRunner.part
                    ended: recipeRunner.ended
                    onCloseWanted: window.closeDrawer()
                    onExpandWanted: window.drawerExpanded = !window.drawerExpanded
                    onNameWanted: name => window.recipeName = name
                    onAddWanted: kind => window.recipeAdd(kind)
                    onChangeWanted: (index, step) => window.recipeChange(index, step)
                    onRemoveWanted: index => window.recipeRemove(index)
                    onMoveWanted: (from, to) => window.recipeMove(from, to)
                    onStarterWanted: key => window.recipeStart(key)
                    onKeptWanted: id => window.openRecipe(Kept.find(id))
                    onNewWanted: window.recipeNew()
                    onRunWanted: window.runRecipe()
                    onStopWanted: recipeRunner.stop()
                    onKeepWanted: window.recipeKeep()
                }
            }

            SpacePane {
                id: spacePane
                width: textPane.width
                x: textPane.x
                height: parent.height
                shown: window.drawer === "space"
                opacity: shown ? 1 : 0
                visible: opacity > 0
                enabled: shown
                Behavior on opacity { NumberAnimation { duration: Tone.quick } }
                expanded: window.drawerExpanded
                roots: window.roots
                onCloseWanted: window.closeDrawer()
                onExpandWanted: window.drawerExpanded = !window.drawerExpanded
                onExited: fileListPane.forceActiveFocus()
                onOpened: path => { window.drawerExpanded = false; window.navigate(path); }
                onPointed: path => { window.drawerExpanded = false; window.showFile(path); }
                onTrashWanted: paths => {
                    window.operationKind = "trash";
                    window.pendingPaths = paths;
                    window.startTrash(paths);
                }
                // what was done or undone may have been in there
                Connections {
                    target: window
                    enabled: spacePane.shown
                    function onOperationHistoryChanged() { spacePane.refresh(); }
                }
            }

            // the edge towards the files can be taken along
            Item {
                id: grip
                objectName: "drawerGrip"
                readonly property bool held: pull.active
                visible: window.drawer !== "" && window.drawer !== "shelf" && !window.drawerOver && !window.drawerExpanded
                x: I18n.rtl ? parent.width - 3 : -window.gap
                width: window.gap + 3
                height: parent.height
                HoverHandler { id: gripHover; cursorShape: Qt.SplitHCursor }
                DragHandler {
                    id: pull
                    target: null
                    xAxis.enabled: true
                    yAxis.enabled: false
                    onCentroidChanged: {
                        if (!active) return;
                        const at = frame.mapFromItem(null, centroid.scenePosition).x, room = frame.width - frame.start;
                        Config.setDrawerShare((I18n.rtl ? at : frame.width - at) / room);
                    }
                }
                TapHandler { onDoubleTapped: Config.setDrawerShare(0.5) }
                Rectangle {
                    anchors.centerIn: parent
                    anchors.horizontalCenterOffset: I18n.rtl ? 2 : -2
                    width: 3
                    height: 34 + 14 * opacity
                    radius: 1.5
                    color: pull.active ? Tone.accent : Lithic.fg3
                    opacity: gripHover.hovered || pull.active ? 1 : 0
                    Behavior on opacity { NumberAnimation { duration: Tone.quick } }
                }
            }
        }

        Glide { id: lifted; target: window.asking ? 100 : 0 }
        Answer {
            id: answer
            z: 3
            open: window.asking
            bar: Qt.rect(0, 0, findBar.width, findBar.line)
            middle: frame.place.x + frame.place.width / 2
            floor: parent.height
            room: frame.place.width - 8
            line: window.searchText
            goes: findBar.goes
            asked: window.asked.chips
            filters: findBar.chips
            hits: window.asking ? window.searchResults : []
            active: window.searchActive
            pending: window.searchPending
            truncated: window.searchTruncated
            skipped: window.searchContentSkipped
            scope: window.shownScope
            onChosen: entry => window.openHit(entry)
            onNamed: words => {
                window.askedNames = window.askedNames.concat([words.toLowerCase()]);
                window.commitSearch();
            }
            onSuggested: line => {
                findBar.searchField.text = line;
                findBar.focusField(false);
            }
            onScopeRequested: scope => {
                if (scope === window.shownScope) return;
                if (window.searchPlace) window.searchPlace = { scope: scope, root: window.searchPlace.root };
                else Config.setSearchScope(scope);
                searchDebounce.stop();
                window.commitSearch();
                findBar.focusField(false);
            }
            onTuned: findBar.toggleFilterPopup()
            onAllWanted: window.showAll()
            onAskWanted: window.ask(window.searchText.trim())
            kept: window.asking ? window.keptShown : []
            offers: window.asking ? window.keptOffers : []
            marked: window.keptMeant
            workspace: window.workspaceId
            keptNow: window.keptNow !== null
            note: window.keepNote
            onKeepWanted: window.keepSearch()
            onKeptChosen: id => window.openKept(id)
            onKeptRenamed: (id, name) => Kept.change(id, { name: name })
            onKeptEdit: id => window.editKept(id)
            onKeptForget: id => window.forgetKept(id)
            onOffered: key => window.keepNew(key)
            onReleased: findBar.focusField(false)
        }

        FindBar {
            id: findBar
            y: parent.height - height - 10 * lifted.value / 100
            z: 4
            asking: window.asking
            tuner: answer.tuner
            x: Math.round(middle.value - width / 2)
            width: implicitWidth
            height: implicitHeight
            room: Math.max(220, frame.place.width - 84)
            transfer: fileDrag
            path: window.currentPath
            typing: !window.typedName ? "" : window.typedMiss ? I18n.tr("Nothing here begins with %1").arg(window.typedName) : window.typedName
            open: window.searchBarOpen
            query: window.searchText
            filters: window.searchFilters
            canBack: window.historyIndex > 0
            canForward: window.historyIndex < window.history.length - 1
            notice: selectionBox.dragging ? I18n.tr("%1 selected").arg(selectionBox.preview.size) : window.notice || (Backend.outdated ? Backend.outdatedText : "")
            noticeIsError: window.notice ? window.noticeIsError : Backend.outdated
            noticeUndo: window._takeBack !== null || (window.noticeUndo && window.canUndo)
            carried: window.atTrash ? null : window.clipboard
            canPaste: window.usingBackend
            tasks: Progress.shown(window.tasks, window.nowMs)
            nowMs: window.nowMs
            onBack: window.goBack()
            onForward: window.goForward()
            onEntered: {
                if (window.atTrash || goes) return;
                window.searchBarOpen = true;
                window.asking = true;
            }
            onWentTo: text => {
                window.goTyped(text);
                window.searchBarOpen = false;
                window.asking = false;
                fileListPane.forceActiveFocus();
            }
            onQueryEdited: text => {
                window.searchText = text;
                if (!text) window.askedNames = [];
                if (searchField.activeFocus && !window.atTrash) window.searchBarOpen = window.asking = true;
                window._pickFirst = window._openFirst = false;
                if (String(text).trim() === "" && window.searchActive) {
                    // the words went, so their answers go in the same frame: no rows
                    // of a search nobody asked for are kept half a second longer
                    searchDebounce.stop();
                    window.commitSearch();
                } else {
                    searchDebounce.restart();
                }
            }
            keepable: answer.keepable
            onKeepFocusWanted: answer.focusKeep()
            onSubmitted: window.showAll()
            onLowered: if (!answer.enterKept()) window.showAll()
            onFirstWanted: {
                if (window.keptMeant >= 0) return window.openKept(window.keptMeant);
                if (searchDebounce.running || !window.searchActive) {
                    searchDebounce.stop();
                    window.commitSearch();
                }
                if (window.searchPending && !window.searchResults.length) window._openFirst = true;
                else if (window.searchActive && window.searchResults.length) window.openHit(window.searchResults[0]);
                else if (window.searchActive && window.searchText.trim() !== "") window.ask(window.searchText.trim(), true);
            }
            onCloseRequested: window.clearSearch()
            onFiltersEdited: filters => {
                searchDebounce.stop();
                window.searchFilters = filters;
                window.commitSearch();
            }
            onFilterOpened: window.closeMenusForFilter()
            shelf: shelf
            shelfOpen: window.drawer === "shelf"
            onShelfWanted: shelfOpen ? window.closeDrawer() : window.openDrawer("shelf")
            onKept: paths => window.shelve(paths)
            onPasted: window.paste()
            onPutDown: {
                window.clipboard = null;
                window.publishClipboard();
                window.setNotice("", false);
            }
            onUndone: window.undo()
            onNoticeRead: window.setNotice("", false)
            onDismissTask: id => window.dismissTask(id)
            onPauseTask: (id, on) => window.pauseTask(id, on)
            onPauseAll: on => window.pauseAll(on)
            canPause: Backend.canPause
            onClearCompleted: window.clearCompletedTasks()
        }

        Flights { id: flights; anchors.fill: parent; z: 5 }

        // Over the file list, and over the find bar at its foot, or over the
        // second folder when it is meant for that.
        Item {
            z: 6
            x: window.atBeside ? side.x : frame.place.x
            y: window.lid
            width: window.atBeside ? side.width : frame.place.width
            height: frame.place.height - y

            FileContextMenu {
                id: fileMenu
                objectName: "fileMenu"
                property point invocation
                readonly property bool offersCreation: items.some(item => item.action === "createNew")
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
                onReleased: window.atBeside ? besidePane.forceActiveFocus() : fileListPane.forceActiveFocus()
                submenu: CreateNewMenu {
                    id: createMenu
                    host: fileMenu
                    onChosen: (command, extension) => window.startOperation(command, fileMenu.filePath, extension)
                }
                sideMenu: OpenWithMenu {
                    id: openWithMenu
                    host: fileMenu
                    onChosen: id => {
                        fileMenu.visible = false;
                        Backend.operation("openWith", { path: fileMenu.filePath, name: id }, (ok, code, message) => {
                            window.setNotice(ok ? "" : I18n.tr(message), !ok);
                        });
                    }
                }
            }
        }
    }

    readonly property bool canCreate: window.usingBackend && !window.atTrash
    readonly property bool actionsBlocked: selectionBox.tracking || fileDrag.active || dropMenu.visible
        || dialogVisible || findBar.filterPopupVisible
    readonly property bool dialogVisible: look.open || transferDialog.visible || createDialog.visible
        || operationDialog.visible || propertiesDialog.visible || aboutDialog.visible
        || conflictDialog.visible
    readonly property bool textInputActive: findBar.searchField.activeFocus || textPane.typing || changesPane.typing || renamePane.typing || answer.typing || home.typing || !!(window.recipePane && window.recipePane.typing)
    // the keys of a list in the drawer are not meant for the files beside it
    readonly property bool drawerHasKeys: archivePane.activeFocus || changesPane.activeFocus || shelfPane.activeFocus || spacePane.activeFocus || answer.hasKeys || home.hasKeys || keepResults.activeFocus || findBar.workHasKeys
        || !!(window.recipePane && window.recipePane.activeFocus)
    readonly property bool fileShortcutsEnabled: !window.actionsBlocked && !window.textInputActive && !window.drawerHasKeys
        && !viewMenu.visible && !fileDetails.columnsOpen
        && !fileMenu.visible
    Shortcut {
        sequence: "Ctrl+C"
        context: Qt.WindowShortcut
        enabled: window.fileShortcutsEnabled && window.chosenPaths.length > 0
        onActivated: window.setClipboard("copy", window.operationPaths(""))
    }
    Shortcut {
        sequence: "Ctrl+X"
        context: Qt.WindowShortcut
        enabled: window.fileShortcutsEnabled && window.chosenPaths.length > 0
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

    Instantiator {
        model: [Config.tilesLayout, Config.listLayout, Config.daysLayout, Config.detailsLayout]
        Shortcut {
            required property int index
            required property var modelData
            sequence: "Ctrl+" + (index + 1)
            context: Qt.WindowShortcut
            enabled: window.fileShortcutsEnabled
            onActivated: window.chooseView(modelData)
        }
    }
    Shortcut {
        sequence: "Ctrl+H"
        context: Qt.WindowShortcut
        enabled: window.fileShortcutsEnabled
        onActivated: window.toggleHiddenFiles()
    }
    Shortcut {
        sequence: "F9"
        context: Qt.WindowShortcut
        enabled: !window.dialogVisible && !fileDrag.active && !selectionBox.tracking
        onActivated: window.toggleSide()
    }
    Shortcut {
        sequence: "Ctrl+I"
        context: Qt.WindowShortcut
        enabled: window.fileShortcutsEnabled && !window.isCompact && !window.overview
        onActivated: window.togglePreviewPane()
    }
    Shortcut {
        sequence: "Ctrl+Z"
        context: Qt.WindowShortcut
        enabled: (window.canUndo || window._takeBack !== null) && !window.actionsBlocked && !window.textInputActive
            && !viewMenu.visible && !fileDetails.columnsOpen
            && !fileMenu.visible
        onActivated: window.undo()
    }
    Shortcut {
        sequence: "Ctrl+Shift+Z"
        context: Qt.WindowShortcut
        enabled: window.canRedo && !window.actionsBlocked && !window.textInputActive
            && !viewMenu.visible && !fileDetails.columnsOpen
            && !fileMenu.visible
        onActivated: window.redo()
    }
    Shortcut {
        sequence: "F5"
        context: Qt.WindowShortcut
        enabled: !window.actionsBlocked && !viewMenu.visible
            && !fileDetails.columnsOpen && !fileMenu.visible
        onActivated: window.refreshFolder()
    }
    Shortcut {
        sequence: "Ctrl+R"
        context: Qt.WindowShortcut
        enabled: !window.actionsBlocked && !window.textInputActive && !viewMenu.visible
            && !fileDetails.columnsOpen && !fileMenu.visible
        onActivated: window.refreshFolder()
    }
    Shortcut {
        sequence: "Ctrl+,"
        context: Qt.WindowShortcut
        enabled: !window.actionsBlocked && !window.textInputActive && !viewMenu.visible
            && !fileDetails.columnsOpen && !fileMenu.visible
        onActivated: window.openSettings(0)
    }
    Shortcut {
        sequence: "Ctrl+/"
        context: Qt.WindowShortcut
        enabled: !window.actionsBlocked && !window.textInputActive && !viewMenu.visible
            && !fileDetails.columnsOpen && !fileMenu.visible
        onActivated: window.openSettings(3)
    }
    Shortcut {
        sequence: "Ctrl+Shift+N"
        context: Qt.WindowShortcut
        enabled: window.canCreate && !window.actionsBlocked && !viewMenu.visible
            && !fileDetails.columnsOpen
        onActivated: window.startOperation("createFolder", "")
    }
    Shortcut {
        sequence: "Ctrl+T"
        context: Qt.WindowShortcut
        enabled: !window.actionsBlocked && !window.textInputActive && !viewMenu.visible
            && !fileDetails.columnsOpen && !fileMenu.visible
        onActivated: window.newTab()
    }
    Shortcut {
        sequence: "Ctrl+W"
        context: Qt.WindowShortcut
        enabled: window.tabs.length > 1 && !window.actionsBlocked && !window.textInputActive
            && !viewMenu.visible && !fileDetails.columnsOpen
            && !fileMenu.visible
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
            findBar.editPath();
        }
    }
    Shortcut {
        sequence: "Ctrl+F"
        enabled: !window.actionsBlocked
        context: Qt.WindowShortcut
        onActivated: textPane.typing ? textPane.find() : window.openSearchBar(true)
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
    // on the shelf with what is chosen, or a look at it
    Shortcut {
        sequence: "Ctrl+B"
        context: Qt.WindowShortcut
        enabled: !window.actionsBlocked && !window.textInputActive && !window.atTrash
        onActivated: {
            const paths = window.operationPaths("");
            if (paths.length && !shelf.holds(paths)) window.shelve(paths);
            else if (window.drawer === "shelf") window.closeDrawer();
            else window.openDrawer("shelf");
        }
    }
    Shortcut {
        sequence: "F3"
        context: Qt.WindowShortcut
        enabled: !window.actionsBlocked && !window.atTrash
        onActivated: window.toggleBeside()
    }
    // the keyboard goes to the other side
    Shortcut {
        sequence: "F6"
        context: Qt.WindowShortcut
        enabled: !window.actionsBlocked && window.drawer === "beside"
        onActivated: {
            if (window.atBeside) return fileListPane.forceActiveFocus();
            besidePane.forceActiveFocus();
            if (!besidePane.chosen.length) besidePane.step("home", false);
        }
    }
    Shortcut {
        sequence: "Ctrl+M"
        context: Qt.WindowShortcut
        enabled: !window.actionsBlocked && !window.textInputActive && !window.atTrash
        onActivated: {
            const entry = window.atBeside ? besidePane.find(window.chosenPath) : window.selectedEntry;
            window.drawer === "space" ? window.closeDrawer() : window.openSpace(entry && entry.kind === "dir" ? entry.path : window.workPath);
        }
    }
    Shortcut {
        sequence: "F2"
        context: Qt.WindowShortcut
        enabled: window.fileShortcutsEnabled && window.chosenPaths.length > 0
        onActivated: window.startOperation("rename", window.chosenPath)
    }
    Shortcut {
        sequence: "Alt+Return"
        context: Qt.WindowShortcut
        enabled: window.fileShortcutsEnabled && window.chosenPaths.length > 0
        onActivated: window.startOperation("properties", window.chosenPath)
    }
    Shortcut {
        sequence: "Delete"
        context: Qt.WindowShortcut
        enabled: window.fileShortcutsEnabled
            && (window.chosenPaths.length > 0 || (window.atTrash && window.files.length > 0))
        onActivated: {
            if (!window.atTrash) {
                window.startOperation("trash", window.chosenPath);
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
        // held a moment too long, it must not run back through the folders
        autoRepeat: false
        enabled: !viewMenu.visible && !fileDetails.columnsOpen
            && !dropMenu.visible && !dialogVisible && !createMenu.visible && !openWithMenu.visible
            && !findBar.filterPopupVisible
        onActivated: {
            // a drawn plan is what Escape says no to
            if (window.job && window.planView.state === "planned") {
                Quickshell.execDetached(["oni-helper", "decide", window.planView.id, "no"]);
                window.planView = null;
                return;
            }
            if (selectionBox.tracking) {
                selectionBox.cancel();
                return;
            }
            if (fileDrag.active) {
                fileDrag.cancel();
                return;
            }
            if (window.sideOver) {
                window.sideOver = false;
                return;
            }
            if (findBar.searchField.activeFocus) {
                findBar.leave();
                return;
            }
            if (answer.stepOut() || home.stepOut()) return;
            if (textPane.shown && textPane.stepOut()) return;
            if (changesPane.shown && changesPane.stepOut()) return;
            if (window.recipePane && window.recipePane.shown && window.recipePane.stepOut()) return;
            if (renamePane.typing) return window.closeDrawer();
            if (window.textInputActive) {
                fileListPane.forceActiveFocus();
                return;
            }
            // one step at a time: what is open goes first, then the selection
            if (fileMenu.visible) {
                fileMenu.visible = false;
                return;
            }
            if (window.drawer !== "") {
                window.closeDrawer();
                return;
            }
            // nothing left to put away: the way back, as far as Home
            const chosen = window.selectedPaths.length > 0 && !(window.cameFrom && window.historyIndex > 0);
            if (chosen || window.typedName) {
                window.typedName = "";
                window.clearSelection();
            } else if (window.searchActive || window.searchBarOpen) window.clearSearch();
            else if (window.currentPath !== window.homePath) window.goBack();
        }
    }

    Look {
        id: look
        anchors.fill: parent
        z: 60
        onMoved: path => {
            if (window.atBeside) return besidePane.pick(path, Qt.NoModifier);
            window.selectedPaths = [path];
            window.selectionAnchor = window.cursorPath = path;
            window.revealIndex(window.shownFiles.findIndex(file => file.path === path));
        }
        onOpened: path => {
            look.close();
            window.atBeside ? window.openInApp(path) : window.activateEntry(path, true);
        }
        onClosed: window.atBeside ? besidePane.forceActiveFocus() : fileListPane.forceActiveFocus()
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
            if (copy) return window.transferFiles("copy", paths, folder);
            const askFirst = () => dropMenu.openFor(paths, folder, position);
            if (fileDrag.ask) return askFirst();
            // On one disk a move is a rename that Undo takes back. To another
            // disk it copies and then removes, so the reader says so first.
            Backend.stat(paths.concat([folder]),
                stats => Drop.oneDisk(stats) ? window.moveDropped("move", paths, folder) : askFirst(), askFirst);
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
            window.moveDropped(command, paths, folder);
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
        window._askAgain();
        window.syncDesktopClipboard();
        window.refreshDevices();
        repository.refresh();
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
        onResolved: (action, name, forAll) => window.finishConflict(action, name, forAll)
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

    // Settings is a whole second window. Opening the menu starts reading its code and
    // building it, so it is ready by the time its row is clicked and never slows the
    // launch, where every file that is named here is compiled first.
    property Component _settings: null
    function warmSettings() {
        if (!window._settings) window._settings = Qt.createComponent("SettingsWindow.qml", Component.Asynchronous);
    }
    LazyLoader {
        id: settingsLoader
        component: window._settings && window._settings.status === Component.Ready ? window._settings : null
        onComponentChanged: if (component) loading = true
        // a function, which a Binding would not carry
        onItemChanged: if (item) item.updateNoticeFor = window.updateNotice
    }
    readonly property var settingsWindow: settingsLoader.item
    Binding { target: window.settingsWindow; property: "selectedPath"; value: window.selectedPath }
    Binding { target: window.settingsWindow; property: "selectedCount"; value: window.selectedPaths.length }
    Connections {
        target: window.settingsWindow
        function onRefreshRequested() { window.refreshListing(); }
        function onToggleDetailColumn(key) { fileDetails.toggleColumn(key); }
        function onApplyUpdateRequested() { window.acceptUpdate(); }
    }
    function openSettings(tab) {
        // asked for by its key: there is no menu to wait behind
        if (!settingsLoader.component) window._settings = Qt.createComponent("SettingsWindow.qml");
        settingsLoader.active = true;
        settingsLoader.item.openTab(tab);
    }
}
