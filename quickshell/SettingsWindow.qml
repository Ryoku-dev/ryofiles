// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Ryofiles-owned Settings window styled after Ryoku Settings (Hub): sidebar
// with search, travelling selection wash and section outline, cut pane with
// registration sheet, masthead/TopBar, folio, colophon, ScrollRail, PageHeader
// and Slab-grouped SettingRows.
import QtQuick
import QtQuick.Templates as T
import Quickshell
import Lithic
import Ryoku.Ui as RyokuUi
import Ryoku.Ui.Singletons
import "Singletons"
import "settings"
import "lib/details.js" as Details
import "lib/files.js" as Files

FloatingWindow {
    id: settingsWin
    objectName: "settingsWindow"

    property string selectedPath: ""
    property int selectedCount: 0
    property var updateNoticeFor: null
    property int currentTab: 0
    property int currentSection: 0
    property bool thumbnailBusy: false
    property string thumbnailStatus: ""
    property bool thumbnailStatusError: false
    property string shortcutQuery: ""
    property string highlightRowId: ""
    property string pendingScrollId: ""
    property bool drawerOpen: false

    // may a question look inside documents; the backend keeps the answer
    property bool documentsInside: false
    property string documentsTrouble: ""
    // One at a time, or the backend could write two presses in the other order. What is asked
    // meanwhile waits, and of that the last press counts.
    property bool _documentsBusy: false
    property var _documentsNext: null
    function askDocuments(mode) {
        if (settingsWin._documentsBusy) {
            if (mode || settingsWin._documentsNext === null) settingsWin._documentsNext = mode;
            return;
        }
        settingsWin._documentsBusy = true;
        Backend.operation("documents", { mode: mode }, (ok, code, message, result) => {
            settingsWin._documentsBusy = false;
            const next = settingsWin._documentsNext;
            settingsWin._documentsNext = null;
            if (next !== null) return settingsWin.askDocuments(next);
            settingsWin.documentsTrouble = ok ? "" : I18n.tr("This could not be read or changed");
            if (ok) settingsWin.documentsInside = result.inside === true;
        });
    }

    signal refreshRequested()
    signal toggleDetailColumn(string key)
    signal applyUpdateRequested()

    readonly property bool canRefreshOne: settingsWin.selectedCount === 1
        && settingsWin.selectedPath !== ""
    readonly property bool canApplyUpdate: Updater.updateAvailable || Updater.canRetryApply
    readonly property var detailColumns: Details.columns(Config.layout.detailColumns)
    readonly property var detailTitles: ({
        type: I18n.tr("Type"),
        size: I18n.tr("Size"),
        modified: I18n.tr("Modified"),
        owner: I18n.tr("Owner"),
        permissions: I18n.tr("Permissions")
    })

    readonly property var pageDefs: [{
        tab: 0, id: "view", number: "01", folio: "01", glyph: "tune",
        gloss: "表", title: I18n.tr("View")
    }, {
        tab: 1, id: "thumbnails", number: "02", folio: "02", glyph: "image",
        gloss: "縮", title: I18n.tr("Thumbnails")
    }, {
        tab: 3, id: "shortcuts", number: "03", folio: "03", glyph: "keyboard",
        gloss: "鍵", title: I18n.tr("Shortcuts")
    }, {
        tab: 4, id: "ask", number: "04", folio: "04", glyph: "chat_bubble",
        gloss: "問", title: I18n.tr("Ask")
    }, {
        tab: 2, id: "updates", number: "05", folio: "05", glyph: "system_update",
        gloss: "更", title: I18n.tr("Updates")
    }]

    readonly property var currentPage: {
        for (let i = 0; i < settingsWin.pageDefs.length; i++) {
            if (settingsWin.pageDefs[i].tab === settingsWin.currentTab)
                return settingsWin.pageDefs[i];
        }
        return settingsWin.pageDefs[0];
    }

    readonly property var shortcutGroups: [{
        id: "sc-nav",
        title: I18n.tr("Navigation"),
        items: [
            { id: "sc-back", label: I18n.tr("Back"), keys: "Alt+Left", kw: "history previous" },
            { id: "sc-fwd", label: I18n.tr("Forward"), keys: "Alt+Right", kw: "history next" },
            { id: "sc-up", label: I18n.tr("Parent folder"), keys: "Backspace / Alt+Up", kw: "parent enclosing" },
            { id: "sc-move", label: I18n.tr("Move between items"), keys: "Left / Right / Up / Down / Home / End", kw: "arrow cursor page" },
            { id: "sc-open", label: I18n.tr("Open the selected item"), keys: "Return", kw: "enter launch" },
            { id: "sc-path", label: I18n.tr("Focus path bar"), keys: "Ctrl+L", kw: "location address" },
            { id: "sc-search", label: I18n.tr("Open search bar"), keys: "Ctrl+F", kw: "find filter" },
            { id: "sc-search-files", label: I18n.tr("Search files"), keys: "Ctrl+Shift+F", kw: "recursive find filter" },
            { id: "sc-new-tab", label: I18n.tr("New tab"), keys: "Ctrl+T", kw: "tab folder" },
            { id: "sc-close-tab", label: I18n.tr("Close tab"), keys: "Ctrl+W", kw: "tab folder" },
            { id: "sc-next-tab", label: I18n.tr("Next folder tab"), keys: "Ctrl+Tab", kw: "cycle" },
            { id: "sc-previous-tab", label: I18n.tr("Previous folder tab"), keys: "Ctrl+Shift+Tab", kw: "cycle" },
            { id: "sc-next-settings-page", label: I18n.tr("Next Settings page"), keys: "Ctrl+Tab", kw: "cycle" },
            { id: "sc-previous-settings-page", label: I18n.tr("Previous Settings page"), keys: "Ctrl+Shift+Tab", kw: "cycle" },
            { id: "sc-settings-search", label: I18n.tr("Focus Settings search"), keys: "Ctrl+F / Ctrl+K / /", kw: "filter find" },
            { id: "sc-refresh", label: I18n.tr("Refresh folder"), keys: "F5 / Ctrl+R", kw: "reload" }
        ]
    }, {
        id: "sc-view",
        title: I18n.tr("Selection and view"),
        items: [
            { id: "sc-hidden", label: I18n.tr("Show or hide hidden files"), keys: "Ctrl+H", kw: "dotfiles" },
            { id: "sc-views", label: I18n.tr("Tiles, List, By day, Details"), keys: "Ctrl+1 / Ctrl+2 / Ctrl+3 / Ctrl+4", kw: "layout view switch columns" },
            { id: "sc-size", label: I18n.tr("Increase or decrease item size"), keys: "Ctrl+Plus / Ctrl+Minus / Ctrl+Scroll", kw: "zoom larger smaller view" },
            { id: "sc-look", label: I18n.tr("Look closer at a picture, or read text"), keys: "Space", kw: "preview open quick look read markdown code drawer" },
            { id: "sc-write", label: I18n.tr("Write in the text that is open"), keys: "Enter", kw: "edit editor change type" },
            { id: "sc-save", label: I18n.tr("Save the text"), keys: "Ctrl+S", kw: "write edit editor" },
            { id: "sc-find-text", label: I18n.tr("Find in the text, while writing"), keys: "Ctrl+F", kw: "search edit editor" },
            { id: "sc-side", label: I18n.tr("Expand or close the side bar"), keys: "F9", kw: "names places groups devices left rail tree" },
            { id: "sc-preview", label: I18n.tr("Show or hide the details panel"), keys: "Ctrl+I", kw: "info inspector metadata exif dimensions duration" },
            { id: "sc-all", label: I18n.tr("Select all visible items"), keys: "Ctrl+A", kw: "selection" },
            { id: "sc-clear", label: I18n.tr("Close what is open, clear the selection, then go back"), keys: "Escape", kw: "cancel deselect dismiss previous" },
            { id: "sc-shortcuts", label: I18n.tr("Open Keyboard shortcuts"), keys: "Ctrl+/", kw: "help keys" },
            { id: "sc-settings", label: I18n.tr("Open Settings"), keys: "Ctrl+,", kw: "preferences" }
        ]
    }, {
        id: "sc-files",
        title: I18n.tr("Files and history"),
        items: [
            { id: "sc-new-folder", label: I18n.tr("New folder"), keys: "Ctrl+Shift+N", kw: "create directory" },
            { id: "sc-rename", label: I18n.tr("Rename what is chosen, one or many"), keys: "F2", kw: "edit name batch number" },
            { id: "sc-copy", label: I18n.tr("Copy"), keys: "Ctrl+C", kw: "clipboard" },
            { id: "sc-cut", label: I18n.tr("Cut"), keys: "Ctrl+X", kw: "move clipboard" },
            { id: "sc-paste", label: I18n.tr("Paste"), keys: "Ctrl+V", kw: "clipboard" },
            { id: "sc-shelf", label: I18n.tr("Keep the chosen files on the shelf, or open it"), keys: "Ctrl+B", kw: "collect gather basket carry move" },
            { id: "sc-beside", label: I18n.tr("Open a second folder beside this one, or close it"), keys: "F3", kw: "two split pane dual side compare" },
            { id: "sc-other", label: I18n.tr("Go to the other of two folders"), keys: "F6", kw: "split pane dual side switch" },
            { id: "sc-space", label: I18n.tr("Show what fills a folder"), keys: "Ctrl+M", kw: "size space disk map usage largest duplicates copies" },
            { id: "sc-undo", label: I18n.tr("Undo last supported action"), keys: "Ctrl+Z", kw: "history" },
            { id: "sc-redo", label: I18n.tr("Redo last undone action"), keys: "Ctrl+Shift+Z", kw: "history" },
            { id: "sc-trash", label: I18n.tr("Move to Trash; in Trash, delete or empty Trash"), keys: "Delete", kw: "remove empty permanently" },
            { id: "sc-props", label: I18n.tr("Properties"), keys: "Alt+Enter", kw: "info metadata" }
        ]
    }]

    readonly property int totalShortcuts: {
        let count = 0;
        for (let i = 0; i < settingsWin.shortcutGroups.length; i++)
            count += settingsWin.shortcutGroups[i].items.length;
        return count;
    }

    readonly property var filteredShortcutGroups: {
        const q = settingsWin.shortcutQuery.trim().toLowerCase();
        if (!q) return settingsWin.shortcutGroups;
        const terms = q.split(/\s+/).filter(t => t.length > 0);
        const out = [];
        for (let i = 0; i < settingsWin.shortcutGroups.length; i++) {
            const group = settingsWin.shortcutGroups[i];
            const items = group.items.filter(item => {
                const hay = (group.title + " " + item.label + " " + item.keys + " " + (item.kw || "")).toLowerCase();
                return terms.every(t => hay.indexOf(t) >= 0);
            });
            if (items.length > 0)
                out.push({ id: group.id, title: group.title, items: items });
        }
        return out;
    }

    readonly property var activeOutline: {
        if (settingsWin.currentTab === 0)
            return [I18n.tr("Layout"), I18n.tr("Listing"), I18n.tr("Details columns"), I18n.tr("Sidebar")];
        if (settingsWin.currentTab === 3)
            return settingsWin.filteredShortcutGroups.map(g => g.title);
        if (settingsWin.currentTab === 2)
            return [I18n.tr("Automatic updates"), I18n.tr("Ryofiles version")];
        return [];
    }

    readonly property var searchEntries: {
        const entries = [
            { tab: 0, rowId: "view-mode", label: I18n.tr("View mode"), crumb: I18n.tr("View · Layout"), kw: "grid list details layout" },
            { tab: 0, rowId: "view-size", label: I18n.tr("View size"), crumb: I18n.tr("View · Layout"), kw: "zoom scale icon slider" },
            { tab: 0, rowId: "view-sort", label: I18n.tr("Sort direction"), crumb: I18n.tr("View · Listing"), kw: "ascending descending order" },
            { tab: 0, rowId: "view-hidden", label: I18n.tr("Show hidden files"), crumb: I18n.tr("View · Listing"), kw: "dotfiles hidden" },
            { tab: 0, rowId: "view-preview", label: I18n.tr("Details panel"), crumb: I18n.tr("View · Listing"), kw: "sidebar preview inspector metadata exif dimensions duration" },
            { tab: 0, rowId: "view-open-here", label: I18n.tr("Open pictures and text here"), crumb: I18n.tr("View · Listing"), kw: "reader markdown code image viewer editor app double click" },
            { tab: 0, rowId: "view-sidebar-icons", label: I18n.tr("Sidebar icon colours"), crumb: I18n.tr("View · Sidebar"), kw: "icons dynamic wallpaper accent tonal category fixed colour color" },
            { tab: 0, rowId: "view-details", label: I18n.tr("Details columns"), crumb: I18n.tr("View · Details columns"), kw: "type size modified owner permissions reset" },
            { tab: 1, rowId: "thumb-refresh", label: I18n.tr("Refresh file preview"), crumb: I18n.tr("Thumbnails · Preview cache"), kw: "thumbnail reload regenerate" },
            { tab: 1, rowId: "thumb-clear", label: I18n.tr("Clear thumbnail cache"), crumb: I18n.tr("Thumbnails · Preview cache"), kw: "delete purge cache" },
            { tab: 4, rowId: "ask-documents", label: I18n.tr("Look inside documents"), crumb: I18n.tr("Ask · Finding files"), kw: "assistant model privacy content words read ember helper" },
            { tab: 2, rowId: "upd-auto", label: I18n.tr("Automatic update checks"), crumb: I18n.tr("Updates · Automatic updates"), kw: "background poll" },
            { tab: 2, rowId: "upd-action", label: I18n.tr("Check for updates"), crumb: I18n.tr("Updates · Ryofiles version"), kw: "version install update" }
        ];
        for (let g = 0; g < settingsWin.shortcutGroups.length; g++) {
            const grp = settingsWin.shortcutGroups[g];
            for (let k = 0; k < grp.items.length; k++) {
                const it = grp.items[k];
                entries.push({
                    tab: 3,
                    rowId: it.id,
                    label: it.label,
                    crumb: I18n.tr("Shortcuts") + " · " + grp.title + " · " + it.keys,
                    kw: it.keys + " " + (it.kw || "")
                });
            }
        }
        return entries;
    }

    readonly property bool detailsDefault: {
        const cols = settingsWin.detailColumns;
        if (cols.length !== Details.defaults.length) return false;
        for (let i = 0; i < cols.length; i++)
            if (cols[i] !== Details.defaults[i]) return false;
        return true;
    }

    readonly property int viewChangedCount: (Config.currentLayout !== Config.tilesLayout ? 1 : 0)
        + (Config.sizeStep !== 3 ? 1 : 0)
        + (!Config.sortAscending ? 1 : 0)
        + (Config.showHidden ? 1 : 0)
        + (!Config.showPreview ? 1 : 0)
        + (!Config.openHere ? 1 : 0)
        + (Config.sidebarIconColours !== "wallpaper" ? 1 : 0)
        + (!settingsWin.detailsDefault ? 1 : 0)

    function resetViewDefaults() {
        Config.chooseLayout(Config.tilesLayout);
        Config.setSizeStep(3);
        Config.setSortAscending(true);
        Config.setShowHidden(false);
        Config.setShowPreview(true);
        Config.setOpenHere(true);
        Config.setSidebarIconColours("wallpaper");
        if (!settingsWin.detailsDefault)
            settingsWin.toggleDetailColumn("");
    }

    function layoutLabel() {
        if (Config.currentLayout === Config.detailsLayout) return I18n.tr("Details");
        if (Config.currentLayout === Config.daysLayout) return I18n.tr("By day");
        return Config.currentLayout === Config.tilesLayout ? I18n.tr("Tiles") : I18n.tr("List");
    }

    // the first screen of a page rises in turn on the style's own reveal: each section settles
    // from below once the page opens, never on scroll and not under reduced motion
    function revealPage(tab) {
        if (tab === 0) {
            secViewLayout.riseReveal.play();
            secViewListing.riseReveal.play();
            secViewDetails.riseReveal.play();
            secViewSidebar.riseReveal.play();
        } else if (tab === 1) {
            secThumbnails.riseReveal.play();
        } else if (tab === 2) {
            secUpdAuto.riseReveal.play();
            secUpdVersion.riseReveal.play();
        } else if (tab === 4) {
            secAskFind.riseReveal.play();
        } else if (tab === 3) {
            for (let i = 0; i < shortcutSectionRepeater.count; i++) {
                const section = shortcutSectionRepeater.itemAt(i);
                if (section && section.riseReveal)
                    section.riseReveal.play();
            }
        }
    }

    function openTab(index) {
        const target = typeof index === "number" ? Math.max(0, Math.min(4, index)) : 0;
        const switched = settingsWin.currentTab !== target;
        const opening = !settingsWin.visible;
        settingsWin.currentTab = target;
        settingsWin.currentSection = 0;
        settingsWin.drawerOpen = false;
        settingsWin.thumbnailStatus = "";
        settingsWin.thumbnailStatusError = false;
        if (switched)
            bodyView.contentY = 0;
        settingsWin.visible = true;
        // a question may have been answered since this page was last open
        if (target === 4)
            settingsWin.askDocuments("");
        if (switched || opening)
            settingsWin.revealPage(target);
    }

    function flipPage(direction) {
        const order = [0, 1, 3, 4, 2];
        const at = order.indexOf(settingsWin.currentTab);
        const next = order[(at + direction + order.length) % order.length];
        settingsWin.openTab(next);
    }

    function scrollToSection(index) {
        const items = settingsWin.currentTab === 0 ? [secViewLayout, secViewListing, secViewDetails]
            : settingsWin.currentTab === 2 ? [secUpdAuto, secUpdVersion]
            : [];
        let target = null;
        if (settingsWin.currentTab === 3) {
            target = shortcutSectionRepeater.itemAt(index);
        } else {
            target = items[index] || null;
        }
        if (!target) return;
        settingsWin.currentSection = index;
        settingsWin.drawerOpen = false;
        const y = target.mapToItem(bodyView.contentItem, 0, 0).y;
        bodyView.scrollTo(y);
    }

    function jumpToEntry(entry) {
        if (!entry) return;
        const same = settingsWin.currentTab === entry.tab;
        if (!same)
            settingsWin.openTab(entry.tab);
        settingsWin.drawerOpen = false;
        if (entry.tab === 3)
            shortcutFilter.clear();
        settingsWin.pendingScrollId = entry.rowId;
        jumpTimer.restart();
    }

    function targetForRowId(rowId) {
        switch (rowId) {
        case "view-mode": return rowViewMode;
        case "view-size": return rowViewSize;
        case "view-sort": return rowSortOrder;
        case "view-hidden": return rowShowHidden;
        case "view-preview": return rowShowPreview;
        case "view-open-here": return rowOpenHere;
        case "view-details": return secViewDetails;
        case "view-sidebar-icons": return rowSidebarIcons;
        case "thumb-refresh": return rowThumbRefresh;
        case "thumb-clear": return rowThumbClear;
        case "ask-documents": return rowAskDocuments;
        case "upd-auto": return rowUpdAuto;
        case "upd-action": return rowUpdAction;
        }
        return null;
    }

    function performJump() {
        const id = settingsWin.pendingScrollId;
        settingsWin.pendingScrollId = "";
        if (!id) return;
        let item = settingsWin.targetForRowId(id);
        if (!item && id.indexOf("sc-") === 0) {
            for (let g = 0; g < shortcutSectionRepeater.count; g++) {
                const sec = shortcutSectionRepeater.itemAt(g);
                if (sec && sec.rowForId) {
                    const hit = sec.rowForId(id);
                    if (hit) { item = hit; break; }
                }
            }
        }
        if (!item) return;
        const y = item.mapToItem(bodyView.contentItem, 0, 0).y - bodyView.height / 3;
        bodyView.scrollTo(y);
        settingsWin.highlightRowId = id;
        highlightClear.restart();
    }

    function updateReadingSection() {
        if (bodyView.contentY >= bodyView.contentHeight - bodyView.height - 1 && settingsWin.activeOutline.length > 0) {
            settingsWin.currentSection = settingsWin.activeOutline.length - 1;
            return;
        }
        let items = [];
        if (settingsWin.currentTab === 0)
            items = [secViewLayout, secViewListing, secViewDetails, secViewSidebar];
        else if (settingsWin.currentTab === 2)
            items = [secUpdAuto, secUpdVersion];
        else if (settingsWin.currentTab === 3) {
            for (let i = 0; i < shortcutSectionRepeater.count; i++)
                items.push(shortcutSectionRepeater.itemAt(i));
        }
        let current = 0;
        for (let i = 0; i < items.length; i++) {
            const item = items[i];
            if (!item) continue;
            const top = item.mapToItem(bodyView.contentItem, 0, 0).y;
            const visibleAbove = top + item.height - bodyView.contentY;
            if (top <= bodyView.contentY + bodyView.height / 3
                    && !(visibleAbove < item.height / 3 && i + 1 < items.length))
                current = i;
        }
        settingsWin.currentSection = current;
    }

    function confirmRefreshOne() {
        const path = settingsWin.selectedPath;
        if (!path || settingsWin.thumbnailBusy) return;
        settingsWin.thumbnailBusy = true;
        settingsWin.thumbnailStatus = "";
        Backend.operation("refreshThumbnail", { path: path }, (ok, code, message) => {
            settingsWin.thumbnailBusy = false;
            Backend.forgetThumbnailsForPath(path);
            if (ok) {
                settingsWin.thumbnailStatusError = false;
                settingsWin.thumbnailStatus = I18n.tr("Preview refreshed for %1").arg(Files.basename(path));
                settingsWin.refreshRequested();
                return;
            }
            settingsWin.thumbnailStatusError = true;
            if (code === "unknown_command")
                settingsWin.thumbnailStatus = I18n.tr("Update the Ryofiles backend to refresh cached previews");
            else
                settingsWin.thumbnailStatus = message || I18n.tr("Operation failed");
        });
    }

    function confirmClearCache() {
        if (settingsWin.thumbnailBusy) return;
        settingsWin.thumbnailBusy = true;
        settingsWin.thumbnailStatus = "";
        Backend.operation("clearThumbnailCache", {}, (ok, code, message) => {
            settingsWin.thumbnailBusy = false;
            if (ok) {
                Backend.resetThumbnails();
                settingsWin.thumbnailStatusError = false;
                settingsWin.thumbnailStatus = I18n.tr("Thumbnail cache cleared");
                settingsWin.refreshRequested();
                return;
            }
            settingsWin.thumbnailStatusError = true;
            if (code === "unknown_command")
                settingsWin.thumbnailStatus = I18n.tr("Update the Ryofiles backend to clear the thumbnail cache");
            else
                settingsWin.thumbnailStatus = message || I18n.tr("Operation failed");
        });
    }

    function updateStatusText() {
        if (Updater.optedOut)
            return I18n.tr("Auto-update is disabled for this launch by RYOFILES_AUTOUPDATE=0");
        if (Updater.applying)
            return I18n.tr("Downloading and installing the update...");
        if (Updater.checking)
            return I18n.tr("Checking GitHub for a newer release...");
        if (Updater.hasError) {
            return settingsWin.updateNoticeFor
                ? settingsWin.updateNoticeFor(Updater.lastCheckCode)
                : I18n.tr("The update failed");
        }
        if (Updater.updateAvailable) {
            return Updater.remoteVersion !== ""
                ? I18n.tr("Version %1 is ready to install").arg(Updater.remoteVersion)
                : I18n.tr("A new version of Ryofiles is ready to install");
        }
        if (Updater.lastCheckState === "up_to_date")
            return I18n.tr("Ryofiles is up to date");
        return I18n.tr("Check GitHub for a newer release");
    }

    function updateStatusBadge() {
        if (Updater.applying)
            return I18n.tr("Updating");
        if (Updater.checking)
            return I18n.tr("Checking");
        if (Updater.hasError)
            return I18n.tr("Failed");
        if (Updater.updateAvailable)
            return I18n.tr("Ready");
        return Updater.lastCheckState === "up_to_date" ? I18n.tr("Current") : I18n.tr("Unknown");
    }

    title: I18n.tr("Ryofiles Settings")
    visible: false
    implicitWidth: 980
    implicitHeight: 680
    minimumSize: Qt.size(560, 440)
    color: Lithic.ground
    onVisibleChanged: if (!visible) {
        refreshConfirm.close();
        clearConfirm.close();
        settingsWin.drawerOpen = false;
        sidebar.clearSearch();
    }

    Timer {
        id: jumpTimer
        interval: 20
        onTriggered: settingsWin.performJump()
    }

    Timer {
        id: highlightClear
        interval: Lithic.reduceMotion ? Lithic.style.motion.placardLife : Lithic.style.motion.highlight + 100
        onTriggered: settingsWin.highlightRowId = ""
    }

    DesignScope {
        id: scope
        anchors.fill: parent
        lithicDesign: Lithic.design
        LayoutMirroring.enabled: I18n.rtl
        LayoutMirroring.childrenInherit: true

        readonly property bool wide: scope.width >= 720
        readonly property real sideWidth: 256
        onWideChanged: if (wide) settingsWin.drawerOpen = false

        Shortcut {
            sequence: "Escape"
            context: Qt.WindowShortcut
            enabled: settingsWin.visible && !refreshConfirm.visible && !clearConfirm.visible
            onActivated: {
                if (sidebar.searching) {
                    sidebar.clearSearch();
                    return;
                }
                if (!scope.wide && settingsWin.drawerOpen) {
                    settingsWin.drawerOpen = false;
                    return;
                }
                settingsWin.visible = false;
            }
        }
        Shortcut {
            sequence: "Ctrl+F"
            context: Qt.WindowShortcut
            enabled: settingsWin.visible
            onActivated: {
                if (!scope.wide) settingsWin.drawerOpen = true;
                sidebar.focusSearch();
            }
        }
        Shortcut {
            sequence: "Ctrl+K"
            context: Qt.WindowShortcut
            enabled: settingsWin.visible
            onActivated: {
                if (!scope.wide) settingsWin.drawerOpen = true;
                sidebar.focusSearch();
            }
        }
        Shortcut {
            sequence: "/"
            context: Qt.WindowShortcut
            enabled: settingsWin.visible && !sidebar.searchField.activeFocus && !shortcutFilter.activeFocus
            onActivated: {
                if (!scope.wide) settingsWin.drawerOpen = true;
                sidebar.focusSearch();
            }
        }
        Shortcut {
            sequence: "Ctrl+Tab"
            context: Qt.WindowShortcut
            enabled: settingsWin.visible
            onActivated: settingsWin.flipPage(1)
        }
        Shortcut {
            sequence: "Ctrl+Shift+Tab"
            context: Qt.WindowShortcut
            enabled: settingsWin.visible
            onActivated: settingsWin.flipPage(-1)
        }

        Rectangle {
            anchors.fill: parent
            color: Tone.side
        }

        // Page pane: same paper + hairline in Lithic, lifted container in Material/Adwaita/Fluent.
        CutRect {
            id: pane
            x: scope.wide ? scope.sideWidth : 8
            y: 8
            width: parent.width - x - 8
            height: parent.height - 16
            part: "pane"
            fill: Tone.pane
            strokeWidth: 1
            strokeColor: Tone.paneStroke
            Behavior on x {
                NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic }
            }

            RegSheet {
                visible: Tone.engraved
                anchors.fill: parent
            }

            SettingsFolio {
                visible: Tone.engraved && bodyView.readProgress < 0
                anchors.right: parent.right
                anchors.rightMargin: 22
                anchors.bottom: colophon.top
                width: Math.max(0, parent.width - 60)
                height: 200
                number: settingsWin.currentPage.folio
                gloss: settingsWin.currentPage.gloss
            }

            SettingsMasthead {
                id: masthead
                width: parent.width
                y: 4
                leadInset: scope.wide ? 28 : 52
                endRoom: 48
                number: settingsWin.currentPage.number
                category: I18n.tr("Settings")
                title: settingsWin.currentPage.title
                gloss: "設"
                pageGloss: settingsWin.currentPage.gloss
                facts: [
                    "P " + settingsWin.currentPage.number + "/05",
                    "RYOFILES",
                    "v" + Config.version
                ]
                progress: bodyView.readProgress
                scrolled: bodyView.contentY > 44
            }

            Plaque {
                part: "iconButton"
                visible: !scope.wide
                x: 10
                y: 10
                small: true
                kind: "quiet"
                glyph: "menu"
                accessibleName: I18n.tr("Show settings navigation")
                onClicked: settingsWin.drawerOpen = true
            }

            Plaque {
                part: "iconButton"
                id: closeButton
                objectName: "closeSettings"
                anchors.right: parent.right
                anchors.rightMargin: Tone.engraved ? 10 : 12
                y: Tone.engraved ? 6 : 12
                small: true
                kind: "quiet"
                glyph: "close"
                accessibleName: I18n.tr("Close settings")
                onClicked: settingsWin.visible = false
            }

            Item {
                id: stage
                y: masthead.y + masthead.height
                width: parent.width
                height: Math.max(0, (Tone.engraved ? colophon.y : parent.height - 8) - y)
                clip: true

                Item {
                    id: contentArea
                    anchors.fill: parent
                    anchors.leftMargin: 28
                    anchors.rightMargin: 4
                    anchors.topMargin: Tone.engraved ? 8 : 0
                    anchors.bottomMargin: 1

                    // Nothing until the window has its size: a Lithic row that was ever too narrow
                    // for its control keeps the control's full width and has no room for its words.
                    readonly property real usableWidth: width < 300 ? 0 : width - Tone.scrollThumb - LithicTokens.space.s3
                    readonly property real columnWidth: Math.min(usableWidth, 860)
                    readonly property real columnX: Math.max(0, Math.min((width - columnWidth) / 2, usableWidth - columnWidth))

                    Flickable {
                        id: bodyView
                        anchors.fill: parent
                        contentWidth: width
                        contentHeight: contentCol.implicitHeight + Lithic.style.size.settingsInsetVertical
                        clip: true
                        boundsBehavior: Flickable.StopAtBounds
                        readonly property real readProgress: contentHeight > height + 1
                            ? contentY / (contentHeight - height) : -1
                        onContentYChanged: settingsWin.updateReadingSection()

                        function scrollTo(targetY) {
                            const maxY = Math.max(0, bodyView.contentHeight - bodyView.height);
                            scrollAnim.stop();
                            scrollAnim.from = bodyView.contentY;
                            scrollAnim.to = Math.max(0, Math.min(maxY, targetY));
                            scrollAnim.start();
                        }

                        NumberAnimation {
                            id: scrollAnim
                            target: bodyView
                            property: "contentY"
                            duration: Lithic.duration(Lithic.style.motion.navigate)
                            easing.type: Easing.BezierSpline
                            easing.bezierCurve: Lithic.curve
                        }

                        RyokuUi.WheelScroll { acceptedDevices: PointerDevice.Mouse }
                        PadScroll {}

                        Column {
                            id: contentCol
                            x: contentArea.columnX
                            width: contentArea.columnWidth
                            spacing: 0

                            // ── VIEW PAGE ────────────────────────────────────
                            Column {
                                width: parent.width
                                visible: settingsWin.currentTab === 0
                                spacing: 0

                                SettingsPageHeader {
                                    width: parent.width
                                    title: I18n.tr("View")
                                    lead: I18n.tr("Arrange files, choose list density, and pick which details appear.")
                                    stateLine: I18n.tr("%1 · Size %2 · %3")
                                        .arg(settingsWin.layoutLabel())
                                        .arg(Config.sizeSummary)
                                        .arg(Config.sortAscending ? I18n.tr("A to Z") : I18n.tr("Z to A"))
                                    gloss: "表示"
                                    facts: [
                                        { label: I18n.tr("Sections"), value: "04" },
                                        { label: I18n.tr("Settings"), value: "08" },
                                        { label: I18n.tr("Changed"), value: "0" + settingsWin.viewChangedCount, lit: settingsWin.viewChangedCount > 0 }
                                    ]

                                    Plaque {
                                        visible: settingsWin.viewChangedCount > 0
                                        kind: "quiet"
                                        small: true
                                        glyph: "restart_alt"
                                        text: I18n.tr("Reset page")
                                        accessibleName: I18n.tr("Reset view settings to defaults")
                                        onClicked: settingsWin.resetViewDefaults()
                                    }
                                }

                                Section {
                                    id: secViewLayout
                                    property var riseReveal: riseViewLayout
                                    width: parent.width
                                    title: I18n.tr("Layout")
                                    ruled: true
                                    mark: "01 / 04"

                                    Reveal {
                                        id: riseViewLayout
                                        item: secViewLayout
                                        order: 1
                                    }

                                    Slab {
                                        width: parent.width
                                        group: true

                                        Column {
                                            width: parent.width

                                            SettingRow {
                                                id: rowViewMode
                                                width: parent.width
                                                first: true
                                                title: I18n.tr("View mode")
                                                detail: I18n.tr("Choose how files are arranged in the pane")
                                                changed: Config.currentLayout !== Config.tilesLayout
                                                highlighted: settingsWin.highlightRowId === "view-mode"
                                                onResetRequested: Config.chooseLayout(Config.tilesLayout)

                                                Segmented {
                                                    id: viewModes
                                                    objectName: "settingsViewMode"
                                                    readonly property var layouts: [Config.tilesLayout, Config.listLayout, Config.daysLayout, Config.detailsLayout]
                                                    model: [I18n.tr("Tiles"), I18n.tr("List"), I18n.tr("By day"), I18n.tr("Details")]
                                                    Binding on currentIndex { value: viewModes.layouts.indexOf(Config.currentLayout) }
                                                    onActivated: index => Config.chooseLayout(layouts[index])
                                                }
                                            }

                                            SettingRow {
                                                id: rowViewSize
                                                width: parent.width
                                                last: true
                                                title: I18n.tr("View size")
                                                detail: Config.sizeSummary
                                                changed: Config.sizeStep !== 3
                                                highlighted: settingsWin.highlightRowId === "view-size"
                                                onResetRequested: Config.setSizeStep(3)

                                                Row {
                                                    spacing: LithicTokens.space.s1
                                                    Plaque {
                                                        part: "iconButton"
                                                        small: true
                                                        width: height
                                                        kind: "quiet"
                                                        glyph: "remove"
                                                        accessibleName: I18n.tr("Decrease view size")
                                                        enabled: Config.sizeStep > 1
                                                        onClicked: Config.setSizeStep(Config.sizeStep - 1)
                                                    }
                                                    Slider {
                                                        id: sizeSlider
                                                        objectName: "settingsSizeSlider"
                                                        width: 120
                                                        anchors.verticalCenter: parent.verticalCenter
                                                        accessibleName: I18n.tr("View size")
                                                        plane: Tone.rowPlane
                                                        from: 1
                                                        to: Config.sizeCount
                                                        stepSize: 1
                                                        snapMode: T.Slider.SnapAlways
                                                        live: true
                                                        Binding on value { value: Config.sizeStep }
                                                        onMoved: Config.setSizeStep(value)
                                                    }
                                                    Plaque {
                                                        part: "iconButton"
                                                        small: true
                                                        width: height
                                                        kind: "quiet"
                                                        glyph: "add"
                                                        accessibleName: I18n.tr("Increase view size")
                                                        enabled: Config.sizeStep < Config.sizeCount
                                                        onClicked: Config.setSizeStep(Config.sizeStep + 1)
                                                    }
                                                }
                                            }
                                        }
                                    }
                                }

                                Section {
                                    id: secViewListing
                                    property var riseReveal: riseViewListing
                                    width: parent.width
                                    title: I18n.tr("Listing")
                                    ruled: true
                                    mark: "02 / 04"

                                    Reveal {
                                        id: riseViewListing
                                        item: secViewListing
                                        order: 2
                                    }

                                    Slab {
                                        width: parent.width
                                        group: true

                                        Column {
                                            width: parent.width

                                            SettingRow {
                                                id: rowSortOrder
                                                width: parent.width
                                                first: true
                                                title: I18n.tr("Sort direction")
                                                detail: I18n.tr("Default ordering for folder listings")
                                                changed: !Config.sortAscending
                                                highlighted: settingsWin.highlightRowId === "view-sort"
                                                onResetRequested: Config.setSortAscending(true)

                                                Segmented {
                                                    objectName: "settingsSortOrder"
                                                    model: [I18n.tr("A to Z"), I18n.tr("Z to A")]
                                                    Binding on currentIndex { value: Config.sortAscending ? 0 : 1 }
                                                    onActivated: index => Config.setSortAscending(index === 0)
                                                }
                                            }

                                            SettingRow {
                                                id: rowShowHidden
                                                width: parent.width
                                                title: I18n.tr("Show hidden files")
                                                detail: I18n.tr("Show files and folders starting with a dot")
                                                changed: Config.showHidden
                                                highlighted: settingsWin.highlightRowId === "view-hidden"
                                                activatable: true
                                                onActivated: Config.setShowHidden(!Config.showHidden)
                                                onResetRequested: Config.setShowHidden(false)

                                                Toggle {
                                                    objectName: "settingsHiddenToggle"
                                                    checked: Config.showHidden
                                                    onToggled: Config.setShowHidden(checked)
                                                }
                                            }

                                            SettingRow {
                                                id: rowShowPreview
                                                width: parent.width
                                                last: false
                                                title: I18n.tr("Details panel")
                                                detail: I18n.tr("Show what a file is beside the list when you click it")
                                                changed: !Config.showPreview
                                                highlighted: settingsWin.highlightRowId === "view-preview"
                                                activatable: true
                                                onActivated: Config.setShowPreview(!Config.showPreview)
                                                onResetRequested: Config.setShowPreview(true)

                                                Toggle {
                                                    objectName: "settingsPreviewToggle"
                                                    checked: Config.showPreview
                                                    onToggled: Config.setShowPreview(checked)
                                                }
                                            }

                                            SettingRow {
                                                id: rowOpenHere
                                                width: parent.width
                                                last: true
                                                title: I18n.tr("Open pictures and text here")
                                                detail: I18n.tr("A double click shows them in Ryofiles. Turn this off to use their own apps")
                                                changed: !Config.openHere
                                                highlighted: settingsWin.highlightRowId === "view-open-here"
                                                activatable: true
                                                onActivated: Config.setOpenHere(!Config.openHere)
                                                onResetRequested: Config.setOpenHere(true)

                                                Toggle {
                                                    objectName: "settingsOpenHereToggle"
                                                    checked: Config.openHere
                                                    onToggled: Config.setOpenHere(checked)
                                                }
                                            }
                                        }
                                    }
                                }

                                Section {
                                    id: secViewDetails
                                    property var riseReveal: riseViewDetails
                                    width: parent.width
                                    title: I18n.tr("Details columns")
                                    ruled: true
                                    mark: "03 / 04"

                                    Reveal {
                                        id: riseViewDetails
                                        item: secViewDetails
                                        order: 3
                                    }

                                    Slab {
                                        width: parent.width
                                        group: true

                                        Column {
                                            width: parent.width

                                            Repeater {
                                                model: Details.optional
                                                SettingRow {
                                                    required property string modelData
                                                    required property int index
                                                    width: parent.width
                                                    first: index === 0
                                                    title: settingsWin.detailTitles[modelData] || modelData
                                                    activatable: true
                                                    onActivated: settingsWin.toggleDetailColumn(modelData)

                                                    Toggle {
                                                        checked: settingsWin.detailColumns.includes(modelData)
                                                        onToggled: settingsWin.toggleDetailColumn(modelData)
                                                    }
                                                }
                                            }

                                            SettingRow {
                                                width: parent.width
                                                last: true
                                                title: I18n.tr("Reset columns")
                                                detail: I18n.tr("Restore default Details columns and widths")
                                                highlighted: settingsWin.highlightRowId === "view-details"

                                                Plaque {
                                                    objectName: "settingsResetColumns"
                                                    kind: "line"
                                                    small: true
                                                    text: I18n.tr("Reset")
                                                    onClicked: settingsWin.toggleDetailColumn("")
                                                }
                                            }
                                        }
                                    }
                                }

                                Section {
                                    id: secViewSidebar
                                    property var riseReveal: riseViewSidebar
                                    width: parent.width
                                    title: I18n.tr("Sidebar")
                                    ruled: true
                                    mark: "04 / 04"

                                    Reveal {
                                        id: riseViewSidebar
                                        item: secViewSidebar
                                        order: 4
                                    }

                                    Slab {
                                        width: parent.width
                                        group: true

                                        Column {
                                            width: parent.width

                                            SettingRow {
                                                id: rowSidebarIcons
                                                width: parent.width
                                                first: true
                                                last: true
                                                title: I18n.tr("Sidebar icon colours")
                                                detail: I18n.tr("Follow the wallpaper or use Material's fixed category colours")
                                                changed: Config.sidebarIconColours !== "wallpaper"
                                                highlighted: settingsWin.highlightRowId === "view-sidebar-icons"
                                                onResetRequested: Config.setSidebarIconColours("wallpaper")

                                                Segmented {
                                                    objectName: "settingsSidebarIcons"
                                                    model: [I18n.tr("Wallpaper"), I18n.tr("Category")]
                                                    Binding on currentIndex { value: Config.sidebarIconColours === "category" ? 1 : 0 }
                                                    onActivated: index => Config.setSidebarIconColours(index === 0 ? "wallpaper" : "category")
                                                }
                                            }
                                        }
                                    }
                                }
                            }

                            // ── THUMBNAILS PAGE ──────────────────────────────
                            Column {
                                width: parent.width
                                visible: settingsWin.currentTab === 1
                                spacing: 0

                                SettingsPageHeader {
                                    width: parent.width
                                    title: I18n.tr("Thumbnails")
                                    lead: I18n.tr("Refresh a stale preview or clear all cached thumbnails.")
                                    stateLine: settingsWin.canRefreshOne
                                        ? I18n.tr("Selected: %1").arg(Files.basename(settingsWin.selectedPath))
                                        : I18n.tr("Select one file in the file pane to refresh its preview")
                                    gloss: "縮図"
                                    facts: [
                                        { label: I18n.tr("Selection"), value: settingsWin.canRefreshOne ? Files.basename(settingsWin.selectedPath) : I18n.tr("None"), lit: settingsWin.canRefreshOne },
                                        { label: I18n.tr("Cache"), value: settingsWin.thumbnailBusy ? I18n.tr("Working") : I18n.tr("Ready") }
                                    ]
                                }

                                Section {
                                    id: secThumbnails
                                    property var riseReveal: riseThumbnails
                                    width: parent.width
                                    title: I18n.tr("Preview cache")
                                    ruled: true
                                    mark: "01 / 01"

                                    Reveal {
                                        id: riseThumbnails
                                        item: secThumbnails
                                        order: 1
                                    }

                                    Column {
                                        width: parent.width
                                        spacing: LithicTokens.space.s2

                                        Slab {
                                            width: parent.width
                                            group: true

                                            Column {
                                                width: parent.width

                                                SettingRow {
                                                    id: rowThumbRefresh
                                                    width: parent.width
                                                    first: true
                                                    title: I18n.tr("Refresh file preview")
                                                    detail: settingsWin.canRefreshOne
                                                        ? settingsWin.selectedPath
                                                        : I18n.tr("Select one file in the file pane to refresh its preview")
                                                    highlighted: settingsWin.highlightRowId === "thumb-refresh"

                                                    Plaque {
                                                        objectName: "refreshPreviewButton"
                                                        kind: "tonal"
                                                        small: true
                                                        glyph: "refresh"
                                                        text: I18n.tr("Refresh")
                                                        enabled: settingsWin.canRefreshOne && !settingsWin.thumbnailBusy
                                                        onClicked: refreshConfirm.open()
                                                    }
                                                }

                                                SettingRow {
                                                    id: rowThumbClear
                                                    width: parent.width
                                                    last: true
                                                    title: I18n.tr("Clear thumbnail cache")
                                                    detail: I18n.tr("Remove all cached previews and failure records")
                                                    highlighted: settingsWin.highlightRowId === "thumb-clear"

                                                    Plaque {
                                                        objectName: "clearCacheButton"
                                                        kind: "line"
                                                        small: true
                                                        glyph: "delete"
                                                        text: I18n.tr("Clear cache")
                                                        enabled: !settingsWin.thumbnailBusy
                                                        onClicked: clearConfirm.open()
                                                    }
                                                }
                                            }
                                        }

                                        Label {
                                            objectName: "thumbnailStatus"
                                            width: parent.width
                                            text: settingsWin.thumbnailStatus
                                            visible: text.length > 0
                                            typeRole: "detail"
                                            inkRole: settingsWin.thumbnailStatusError ? "jasper" : "fg2"
                                            wrapMode: Text.Wrap
                                            elide: Text.ElideNone
                                        }
                                    }
                                }
                            }

                            // ── ASK PAGE ─────────────────────────────────────
                            Column {
                                width: parent.width
                                visible: settingsWin.currentTab === 4
                                spacing: 0

                                SettingsPageHeader {
                                    width: parent.width
                                    title: I18n.tr("Ask")
                                    lead: I18n.tr("Ask is the button beside the views: say there what you want done with your files. It needs Oni Helper, where you also choose the model.")
                                    stateLine: settingsWin.documentsInside ? I18n.tr("Names, dates, sizes and words in documents") : I18n.tr("Names, dates and sizes")
                                    gloss: "質問"
                                    facts: [{ label: I18n.tr("Documents"), value: settingsWin.documentsInside ? I18n.tr("Looked into") : I18n.tr("Not opened"), lit: settingsWin.documentsInside }]
                                }

                                Section {
                                    id: secAskFind
                                    property var riseReveal: riseAskFind
                                    width: parent.width
                                    title: I18n.tr("Finding files")
                                    ruled: true
                                    mark: "01 / 01"

                                    Reveal {
                                        id: riseAskFind
                                        item: secAskFind
                                        order: 1
                                    }

                                    Slab {
                                        width: parent.width
                                        group: true

                                        SettingRow {
                                            id: rowAskDocuments
                                            width: parent.width
                                            first: true
                                            last: true
                                            title: I18n.tr("Look inside documents")
                                            detail: settingsWin.documentsTrouble !== "" ? settingsWin.documentsTrouble
                                                : I18n.tr("Your documents are read on this computer, and this search never sends their text. The model that answers you, on this computer or online, learns their names, folders, dates and sizes, and which of its words are in which")
                                            changed: settingsWin.documentsInside
                                            highlighted: settingsWin.highlightRowId === "ask-documents"
                                            activatable: settingsWin.documentsTrouble === ""
                                            onActivated: settingsWin.askDocuments(settingsWin.documentsInside ? "off" : "on")
                                            onResetRequested: settingsWin.askDocuments("off")

                                            Toggle {
                                                objectName: "askDocumentsToggle"
                                                checked: settingsWin.documentsInside
                                                enabled: settingsWin.documentsTrouble === ""
                                                onToggled: settingsWin.askDocuments(checked ? "on" : "off")
                                            }
                                        }
                                    }
                                }
                            }

                            // ── UPDATES PAGE ─────────────────────────────────
                            Column {
                                width: parent.width
                                visible: settingsWin.currentTab === 2
                                spacing: 0

                                SettingsPageHeader {
                                    width: parent.width
                                    title: I18n.tr("Updates")
                                    lead: I18n.tr("Keep Ryofiles up to date with the latest release.")
                                    stateLine: settingsWin.updateStatusText()
                                    gloss: "更新"
                                    facts: [
                                        { label: I18n.tr("Version"), value: Config.version },
                                        { label: I18n.tr("Auto-check"), value: Updater.optedOut ? I18n.tr("Opted out") : Config.autoUpdate ? I18n.tr("On") : I18n.tr("Off") },
                                        { label: I18n.tr("Status"), value: settingsWin.updateStatusBadge(), lit: Updater.updateAvailable && !Updater.applying && !Updater.checking }
                                    ]
                                }

                                Section {
                                    id: secUpdAuto
                                    property var riseReveal: riseUpdAuto
                                    width: parent.width
                                    title: I18n.tr("Automatic updates")
                                    ruled: true
                                    mark: "01 / 02"

                                    Reveal {
                                        id: riseUpdAuto
                                        item: secUpdAuto
                                        order: 1
                                    }

                                    Slab {
                                        width: parent.width
                                        group: true

                                        SettingRow {
                                            id: rowUpdAuto
                                            width: parent.width
                                            first: true
                                            last: true
                                            title: I18n.tr("Automatic update checks")
                                            detail: Updater.optedOut
                                                ? I18n.tr("Disabled for this launch by RYOFILES_AUTOUPDATE=0")
                                                : I18n.tr("Poll GitHub in the background for new releases")
                                            changed: !Updater.optedOut && !Config.autoUpdate
                                            highlighted: settingsWin.highlightRowId === "upd-auto"
                                            activatable: !Updater.optedOut
                                            onActivated: if (!Updater.optedOut) Config.setAutoUpdate(!Config.autoUpdate)
                                            onResetRequested: Config.setAutoUpdate(true)

                                            Toggle {
                                                objectName: "autoUpdateToggle"
                                                checked: Config.autoUpdate && !Updater.optedOut
                                                enabled: !Updater.optedOut
                                                onToggled: Config.setAutoUpdate(checked)
                                            }
                                        }
                                    }
                                }

                                Section {
                                    id: secUpdVersion
                                    property var riseReveal: riseUpdVersion
                                    width: parent.width
                                    title: I18n.tr("Ryofiles version")
                                    ruled: true
                                    mark: "02 / 02"

                                    Reveal {
                                        id: riseUpdVersion
                                        item: secUpdVersion
                                        order: 2
                                    }

                                    Slab {
                                        width: parent.width
                                        group: true

                                        SettingRow {
                                            id: rowUpdAction
                                            width: parent.width
                                            first: true
                                            last: true
                                            title: Updater.updateAvailable
                                                ? I18n.tr("Update available")
                                                : I18n.tr("Version %1").arg(Config.version)
                                            detail: settingsWin.updateStatusText()
                                            highlighted: settingsWin.highlightRowId === "upd-action"

                                            Plaque {
                                                objectName: "updateActionButton"
                                                small: true
                                                glyph: settingsWin.canApplyUpdate ? "system_update" : "refresh"
                                                text: Updater.applying ? I18n.tr("Updating...")
                                                    : Updater.checking ? I18n.tr("Checking...")
                                                    : Updater.canRetryApply ? I18n.tr("Retry update")
                                                    : Updater.updateAvailable ? I18n.tr("Update now")
                                                    : I18n.tr("Check for updates")
                                                kind: settingsWin.canApplyUpdate ? "gold" : "tonal"
                                                enabled: !Updater.optedOut && !Updater.applying && !Updater.checking
                                                onClicked: {
                                                    if (settingsWin.canApplyUpdate)
                                                        settingsWin.applyUpdateRequested();
                                                    else
                                                        Updater.checkNow();
                                                }
                                            }
                                        }
                                    }
                                }
                            }

                            // ── SHORTCUTS PAGE ───────────────────────────────
                            Column {
                                width: parent.width
                                visible: settingsWin.currentTab === 3
                                spacing: 0

                                SettingsPageHeader {
                                    width: parent.width
                                    title: I18n.tr("Keyboard shortcuts")
                                    lead: I18n.tr("Every shortcut in Ryofiles, grouped by where you use it.")
                                    gloss: "鍵"
                                    facts: [
                                        { label: I18n.tr("Groups"), value: "0" + settingsWin.shortcutGroups.length },
                                        { label: I18n.tr("Shortcuts"), value: String(settingsWin.totalShortcuts) }
                                    ]
                                }

                                Search {
                                    id: shortcutFilter
                                    objectName: "shortcutFilter"
                                    width: Math.min(contentCol.width, Lithic.style.size.settingsControlMax)
                                    placeholderText: I18n.tr("Filter shortcuts")
                                    accessibleName: I18n.tr("Filter shortcuts")
                                    onTextChanged: settingsWin.shortcutQuery = text
                                }

                                Item { width: 1; height: LithicTokens.space.s5 }

                                Label {
                                    visible: settingsWin.shortcutQuery.trim().length > 0
                                        && settingsWin.filteredShortcutGroups.length === 0
                                    width: parent.width
                                    bottomPadding: LithicTokens.space.s5
                                    text: I18n.tr("No shortcuts match \u201c%1\u201d").arg(settingsWin.shortcutQuery.trim())
                                    typeRole: "body"
                                    inkRole: "fg2"
                                    wrapMode: Text.Wrap
                                    elide: Text.ElideNone
                                }

                                Repeater {
                                    id: shortcutSectionRepeater
                                    model: settingsWin.filteredShortcutGroups

                                    Section {
                                        id: shortcutSection
                                        required property var modelData
                                        required property int index
                                        property var rowMap: ({})
                                        property var riseReveal: shortcutRise
                                        function rowForId(id) { return rowMap[id] || null; }

                                        width: parent.width
                                        title: modelData.title
                                        ruled: true
                                        mark: "0" + (index + 1) + " / 0" + settingsWin.filteredShortcutGroups.length

                                        Reveal {
                                            id: shortcutRise
                                            item: shortcutSection
                                            order: Math.min(index, 8) + 1
                                        }

                                        Slab {
                                            width: parent.width
                                            group: true

                                            Column {
                                                width: parent.width

                                                Repeater {
                                                    model: shortcutSection.modelData.items
                                                    SettingRow {
                                                        id: scRow
                                                        required property var modelData
                                                        required property int index
                                                        width: parent.width
                                                        first: index === 0
                                                        last: index === shortcutSection.modelData.items.length - 1
                                                        title: modelData.label
                                                        highlighted: settingsWin.highlightRowId === modelData.id
                                                        Component.onCompleted: {
                                                            const next = Object.assign({}, shortcutSection.rowMap);
                                                            next[modelData.id] = scRow;
                                                            shortcutSection.rowMap = next;
                                                        }

                                                        ShortcutCaps {
                                                            keys: modelData.keys
                                                        }
                                                    }
                                                }
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }

                    ScrollRail {
                        flickable: bodyView
                        anchors.top: parent.top
                        anchors.bottom: parent.bottom
                        anchors.right: parent.right
                    }
                }
            }

            SettingsColophon {
                id: colophon
                visible: Tone.engraved
                anchors.right: parent.right
                anchors.rightMargin: 20
                anchors.bottom: parent.bottom
                anchors.bottomMargin: 6
                pageId: settingsWin.currentPage.id
            }
        }

        // Narrow window scrim + slide-out sidebar drawer, matching Hub.qml.
        Rectangle {
            anchors.fill: parent
            color: Lithic.scrim
            opacity: !scope.wide && settingsWin.drawerOpen ? 1 : 0
            visible: opacity > 0
            Behavior on opacity { NumberAnimation { duration: Tone.move } }
            MouseArea {
                anchors.fill: parent
                onClicked: settingsWin.drawerOpen = false
            }
        }

        SettingsSidebar {
            id: sidebar
            width: scope.sideWidth
            height: parent.height
            enabled: scope.wide || settingsWin.drawerOpen
            x: scope.wide || settingsWin.drawerOpen ? 0 : -width - 1
            currentTab: settingsWin.currentTab
            currentSection: settingsWin.currentSection
            outline: settingsWin.activeOutline
            pages: settingsWin.pageDefs
            searchIndex: settingsWin.searchEntries
            updateAvailable: Updater.updateAvailable
            versionText: "v" + Config.version
            onPageSelected: tab => settingsWin.openTab(tab)
            onSectionSelected: idx => settingsWin.scrollToSection(idx)
            onSearchPicked: entry => settingsWin.jumpToEntry(entry)
            Behavior on x {
                NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic }
            }
        }

        Confirm {
            id: refreshConfirm
            objectName: "refreshPreviewConfirm"
            overlayParent: scope
            title: I18n.tr("Refresh preview?")
            text: I18n.tr("Delete the cached preview for %1 and render it again?").arg(Files.basename(settingsWin.selectedPath))
            actionText: I18n.tr("Refresh")
            cancelText: I18n.tr("Cancel")
            onConfirmed: settingsWin.confirmRefreshOne()
        }

        Confirm {
            id: clearConfirm
            objectName: "clearCacheConfirm"
            overlayParent: scope
            title: I18n.tr("Clear thumbnail cache?")
            text: I18n.tr("Remove all cached previews and failure records? Previews will be generated again as you browse.")
            actionText: I18n.tr("Clear cache")
            cancelText: I18n.tr("Cancel")
            destructive: true
            onConfirmed: settingsWin.confirmClearCache()
        }
    }
}
