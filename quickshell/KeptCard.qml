// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// One kept thing to press: its picture, its name, and what it holds. Under the
// pointer it can be changed or forgotten; F2 and Delete do the same by keys.
import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

T.AbstractButton {
    id: root
    property string kind: "search"
    property string hint: ""
    property var signs: []
    // Enter in the find bar opens this one
    property bool marked: false
    // a workspace that is open now
    property bool isOpen: false
    // something to begin: it cannot be renamed or forgotten
    property bool offer: false
    property bool changing: false
    signal renamed(string name)
    signal editWanted()
    signal forgetWanted()

    function rename() {
        if (root.offer) return;
        name.text = root.text;
        root.changing = true;
        name.forceActiveFocus();
        name.selectAll();
    }
    function keep(it) {
        if (!root.changing) return;
        const said = name.text.trim();
        const held = name.activeFocus;
        root.changing = false;
        if (held) root.forceActiveFocus(Qt.TabFocusReason);
        if (it && said !== "" && said !== root.text) root.renamed(said);
    }

    implicitWidth: 188
    implicitHeight: 58
    hoverEnabled: true
    focusPolicy: Qt.TabFocus
    Accessible.role: Accessible.Button
    Accessible.name: text
    Accessible.description: isOpen ? I18n.tr("%1, open now").arg(hint) : hint
    HoverHandler { cursorShape: Qt.PointingHandCursor }
    scale: down && !Tone.engraved ? 0.97 : 1
    Behavior on scale { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutBack } }
    Keys.onReturnPressed: click()
    Keys.onEnterPressed: click()
    Keys.onPressed: event => {
        if (root.offer || root.changing || event.modifiers & ~Qt.KeypadModifier) return;
        if (event.key === Qt.Key_F2) root.rename();
        else if (event.key === Qt.Key_Delete) root.forgetWanted();
        else return;
        event.accepted = true;
    }

    readonly property bool _warm: hovered || visualFocus || changing
    property real _lift: _warm ? 1 : 0
    Behavior on _lift { NumberAnimation { duration: Tone.move; easing.type: Easing.OutBack; easing.overshoot: 2 } }

    background: CutRect {
        part: "card"
        fill: root._warm ? Lithic.mix(Tone.raised, Lithic.fg, 0.1) : root.offer ? "transparent" : Lithic.mix(Tone.raised, Lithic.fg, 0.03)
        strokeWidth: root.marked ? 1.5 : root.offer ? 1 : 0
        strokeColor: root.marked ? Tone.accent : Tone.folderLine
        Behavior on fill { ColorAnimation { duration: Tone.quick } }
        FocusRing {
            anchors.fill: parent
            anchors.margins: -outset
            keyboardFocusVisible: root.visualFocus
            part: "card"
        }
    }
    contentItem: Item {
        KeptArt {
            id: art
            x: I18n.rtl ? parent.width - width - 9 : 9
            anchors.verticalCenter: parent.verticalCenter
            kind: root.kind
            signs: root.signs
            lifted: root._lift
            opacity: root.offer && !root._warm ? 0.7 : 1
        }
        Column {
            anchors.verticalCenter: parent.verticalCenter
            x: I18n.rtl ? 10 : art.width + 18
            width: parent.width - art.width - 28
            spacing: 2
            Item {
                width: parent.width - (tools.opacity > 0 ? tools.width - 4 : 0)
                height: 18
                Label {
                    anchors.fill: parent
                    horizontalAlignment: Text.AlignLeft
                    visible: !root.changing
                    text: root.text
                    typeRole: "detail"
                    font.pixelSize: 13
                    font.weight: Font.Medium
                    elide: Text.ElideRight
                    maximumLineCount: 1
                }
                TextInput {
                    id: name
                    objectName: "keptName"
                    anchors.fill: parent
                    opacity: root.changing ? 1 : 0
                    enabled: root.changing
                    clip: true
                    verticalAlignment: TextInput.AlignVCenter
                    maximumLength: 80
                    color: Lithic.fg
                    selectionColor: Lithic.sel
                    selectedTextColor: Lithic.onSel
                    selectByMouse: true
                    font.family: Lithic.font.sans
                    font.pixelSize: 13
                    Accessible.name: I18n.tr("Name")
                    Keys.onReturnPressed: root.keep(true)
                    Keys.onEnterPressed: root.keep(true)
                    onActiveFocusChanged: if (!activeFocus) root.keep(true)
                }
                Rectangle {
                    visible: root.changing
                    anchors.top: parent.bottom
                    width: parent.width
                    height: 1.5
                    color: Tone.accent
                }
            }
            Item {
                width: parent.width
                height: 14
                // a small mark: it is the one that is open
                Sign {
                    id: here
                    anchors.left: parent.left
                    anchors.verticalCenter: parent.verticalCenter
                    name: "check"
                    size: 13
                    weight: 2.2
                    ink: Tone.accent
                    scale: root.isOpen ? 1 : 0
                    Behavior on scale { NumberAnimation { duration: Tone.move; easing.type: Easing.OutBack; easing.overshoot: 3 } }
                }
                Label {
                    anchors.left: parent.left
                    anchors.leftMargin: root.isOpen ? 17 : 0
                    Behavior on anchors.leftMargin { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    horizontalAlignment: Text.AlignLeft
                    text: root.hint
                    typeRole: "caption"
                    font.pixelSize: 11
                    inkRole: "fg3"
                    elide: Text.ElideRight
                    maximumLineCount: 1
                }
            }
        }
        Row {
            id: tools
            x: I18n.rtl ? 5 : parent.width - width - 5
            y: 5
            opacity: root.hovered && !root.offer && !root.changing ? 1 : 0
            visible: opacity > 0
            Behavior on opacity { NumberAnimation { duration: Tone.quick } }
            component Small: T.AbstractButton {
                id: small
                property string glyph: ""
                width: 22
                height: 22
                hoverEnabled: true
                focusPolicy: Qt.NoFocus
                Accessible.name: text
                background: CutRect { part: "iconButton"; fill: small.hovered ? Lithic.mix(Tone.raised, Lithic.fg, 0.2) : "transparent" }
                contentItem: Item {
                    Sign { anchors.centerIn: parent; name: small.glyph; size: 14; ink: small.hovered ? Lithic.fg : Lithic.fg2; scale: small.down ? 0.8 : small.hovered ? 1.15 : 1
                        Behavior on scale { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutBack } } }
                }
            }
            Small { objectName: "keptEdit"; glyph: "edit"; text: root.kind === "recipe" ? I18n.tr("Edit") : I18n.tr("Rename"); onClicked: root.editWanted() }
            Small { objectName: "keptForget"; glyph: "close"; text: I18n.tr("Forget"); onClicked: root.forgetWanted() }
        }
    }
}
