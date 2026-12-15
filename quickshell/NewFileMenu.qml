// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Switch lists in place so Show More keeps the same footprint.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

FileSubmenu {
    id: types
    objectName: "newFileMenu"
    property bool more: false
    height: Math.min(implicitHeight, paneHeight, 7 * Tone.menuItem
                     + LithicTokens.size.hairline + 2 * Tone.menuPad
                     + 7 * Tone.menuItemGap)
    onVisibleChanged: if (!visible) more = false

    function option(label, extension) {
        return { label: label, extension: extension, action: extension || "empty" };
    }

    function toggleMore() {
        more = !more;
        focusRow(more ? items.findIndex(item => item.action) : items.length - 1);
    }

    items: {
        if (!more) return [
            option(I18n.tr("Text File"), ".txt"),
            option(I18n.tr("Empty File"), ""),
            option(I18n.tr("Word"), ".docx"),
            option(I18n.tr("Excel"), ".xlsx"),
            option(I18n.tr("Markdown"), ".md"),
            option(I18n.tr("CSV"), ".csv"),
            { divider: true },
            { label: I18n.tr("Show More"), glyph: "expand_more", toggle: toggleMore }
        ];
        return [
            { label: I18n.tr("Show Less"), glyph: "expand_less", toggle: toggleMore },
            { divider: true },
            option(I18n.tr("JSON"), ".json"),
            option(I18n.tr("YAML"), ".yaml"),
            option(I18n.tr("XML"), ".xml"),
            option(I18n.tr("INI"), ".ini"),
            { divider: true },
            option(I18n.tr("HTML"), ".html"),
            option(I18n.tr("CSS"), ".css"),
            option(I18n.tr("JavaScript"), ".js"),
            option(I18n.tr("TypeScript"), ".ts"),
            option(I18n.tr("Python"), ".py"),
            option(I18n.tr("Shell Script"), ".sh"),
            option(I18n.tr("SQL"), ".sql")
        ];
    }
}
