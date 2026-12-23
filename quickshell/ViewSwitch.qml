// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// How the folder is shown, in words. The mark under the chosen one slides: its
// front lands first and its tail catches up.
import QtQuick
import QtQuick.Templates as T
import Lithic
import "Singletons"

Item {
    id: root

    // { value, label, glyph, name }
    property var choices: []
    property var value
    // a narrow sheet has no room for words
    property bool short: false
    signal chosen(var value)

    readonly property int at: choices.findIndex(choice => choice.value === value)
    property real _from: 0
    property real _to: 0
    readonly property string _head: Clock.name()
    readonly property string _tail: Clock.name()
    property bool _set: false

    onAtChanged: Qt.callLater(slide)
    onShortChanged: Qt.callLater(jump)
    onChoicesChanged: Qt.callLater(jump)
    Component.onCompleted: Qt.callLater(jump)

    function _seat() { return root.at < 0 ? null : options.itemAt(root.at); }
    function jump() {
        const item = root._seat();
        Clock.stop(root._head);
        Clock.stop(root._tail);
        root._from = item ? item.x : 0;
        root._to = item ? item.x + item.width : 0;
        root._set = item !== null;
    }
    function slide() {
        const item = root._seat();
        if (!item || !root._set || root._to <= root._from) return root.jump();
        const a = root._from, b = root._to;
        const spring = Clock.small, on = item.x > a;
        const quick = [Math.max(0.8, spring[0]), spring[1] * 1.25], slow = [Math.max(0.8, spring[0]), spring[1] * 0.72];
        Clock.run(root._tail, on ? slow : quick, v => root._from = a + (item.x - a) * v);
        Clock.run(root._head, on ? quick : slow, v => root._to = b + (item.x + item.width - b) * v);
    }

    implicitWidth: words.implicitWidth
    implicitHeight: 32

    CutRect {
        x: root._from
        width: Math.max(2, root._to - root._from)
        height: root.height
        part: Tone.engraved ? "" : "row"
        cut: Tone.engraved ? 5 : partCut(part, "")
        fill: Tone.raised
    }
    Row {
        id: words
        // the words can settle after the choice did
        onPositioningComplete: if (root._set && !Clock.busy(root._head) && !Clock.busy(root._tail)) root.jump()
        Repeater {
            id: options
            model: root.choices
            T.AbstractButton {
                id: option
                required property var modelData
                readonly property bool on: modelData.value === root.value
                objectName: modelData.name
                implicitWidth: root.short ? 32 : word.implicitWidth + 24
                height: root.height
                hoverEnabled: true
                focusPolicy: Qt.TabFocus
                Accessible.name: modelData.label
                Accessible.checked: on
                onClicked: root.chosen(modelData.value)
                HoverHandler { cursorShape: Qt.PointingHandCursor }
                background: CutRect {
                    part: Tone.engraved ? "" : "row"
                    cut: Tone.engraved ? 5 : partCut(part, "")
                    fill: option.hovered && !option.on ? Tone.hover : "transparent"
                    FocusRing { anchors.fill: parent; anchors.margins: -outset; keyboardFocusVisible: option.visualFocus; part: "row" }
                }
                contentItem: Item {
                    Label {
                        id: word
                        visible: !root.short
                        anchors.centerIn: parent
                        text: option.modelData.label
                        typeRole: "detail"
                        font.pixelSize: 13
                        ink: option.on || option.hovered ? Lithic.fg : Lithic.fg3
                    }
                    Glyph {
                        visible: root.short
                        anchors.centerIn: parent
                        name: option.modelData.glyph
                        size: 18
                        ink: option.on ? Lithic.fg : Lithic.fg3
                    }
                }
                scale: down ? 0.96 : 1
                Behavior on scale { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutBack } }
            }
        }
    }
}
