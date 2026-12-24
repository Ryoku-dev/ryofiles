// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A search kept under a name, as a tile of Home: a folder with the lens on it,
// its name under it. It lifts under the pointer like the folders beside it.
// F2 and Delete change and forget it; the arrows go on to the other tiles.
import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

T.AbstractButton {
    id: root
    objectName: "home-search"
    // the sign of what is looked for, and where it looks
    property var signs: []
    property string hint: ""
    property bool changing: false
    signal renamed(string name)
    signal forgetWanted()
    signal menuWanted(real x, real y)
    // a way for Home to walk on: as Board.step takes it
    signal walked(string way)

    function rename() {
        field.text = root.text;
        root.changing = true;
        field.forceActiveFocus();
        field.selectAll();
    }
    function keep(it) {
        if (!root.changing) return;
        const said = field.text.trim();
        const held = field.activeFocus;
        root.changing = false;
        if (held) root.forceActiveFocus(Qt.TabFocusReason);
        if (it && said !== "" && said !== root.text) root.renamed(said);
    }
    // Escape: out of the name, and the name is left as it was
    function stepOut() {
        if (!root.changing) return false;
        root.keep(false);
        return true;
    }

    height: width * 0.82 + 28
    hoverEnabled: true
    focusPolicy: Qt.TabFocus
    Accessible.role: Accessible.Button
    Accessible.name: text
    Accessible.description: hint
    HoverHandler { cursorShape: Qt.PointingHandCursor }
    TapHandler { acceptedButtons: Qt.RightButton; onTapped: point => root.menuWanted(point.position.x, point.position.y) }
    Keys.onMenuPressed: root.menuWanted(width / 2, height / 2)
    Keys.onReturnPressed: if (!root.changing) click()
    Keys.onEnterPressed: if (!root.changing) click()
    Keys.onPressed: event => {
        if (root.changing || event.modifiers & ~Qt.KeypadModifier) return;
        const ways = { [Qt.Key_Left]: "left", [Qt.Key_Right]: "right", [Qt.Key_Up]: "up", [Qt.Key_Down]: "down", [Qt.Key_Home]: "home", [Qt.Key_End]: "end" };
        if (event.key === Qt.Key_F2) root.rename();
        else if (event.key === Qt.Key_Delete) root.forgetWanted();
        else if (ways[event.key]) root.walked(ways[event.key]);
        else return;
        event.accepted = true;
    }

    property real lift: hovered || visualFocus || changing ? 1 : 0
    Behavior on lift { NumberAnimation { duration: Tone.move; easing.type: Easing.OutBack; easing.overshoot: 0.9 } }

    contentItem: Item {
        // the folder and the lens rise together
        Item {
            id: art
            width: parent.width
            height: parent.width * 0.82
            y: -4 * root.lift
            scale: root.down ? 0.97 : 1
            Behavior on scale { NumberAnimation { duration: Tone.quick } }
            FolderArt {
                anchors.fill: parent
                open: root.lift
            }
            KeptArt {
                kind: "glass"
                signs: root.signs
                lifted: root.lift
                scale: root.width / 62
                x: (parent.width - width) / 2
                y: parent.height * 0.4 + (parent.height * 0.6 - height) / 2 - 3
            }
        }
        Label {
            x: 2
            y: root.width * 0.82 + 6
            width: parent.width - 4
            horizontalAlignment: Text.AlignLeft
            visible: !root.changing
            text: root.text
            typeRole: "detail"
            font.pixelSize: 13
            inkRole: root.lift > 0 ? "fg" : "fg2"
            elide: Text.ElideMiddle
        }
        TextInput {
            id: field
            objectName: "keptName"
            x: 2
            y: root.width * 0.82 + 6
            width: parent.width - 4
            height: 18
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
            x: 2
            y: root.width * 0.82 + 26
            width: parent.width - 4
            height: 1.5
            color: Tone.accent
        }
    }
    FocusRing { anchors.fill: parent; anchors.margins: -5; keyboardFocusVisible: root.visualFocus; part: "tile" }
}
