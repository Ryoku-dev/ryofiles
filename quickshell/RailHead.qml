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
        visible: Tone.engraved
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

    RyokuMark {
        id: mark
        visible: !Tone.engraved
        anchors.left: parent.left
        anchors.leftMargin: Tone.navInset
        anchors.verticalCenter: parent.verticalCenter
        width: 20
        height: 18
        ink: Lithic.fg
        accent: Tone.accent
    }

    Label {
        anchors.left: Tone.engraved ? seal.right : mark.right
        anchors.leftMargin: Tone.engraved ? 8 : 10
        anchors.verticalCenter: parent.verticalCenter
        text: Tone.engraved ? I18n.tr("RYOFILES") : I18n.tr("Ryofiles")
        typeRole: Tone.engraved ? "group" : "section"
        inkRole: Tone.engraved ? "fg2" : "fg"
        font.capitalization: Tone.engraved ? Font.AllUppercase : Font.MixedCase
        font.letterSpacing: Tone.engraved ? 1.6 : 0
    }

    Plaque {
        id: collapse
        part: "iconButton"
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
