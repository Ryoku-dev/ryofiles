// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The way to the open folder, on one quiet line beside its tab. Each folder
// opens on a click and takes what is dropped on it. Those the reader just came
// up from stay at the end, fainter, so nothing moves on the way up. What does
// not fit folds into one part that lists it.
import QtQuick
import QtQuick.Controls as Controls
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/folio.js" as Folio

Item {
    id: root
    objectName: "pathStrip"

    required property FileDrag transfer
    required property Item stage
    // { path, title } from the root of the place down, and which one is open
    property var steps: []
    property int current: 0
    signal climbed(string path)
    signal opened(string path)
    signal edited()

    // a name has this much beside it, then the sign that leads to the next
    readonly property real pad: 9
    readonly property real lead: 16
    readonly property var plan: Folio.strip(root.steps.map(step => Math.min(200, Math.ceil(fontOf.advanceWidth(step.title)) + 1) + 2 * root.pad + root.lead),
        root.current, root.width + root.lead, 0, 26 + root.lead)

    FontMetrics { id: fontOf; font.family: Lithic.font.sans; font.pixelSize: 14; font.weight: Font.DemiBold }

    // The parts stay while the way changes; only what is new is built.
    ListModel { id: parts }
    readonly property int wanted: plan.slots.length
    onWantedChanged: _count()
    Component.onCompleted: _count()
    function _count() {
        while (parts.count < root.wanted) parts.append({ n: parts.count });
        if (parts.count > root.wanted) parts.remove(root.wanted, parts.count - root.wanted);
    }

    Repeater {
        model: parts
        T.AbstractButton {
            id: leaf
            required property int index
            readonly property var slot: root.plan.slots[index] || ({ step: -1, x: 0, width: 0 })
            // -1 is the part that holds the others
            readonly property var step: root.steps[slot.step] || null
            readonly property bool here: step !== null && slot.step === root.current
            readonly property bool past: slot.step > root.current
            objectName: step ? "step-" + step.path : "step-more"
            x: I18n.rtl ? root.width - slot.x - slot.width : slot.x
            width: slot.width
            height: root.height
            hoverEnabled: true
            focusPolicy: Qt.TabFocus
            Accessible.role: Accessible.Button
            Accessible.name: step ? step.title : I18n.tr("More folders of this path")
            // the folder can change under a press, and this part then stands for another step
            readonly property string mine: (step ? step.path : "") + " " + here
            property string aim: ""
            onPressed: aim = mine
            onClicked: if (aim !== mine) return; else if (here) root.edited(); else if (step) root.climbed(step.path); else more.show()
            HoverHandler { cursorShape: Qt.PointingHandCursor }

            // a new one comes out of the folder before it
            property real come: 0
            Component.onCompleted: come = 1
            Behavior on come { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
            opacity: come
            transform: Translate { x: (I18n.rtl ? 12 : -12) * (1 - leaf.come) }
            readonly property bool lit: hovered || visualFocus || drop.containsDrag

            background: Item {
                CutRect {
                    x: I18n.rtl ? root.lead : 0
                    width: parent.width - root.lead
                    height: 30
                    anchors.verticalCenter: parent.verticalCenter
                    part: "row"
                    fill: drop.containsDrag ? Lithic.alpha(Tone.accent, 0.22) : Tone.warmed
                    opacity: leaf.lit ? 1 : 0
                    scale: leaf.down ? 0.96 : 1
                    Behavior on opacity { NumberAnimation { duration: Tone.quick } }
                    Behavior on scale { NumberAnimation { duration: Tone.quick } }
                    FocusRing { anchors.fill: parent; anchors.margins: -outset; keyboardFocusVisible: leaf.visualFocus; part: "row" }
                }
                Glyph {
                    visible: leaf.index < parts.count - 1
                    x: I18n.rtl ? 1 : parent.width - width - 1
                    anchors.verticalCenter: parent.verticalCenter
                    name: I18n.rtl ? "chevron_left" : "chevron_right"
                    size: 14
                    ink: Lithic.fg3
                    opacity: leaf.past || leaf.here ? 0.5 : 1
                    Behavior on opacity { NumberAnimation { duration: Tone.move } }
                }
            }
            contentItem: Item {
                Label {
                    x: I18n.rtl ? parent.width - width - root.pad : root.pad
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.max(0, leaf.width - 2 * root.pad - root.lead)
                    horizontalAlignment: leaf.step ? Text.AlignLeft : Text.AlignHCenter
                    text: leaf.step ? leaf.step.title : "…"
                    typeRole: "detail"
                    font.pixelSize: 14
                    font.weight: leaf.here ? Font.DemiBold : Font.Normal
                    ink: leaf.lit || leaf.here ? Lithic.fg : leaf.past ? Lithic.fg3 : Lithic.fg2
                    Behavior on ink { ColorAnimation { duration: Tone.quick } }
                    elide: Text.ElideMiddle
                }
            }

            Tooltip {
                parent: root.stage
                anchorItem: leaf
                text: !leaf.step ? leaf.Accessible.name : leaf.here ? I18n.tr("%1. Click to type a path.").arg(leaf.step.path) : leaf.step.path
                visible: leaf.hovered && root.transfer.enabled && !root.transfer.active && !more.visible
            }
            FileDropArea {
                id: drop
                anchors.fill: parent
                transfer: root.transfer
                folder: leaf.step ? leaf.step.path : ""
                bare: true
            }
            TapHandler {
                acceptedButtons: Qt.MiddleButton
                onTapped: if (leaf.step) root.opened(leaf.step.path)
            }
        }
    }

    Controls.Popup {
        id: more
        objectName: "pathMore"
        padding: 0
        margins: 8
        background: null
        focus: true
        closePolicy: Controls.Popup.CloseOnEscape | Controls.Popup.CloseOnPressOutside
        function show() {
            const at = root.plan.slots.findIndex(slot => slot.step < 0);
            const slot = root.plan.slots[at];
            x = I18n.rtl ? root.width - slot.x - implicitWidth : slot.x;
            y = root.height + 4;
            hidden.visible = true;
            open();
        }
        onOpened: hidden.forceActiveFocus(Qt.PopupFocusReason)
        FileContextMenu {
            id: hidden
            objectName: "pathMoreList"
            // those above the open folder, and apart from them those below it
            items: {
                const row = i => ({ label: root.steps[i].title, glyph: "folder", action: root.steps[i].path });
                const above = root.plan.folded.filter(i => i < root.current).map(row), below = root.plan.folded.filter(i => i > root.current).map(row);
                return above.length && below.length ? above.concat([{ divider: true }], below) : above.concat(below);
            }
            onAction: path => { more.close(); root.climbed(path); }
        }
    }
}
