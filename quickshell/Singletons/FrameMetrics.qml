// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

pragma Singleton
import QtQuick

// The numbers of the window's frame. Everything that stands beside something
// else reads its room here.
QtObject {
    // below this the details panel gives its room to the files
    readonly property int compactMax: 760

    readonly property int windowPadding: 8
    readonly property int gap: 6
    readonly property int railWidth: 42
    readonly property int spineWidth: 36
    readonly property int panelWidth: 260
    readonly property int lid: 44
    // the air around the find bar in its bay
    readonly property int bayGap: 8
    readonly property int fieldHeight: 36
}
