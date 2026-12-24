// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The top line of a drawer: what it shows, what can be done with it, and the
// way out. Buttons of its own stand before the ones every drawer has.
import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

Item {
    id: root

    property string glyph: ""
    // it leads back to what the drawer showed before
    property bool returns: false
    // its name can be pressed for more
    property bool opens: false
    property bool opened: false
    property string title: ""
    property string caption: ""
    // a mark after the name: these words are not on the disk yet
    property bool marked: false
    property bool expandable: false
    property bool expanded: false
    // the name can be changed where it stands; an empty one shows the hint
    property bool editable: false
    property string hint: ""
    property bool changing: false
    default property alias tools: extra.data
    signal backWanted()
    signal titleWanted()
    signal expandWanted()
    signal closeWanted()
    signal renamed(string name)

    implicitHeight: 54

    function rename() {
        if (!root.editable) return;
        field.text = root.title;
        root.changing = true;
        field.forceActiveFocus();
        field.selectAll();
    }
    // keep says whether the word is taken
    function leaveName(keep) {
        if (!root.changing) return;
        const said = field.text.trim(), held = field.activeFocus;
        root.changing = false;
        if (held) root.forceActiveFocus(Qt.TabFocusReason);
        if (keep && said !== root.title) root.renamed(said);
    }

    Sign {
        id: mark
        anchors.left: parent.left
        anchors.leftMargin: 16
        anchors.verticalCenter: parent.verticalCenter
        name: root.glyph
        size: 20
        ink: Lithic.fg2
        visible: !root.returns
    }
    PaneTool {
        objectName: "drawerBack"
        visible: root.returns
        anchors.centerIn: mark
        glyph: I18n.rtl ? "arrow_forward" : "arrow_back"
        accessibleName: I18n.tr("Back")
        onClicked: root.backWanted()
    }
    T.AbstractButton {
        id: press
        objectName: "drawerTitle"
        visible: root.opens
        x: I18n.rtl ? words.x + words.width - width + 8 : words.x - 8
        anchors.verticalCenter: parent.verticalCenter
        width: name.width + 38
        height: 42
        hoverEnabled: true
        focusPolicy: Qt.TabFocus
        Accessible.name: root.title
        Keys.onReturnPressed: click()
        onClicked: root.titleWanted()
        HoverHandler { cursorShape: Qt.PointingHandCursor }
        background: CutRect {
            part: "row"
            fill: press.hovered || root.opened ? Tone.warmed : "transparent"
            Behavior on fill { ColorAnimation { duration: Tone.quick } }
            FocusRing { anchors.fill: parent; anchors.margins: -outset; keyboardFocusVisible: press.visualFocus; part: "row" }
        }
    }
    Column {
        id: words
        anchors.left: mark.right
        anchors.leftMargin: 12
        anchors.right: buttons.left
        anchors.rightMargin: 10
        anchors.verticalCenter: parent.verticalCenter
        Item {
            width: parent.width
            height: name.height
            Label {
                id: name
                anchors.left: parent.left
                width: Math.min(implicitWidth, parent.width - (root.marked ? 14 : 0) - (root.opens ? 20 : 0))
                horizontalAlignment: Text.AlignLeft
                visible: !root.changing
                text: root.title !== "" || !root.editable ? root.title : root.hint
                typeRole: "row"
                font.weight: Font.DemiBold
                inkRole: root.title === "" && root.editable ? "fg3" : "fg"
                elide: Text.ElideMiddle
                HoverHandler { id: nameHover; enabled: root.editable; cursorShape: Qt.IBeamCursor }
                TapHandler { enabled: root.editable; onTapped: root.rename() }
            }
            TextInput {
                id: field
                objectName: "drawerName"
                anchors.left: parent.left
                width: parent.width
                height: name.height
                visible: root.changing
                clip: true
                verticalAlignment: TextInput.AlignVCenter
                maximumLength: 80
                color: Lithic.fg
                selectionColor: Lithic.sel
                selectedTextColor: Lithic.onSel
                selectByMouse: true
                font.family: Lithic.font.sans
                font.pixelSize: name.font.pixelSize
                font.weight: Font.DemiBold
                Accessible.name: I18n.tr("Name")
                Keys.onReturnPressed: root.leaveName(true)
                Keys.onEnterPressed: root.leaveName(true)
                Keys.onEscapePressed: root.leaveName(false)
                onActiveFocusChanged: if (!activeFocus) root.leaveName(true)
            }
            // what can be changed has its line under it, in the accent while it is
            Rectangle {
                anchors.top: name.bottom
                anchors.topMargin: 1
                width: root.changing ? parent.width : Math.min(name.width, parent.width)
                height: root.changing ? 1.5 : 1
                color: root.changing ? Tone.accent : Tone.line
                opacity: root.editable && (root.changing || nameHover.hovered || root.title === "") ? 1 : 0
                Behavior on opacity { NumberAnimation { duration: Tone.quick } }
            }
            Rectangle {
                x: I18n.rtl ? name.x - 13 : name.x + name.width + 6
                anchors.verticalCenter: name.verticalCenter
                width: 7
                height: 7
                radius: 3.5
                color: Tone.accent
                scale: root.marked ? 1 : 0
                visible: scale > 0
                Behavior on scale { NumberAnimation { duration: Tone.move; easing.type: Easing.OutBack } }
            }
            Glyph {
                visible: root.opens
                x: I18n.rtl ? name.x - width - 2 : name.x + name.width + 2
                anchors.verticalCenter: name.verticalCenter
                name: "expand_more"
                size: 18
                ink: press.hovered || root.opened ? Lithic.fg : Lithic.fg3
                rotation: root.opened ? 180 : 0
                Behavior on rotation { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
            }
        }
        Label {
            width: parent.width
            horizontalAlignment: Text.AlignLeft
            visible: text !== ""
            text: root.caption
            typeRole: "caption"
            inkRole: "fg3"
            numeric: true
            elide: Text.ElideRight
        }
    }
    Row {
        id: buttons
        anchors.right: parent.right
        anchors.rightMargin: 9
        anchors.verticalCenter: parent.verticalCenter
        spacing: 2
        Row {
            id: extra
            spacing: 2
            anchors.verticalCenter: parent.verticalCenter
        }
        PaneTool {
            objectName: "drawerExpand"
            visible: root.expandable
            glyph: root.expanded ? "close_fullscreen" : "open_in_full"
            accessibleName: root.expanded ? I18n.tr("Beside the files") : I18n.tr("Full window")
            onClicked: root.expandWanted()
        }
        PaneTool {
            objectName: "drawerClose"
            glyph: "close"
            accessibleName: I18n.tr("Close")
            onClicked: root.closeWanted()
        }
    }
    Rectangle {
        x: 12
        width: parent.width - 24
        height: 1
        anchors.bottom: parent.bottom
        color: Tone.line
    }
}
