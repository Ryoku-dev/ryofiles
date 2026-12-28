// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The one bar at the foot of the window: back and forward, and a field that
// finds files as you type or goes to a path, like Code/shop, /etc or ~. What just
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
    property string path: ""
    // the search row is shown
    property bool open: false
    // its answer is up, and it lies at the foot of that
    property bool asking: false
    // what the filters popup hangs from
    property Item tuner: null
    property bool canBack: false
    property bool canForward: false
    property string notice: ""
    property bool noticeIsError: false
    property bool noticeUndo: false
    // { mode, paths } while files wait to be pasted
    property var carried: null
    property bool canPaste: true
    property var tasks: []
    property real nowMs: Date.now()
    // false against a backend that cannot pause
    property bool canPause: true
    // a button of the work panel has the keys
    readonly property bool workHasKeys: work.hasKeys
    required property FileDrag transfer
    required property Shelf shelf
    // the shelf is open beside the files
    property bool shelfOpen: false
    // the most room it may take
    property real room: 600
    property bool _syncingField: false

    readonly property alias searchField: field
    readonly property bool filterPopupVisible: filterPopup.visible
    readonly property int activeFilterCount: chips.length
    // what is being typed at the files, to go to a name
    property string typing: ""
    // a path in the field goes somewhere, anything else is looked for
    readonly property bool goes: /^~|\//.test(field.text)
    // Results over the files hold the line in the bar, and still say what Undo takes back.
    readonly property bool telling: root.notice !== "" && !field.activeFocus && (!root.open || root.noticeUndo && !root.asking)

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
    // the results on the sheet, or the first of them at once
    signal submitted()
    // Down in an empty field
    signal lowered()
    signal firstWanted()
    signal closeRequested()
    signal filtersEdited(var filters)
    signal filterOpened()
    signal entered()
    signal wentTo(string path)
    signal back()
    signal forward()
    signal pasted()
    signal putDown()
    signal undone()
    signal shelfWanted()
    signal kept(var paths)
    signal noticeRead()
    // Tab goes to the Keep button of the sheet when there is one
    property bool keepable: false
    signal keepFocusWanted()
    signal dismissTask(int id)
    signal pauseTask(int id, bool on)
    signal pauseAll(bool on)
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
    // "/" and "~" begin a path from anywhere in the window
    function startPath(text) {
        root._put(text);
        root.focusField(false);
        field.cursorPosition = text.length;
    }
    // one step out of the field: a search empties first, a path is left at once
    function leave() {
        if (field.text.length > 0 && !root.goes) return field.clear();
        root._put("");
        root.closeRequested();
    }
    function openFilterPopup() { root.filterOpened(); filterPopup.open(); }
    function toggleFilterPopup() { filterPopup.visible ? filterPopup.close() : root.openFilterPopup(); }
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
    // however tall it grows, its corners stay those of the slim line
    readonly property real corner: Lithic.partCorner("search", root.width, root.line)
    readonly property real more: (work.visible && !root.asking ? work.height + 18 : 0)
    readonly property real wide: Math.min(root.room, root.asking || field.activeFocus ? 596 : root.open ? 460
        : root.tasks.length && !root.telling ? 420
        : (root.telling ? Math.max(root.tasks.length ? 420 : 380, tale.implicitWidth + (undo.visible ? undo.width + 8 : 0) + 160) : 380) + (tray.visible ? tray.width : 0)
            + (stack.visible ? stack.width : 0))
    // while files are dragged the bar is the way onto the shelf
    readonly property bool offers: root.transfer.active && !root.asking && !root.shelfOpen
    Spring { id: broad; kind: "move"; target: root.wide; epsilon: 0.3; duration: 220 }
    Spring { id: high; kind: "move"; target: root.line + root.more + (root.offers ? 14 : 0); epsilon: 0.3; duration: 220 }
    implicitWidth: broad.value
    implicitHeight: high.value

    component Way: T.AbstractButton {
        id: way
        property string glyph: ""
        property string accessibleName: ""
        width: 28
        height: 28
        anchors.verticalCenter: parent ? parent.verticalCenter : undefined
        hoverEnabled: true
        focusPolicy: Qt.NoFocus
        Accessible.name: accessibleName
        opacity: enabled ? 1 : 0.32
        HoverHandler { cursorShape: Qt.PointingHandCursor }
        background: CutRect {
            part: "iconButton"
            fill: way.hovered ? Tone.raised : "transparent"
            Behavior on fill { ColorAnimation { duration: Tone.quick } }
        }
        contentItem: Item {
            scale: way.down ? 0.86 : way.hovered ? 1.1 : 1
            Behavior on scale { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutBack } }
            Sign { anchors.centerIn: parent; name: way.glyph; size: 18; ink: way.hovered ? Lithic.fg : Lithic.fg2 }
        }
    }

    CutRect {
        id: plate
        anchors.fill: parent
        part: "search"
        cut: root.corner
        fill: Lithic.mix(Tone.side, Lithic.fg, (Lithic.dark ? 0.12 : 0.07) + (root.asking ? 0.08 : touch.hovered ? 0.015 : 0))
        ChiselColorBehavior on fill { duration: Lithic.style.motion.hoverIn }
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
            visible: root.tasks.length > 0 && !root.asking
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.margins: 10
            anchors.bottom: row.top
            height: implicitHeight
            tasks: root.tasks
            nowMs: root.nowMs
            canPause: root.canPause
            onDismiss: id => root.dismissTask(id)
            onPauseWanted: (id, on) => root.pauseTask(id, on)
            onPauseAll: on => root.pauseAll(on)
            onClearCompleted: root.clearCompleted()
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
            opacity: 1 - offer.opacity

            Row {
                id: ways
                anchors.left: parent.left
                height: parent.height
                Way { glyph: I18n.rtl ? "forward" : "back"; accessibleName: I18n.tr("Back"); enabled: root.canBack; onClicked: root.back() }
                Way { glyph: I18n.rtl ? "back" : "forward"; accessibleName: I18n.tr("Forward"); enabled: root.canForward; onClicked: root.forward() }
            }

            Sign {
                id: sign
                anchors.left: ways.right
                anchors.leftMargin: 8
                anchors.verticalCenter: parent.verticalCenter
                size: 18
                name: root.telling ? (root.noticeIsError ? "error" : "check") : root.goes ? "go" : "search"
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
                font.pixelSize: 14
                selectByMouse: true
                Accessible.name: I18n.tr("Find, go to, or ask")
                Label {
                    anchors.verticalCenter: parent.verticalCenter
                    width: parent.width
                    horizontalAlignment: Text.AlignLeft
                    visible: field.text === "" && field.preeditText === ""
                    text: root.typing || I18n.tr("Find, go to, or ask")
                    typeRole: "detail"
                    inkRole: root.typing ? "fg" : "fg3"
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
                    } else {
                        // an abandoned path must not stay in the field
                        if (root.goes) root._put(root.query);
                    }
                }
                function go() {
                    if (!root.goes) return root.firstWanted();
                    // "/" opened the field, and "~" begins a path as well
                    const typed = field.text.replace(/^\/~(?=\/|$)/, "~");
                    root._put("");
                    root.wentTo(typed);
                }
                Keys.onTabPressed: event => {
                    event.accepted = root.keepable;
                    if (root.keepable) root.keepFocusWanted();
                }
                Keys.onReturnPressed: field.go()
                Keys.onEnterPressed: field.go()
                Keys.onDownPressed: event => {
                    if (field.text === "") root.lowered();
                    else if (!root.goes) root.submitted();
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
                objectName: "noticeWords"
                anchors.left: field.left
                anchors.right: undo.visible ? undo.left : field.right
                anchors.rightMargin: undo.visible ? 8 : 0
                anchors.verticalCenter: parent.verticalCenter
                visible: root.telling
                text: root.notice
                typeRole: "detail"
                inkRole: root.noticeIsError ? "jasper" : "fg"
                // two lines, as high as the bar together
                wrapMode: Text.Wrap
                maximumLineCount: 2
                lineHeightMode: Text.FixedHeight
                lineHeight: root.line / 2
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
                    // in a small window the words go first; it is back when they have been read
                    visible: root.carried !== null && !root.open && !field.activeFocus && !(root.telling && root.room < 620)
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

                // what was collected, to be put down somewhere
                T.AbstractButton {
                    id: stack
                    objectName: "shelfChip"
                    visible: root.shelf.count > 0 && !root.open && !field.activeFocus
                    anchors.verticalCenter: parent.verticalCenter
                    width: 24 + number.implicitWidth + 16
                    height: 26
                    hoverEnabled: true
                    focusPolicy: Qt.NoFocus
                    Accessible.name: hint.text
                    onClicked: root.shelfWanted()
                    HoverHandler { cursorShape: Qt.PointingHandCursor }
                    background: CutRect {
                        part: "iconButton"
                        fill: stack.hovered || root.shelfOpen ? Tone.raised : "transparent"
                        Behavior on fill { ColorAnimation { duration: Tone.quick } }
                    }
                    contentItem: Item {
                        Sign { id: board; x: I18n.rtl ? parent.width - width - 6 : 6; anchors.verticalCenter: parent.verticalCenter; name: "shelf"; size: 17; ink: stack.hovered || root.shelfOpen ? Lithic.fg : Lithic.fg2 }
                        Label { id: number; x: I18n.rtl ? 9 : parent.width - width - 9; anchors.verticalCenter: parent.verticalCenter; text: root.shelf.count; typeRole: "monoSm"; font.pixelSize: 12; font.weight: Font.DemiBold; ink: Tone.accent; numeric: true }
                    }
                    // one more came: it nods
                    property int had: 0
                    property int now: root.shelf.count
                    onNowChanged: { if (now > had && visible) nod.restart(); had = now; }
                    NumberAnimation { id: nod; target: stack; property: "scale"; from: 1.28; to: 1; duration: Lithic.duration(420); easing.type: Easing.OutBack }
                    Tooltip { id: hint; parent: root; anchorItem: stack; text: root.shelf.count === 1 ? I18n.tr("1 item on the shelf") : I18n.tr("%1 items on the shelf").arg(root.shelf.count); visible: stack.hovered && !root.shelfOpen }
                }

                Label {
                    visible: !root.open && !root.telling && !field.activeFocus && !tray.visible && !stack.visible
                    anchors.verticalCenter: parent.verticalCenter
                    rightPadding: 10
                    text: "/"
                    typeRole: "monoSm"
                    inkRole: "fg3"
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

    CutRect {
        id: offer
        objectName: "shelfOffer"
        readonly property bool known: root.shelf.holds(root.transfer.paths)
        anchors.fill: parent
        part: "search"
        cut: root.corner
        fill: Lithic.mix(plate.fill, Tone.accent, over.containsDrag ? 0.34 : 0.13)
        strokeWidth: 1.5
        strokeColor: over.containsDrag ? Tone.accent : Lithic.alpha(Tone.accent, 0.5)
        opacity: root.offers ? 1 : 0
        visible: opacity > 0
        Behavior on opacity { NumberAnimation { duration: Tone.quick } }
        Behavior on fill { ColorAnimation { duration: Tone.quick } }
        Row {
            anchors.centerIn: parent
            spacing: 9
            scale: over.containsDrag ? 1.06 : 1
            Behavior on scale { NumberAnimation { duration: Tone.move; easing.type: Easing.OutBack } }
            Sign { anchors.verticalCenter: parent.verticalCenter; name: "shelf"; size: 20; ink: Lithic.fg }
            Label { anchors.verticalCenter: parent.verticalCenter; text: offer.known ? I18n.tr("Already on the shelf") : I18n.tr("Keep on the shelf"); typeRole: "detail" }
        }
    }
    FileDropArea {
        id: over
        anchors.fill: parent
        transfer: root.transfer
        keeps: true
        bare: true
        enabled: root.offers && root.transfer.enabled
        onContainsDragChanged: root.transfer.small = containsDrag
        onKept: paths => root.kept(paths)
    }
    // files from another app go into the open folder, as they do on the sheet
    FileDropArea {
        anchors.fill: parent
        transfer: root.transfer
        enabled: !root.transfer.active && root.transfer.enabled && folder !== ""
        folder: root.path.startsWith("/") ? root.path : ""
    }

    SearchFilterPopup {
        id: filterPopup
        parent: root.tuner || root
        anchorItem: root.tuner || root
        opener: root.tuner
        filters: root.filters
        onFiltersEdited: filters => root.filtersEdited(filters)
        onClosed: if (root.asking) root.focusField(false)
    }
}
