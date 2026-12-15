// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Dolphin-style filter popup for the search bar: content, type, modified date
// and size filters. Edits validate locally and reach the backend through the
// bar's filtersEdited signal.
import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/search.js" as FileSearch

Popover {
    id: popup
    objectName: "searchFilterPopup"

    property var filters: ({ type: "any", minSize: "", maxSize: "", date: "any", content: "" })
    property string failure: ""
    property bool _loading: false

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

    signal filtersEdited(var filters)

    menuFocus: false
    closePolicy: T.Popup.CloseOnEscape | T.Popup.CloseOnPressOutsideParent

    function load() {
        const f = popup.filters || {};
        popup._loading = true;
        popup.failure = "";
        contentField.text = f.content || "";
        minSizeField.text = f.minSize || "";
        maxSizeField.text = f.maxSize || "";
        const typeIndex = popup.typeValues.indexOf(f.type || "any");
        typePicker.currentIndex = typeIndex >= 0 ? typeIndex : 0;
        const dateIndex = popup.dateValues.indexOf(f.date || "any");
        datePicker.currentIndex = dateIndex >= 0 ? dateIndex : 0;
        popup._loading = false;
        applyTimer.stop();
    }

    function schedule() {
        if (popup._loading) return;
        popup.failure = "";
        applyTimer.restart();
    }

    function applyNow() {
        applyTimer.stop();
        const minSize = FileSearch.parseSizeMB(minSizeField.text);
        const maxSize = FileSearch.parseSizeMB(maxSizeField.text);
        if (minSize < 0 || maxSize < 0) {
            popup.failure = I18n.tr("Enter sizes in MB as numbers, for example 1.5");
            return;
        }
        if (maxSize > 0 && minSize > maxSize) {
            popup.failure = I18n.tr("Maximum size must be at least minimum size");
            return;
        }
        popup.failure = "";
        popup.filtersEdited({
            type: popup.typeValues[typePicker.currentIndex] || "any",
            minSize: minSizeField.text.trim(),
            maxSize: maxSizeField.text.trim(),
            date: popup.dateValues[datePicker.currentIndex] || "any",
            content: contentField.text.trim()
        });
    }

    function clearFilters() {
        popup._loading = true;
        contentField.text = "";
        minSizeField.text = "";
        maxSizeField.text = "";
        typePicker.currentIndex = 0;
        datePicker.currentIndex = 0;
        popup._loading = false;
        popup.failure = "";
        applyTimer.stop();
        popup.filtersEdited(FileSearch.emptyFilters());
    }

    onAboutToShow: popup.load()
    onOpened: contentField.forceActiveFocus()
    onAboutToHide: applyTimer.stop()

    Timer {
        id: applyTimer
        interval: 300
        repeat: false
        onTriggered: popup.applyNow()
    }

    CutRect {
        implicitWidth: Math.max(Lithic.style.size.menuWidthMin, 320)
        implicitHeight: controls.implicitHeight + 2 * LithicTokens.space.s3
        part: "menu"
        shadow: "menu"
        fill: Tone.menuFill
        strokeColor: Tone.menuStroke
        strokeWidth: LithicTokens.size.hairline

        Column {
            id: controls
            anchors.centerIn: parent
            width: parent.width - 2 * LithicTokens.space.s2
            spacing: LithicTokens.space.s2

            Label {
                text: I18n.tr("Search filters")
                typeRole: "row"
            }

            TextField {
                id: contentField
                objectName: "searchContent"
                width: parent.width
                label: I18n.tr("Text contains")
                placeholderText: I18n.tr("Searches text files up to 8 MB")
                onTextChanged: popup.schedule()
                onAccepted: popup.applyNow()
                onEditingFinished: if (popup.visible) popup.applyNow()
            }

            Row {
                width: parent.width
                spacing: LithicTokens.space.s2

                TextField {
                    id: minSizeField
                    objectName: "searchMinSize"
                    width: Math.max(0, (parent.width - parent.spacing) / 2)
                    label: I18n.tr("Minimum size (MB)")
                    placeholderText: I18n.tr("Any")
                    onTextChanged: popup.schedule()
                    onAccepted: popup.applyNow()
                    onEditingFinished: if (popup.visible) popup.applyNow()
                }

                TextField {
                    id: maxSizeField
                    objectName: "searchMaxSize"
                    width: Math.max(0, (parent.width - parent.spacing) / 2)
                    label: I18n.tr("Maximum size (MB)")
                    placeholderText: I18n.tr("Any")
                    onTextChanged: popup.schedule()
                    onAccepted: popup.applyNow()
                    onEditingFinished: if (popup.visible) popup.applyNow()
                }
            }

            Picker {
                id: typePicker
                objectName: "searchType"
                width: parent.width
                label: I18n.tr("Type")
                options: popup.typeLabels
                currentIndex: 0
                onActivated: popup.applyNow()
            }

            Picker {
                id: datePicker
                objectName: "searchDate"
                width: parent.width
                label: I18n.tr("Modified")
                options: popup.dateLabels
                currentIndex: 0
                onActivated: popup.applyNow()
            }

            Label {
                objectName: "searchFilterFailure"
                width: parent.width
                text: popup.failure
                visible: text.length > 0
                textFormat: Text.PlainText
                wrapMode: Text.Wrap
                elide: Text.ElideNone
                typeRole: "body"
                inkRole: "jasper"
            }

            Plaque {
                objectName: "searchClearFiltersButton"
                small: true
                kind: "quiet"
                glyph: "close"
                text: I18n.tr("Clear filters")
                accessibleName: I18n.tr("Clear filters")
                onClicked: popup.clearFilters()
            }
        }
    }
}
