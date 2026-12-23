// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A small icon to press at the top of a drawer, with its name under the pointer.
import QtQuick
import QtQuick.Window
import Lithic

Plaque {
    id: tool
    part: "iconButton"
    width: 34
    height: 34
    kind: "quiet"
    focusPolicy: Qt.TabFocus
    Tooltip {
        parent: tool.Window.contentItem
        anchorItem: tool
        text: tool.accessibleName
        visible: tool.hovered
    }
}
