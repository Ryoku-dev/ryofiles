// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The sidebar's head: the 力 seal and app name when the toolbar hides its
// brand, a search field, and a collapse-all action at the end.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

Item {
    id: head

    property bool anyOpen: true
    property string searchText: ""
    property bool showBrand: false
    // Exposed so a press outside the field can find and defocus it.
    property alias searchField: searchField
    signal collapseAll()
    signal searchChanged(string text)

    function focusSearch() {
        searchField.forceActiveFocus();
    }

    implicitHeight: Tone.engraved ? 40 : Math.max(40, Tone.searchHeight)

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
        visible: head.showBrand
    }

    Label {
        anchors.left: seal.right
        anchors.leftMargin: 8
        anchors.verticalCenter: parent.verticalCenter
        text: "Ryofiles"
        typeRole: Tone.engraved ? "group" : "title"
        inkRole: Tone.engraved ? "fg2" : "fg"
        font.capitalization: Tone.engraved ? Font.AllUppercase : Font.MixedCase
        font.letterSpacing: Tone.engraved ? 1.6 : 0
        visible: head.showBrand
    }

    Search {
        id: searchField
        anchors.left: parent.left
        anchors.right: collapse.left
        anchors.rightMargin: 8
        anchors.verticalCenter: parent.verticalCenter
        height: Tone.searchHeight
        placeholderText: I18n.tr("Search folders")
        shortcutHint: "/"
        accessibleName: I18n.tr("Search folders")
        text: head.searchText
        onTextChanged: head.searchChanged(text)
        // An abandoned edit must not break the binding: once focus leaves,
        // the field follows the shared search text again, so programmatic
        // clears reach it.
        onActiveFocusChanged: {
            if (!activeFocus)
                searchField.text = Qt.binding(() => head.searchText);
        }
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
