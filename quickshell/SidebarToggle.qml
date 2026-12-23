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
    readonly property bool down: press.pressed
    readonly property alias hovered: hover.hovered
    readonly property real pressX: press.pressed ? press.mouseX : 0
    readonly property real pressY: press.pressed ? press.mouseY : 0
    readonly property color ink: hover.hovered || press.pressed ? Lithic.fg : Lithic.fg2
    signal clicked()

    CutRect {
        anchors.fill: parent
        part: "iconButton"
        fill: Lithic.stateFill("transparent", toggle.ink, hover.hovered, press.pressed, false)
        pressSource: toggle
        pressInk: toggle.ink
        ChiselColorBehavior on fill {
            duration: hover.hovered ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut
        }
    }

    SidebarGlyph {
        anchors.centerIn: parent
        width: LithicTokens.size.iconPlaqueIconSmall
        height: LithicTokens.size.iconPlaqueIconSmall
        open: toggle.open ? 1 : 0
        ink: toggle.ink
    }

    HoverHandler { id: hover; enabled: toggle.enabled }
    MouseArea {
        id: press
        anchors.fill: parent
        cursorShape: Qt.PointingHandCursor
        onClicked: toggle.clicked()
    }
}
