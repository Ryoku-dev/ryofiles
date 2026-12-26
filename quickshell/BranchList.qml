// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The branches of the open repository, the last used first. A click goes to
// one; a name that is not there yet begins a new one where the reader is.
import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/files.js" as Files
import "lib/git.js" as Git

FocusScope {
    id: root
    objectName: "branchList"

    required property Repository repo
    property bool shown: false
    signal closeWanted()
    signal wanted(string name, bool begin)

    // what git said when it would not go
    property string said: ""
    readonly property bool typing: field.activeFocus
    readonly property var rows: Git.branches(root.repo.branches, root.repo.status, field.text)
    onShownChanged: {
        root.said = "";
        field.text = "";
        if (!shown) return;
        root.repo.askBranches();
        list.currentIndex = -1;
        arrive.restart();
        // it cannot take the keys before it is enabled
        Qt.callLater(() => { if (root.shown) field.forceActiveFocus(); });
    }
    // somebody else can make one too
    Connections { target: root.repo; enabled: root.shown; function onTickChanged() { root.repo.askBranches(); } }

    function _go(row) {
        if (!row || root.repo.busy) return;
        root.said = "";
        if (row.here) root.closeWanted();
        else root.wanted(row.name, row.begin);
    }
    function _step(by) { list.currentIndex = Math.max(0, Math.min(list.count - 1, list.currentIndex + by)); }

    property real came: 1
    NumberAnimation { id: arrive; target: root; property: "came"; from: 0; to: 1; duration: Lithic.duration(420) }

    CutRect {
        id: sheet
        x: 12
        y: 12
        width: parent.width - 24
        height: 38
        part: "field"
        fill: Lithic.paint("field")
        strokeWidth: field.activeFocus ? 1.5 : 1
        strokeColor: field.activeFocus ? Lithic.paint("fieldFocus") : over.hovered ? Lithic.fg3 : Lithic.mix(Tone.pane, Lithic.fg, 0.2)
        Behavior on strokeColor { ColorAnimation { duration: Tone.quick } }
        HoverHandler { id: over; cursorShape: Qt.IBeamCursor }
        TapHandler { onTapped: field.forceActiveFocus() }
        TextInput {
            id: field
            objectName: "branchName"
            anchors.fill: parent
            anchors.leftMargin: 12
            anchors.rightMargin: 12
            verticalAlignment: TextInput.AlignVCenter
            focus: true
            clip: true
            color: Lithic.fg
            selectionColor: Lithic.sel
            selectedTextColor: Lithic.onSel
            selectByMouse: true
            maximumLength: 200
            font.family: Lithic.font.sans
            font.pixelSize: 13
            Accessible.name: placeholder.text
            onTextEdited: { root.said = ""; list.currentIndex = text.trim() === "" ? -1 : 0; }
            Keys.onUpPressed: root._step(-1)
            Keys.onDownPressed: root._step(1)
            Keys.onReturnPressed: root._go(root.rows[list.currentIndex])
            Keys.onEnterPressed: root._go(root.rows[list.currentIndex])
            Keys.onEscapePressed: root.closeWanted()
            Label {
                id: placeholder
                anchors.verticalCenter: parent.verticalCenter
                visible: field.text === "" && field.preeditText === ""
                text: I18n.tr("Find a branch, or name a new one")
                typeRole: "detail"
                font.pixelSize: 13
                inkRole: "fg3"
            }
        }
    }
    Item {
        id: rail
        z: 1
        anchors.right: list.right
        anchors.top: list.top
        anchors.bottom: list.bottom
        width: 14
        visible: list.contentHeight > list.height
    }
    ListView {
        id: list
        objectName: "branchRows"
        anchors.top: sheet.bottom
        anchors.topMargin: 8
        anchors.bottom: refusal.top
        width: parent.width
        clip: true
        model: root.rows
        currentIndex: -1
        boundsBehavior: Flickable.StopAtBounds
        reuseItems: true
        bottomMargin: 8
        PadScroll {}
        T.ScrollBar.vertical: FileScrollBar { parent: rail; view: list }
        delegate: T.AbstractButton {
            id: row
            required property var modelData
            required property int index
            objectName: "branch-" + modelData.name
            readonly property real risen: index > 14 ? 1 : Math.max(0, Math.min(1, root.came * 2.2 - index * 0.08))
            width: list.width
            height: 48
            opacity: risen
            transform: Translate { y: (1 - row.risen) * 10 }
            hoverEnabled: true
            focusPolicy: Qt.NoFocus
            enabled: !root.repo.busy
            Accessible.name: title.text
            onClicked: root._go(modelData)
            HoverHandler { cursorShape: Qt.PointingHandCursor }
            background: Item {
                CutRect {
                    anchors.fill: parent
                    anchors.leftMargin: 8
                    anchors.rightMargin: 8
                    anchors.topMargin: 1
                    anchors.bottomMargin: 1
                    part: "row"
                    fill: list.currentIndex === row.index ? Tone.hover : row.hovered ? Tone.warmed : "transparent"
                    Behavior on fill { ColorAnimation { duration: Tone.quick } }
                }
            }
            contentItem: Item {
                Sign {
                    id: sign
                    x: I18n.rtl ? parent.width - width - 20 : 20
                    anchors.verticalCenter: parent.verticalCenter
                    name: row.modelData.begin ? "add" : row.modelData.here ? "check" : row.modelData.remote ? "cloud" : "branch"
                    size: 18
                    ink: row.modelData.begin || row.modelData.here ? Tone.accent : Lithic.fg3
                }
                Column {
                    anchors.left: sign.right
                    anchors.right: when.left
                    anchors.leftMargin: 12
                    anchors.rightMargin: 10
                    anchors.verticalCenter: parent.verticalCenter
                    Label {
                        id: title
                        width: parent.width
                        horizontalAlignment: Text.AlignLeft
                        text: row.modelData.begin ? I18n.tr("New branch %1").arg(row.modelData.name) : row.modelData.name
                        typeRole: "detail"
                        font.pixelSize: 13
                        font.weight: row.modelData.here ? Font.DemiBold : Font.Normal
                        ink: Lithic.fg
                        elide: Text.ElideMiddle
                    }
                    Label {
                        width: parent.width
                        horizontalAlignment: Text.AlignLeft
                        text: row.modelData.begin ? I18n.tr("Begins at %1").arg(root.repo.branch) : row.modelData.here ? I18n.tr("You are here")
                            : row.modelData.remote ? I18n.tr("On the server so far") : row.modelData.words
                        typeRole: "caption"
                        inkRole: "fg3"
                    }
                }
                Label {
                    id: when
                    x: I18n.rtl ? 22 : parent.width - width - 22
                    anchors.verticalCenter: parent.verticalCenter
                    text: row.modelData.begin || !row.modelData.when ? "" : I18n.tr(Files.when(row.modelData.when, new Date(), TimeFormat.format).day)
                    typeRole: "monoSm"
                    font.pixelSize: 11
                    ink: Lithic.fg3
                    numeric: true
                }
            }
        }
    }
    Refusal {
        id: refusal
        objectName: "branchRefusal"
        anchors.bottom: parent.bottom
        anchors.bottomMargin: height > 0 ? 12 : 0
        width: parent.width
        title: I18n.tr("Still on %1. Git answered:").arg(root.repo.branch)
        words: root.said
        onClosed: root.said = ""
    }
}
