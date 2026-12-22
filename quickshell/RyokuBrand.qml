// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The Ryoku brand at the app's top-left corner: the 力 seal and the wordmark in
// Lithic's engraved style, and the Ryoku mark with a mixed-case name elsewhere.
// The toolbar owns it in wide frames; the wordmark hides when the sidebar is
// closed so the mark and the toggle can sit side by side.
import QtQuick
import Lithic
import "Singletons"

Item {
    id: brand

    property bool showWordmark: true

    readonly property int sealSize: 18
    readonly property int markWidth: Tone.engraved ? sealSize : 20
    width: showWordmark ? Tone.navMarkX + markWidth + 6 + wordmark.implicitWidth
        : Tone.navMarkX + markWidth
    height: sealSize

    Text {
        id: seal
        visible: Tone.engraved
        anchors.left: parent.left
        anchors.leftMargin: Tone.navMarkX
        y: -3
        text: "力"
        color: Tone.accent
        font.family: "Noto Sans CJK JP"
        font.pixelSize: brand.sealSize
        font.weight: Font.Medium
        renderType: Text.NativeRendering
    }

    RyokuMark {
        id: mark
        visible: !Tone.engraved
        anchors.left: parent.left
        anchors.leftMargin: Tone.navMarkX
        anchors.verticalCenter: parent.verticalCenter
        width: 20
        height: 18
        ink: Lithic.fg
        accent: Tone.accent
    }

    Label {
        id: wordmark
        anchors.left: Tone.engraved ? seal.right : mark.right
        anchors.leftMargin: 6
        y: (brand.sealSize - height) / 2
        text: "Ryofiles"
        typeRole: Tone.engraved ? "group" : "section"
        inkRole: "fg"
        font.capitalization: Tone.engraved ? Font.AllUppercase : Font.MixedCase
        font.letterSpacing: Tone.engraved ? 1.6 : 0
        opacity: brand.showWordmark ? 1 : 0
        visible: opacity > 0
    }
}
