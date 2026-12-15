// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Dolphin-style search bar shown above the file list pane: a search field with
// clear, filter and close actions, a Here / Everywhere scope row and chips for
// active filters. Text edits are debounced by the window; Enter and Down commit
// immediately and move focus to the listing.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/search.js" as FileSearch

Item {
    id: root
    objectName: "searchBar"

    property string query: ""
    property var filters: ({ type: "any", minSize: "", maxSize: "", date: "any", content: "" })
    property string scope: "here"
    property bool _syncingField: false

    readonly property alias searchField: searchField
    readonly property bool filterPopupVisible: filterPopup.visible
    readonly property int padding: LithicTokens.space.s2
    readonly property int gap: LithicTokens.space.s1
    readonly property int activeFilterCount: chips.length

    readonly property var typeValues: ["any", "file", "dir", "link", "text", "image", "audio", "video", "archive", "document"]
    readonly property var typeLabels: [
        I18n.tr("Any type"), I18n.tr("Files"), I18n.tr("Folders"), I18n.tr("Links"),
        I18n.tr("Text"), I18n.tr("Images"), I18n.tr("Audio"), I18n.tr("Video"),
        I18n.tr("Archives"), I18n.tr("Documents")
    ]
    readonly property var dateValues: ["any", "today", "7d", "30d", "year"]
    readonly property var dateLabels: [
        I18n.tr("Any time"), I18n.tr("Today"), I18n.tr("Last 7 days"),
        I18n.tr("Last 30 days"), I18n.tr("This year")
    ]

    readonly property var chips: {
        const f = root.filters || {};
        const out = [];
        const content = String(f.content || "").trim();
        if (content !== "") out.push({ key: "content", label: I18n.tr("Text: %1").arg(content) });
        const typeIndex = root.typeValues.indexOf(String(f.type || "any"));
        if (typeIndex > 0) out.push({ key: "type", label: root.typeLabels[typeIndex] });
        const dateIndex = root.dateValues.indexOf(String(f.date || "any"));
        if (dateIndex > 0) out.push({ key: "date", label: root.dateLabels[dateIndex] });
        const minSize = String(f.minSize || "").trim();
        if (minSize !== "") out.push({ key: "min", label: I18n.tr("Min %1 MB").arg(minSize) });
        const maxSize = String(f.maxSize || "").trim();
        if (maxSize !== "") out.push({ key: "max", label: I18n.tr("Max %1 MB").arg(maxSize) });
        return out;
    }

    signal queryEdited(string text)
    signal submitted()
    signal closeRequested()
    signal scopeRequested(string scope)
    signal filtersEdited(var filters)
    signal filterOpened()

    function focusField(selectAll) {
        searchField.forceActiveFocus();
        if (selectAll) searchField.selectAll();
    }

    function openFilterPopup() {
        filterPopup.open();
    }

    function closeFilterPopup() {
        filterPopup.close();
    }

    function _syncField() {
        if (searchField.text === root.query) return;
        root._syncingField = true;
        searchField.text = root.query;
        root._syncingField = false;
    }

    onQueryChanged: root._syncField()
    onVisibleChanged: if (!visible) filterPopup.close()
    Component.onCompleted: {
        root._syncingField = true;
        searchField.text = root.query;
        root._syncingField = false;
    }

    Keys.onEscapePressed: event => {
        if (searchField.text.length > 0) {
            searchField.clear();
        } else {
            root.closeRequested();
        }
        event.accepted = true;
    }

    implicitHeight: contentColumn.implicitHeight + 2 * root.padding

    CutRect {
        anchors.fill: parent
        part: "pane"
        fill: Tone.pane
        strokeColor: Tone.paneStroke
        strokeWidth: 1
    }

    Column {
        id: contentColumn
        x: root.padding
        y: root.padding
        width: parent.width - 2 * root.padding
        spacing: root.gap

        Row {
            id: topRow
            width: parent.width
            spacing: root.gap

            Search {
                id: searchField
                objectName: "searchField"
                width: Math.max(0, parent.width - filterButton.width - closeButton.width
                    - 2 * parent.spacing)
                height: Tone.fieldHeight
                glyph: "search"
                placeholderText: I18n.tr("Search...")
                accessibleName: I18n.tr("Search files")
                onTextChanged: {
                    if (root._syncingField) return;
                    root.queryEdited(searchField.text);
                }
                Keys.onReturnPressed: root.submitted()
                Keys.onEnterPressed: root.submitted()
                Keys.onDownPressed: event => {
                    root.submitted();
                    event.accepted = true;
                }
            }

            Plaque {
                id: filterButton
                objectName: "searchFilterButton"
                width: height
                height: Tone.fieldHeight
                kind: root.activeFilterCount > 0 ? "gold" : "quiet"
                glyph: "tune"
                accessibleName: I18n.tr("Search filters")
                focusPolicy: Qt.NoFocus
                onClicked: {
                    if (filterPopup.visible) filterPopup.close();
                    else {
                        root.filterOpened();
                        filterPopup.open();
                    }
                }
            }

            Plaque {
                id: closeButton
                objectName: "searchCloseButton"
                width: height
                height: Tone.fieldHeight
                kind: "quiet"
                glyph: "close"
                accessibleName: I18n.tr("Quit searching")
                focusPolicy: Qt.NoFocus
                onClicked: root.closeRequested()
            }
        }

        Flow {
            id: secondRow
            width: parent.width
            spacing: root.gap

            Plaque {
                objectName: "searchHereButton"
                small: true
                kind: root.scope === "here" ? "gold" : "quiet"
                text: I18n.tr("Here")
                accessibleName: I18n.tr("Search here")
                focusPolicy: Qt.NoFocus
                onClicked: root.scopeRequested("here")
            }

            Plaque {
                objectName: "searchEverywhereButton"
                small: true
                kind: root.scope === "everywhere" ? "gold" : "quiet"
                text: I18n.tr("Everywhere")
                accessibleName: I18n.tr("Search everywhere")
                focusPolicy: Qt.NoFocus
                onClicked: root.scopeRequested("everywhere")
            }

            Repeater {
                model: root.chips
                delegate: Plaque {
                    required property var modelData
                    objectName: "searchChip-" + modelData.key
                    small: true
                    kind: "quiet"
                    text: modelData.label
                    accessibleName: modelData.label
                    focusPolicy: Qt.NoFocus
                    onClicked: {
                        root.filterOpened();
                        filterPopup.open();
                    }
                }
            }
        }
    }

    SearchFilterPopup {
        id: filterPopup
        parent: filterButton
        anchorItem: filterButton
        opener: filterButton
        filters: root.filters
        onFiltersEdited: filters => root.filtersEdited(filters)
    }
}
