// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

pragma Singleton
import QtQuick

// The frame numbers that were once repeated across MainWindow, the masthead
// and the status line. One place to change the app's geometry.
QtObject {
    readonly property int compactMax: 760
    readonly property int mediumMax: 1100

    readonly property int windowPadding: 8
    readonly property int toolbarGap: 8
    readonly property int sidebarGap: 0
    readonly property int fieldGap: 8
    readonly property int toolbarGroupGap: 13
    readonly property int fieldHeight: 36
    readonly property int toolbarBrandRoom: 40

    readonly property int sidebarTreeWidth: 272
    readonly property int contentInsetExpanded: 34
    readonly property int contentInsetMedium: 21
    readonly property int contentInsetCompact: 13

    readonly property int mastheadInset: 28
    readonly property int mastheadCompactInset: 52
    readonly property int mastheadEndRoom: 48
}
