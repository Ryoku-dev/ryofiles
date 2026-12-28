// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

pragma Singleton
import QtQuick

// The numbers of the window's frame. Everything that stands beside something
// else reads its room here.
QtObject {
    // below this the details panel gives its room to the files
    readonly property int compactMax: 980

    readonly property int windowPadding: 10
    readonly property int gap: 8
    readonly property int railWidth: 38
    // the side bar with its names
    readonly property int sideWidth: 240
    readonly property int spineWidth: 36
    // the panel takes a little of what a large window has to spare
    function panelWidth(window) { return Math.round(Math.max(244, Math.min(340, window * 0.17))); }
    // the sheet's tab has one length, or what stands beside it would move with every name
    function tabWidth(window) { return Math.round(Math.max(190, Math.min(300, window * 0.26))); }
    readonly property int lid: 44
    // the air around the find bar in its bay
    readonly property int bayGap: 7
    readonly property int bayRoom: 12
    readonly property int fieldHeight: 36
}
