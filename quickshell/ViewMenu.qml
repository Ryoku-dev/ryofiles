import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

Popover {
    id: popup

    // Zero selects Grid. The List entries carry the requested count even
    // when fewer columns currently fit.
    signal chosen(int columns)
    signal chooseColumns()
    readonly property int currentLayout: Config.currentLayout
    readonly property string layoutSummary: currentLayout === Config.detailsLayout ? I18n.tr("Details")
        : currentLayout === 0 ? I18n.tr("Grid")
        : currentLayout === 1 ? I18n.tr("1 column") : I18n.tr("%1 columns").arg(currentLayout)

    anchorItem: parent
    keysOpened: anchorItem && anchorItem.visualFocus
    closePolicy: T.Popup.CloseOnEscape | T.Popup.CloseOnPressOutsideParent
    onAboutToHide: layouts.close()

    Menu {
        id: mainMenu
        items: [{
            label: I18n.tr("Layout"),
            glyph: I18n.rtl ? "chevron_right" : "chevron_left",
            shortcut: popup.layoutSummary
        }]
        onTriggered: layouts.visible ? layouts.close() : layouts.open()
        Keys.onPressed: event => {
            if (event.key === (I18n.rtl ? Qt.Key_Right : Qt.Key_Left)) {
                layouts.open();
                event.accepted = true;
            }
        }

        // Keep the parent row fixed while the choices open beside it. The
        // toolbar sits at the opposite edge in right-to-left layouts.
        Popover {
            id: layouts
            parent: mainMenu
            x: I18n.rtl ? mainMenu.width + LithicTokens.size.popoverAnchorGap
                        : -width - LithicTokens.size.popoverAnchorGap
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
