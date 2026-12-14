// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

pragma Singleton

import QtQuick
import Quickshell
import Lithic

// Settings' surfaces and motion, in the design language the desktop draws in (Lithic.design).
// Lithic lays everything on one paper and draws each plane by its cut hairline; the round
// designs lift the page and its groups of rows off the ground in their palette's surface
// containers. Every shape is a CutRect, so its corners follow the design too.
Singleton {
    readonly property string design: Lithic.shape.id
    readonly property bool flat: design === "lithic"

    // the planes of the style in use, from the library
    readonly property var _planes: Lithic.planes()

    readonly property color side: _planes.side
    readonly property color pane: _planes.pane
    readonly property color paneStroke: _planes.paneStroke
    readonly property color card: _planes.card
    readonly property color cardStroke: _planes.cardStroke
    readonly property color line: Lithic.alpha(Lithic.fg, Lithic.dark ? 0.08 : 0.1)
    readonly property color guide: Lithic.alpha(Lithic.fg, Lithic.dark ? 0.16 : 0.2)
    readonly property color guideLit: Lithic.alpha(Lithic.fg, Lithic.dark ? 0.36 : 0.42)
    readonly property color hover: Lithic.alpha(Lithic.fg, Lithic.dark ? 0.06 : 0.07)
    readonly property color press: Lithic.alpha(Lithic.fg, Lithic.dark ? 0.1 : 0.12)
    readonly property color accent: Lithic.sel
    // Faint state washes: selection 32%, selected and hovered 40%, hover 6%.
    readonly property color selectionWash: Lithic.alpha(Lithic.sel, 0.32)
    readonly property color selectionHoverWash: Lithic.alpha(Lithic.sel, 0.40)
    readonly property color boxWash: Lithic.alpha(Lithic.sel, 0.12)
    readonly property color hoverWash: Lithic.alpha(Lithic.fg, 0.06)
    readonly property color accentInk: Lithic.onSel
    // the open page's wash and the ink on it
    readonly property color select: Lithic.container
    readonly property color selectInk: Lithic.containerInk

    // cuts, which each design turns into its own corner
    readonly property int paneCut: LithicTokens.cut.large
    readonly property int cardCut: LithicTokens.cut.mid
    readonly property int rowCut: LithicTokens.cut.small

    // One vocabulary for the nav tree and its folded rail: every row, glyph
    // and inset reads these, so repeated items cannot drift apart.
    readonly property int navInset: LithicTokens.space.s2
    readonly property int navGlyph: LithicTokens.size.menuIcon
    readonly property int navRow: LithicTokens.size.menuItem
    // from the Hub's HubSidebar: head x:12 + mark leftMargin:2, body x:4
    readonly property int navMarkX: 14
    readonly property int treeInset: 4

    // quick, interruptible feedback; a new target cuts into a running move
    readonly property int quick: Lithic.duration(120)
    readonly property int move: Lithic.duration(240)
    readonly property int unfold: Lithic.duration(260)
    readonly property int slow: Lithic.duration(200)
    readonly property int stagger: Lithic.reduceMotion ? 0 : 18
}
