// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The Hub colophon binds to its page registry, so this one draws the sheet
// foot from the current folder id instead.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

Item {
    id: root

    property string folderId: "ryofiles"

    implicitWidth: barcode.implicitWidth + (UiPreferences.showJapaneseGloss
        ? gloss.implicitWidth + gloss.anchors.rightMargin : 0)
    implicitHeight: 26

    Label {
        id: gloss
        visible: UiPreferences.showJapaneseGloss
        anchors.right: barcode.left
        anchors.rightMargin: 16
        anchors.verticalCenter: parent.verticalCenter
        text: "力と美のために"
        typeRole: "caption"
        font.pixelSize: 11
        font.letterSpacing: 2
        inkRole: "fg3"
    }

    FolderBarcode {
        id: barcode
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        text: root.folderId
        ink: Lithic.fg3
        barHeight: 9
        unit: 1
    }
}
