// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The compact drawer's head: the 力 seal and app name (the toolbar hides its
// brand there) and a collapse-all action at the end.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

Item {
    id: head

    property bool anyOpen: true
    signal collapseAll()

    implicitHeight: Tone.engraved ? 40 : Math.max(40, Tone.fieldHeight)

    Text {
        id: seal
        anchors.left: parent.left
        anchors.leftMargin: 2
        anchors.verticalCenter: parent.verticalCenter
        text: "力"
        color: Tone.accent
        font.family: "Noto Sans CJK JP"
        font.pixelSize: 18
        font.weight: Font.Medium
        renderType: Text.NativeRendering
    }

    Label {
        anchors.left: seal.right
        anchors.leftMargin: 8
        anchors.verticalCenter: parent.verticalCenter
        text: I18n.tr("RYOFILES")
        typeRole: "group"
        inkRole: "fg2"
        font.capitalization: Font.AllUppercase
        font.letterSpacing: 1.6
    }

    Plaque {
        id: collapse
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        width: Tone.engraved ? 30 : Math.min(40, Math.max(32, Tone.fieldHeight))
        height: width
        kind: "quiet"
        glyph: "unfold_less"
        accessibleName: I18n.tr("Close every folder")
        focusPolicy: Qt.NoFocus
        enabled: head.anyOpen
        opacity: enabled ? 1 : 0.35
        onClicked: head.collapseAll()
    }
}
