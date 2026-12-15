// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Sheet colophon at the page's foot: motto and page barcode in Lithic's engraved style.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import ".."

Item {
    id: root

    property string pageId: "view"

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
        text: root.pageId
        ink: Lithic.fg3
        barHeight: 9
        unit: 1
    }
}
