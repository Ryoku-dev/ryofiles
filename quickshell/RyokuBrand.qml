// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The Ryoku brand at the app's top-left corner: the 力 seal and the wordmark.
// The toolbar owns it in wide frames; the wordmark hides when the sidebar is
// closed so the mark and the toggle can sit side by side.
import QtQuick
import Lithic
import "Singletons"

Item {
    id: brand

    property bool showWordmark: true

    readonly property int sealSize: 18
    width: showWordmark ? sealSize + Tone.navMarkX + 6 + wordmark.implicitWidth : sealSize + Tone.navMarkX
    height: sealSize

    Text {
        id: seal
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

    Label {
        id: wordmark
        anchors.left: seal.right
        anchors.leftMargin: 6
        y: (brand.sealSize - height) / 2
        text: "Ryofiles"
        typeRole: Tone.engraved ? "group" : "title"
        inkRole: "fg"
        // spaced capitals are Lithic's; the other styles write the name plainly
        font.capitalization: Tone.engraved ? Font.AllUppercase : Font.MixedCase
        font.letterSpacing: Tone.engraved ? 1.6 : 0
        opacity: brand.showWordmark ? 1 : 0
        visible: opacity > 0
    }
}
