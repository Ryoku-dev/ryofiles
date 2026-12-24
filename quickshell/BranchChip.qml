// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The branch the open folder is on, and how many files of its repository
// changed. It is there only in a repository; a click opens what changed, the
// other button the branches.
import QtQuick
import QtQuick.Templates as T
import QtQuick.Window
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

T.AbstractButton {
    id: root
    objectName: "branchChip"
    required property Repository repo
    // a narrow sheet has no room for the name
    property bool short: false
    property bool open: false
    readonly property int count: repo.rows.length
    // it keeps its words while it goes
    property string _name: ""
    Binding on _name { when: root.repo.here; restoreMode: Binding.RestoreNone; value: root.repo.branch }

    readonly property real full: 30 + (short ? 0 : Math.min(130, name.implicitWidth) + 6) + (count > 0 ? number.implicitWidth + 8 : 0) + 6
    property real shown: repo.here ? 1 : 0
    Behavior on shown { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
    width: full * shown
    height: 32
    visible: shown > 0
    opacity: shown
    clip: shown < 1
    hoverEnabled: true
    focusPolicy: Qt.TabFocus
    Accessible.role: Accessible.Button
    Accessible.name: hint.text
    Keys.onReturnPressed: click()
    signal branchesWanted()
    HoverHandler { cursorShape: Qt.PointingHandCursor }
    TapHandler { acceptedButtons: Qt.RightButton; onTapped: root.branchesWanted() }
    scale: down ? 0.96 : 1
    Behavior on scale { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutBack } }
    background: CutRect {
        part: Tone.engraved ? "" : "row"
        cut: Tone.engraved ? 5 : partCut(part, "")
        fill: root.open ? Tone.raised : root.hovered ? Tone.hover : "transparent"
        Behavior on fill { ColorAnimation { duration: Tone.quick } }
        FocusRing { anchors.fill: parent; anchors.margins: -outset; keyboardFocusVisible: root.visualFocus; part: "row" }
    }
    contentItem: Item {
        Sign {
            id: sign
            x: I18n.rtl ? parent.width - width - 8 : 8
            anchors.verticalCenter: parent.verticalCenter
            name: "branch"
            size: 16
            ink: root.open || root.hovered ? Lithic.fg : Lithic.fg3
        }
        Label {
            id: name
            visible: !root.short
            x: I18n.rtl ? sign.x - width - 6 : sign.x + sign.width + 6
            anchors.verticalCenter: parent.verticalCenter
            width: Math.min(130, implicitWidth)
            text: root._name
            textFormat: Text.PlainText
            typeRole: "detail"
            font.pixelSize: 13
            ink: root.open || root.hovered ? Lithic.fg : Lithic.fg3
            elide: Text.ElideMiddle
        }
        Label {
            id: number
            visible: root.count > 0
            readonly property real start: root.short ? sign.x + (I18n.rtl ? 0 : sign.width) : I18n.rtl ? name.x : name.x + name.width
            x: I18n.rtl ? start - width - 8 : start + 8
            anchors.verticalCenter: parent.verticalCenter
            text: root.count + (root.repo.status && root.repo.status.partial ? "+" : "")
            typeRole: "monoSm"
            font.pixelSize: 12
            font.weight: Font.DemiBold
            ink: Tone.accent
            numeric: true
        }
    }
    Tooltip {
        id: hint
        parent: root.Window.contentItem
        anchorItem: root
        text: root.count === 0 ? I18n.tr("On branch %1, nothing changed").arg(root._name)
            : root.count === 1 ? I18n.tr("On branch %1, 1 changed file").arg(root._name) : I18n.tr("On branch %1, %2 changed files").arg(root._name).arg(root.count)
        visible: root.hovered && !root.open && root.shown === 1
    }
}
