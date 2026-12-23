// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The one bar at the foot of the window: back and forward, and a field that
// finds files as you type or goes to a path that starts with / or ~. What just
// happened, what is being carried and running work show here too, so there is
// one place to look. It is slim at rest and grows upwards when it has more.
import QtQuick
import QtQuick.Templates as T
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
    property string path: ""
    // the search row is shown
    property bool open: false
    property bool canBack: false
    property bool canForward: false
    property string notice: ""
    property bool noticeIsError: false
    property bool noticeUndo: false
    // { mode, paths } while files wait to be pasted
    property var carried: null
    property bool canPaste: true
    property var tasks: []
    required property FileDrag transfer
    // the most room it may take
    property real room: 600
    property bool _syncingField: false

    readonly property alias searchField: field
    readonly property bool filterPopupVisible: filterPopup.visible
    readonly property int gap: LithicTokens.space.s1
    readonly property int activeFilterCount: chips.length
    // a path in the field goes somewhere, anything else is looked for
    readonly property bool goes: /^[~\/]/.test(field.text)
    readonly property bool telling: root.notice !== "" && !field.activeFocus && !root.open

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
    signal entered()
    signal wentTo(string path)
    signal back()
    signal forward()
    signal pasted()
    signal putDown()
    signal undone()
    signal noticeRead()
    signal dismissTask(int id)
    signal clearCompleted()

    function focusField(selectAll) {
        field.forceActiveFocus();
        if (selectAll) field.selectAll();
    }
    // the open folder's own path, ready to be changed
    function editPath() {
        root._put(root.path);
        root.focusField(true);
    }
    // one step out of the field: a search empties first, a path is left at once
    function leave() {
        if (field.text.length > 0 && !root.goes) return field.clear();
        root._put("");
        root.closeRequested();
    }
    function openFilterPopup() { filterPopup.open(); }
    function closeFilterPopup() { filterPopup.close(); }

    function _put(text) {
        if (field.text === text) return;
        root._syncingField = true;
        field.text = text;
        root._syncingField = false;
    }
    onQueryChanged: root._put(root.query)
    onPathChanged: if (root.goes) root._put(root.query)
    onOpenChanged: if (!open) filterPopup.close()
    Component.onCompleted: root._put(root.query)

    // ── its size ──
    readonly property int line: 34
    readonly property real more: (work.visible ? work.height + 8 : 0) + (root.open ? choices.height + 8 : 0)
    readonly property real wide: Math.min(root.room, root.open || field.activeFocus ? 500 : root.tasks.length ? 420
        : (root.telling ? Math.max(340, tale.implicitWidth + (undo.visible ? undo.width + 8 : 0) + 160) : 340) + (tray.visible ? tray.width : 0))
    Spring { id: broad; kind: "move"; target: root.wide; epsilon: 0.3; duration: 220 }
    Spring { id: high; kind: "move"; target: root.line + root.more; epsilon: 0.3; duration: 220 }
    implicitWidth: broad.value
    implicitHeight: high.value

    component Way: Plaque {
        part: "iconButton"
        kind: "quiet"
        width: 28
        height: 28
        anchors.verticalCenter: parent.verticalCenter
        focusPolicy: Qt.NoFocus
    }

    CutRect {
        id: plate
        anchors.fill: parent
        part: "search"
        fill: Lithic.mix(Tone.side, Lithic.fg, (Lithic.dark ? 0.1 : 0.06) + (field.activeFocus ? 0.02 : touch.hovered ? 0.015 : 0))
        strokeWidth: 1
        strokeColor: field.activeFocus ? Lithic.alpha(Tone.accent, 0.7) : Tone.paneStroke
        ChiselColorBehavior on fill { duration: Lithic.style.motion.hoverIn }
        ChiselColorBehavior on strokeColor { duration: Lithic.style.motion.hoverIn }
        // it never lets a press through to the files behind
        MouseArea { anchors.fill: parent; acceptedButtons: Qt.AllButtons; onClicked: root.focusField(false); onWheel: event => event.accepted = true }
        HoverHandler { id: touch }
    }

    Item {
        anchors.fill: parent
        clip: true

        // ── running work ──
        OperationProgress {
            id: work
            visible: root.tasks.length > 0
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.margins: 10
            anchors.bottom: root.open ? choices.top : row.top
            anchors.bottomMargin: root.open ? 8 : 0
            height: implicitHeight
            tasks: root.tasks
            onDismiss: id => root.dismissTask(id)
            onClearCompleted: root.clearCompleted()
        }

        // ── where to look, and what for ──
        Flow {
            id: choices
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.margins: 13
            anchors.bottom: row.top
            anchors.bottomMargin: 2
            spacing: root.gap
            opacity: root.open ? 1 : 0
            visible: opacity > 0
            enabled: root.open
            Behavior on opacity { NumberAnimation { duration: Tone.quick } }

            Segmented {
                objectName: "searchScope"
                model: [I18n.tr("Here"), I18n.tr("Everywhere")]
                currentIndex: root.scope === "everywhere" ? 1 : 0
                accessibleName: I18n.tr("Search scope")
                onActivated: index => root.scopeRequested(index === 0 ? "here" : "everywhere")
            }
            Repeater {
                model: root.chips
                delegate: Filters {
                    required property var modelData
                    objectName: "searchChip-" + modelData.key
                    model: [modelData.label]
                    currentIndex: 0
                    accessibleName: modelData.label
                    onActivated: index => {
                        root.filterOpened();
                        filterPopup.open();
                    }
                }
            }
        }

        // ── the slim line itself ──
        Item {
            id: row
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            anchors.leftMargin: 5
            anchors.rightMargin: 5
            height: root.line

            Row {
                id: ways
                anchors.left: parent.left
                height: parent.height
                Way { glyph: "arrow_back"; accessibleName: I18n.tr("Back"); enabled: root.canBack; onClicked: root.back() }
                Way { glyph: "arrow_forward"; accessibleName: I18n.tr("Forward"); enabled: root.canForward; onClicked: root.forward() }
            }

            Glyph {
                id: sign
                anchors.left: ways.right
                anchors.leftMargin: 8
                anchors.verticalCenter: parent.verticalCenter
                size: 17
                name: root.telling ? (root.noticeIsError ? "error" : "check") : root.goes ? "arrow_forward" : "search"
                ink: root.telling && root.noticeIsError ? Lithic.jasper : root.telling || field.activeFocus ? Tone.accent : Lithic.fg3
            }

            T.TextField {
                id: field
                objectName: "searchField"
                anchors.left: sign.right
                anchors.leftMargin: 8
                anchors.right: ends.left
                anchors.rightMargin: 6
                height: parent.height
                opacity: root.telling ? 0 : 1
                verticalAlignment: TextInput.AlignVCenter
                clip: true
                color: Lithic.fg
                selectionColor: Lithic.sel
                selectedTextColor: Lithic.onSel
                font.family: Lithic.font.sans
                font.pixelSize: 13
                selectByMouse: true
                Accessible.name: I18n.tr("Find files or go to a path")
                Label {
                    anchors.verticalCenter: parent.verticalCenter
                    width: parent.width
                    horizontalAlignment: Text.AlignLeft
                    visible: field.text === "" && field.preeditText === ""
                    text: I18n.tr("Find, or go to a path")
                    typeRole: "detail"
                    inkRole: "fg3"
                    elide: Text.ElideRight
                }
                onTextChanged: {
                    if (root._syncingField) return;
                    if (!root.goes) root.queryEdited(field.text);
                    else if (root.query !== "") root.queryEdited("");
                }
                onActiveFocusChanged: {
                    if (activeFocus) {
                        root.noticeRead();
                        root.entered();
                    } else if (root.goes) {
                        // an abandoned path must not stay in the field
                        root._put(root.query);
                    }
                }
                function go() {
                    if (!root.goes) return root.submitted();
                    const typed = field.text;
                    root._put("");
                    root.wentTo(typed);
                }
                Keys.onReturnPressed: field.go()
                Keys.onEnterPressed: field.go()
                Keys.onDownPressed: event => {
                    if (!root.goes) root.submitted();
                    event.accepted = true;
                }
                Keys.onEscapePressed: event => {
                    root.leave();
                    event.accepted = true;
                }
            }

            // what just happened takes the field's place until the field is wanted
            Label {
                id: tale
                anchors.left: field.left
                anchors.right: undo.visible ? undo.left : field.right
                anchors.rightMargin: undo.visible ? 8 : 0
                anchors.verticalCenter: parent.verticalCenter
                visible: root.telling
                text: root.notice
                typeRole: "detail"
                inkRole: root.noticeIsError ? "jasper" : "fg"
                elide: Text.ElideRight
                MouseArea { anchors.fill: parent; cursorShape: Qt.IBeamCursor; onClicked: root.focusField(false) }
            }
            Plaque {
                id: undo
                objectName: "noticeUndo"
                visible: root.telling && root.noticeUndo
                anchors.right: field.right
                anchors.verticalCenter: parent.verticalCenter
                small: true
                height: 26
                kind: "tonal"
                text: I18n.tr("Undo")
                focusPolicy: Qt.NoFocus
                onClicked: root.undone()
            }

            Row {
                id: ends
                anchors.right: parent.right
                height: parent.height
                spacing: 2

                // files that wait to be put somewhere
                Row {
                    id: tray
                    objectName: "carried"
                    visible: root.carried !== null && !root.open && !field.activeFocus
                    height: parent.height
                    spacing: 6
                    rightPadding: 2
                    Glyph {
                        anchors.verticalCenter: parent.verticalCenter
                        name: root.carried && root.carried.mode === "cut" ? "content_cut" : "content_copy"
                        size: 15
                        ink: Lithic.fg2
                    }
                    Label {
                        anchors.verticalCenter: parent.verticalCenter
                        typeRole: "label"
                        text: !root.carried ? "" : root.carried.paths.length === 1 ? I18n.tr("1 file") : I18n.tr("%1 files").arg(root.carried.paths.length)
                    }
                    Plaque {
                        objectName: "pasteHere"
                        anchors.verticalCenter: parent.verticalCenter
                        small: true
                        height: 26
                        kind: "gold"
                        enabled: root.canPaste
                        text: root.carried && root.carried.mode === "cut" ? I18n.tr("Move here") : I18n.tr("Paste here")
                        focusPolicy: Qt.NoFocus
                        onClicked: root.pasted()
                    }
                    Way { objectName: "putDown"; visible: !root.telling; glyph: "close"; accessibleName: I18n.tr("Put down"); onClicked: root.putDown() }
                }

                Way {
                    id: filterButton
                    objectName: "searchFilterButton"
                    visible: root.open
                    kind: root.activeFilterCount > 0 ? "gold" : "quiet"
                    glyph: "tune"
                    accessibleName: I18n.tr("Search filters")
                    onClicked: {
                        if (filterPopup.visible) filterPopup.close();
                        else {
                            root.filterOpened();
                            filterPopup.open();
                        }
                    }
                }
                Way {
                    objectName: "searchCloseButton"
                    visible: root.open || root.telling
                    glyph: "close"
                    accessibleName: root.open ? I18n.tr("Quit searching") : I18n.tr("Dismiss")
                    onClicked: root.open ? root.closeRequested() : root.noticeRead()
                }
            }
        }
    }

    // dropping on the bar puts files in the open folder
    FileDropArea {
        anchors.fill: parent
        transfer: root.transfer
        folder: root.path.startsWith("/") ? root.path : ""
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
