// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

Popover {
    id: popup
    objectName: "viewMenu"

    // Zero selects Grid. The List entries carry the requested count even
    // when fewer columns currently fit.
    signal chosen(int columns)
    signal chooseColumns()
    signal sortOrder(bool ascending)
    signal sortBy(string key)
    signal toggleHidden()
    signal togglePreview()
    signal toggleSide()
    signal refresh()
    signal undo()
    signal redo()
    signal showShortcuts()
    signal showSettings()
    signal showAbout()
    signal newTab()
    signal search()
    property bool sortAscending: true
    property bool showHidden: false
    property bool showPreview: false
    // Home and a small window have no room for it
    property bool canPreview: true
    property bool sideOpen: false
    property bool canUndo: false
    property bool canRedo: false
    property string undoLabel: I18n.tr("Undo")
    property string redoLabel: I18n.tr("Redo")
    readonly property int currentLayout: Config.currentLayout
    readonly property string layoutSummary: currentLayout === Config.detailsLayout ? I18n.tr("Details")
        : currentLayout === Config.daysLayout ? I18n.tr("By day")
        : currentLayout === Config.tilesLayout ? I18n.tr("Tiles") : I18n.tr("List")
    readonly property var sortTitles: ({
        name: I18n.tr("Name"), type: I18n.tr("Type"), size: I18n.tr("Size"), modified: I18n.tr("Modified"),
        owner: I18n.tr("Owner"), permissions: I18n.tr("Permissions")
    })
    // days have an order of their own
    readonly property bool byDay: currentLayout === Config.daysLayout
    readonly property string sortSummary: byDay ? I18n.tr("Newest first") : sortTitles[Config.sortKey] + (sortAscending ? " \u2191" : " \u2193")

    anchorItem: parent
    keysOpened: anchorItem && anchorItem.visualFocus
    closePolicy: T.Popup.CloseOnEscape | T.Popup.CloseOnPressOutsideParent
    onAboutToHide: {
        layouts.close();
        sizes.close();
        sortMenu.close();
    }

    Menu {
        id: mainMenu
        objectName: "viewMenuItems"
        // every row and its shortcut in one piece, as far as the window allows
        menuWidth: 360
        implicitHeight: Math.min(_itemsHeight + topPadding + bottomPadding,
            popup.anchorItem && popup.anchorItem.Window.window
                ? popup.anchorItem.Window.window.height - popup.anchorItem.height - 32 : 10000)
        readonly property string arrow: I18n.rtl ? "chevron_right" : "chevron_left"
        items: [{
            label: I18n.tr("New Tab"),
            glyph: "add",
            shortcut: "Ctrl+T",
            menuAction: "newTab"
        }, {
            label: I18n.tr("Layout"),
            glyph: arrow,
            shortcut: popup.layoutSummary,
            submenuIndex: 0
        }, {
            label: I18n.tr("View size"),
            glyph: arrow,
            shortcut: "Ctrl+Scroll · " + Config.sizeSummary,
            submenuIndex: 1
        }, {
            label: I18n.tr("Sort"),
            glyph: arrow,
            shortcut: popup.sortSummary,
            disabled: popup.byDay,
            submenuIndex: 2
        }, {
            label: I18n.tr("Search files..."),
            glyph: "search",
            shortcut: "Ctrl+Shift+F",
            menuAction: "search"
        }, {
            label: I18n.tr("Show hidden files"),
            // a blank keeps the words in line with the others
            glyph: popup.showHidden ? "check" : " ",
            shortcut: "Ctrl+H",
            menuAction: "toggleHidden"
        }, {
            label: popup.sideOpen ? I18n.tr("Close side bar") : I18n.tr("Expand side bar"),
            glyph: "side_navigation",
            shortcut: "F9",
            menuAction: "toggleSide"
        }, {
            label: I18n.tr("Details panel"),
            glyph: popup.showPreview ? "check" : " ",
            shortcut: "Ctrl+I",
            disabled: !popup.canPreview,
            menuAction: "togglePreview"
        }, {
            label: I18n.tr("Refresh"),
            glyph: "refresh",
            shortcut: "F5",
            menuAction: "refresh"
        }, { divider: true }, {
            label: popup.undoLabel,
            glyph: "undo",
            shortcut: "Ctrl+Z",
            disabled: !popup.canUndo,
            historyAction: "undo",
            menuAction: "undo"
        }, {
            label: popup.redoLabel,
            glyph: "redo",
            shortcut: "Ctrl+Shift+Z",
            disabled: !popup.canRedo,
            historyAction: "redo",
            menuAction: "redo"
        }, { divider: true }, {
            label: I18n.tr("Keyboard shortcuts"),
            glyph: "keyboard",
            shortcut: "Ctrl+/",
            menuAction: "shortcuts"
        }, {
            label: I18n.tr("Settings"),
            glyph: "settings",
            shortcut: "Ctrl+,",
            menuAction: "settings"
        }, {
            label: I18n.tr("About Ryofiles"),
            glyph: "info",
            about: true,
            menuAction: "about"
        }]
        function sideX(panelWidth) {
            return I18n.rtl ? width + Lithic.style.size.popoverAnchorGap
                            : -panelWidth - Lithic.style.size.popoverAnchorGap;
        }
        function showChoices(index, toggle) {
            // New Tab sits above Layout, so the three submenu rows start at 1.
            const panelIndex = index - 1;
            if (panelIndex < 0 || panelIndex > 2 || items[index].disabled) return;
            const panels = [layouts, sizes, sortMenu];
            const target = panels[panelIndex];
            for (let i = 0; i < panels.length; ++i) {
                if (i !== panelIndex) panels[i].close();
            }
            if (toggle) target.toggle();
            else target.open();
        }
        onTriggered: index => {
            const item = items[index];
            if (item.disabled) return;
            if (item.about) {
                popup.close();
                popup.showAbout();
            } else if (item.menuAction === "newTab") {
                popup.close();
                popup.newTab();
            } else if (item.menuAction === "search") {
                popup.close();
                popup.search();
            } else if (item.menuAction === "toggleHidden") {
                popup.close();
                popup.toggleHidden();
            } else if (item.menuAction === "toggleSide") {
                popup.close();
                popup.toggleSide();
            } else if (item.menuAction === "togglePreview") {
                popup.close();
                popup.togglePreview();
            } else if (item.menuAction === "refresh") {
                popup.close();
                popup.refresh();
            } else if (item.menuAction === "undo") {
                popup.close();
                popup.undo();
            } else if (item.menuAction === "redo") {
                popup.close();
                popup.redo();
            } else if (item.menuAction === "shortcuts") {
                popup.close();
                popup.showShortcuts();
            } else if (item.menuAction === "settings") {
                popup.close();
                popup.showSettings();
            } else {
                showChoices(index, true);
            }
        }
        Keys.onPressed: event => {
            if (event.key === (I18n.rtl ? Qt.Key_Right : Qt.Key_Left)) {
                showChoices(focusedIndex, false);
                event.accepted = true;
            }
        }

        // Panels open beside their row and leave the main menu in place.
        ViewSizePopup {
            id: sizes
            parent: mainMenu
            x: mainMenu.sideX(width)
            y: 2 * (Tone.menuItem + Tone.menuItemGap)
            closePolicy: T.Popup.CloseOnEscape | T.Popup.CloseOnPressOutsideParent
                | T.Popup.CloseMultiple
        }

        Popover {
            id: sortMenu
            objectName: "sortSubmenu"
            parent: mainMenu
            x: mainMenu.sideX(width)
            y: 3 * (Tone.menuItem + Tone.menuItemGap)
            closePolicy: T.Popup.CloseOnEscape | T.Popup.CloseOnPressOutsideParent
                | T.Popup.CloseMultiple

            Menu {
                objectName: "sortSubmenuItems"
                items: ["name", "type", "size", "modified"].map(key => ({
                    label: popup.sortTitles[key], sortKey: key, checked: Config.sortKey === key
                })).concat([{ divider: true }, {
                    label: I18n.tr("Ascending"),
                    ascending: true,
                    checked: popup.sortAscending
                }, {
                    label: I18n.tr("Descending"),
                    ascending: false,
                    checked: !popup.sortAscending
                }])
                Keys.onPressed: event => {
                    if (event.key === (I18n.rtl ? Qt.Key_Left : Qt.Key_Right)) {
                        sortMenu.close();
                        mainMenu.focusItem(3, true);
                        event.accepted = true;
                    }
                }
                onTriggered: index => {
                    const item = items[index];
                    popup.close();
                    if (item.sortKey) popup.sortBy(item.sortKey);
                    else popup.sortOrder(item.ascending);
                }
            }
        }

        Popover {
            id: layouts
            parent: mainMenu
            x: mainMenu.sideX(width)
            y: Tone.menuItem + Tone.menuItemGap
            closePolicy: T.Popup.CloseOnEscape | T.Popup.CloseOnPressOutsideParent
                | T.Popup.CloseMultiple

            Menu {
                items: {
                    const rows = [
                        option(Config.tilesLayout, I18n.tr("Tiles")),
                        option(Config.listLayout, I18n.tr("List")),
                        option(Config.daysLayout, I18n.tr("By day")),
                        option(Config.detailsLayout, I18n.tr("Details"))
                    ];
                    if (popup.currentLayout === Config.detailsLayout)
                        rows.push({ divider: true }, { label: I18n.tr("Choose columns"), glyph: "view_column" });
                    return rows;
                }

                function option(columns, label) {
                    return { columns: columns, label: label, glyph: Config.layoutGlyph(columns),
                             checked: popup.currentLayout === columns,
                             shortcut: "Ctrl+" + ([Config.tilesLayout, Config.listLayout, Config.daysLayout, Config.detailsLayout].indexOf(columns) + 1) };
                }

                Keys.onPressed: event => {
                    if (event.key === (I18n.rtl ? Qt.Key_Left : Qt.Key_Right)) {
                        layouts.close();
                        mainMenu.focusItem(1, true);
                        event.accepted = true;
                    }
                }
                onTriggered: index => {
                    const columns = items[index].columns;
                    popup.close();
                    if (columns === undefined) popup.chooseColumns();
                    else popup.chosen(columns);
                }
            }
        }
    }
}
