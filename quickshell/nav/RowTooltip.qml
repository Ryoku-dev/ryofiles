// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Hover tooltip for the sidebar's small action icons. The holder is a wide
// item (the sidebar) so placement stays inside the rail.
import QtQuick
import Lithic

Tooltip {
    id: tip
    property Item holder: null

    parent: tip.holder || (tip.anchorItem ? tip.anchorItem.parent : null)
    enter: Transition {
        NumberAnimation { property: "opacity"; from: 0; to: 1; duration: 120 }
    }
}
