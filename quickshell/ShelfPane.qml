// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The shelf in the place of the panel: what was collected, and the two buttons
// that put all of it into the open folder. Files are dropped on it, and one can
// be dragged out of it again.
import QtQuick
import QtQuick.Templates as T
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/files.js" as Files

FocusScope {
    id: root
    objectName: "shelfPane"

    required property Shelf shelf
    required property FileDrag transfer
    // the open folder can take something
    property bool canPut: true
    property bool shown: false
    readonly property var rows: shelf.rows
    readonly property real size: rows.reduce((sum, row) => sum + row.size, 0)
    signal closeWanted()
    signal pointed(string path)
    signal kept(var paths)
    signal putHere(string command, var paths)
    signal exited()

    onShownChanged: if (shown) arrive.restart()
    property real came: 1
    NumberAnimation { id: arrive; target: root; property: "came"; from: 0; to: 1; duration: Lithic.duration(420) }

    function enter() {
        if (list.currentIndex < 0) list.currentIndex = 0;
        if (list.currentItem) list.currentItem.forceActiveFocus(Qt.TabFocusReason);
    }
    function _step(by) {
        list.currentIndex = Math.max(0, Math.min(list.count - 1, list.currentIndex + by));
        if (list.currentItem) list.currentItem.forceActiveFocus(Qt.TabFocusReason);
    }

    DrawerHead {
        id: head
        width: parent.width
        glyph: "shelf"
        title: I18n.tr("Shelf")
        caption: root.rows.length === 0 ? "" : (root.rows.length === 1 ? I18n.tr("1 item") : I18n.tr("%1 items").arg(root.rows.length))
            + (root.size > 0 ? "  ·  " + Files.formatSize(root.size) : "")
        onCloseWanted: root.closeWanted()
        PaneTool {
            objectName: "shelfClear"
            visible: root.rows.length > 0
            glyph: "clear_all"
            accessibleName: I18n.tr("Take everything off")
            onClicked: root.shelf.clear()
        }
    }

    Item {
        id: rail
        z: 1
        anchors.right: parent.right
        anchors.top: list.top
        anchors.bottom: list.bottom
        width: 14
        visible: list.contentHeight > list.height
    }
    ListView {
        id: list
        objectName: "shelfList"
        anchors.top: head.bottom
        anchors.topMargin: 6
        anchors.bottom: foot.top
        width: parent.width
        clip: true
        // told apart by their paths, so the others stay and close the gap
        model: ScriptModel { values: root.rows; objectProp: "path" }
        currentIndex: -1
        boundsBehavior: Flickable.StopAtBounds
        bottomMargin: 8
        PadScroll {}
        T.ScrollBar.vertical: FileScrollBar { parent: rail; view: list }
        delegate: T.AbstractButton {
            id: row
            required property var modelData
            required property int index
            objectName: "shelf-" + modelData.name
            readonly property real risen: index > 10 ? 1 : Math.max(0, Math.min(1, root.came * 2.2 - index * 0.08))
            width: list.width
            height: 50
            opacity: risen * (carried ? 0.4 : 1)
            readonly property bool carried: root.transfer.owner === pointer
            transform: Translate { y: (1 - row.risen) * 10 }
            hoverEnabled: true
            focusPolicy: Qt.TabFocus
            Accessible.name: modelData.name
            onActiveFocusChanged: if (activeFocus) list.currentIndex = index
            onClicked: if (!modelData.missing) root.pointed(modelData.path)
            Keys.onReturnPressed: click()
            Keys.onUpPressed: root._step(-1)
            Keys.onDownPressed: root._step(1)
            Keys.onDeletePressed: { root.shelf.take([modelData.path]); Qt.callLater(root.enter); }
            Keys.onEscapePressed: root.exited()
            background: Item {
                CutRect {
                    id: plate
                    anchors.fill: parent
                    anchors.leftMargin: 7
                    anchors.rightMargin: 7
                    anchors.topMargin: 1
                    anchors.bottomMargin: 1
                    part: "row"
                    fill: over.hovered ? Tone.warmed : "transparent"
                    Behavior on fill { ColorAnimation { duration: Tone.quick } }
                }
                FocusRing { anchors.fill: plate; anchors.margins: -outset; keyboardFocusVisible: row.visualFocus; part: "row" }
            }
            contentItem: Item {
                opacity: row.modelData.missing ? 0.45 : 1
                HoverHandler { id: over }
                FilePreview {
                    id: art
                    anchors.left: parent.left
                    anchors.leftMargin: 16
                    anchors.verticalCenter: parent.verticalCenter
                    modelData: row.modelData
                    iconName: Files.iconName(row.modelData)
                    imageSize: 32
                    nearViewport: root.shown
                    scale: over.hovered ? 1.08 : 1
                    Behavior on scale { NumberAnimation { duration: Tone.move; easing.type: Easing.OutBack } }
                }
                Column {
                    anchors.left: art.right
                    anchors.leftMargin: 12
                    anchors.right: parent.right
                    anchors.rightMargin: over.hovered || row.visualFocus ? 44 : 16
                    anchors.verticalCenter: parent.verticalCenter
                    Label {
                        width: parent.width
                        horizontalAlignment: Text.AlignLeft
                        text: row.modelData.name
                        textFormat: Text.PlainText
                        typeRole: "detail"
                        font.pixelSize: 13
                        elide: Text.ElideMiddle
                    }
                    Label {
                        width: parent.width
                        horizontalAlignment: Text.AlignLeft
                        text: row.modelData.missing ? I18n.tr("Not there now") : Files.basename(row.modelData.folder) || "/"
                        textFormat: Text.PlainText
                        typeRole: "caption"
                        inkRole: "fg3"
                        elide: Text.ElideMiddle
                    }
                }
                FilePointer {
                    id: pointer
                    anchors.fill: parent
                    enabled: !row.modelData.missing
                    entry: row.modelData
                    artwork: art
                    transfer: root.transfer
                    alone: true
                    acceptedButtons: Qt.LeftButton
                    onPicked: row.click()
                }
                PaneTool {
                    objectName: "shelfTake"
                    anchors.right: parent.right
                    anchors.rightMargin: 13
                    anchors.verticalCenter: parent.verticalCenter
                    width: 28
                    height: 28
                    visible: over.hovered || row.visualFocus || activeFocus
                    glyph: "close"
                    accessibleName: I18n.tr("Take off the shelf")
                    property string aim: ""
                    onPressed: aim = row.modelData.path
                    onClicked: if (aim === row.modelData.path) root.shelf.take([aim])
                }
            }
        }
        add: Transition { NumberAnimation { property: "scale"; from: 0.86; to: 1; duration: Tone.move; easing.type: Easing.OutBack } }
        remove: Transition { NumberAnimation { properties: "scale,opacity"; to: 0; duration: Tone.quick } }
        displaced: Transition { NumberAnimation { property: "y"; duration: Tone.move; easing.type: Easing.OutCubic } }
    }
    Column {
        anchors.centerIn: list
        width: parent.width - 48
        spacing: 12
        visible: root.rows.length === 0
        Sign { anchors.horizontalCenter: parent.horizontalCenter; name: "shelf"; size: 34; ink: Lithic.fg3 }
        Label {
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.Wrap
            elide: Text.ElideNone
            text: I18n.tr("Drop files here from any folder. They stay where they are until you put them down.")
            typeRole: "caption"
            inkRole: "fg2"
        }
    }

    Item {
        id: foot
        anchors.bottom: parent.bottom
        width: parent.width
        height: root.rows.length ? 58 : 0
        visible: root.rows.length > 0
        Rectangle { x: 12; width: parent.width - 24; height: 1; color: Tone.line }
        Row {
            anchors.left: parent.left
            anchors.leftMargin: 14
            anchors.verticalCenter: parent.verticalCenter
            spacing: 8
            enabled: root.canPut && root.shelf.present.length > 0
            opacity: enabled ? 1 : 0.5
            PaneButton { objectName: "shelfCopy"; main: true; text: I18n.tr("Copy here"); onClicked: root.putHere("copy", root.shelf.present) }
            PaneButton { objectName: "shelfMove"; text: I18n.tr("Move here"); onClicked: root.putHere("move", root.shelf.present) }
        }
    }

    FileDropArea {
        id: drop
        anchors.fill: parent
        transfer: root.transfer
        keeps: true
        bare: true
        onKept: paths => root.kept(paths)
    }
    CutRect {
        anchors.fill: parent
        anchors.margins: 5
        part: "pane"
        fill: Tone.hoverWash
        strokeWidth: 1.5
        strokeColor: Tone.accent
        opacity: drop.containsDrag && !root.shelf.holds(root.transfer.paths) ? 1 : 0
        Behavior on opacity { NumberAnimation { duration: Tone.quick } }
    }
}
