// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The rail toggle in the toolbar: a quiet plaque holding the morphing pane glyph.
// Hover and press use the live design's washes; the glyph fills as the rail opens.
import QtQuick
import Lithic
import "Singletons"

Item {
    id: toggle

    property bool open: true
    signal clicked()

    CutRect {
        anchors.fill: parent
        cut: Tone.rowCut
        fill: press.pressed ? Tone.press : Tone.hover
        opacity: press.pressed || hover.hovered ? 1 : 0
        Behavior on opacity { NumberAnimation { duration: Tone.quick } }
    }

    SidebarGlyph {
        anchors.centerIn: parent
        width: LithicTokens.size.iconPlaqueIconSmall
        height: LithicTokens.size.iconPlaqueIconSmall
        open: toggle.open ? 1 : 0
        ink: hover.hovered ? Lithic.fg : Lithic.fg2
    }

    HoverHandler { id: hover; enabled: toggle.enabled }
    MouseArea {
        id: press
        anchors.fill: parent
        cursorShape: Qt.PointingHandCursor
        onClicked: toggle.clicked()
    }
}
