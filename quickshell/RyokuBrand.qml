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
        typeRole: "group"
        inkRole: "fg"
        font.capitalization: Font.AllUppercase
        font.letterSpacing: 1.6
        opacity: brand.showWordmark ? 1 : 0
        visible: opacity > 0
    }
}
