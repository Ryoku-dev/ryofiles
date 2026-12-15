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
    signal undo()
    signal redo()
    signal showAbout()
    property bool canUndo: false
    property bool canRedo: false
    property string undoLabel: I18n.tr("Undo")
    property string redoLabel: I18n.tr("Redo")
    readonly property int currentLayout: Config.currentLayout
    readonly property string layoutSummary: currentLayout === Config.detailsLayout ? I18n.tr("Details")
        : currentLayout === 0 ? I18n.tr("Grid")
        : currentLayout === 1 ? I18n.tr("1 column") : I18n.tr("%1 columns").arg(currentLayout)

    anchorItem: parent
    keysOpened: anchorItem && anchorItem.visualFocus
    closePolicy: T.Popup.CloseOnEscape | T.Popup.CloseOnPressOutsideParent
    onAboutToHide: {
        layouts.close();
        sizes.close();
    }

    Menu {
        id: mainMenu
        objectName: "viewMenuItems"
        readonly property string arrow: I18n.rtl ? "chevron_right" : "chevron_left"
        items: [{
            label: I18n.tr("Layout"),
            glyph: arrow,
            shortcut: popup.layoutSummary
        }, {
            label: I18n.tr("View size"),
            glyph: arrow,
            shortcut: Config.sizeSummary
        }, { divider: true }, {
            label: popup.undoLabel,
            glyph: "undo",
            shortcut: "Ctrl+Z",
            disabled: !popup.canUndo,
            historyAction: "undo"
        }, {
            label: popup.redoLabel,
            glyph: "redo",
            shortcut: "Ctrl+Shift+Z",
            disabled: !popup.canRedo,
            historyAction: "redo"
        }, { divider: true }, {
            label: I18n.tr("About Ryofiles"),
            glyph: "info",
            about: true
        }]
        function sideX(panelWidth) {
            return I18n.rtl ? width + Lithic.style.size.popoverAnchorGap
                            : -panelWidth - Lithic.style.size.popoverAnchorGap;
        }
        function showChoices(index, toggle) {
            if (index !== 0 && index !== 1) return;
            const target = index === 1 ? sizes : layouts;
            const other = index === 1 ? layouts : sizes;
            other.close();
            if (toggle) target.toggle();
            else target.open();
        }
        onTriggered: index => {
            const item = items[index];
            if (item.disabled) return;
            if (item.about) {
                popup.close();
                popup.showAbout();
            } else if (item.historyAction === "undo") {
                popup.close();
                popup.undo();
            } else if (item.historyAction === "redo") {
                popup.close();
                popup.redo();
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

        // Both panels open beside their row and leave the main menu in place.
        ViewSizePopup {
            id: sizes
            parent: mainMenu
            x: mainMenu.sideX(width)
            y: Tone.menuItem + Tone.menuItemGap
            closePolicy: T.Popup.CloseOnEscape | T.Popup.CloseOnPressOutsideParent
                | T.Popup.CloseMultiple
        }

        Popover {
            id: layouts
            parent: mainMenu
            x: mainMenu.sideX(width)
            y: 0
            closePolicy: T.Popup.CloseOnEscape | T.Popup.CloseOnPressOutsideParent
                | T.Popup.CloseMultiple

            Menu {
                items: {
                    const rows = [
                        option(0, I18n.tr("Grid view")),
                        option(1, I18n.tr("List (1 column)")),
                        option(2, I18n.tr("List (2 columns)")),
                        option(3, I18n.tr("List (3 columns)")),
                        option(Config.detailsLayout, I18n.tr("Details"))
                    ];
                    if (popup.currentLayout === Config.detailsLayout)
                        rows.push({ divider: true }, { label: I18n.tr("Choose columns"), glyph: "view_column" });
                    return rows;
                }

                function option(columns, label) {
                    return { columns: columns, label: label, glyph: Config.layoutGlyph(columns),
                             checked: popup.currentLayout === columns };
                }

                Keys.onPressed: event => {
                    if (event.key === (I18n.rtl ? Qt.Key_Left : Qt.Key_Right)) {
                        layouts.close();
                        mainMenu.focusItem(0, true);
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
