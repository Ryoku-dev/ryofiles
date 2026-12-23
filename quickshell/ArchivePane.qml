// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A look into an archive before anything of it is on the disk. Folders in it
// open here; what is chosen, or all of it, is taken out beside the archive.
import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/archive.js" as Archive
import "lib/files.js" as Files

FocusScope {
    id: root
    objectName: "archivePane"

    property var entry: null
    property bool shown: false
    property bool expanded: false
    property int refreshTick: 0
    signal closeWanted()
    signal expandWanted()
    signal opened(string path)
    signal exited()
    signal extractWanted(string path, string only)

    readonly property string path: root.entry ? root.entry.path : ""
    property var list: null
    property string problem: ""
    property string at: ""
    property string chosen: ""
    readonly property var rows: root.list ? Archive.inside(root.list.entries, root.at) : []
    property int _asked: 0

    // It is read while it is on show, and once: a large one takes a while.
    readonly property string _wanted: root.shown ? root.path : ""
    onShownChanged: if (!shown) root.chosen = ""
    on_WantedChanged: if (root._wanted !== "" && !(root.list && root.list.path === root._wanted)) load()
    onRefreshTickChanged: if (root._wanted !== "") load()
    Component.onDestruction: Backend.cancel(root._asked)

    function load() {
        const path = root.path, same = root.list !== null && root.list.path === path;
        Backend.cancel(root._asked);
        root.problem = "";
        if (!same) {
            root.list = null;
            root.chosen = "";
            root.at = "";
        }
        root._asked = Backend.listArchive(path, list => {
            if (path !== root.path) return;
            root.list = list;
            if (!same || !root.rows.length) root.go(Archive.start(list.entries));
        }, message => { if (path === root.path) { root.list = null; root.problem = message; } });
    }
    function go(at) {
        root.at = at;
        root.chosen = "";
        view.contentY = 0;
        arrive.restart();
    }

    // the keyboard goes into the list, Tab and the arrows go on from there
    function enter() {
        view.currentIndex = 0;
        if (view.currentItem) view.currentItem.forceActiveFocus(Qt.TabFocusReason);
    }
    function _step(by) {
        view.currentIndex = Math.max(0, Math.min(view.count - 1, view.currentIndex + by));
        if (view.currentItem) view.currentItem.forceActiveFocus(Qt.TabFocusReason);
    }
    function take(only) {
        root.chosen = "";
        root.extractWanted(root.path, only);
    }

    property real came: 1
    NumberAnimation { id: arrive; target: root; property: "came"; from: 0; to: 1; duration: Lithic.duration(420) }

    DrawerHead {
        id: head
        width: parent.width
        glyph: "folder_zip"
        title: root.entry ? Files.fileName(root.entry) : ""
        caption: !root.list ? root.problem === "" ? I18n.tr("Looking inside") : I18n.tr("Archive")
            : (root.list.files === 1 ? I18n.tr("1 file") : I18n.tr("%1 files").arg(root.list.files.toLocaleString()))
                + (root.list.size > 0 ? "  ·  " + I18n.tr("%1 unpacked").arg(Files.formatSize(root.list.size)) : "")
        expandable: true
        expanded: root.expanded
        onExpandWanted: root.expandWanted()
        onCloseWanted: root.closeWanted()
        PaneTool {
            glyph: "open_in_new"
            accessibleName: I18n.tr("Open in its app")
            onClicked: root.opened(root.path)
        }
    }

    // ── the way down ──
    Row {
        id: way
        anchors.top: head.bottom
        x: 10
        height: root.at === "" ? 0 : 40
        visible: height > 0
        Behavior on height { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutCubic } }
        clip: true
        // the last few steps; the archive's own name always leads back to its top
        readonly property var steps: [{ name: I18n.tr("Top"), path: "" }].concat(Archive.steps(root.at).slice(-3))
        Repeater {
            model: way.steps
            Row {
                id: step
                required property var modelData
                required property int index
                readonly property bool last: index === way.steps.length - 1
                height: way.height
                Glyph { visible: step.index > 0; anchors.verticalCenter: parent.verticalCenter; name: I18n.rtl ? "chevron_left" : "chevron_right"; size: 14; ink: Lithic.fg3 }
                T.AbstractButton {
                    id: stepButton
                    enabled: !step.last
                    anchors.verticalCenter: parent.verticalCenter
                    implicitWidth: Math.min(stepName.implicitWidth, 170) + 14
                    implicitHeight: 26
                    hoverEnabled: true
                    focusPolicy: Qt.TabFocus
                    Accessible.name: step.modelData.name
                    onClicked: root.go(step.modelData.path)
                    HoverHandler { cursorShape: stepButton.enabled ? Qt.PointingHandCursor : Qt.ArrowCursor }
                    background: CutRect { cut: 5; fill: stepButton.hovered && stepButton.enabled ? Tone.warmed : "transparent"; FocusRing { anchors.fill: parent; anchors.margins: -outset; keyboardFocusVisible: stepButton.visualFocus; part: "row" } }
                    contentItem: Item {
                        Label {
                            id: stepName
                            anchors.verticalCenter: parent.verticalCenter
                            x: 7
                            width: Math.min(implicitWidth, 170)
                            text: step.modelData.name
                            typeRole: "detail"
                            font.pixelSize: 13
                            font.weight: step.last ? Font.DemiBold : Font.Normal
                            inkRole: step.last ? "fg" : "fg2"
                            elide: Text.ElideMiddle
                        }
                    }
                }
            }
        }
    }

    Item {
        id: rail
        anchors.right: parent.right
        anchors.top: view.top
        anchors.bottom: view.bottom
        width: 14
        visible: view.contentHeight > view.height
    }
    ListView {
        id: view
        objectName: "archiveList"
        anchors.top: way.bottom
        anchors.topMargin: way.visible ? 0 : 8
        anchors.bottom: foot.top
        width: parent.width
        clip: true
        model: root.rows
        boundsBehavior: Flickable.StopAtBounds
        reuseItems: true
        bottomMargin: 8
        PadScroll {}
        TapHandler { onTapped: point => { if (!view.itemAt(point.position.x, point.position.y + view.contentY)) root.chosen = ""; } }
        T.ScrollBar.vertical: FileScrollBar {
            parent: rail
            view: view
        }
        delegate: T.AbstractButton {
            id: row
            required property var modelData
            required property int index
            readonly property bool folder: modelData.kind === "dir"
            readonly property bool picked: root.chosen === modelData.path
            // the first rows come up one after another
            readonly property real risen: index > 14 ? 1 : Math.max(0, Math.min(1, root.came * 2.2 - index * 0.08))
            width: view.width
            height: 38
            opacity: risen
            transform: Translate { y: (1 - row.risen) * 10 }
            hoverEnabled: true
            focusPolicy: Qt.TabFocus
            Accessible.name: modelData.name
            onClicked: root.chosen = modelData.path
            onDoubleClicked: if (folder) root.go(modelData.path); else root.take(modelData.path)
            onActiveFocusChanged: if (activeFocus) view.currentIndex = index
            Keys.onUpPressed: root._step(-1)
            Keys.onDownPressed: root._step(1)
            Keys.onEscapePressed: root.exited()
            Keys.onPressed: event => {
                if (event.key !== Qt.Key_Backspace || root.at === "") return;
                event.accepted = true;
                root.go(root.at.slice(0, Math.max(0, root.at.lastIndexOf("/"))));
                Qt.callLater(root.enter);
            }
            Keys.onReturnPressed: folder ? root.go(modelData.path) : root.take(modelData.path)
            background: Item {
                CutRect {
                    id: plate
                    anchors.fill: parent
                    anchors.leftMargin: 8
                    anchors.rightMargin: 8
                    anchors.topMargin: 1
                    anchors.bottomMargin: 1
                    part: "row"
                    fill: row.picked ? Tone.select : row.hovered ? Tone.warmed : "transparent"
                    Behavior on fill { ColorAnimation { duration: Tone.quick } }
                }
                FocusRing { anchors.fill: plate; anchors.margins: -outset; keyboardFocusVisible: row.visualFocus; part: "row" }
            }
            contentItem: Item {
                Glyph {
                    id: sign
                    anchors.left: parent.left
                    anchors.leftMargin: 20
                    anchors.verticalCenter: parent.verticalCenter
                    name: row.folder ? "folder" : Files.glyphFor(row.modelData.kind)
                    size: 18
                    ink: row.picked ? Tone.selectInk : row.folder ? Tone.accent : Lithic.fg3
                }
                Label {
                    anchors.left: sign.right
                    anchors.leftMargin: 11
                    anchors.right: facts.left
                    anchors.rightMargin: 10
                    anchors.verticalCenter: parent.verticalCenter
                    horizontalAlignment: Text.AlignLeft
                    text: row.modelData.name
                    textFormat: Text.PlainText
                    typeRole: "detail"
                    font.pixelSize: 13
                    ink: row.picked ? Tone.selectInk : Lithic.fg
                    elide: Text.ElideMiddle
                }
                Label {
                    id: facts
                    anchors.right: parent.right
                    anchors.rightMargin: 43
                    anchors.verticalCenter: parent.verticalCenter
                    text: row.modelData.size > 0 ? Files.formatSize(row.modelData.size) : ""
                    typeRole: "monoSm"
                    font.pixelSize: 11
                    ink: row.picked ? Tone.selectInk : Lithic.fg3
                    numeric: true
                }
                PaneTool {
                    id: enter
                    anchors.right: parent.right
                    anchors.rightMargin: 11
                    anchors.verticalCenter: parent.verticalCenter
                    width: 28
                    height: 28
                    visible: row.folder
                    glyph: I18n.rtl ? "chevron_left" : "chevron_right"
                    accessibleName: I18n.tr("Look into %1").arg(row.modelData.name)
                    onClicked: root.go(row.modelData.path)
                }
            }
        }
    }
    Label {
        anchors.centerIn: view
        width: parent.width - 60
        visible: root.problem !== "" || root.list !== null && !root.rows.length
        horizontalAlignment: Text.AlignHCenter
        text: I18n.tr(root.problem || "There is nothing in this archive")
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
    Label {
        anchors.centerIn: view
        // most open before anybody could read this
        opacity: waiting.passed ? 1 : 0
        visible: root.list === null && root.problem === ""
        Behavior on opacity { NumberAnimation { duration: Tone.move } }
        text: I18n.tr("Looking inside")
        inkRole: "fg3"
        Timer {
            id: waiting
            property bool passed: false
            interval: 350
            running: parent.visible
            onRunningChanged: if (!running) passed = !parent.visible ? false : passed
            onTriggered: passed = true
        }
    }

    Item {
        id: foot
        anchors.bottom: parent.bottom
        width: parent.width
        height: 58
        visible: root.problem === ""
        Rectangle { x: 12; width: parent.width - 24; height: 1; color: Tone.line }
        PaneButton {
            id: go
            objectName: "extractButton"
            x: I18n.rtl ? parent.width - width - 16 : 16
            anchors.verticalCenter: parent.verticalCenter
            main: true
            enabled: root.list !== null && root.rows.length > 0
            opacity: enabled ? 1 : 0.5
            text: root.chosen === "" ? I18n.tr("Extract all") : I18n.tr("Extract this")
            onClicked: root.take(root.chosen)
            Behavior on implicitWidth { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutCubic } }
        }
        Label {
            anchors.left: I18n.rtl ? parent.left : go.right
            anchors.right: I18n.rtl ? go.left : parent.right
            anchors.leftMargin: 14
            anchors.rightMargin: 14
            anchors.verticalCenter: parent.verticalCenter
            text: root.list && root.list.partial ? I18n.tr("Only the first %1 are listed. Extract takes all.").arg(root.list.entries.length.toLocaleString())
                : root.chosen !== "" ? Files.basename(root.chosen) : I18n.tr("Beside the archive")
            typeRole: "caption"
            inkRole: "fg3"
            elide: Text.ElideMiddle
        }
    }
}
