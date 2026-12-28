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
    readonly property var _style: Lithic.style
    // Ornaments (the registration sheet, the tick ruler, the number and kanji gloss,
    // the barcode) belong to the engraved style alone.
    readonly property bool engraved: _style.look.engraved
    // the planes of the style in use, from the library
    readonly property var _planes: Lithic.planes()
    // The files never lie on the tone of the window's side. An older Lithic and
    // some palettes give both the same one; then the sheet is lifted off it.
    function _light(ink) { return 0.3 * ink.r + 0.6 * ink.g + 0.1 * ink.b; }
    readonly property bool _flat: Math.abs(_light(_planes.pane) - _light(_planes.side)) < 0.028
    readonly property color side: _flat && !Lithic.dark ? Lithic.mix(_planes.side, Lithic.fg, 0.07) : _planes.side
    readonly property color pane: _flat && Lithic.dark ? Lithic.mix(Lithic.mix(_planes.side, Lithic.fg, 0.075), Lithic.gold, 0.02) : _planes.pane
    // Lithic sets a sheet apart by its tone and draws it with a fine line as well
    readonly property color paneStroke: engraved ? Lithic.mix(pane, Lithic.fg, 0.13) : _planes.paneStroke
    readonly property color card: _planes.card
    readonly property color cardStroke: _planes.cardStroke
    readonly property color line: Lithic.alpha(Lithic.fg, Lithic.dark ? 0.08 : 0.1)
    readonly property color guide: Lithic.alpha(Lithic.fg, Lithic.dark ? 0.16 : 0.2)
    readonly property color guideLit: Lithic.alpha(Lithic.fg, Lithic.dark ? 0.36 : 0.42)
    // the round designs take their state layers from the style (Material: 0.08, 0.10)
    readonly property color hover: engraved ? Lithic.alpha(Lithic.fg, Lithic.dark ? 0.06 : 0.07)
        : Lithic.alpha(Lithic.fg, _style.alpha.hoverPlane)
    readonly property color press: engraved ? Lithic.alpha(Lithic.fg, Lithic.dark ? 0.1 : 0.12)
        : Lithic.alpha(Lithic.fg, _style.alpha.pressRow)
    // the face of the one main action, and the accent as a line, a mark or a word:
    // on light paper that face is too pale to read
    readonly property color main: engraved ? Lithic.gold : Lithic.sel
    readonly property color accent: engraved && Lithic.dark ? Lithic.gold : Lithic.sel

    // a small button on a sheet, and a line under the pointer. From the sheet up:
    // Fluent's dark sheet is a plane of its palette itself
    readonly property color raised: Lithic.mix(pane, Lithic.fg, 0.085)
    readonly property color warmed: Lithic.mix(pane, Lithic.fg, 0.055)
    // a folder is paper too, a shade over its sheet, and drawn by its line
    readonly property color folderFront: Lithic.mix(pane, Lithic.fg, 0.055)
    readonly property color folderBack: Lithic.mix(pane, Lithic.fg, 0.14)
    readonly property color folderLine: Lithic.mix(pane, Lithic.fg, 0.22)
    readonly property color chosenFill: Lithic.mix(pane, accent, 0.26)
    // the card under code, sound and archives
    readonly property color plate: Lithic.mix(pane, Lithic.fg, 0.1)
    // a page of prose is paper in the dark as well
    readonly property color paper: Lithic.dark ? Lithic.mix(Lithic.fg, pane, 0.04) : Lithic.mix(pane, Lithic.white, 0.75)
    // on a light sheet its edge is all that tells the page from it
    readonly property color paperEdge: Lithic.dark ? "transparent" : Lithic.mix(paper, Lithic.fg, 0.16)
    readonly property color paperInk: Lithic.dark ? Lithic.mix(pane, Lithic.fg, 0.08) : Lithic.fg
    readonly property color paperFaint: Lithic.dark ? Lithic.mix(pane, Lithic.fg, 0.28) : Lithic.fg2

    // the roles a chosen line and a row of a list wear: the style names their face and
    // its ink, so a round design's selection is its own container rather than a wash
    readonly property color navInk: Lithic.paint("navInk")
    readonly property color rowInk: Lithic.paint("rowInk")
    readonly property color rowOn: Lithic.paint("rowOn")
    readonly property color rowOnInk: Lithic.paint("rowOnInk")
    readonly property color rowPlane: Lithic.paint("rowPlane")
    readonly property color rowLine: Lithic.paint("rowLine")

    // the rule between a pane and its foot strip
    readonly property color divider: engraved ? guide : rowLine

    // A file item's selection and hover. Lithic keeps its faint washes; a round
    // design lays the role's ink over the page, as its list rows do.
    readonly property color selectionWash: engraved ? chosenFill : rowOn
    readonly property color selectionHoverWash: engraved ? Lithic.mix(chosenFill, Lithic.fg, 0.05)
        : Lithic.mix(rowOn, rowOnInk, _style.alpha.hoverPlane)
    readonly property color boxWash: engraved ? Lithic.alpha(accent, 0.26)
        : Lithic.alpha(accent, _style.look.layer ? 0.16 : 0.12)
    readonly property color hoverWash: engraved ? Lithic.alpha(Lithic.fg, 0.06)
        : Lithic.alpha(rowInk, _style.alpha.hoverPlane)
    readonly property color accentInk: engraved ? Lithic.onGold : Lithic.onSel
    // the open page's wash and the ink on it
    readonly property color select: engraved ? Lithic.container : Lithic.paint("navOn")
    readonly property color selectInk: engraved ? Lithic.containerInk : Lithic.paint("navOnInk")

    // the state layers a nav line lays over its plane
    function stateHover(ink) {
        return Lithic.alpha(ink, _style.alpha.hoverPlane);
    }
    function statePress(ink) {
        return Lithic.alpha(ink, _style.alpha.pressRow + _style.alpha.hoverPlane);
    }

    // cuts, which each design turns into its own corner
    readonly property int cardCut: LithicTokens.cut.mid
    readonly property int rowCut: LithicTokens.cut.small

    // One vocabulary for the nav tree and its folded rail: every row, glyph
    // and inset reads these, so repeated items cannot drift apart.
    readonly property int navInset: engraved ? LithicTokens.space.s2 : _style.size.navInset
    readonly property int navGlyph: engraved ? LithicTokens.size.menuIcon : _style.size.navIcon
    readonly property int navRow: engraved ? 34 : _style.size.navHeight
    readonly property int navGap: _style.size.navGap
    readonly property int navBar: _style.size.navBar
    // how far a nav line stands from the edge of the tree
    readonly property int navEdge: engraved ? 4 : 8
    // where a nav line's words start, level with the end of its mark
    readonly property int navText: navEdge + navInset + navGlyph + navGap
    // from the Hub's HubSidebar: head x:12 + mark leftMargin:2, body x:4
    readonly property int treeInset: 4

    // the file header is the Hub's plain title bar outside the engraved style
    readonly property int topBarHeight: 48

    // the floating planes and the scroll rail, from the style's own parts
    readonly property color menuFill: Lithic.paint("menu")
    readonly property color menuStroke: Lithic.paint("menuStroke")
    readonly property color menuHover: Lithic.hoverPlane(menuFill, 1)
    readonly property color menuPress: Lithic.pressRow(menuFill, 1)
    readonly property int menuItem: _style.size.menuItem
    readonly property int menuItemGap: _style.size.menuItemGap
    readonly property int menuItemInset: _style.size.menuItemInset
    readonly property int menuInset: _style.size.menuInset
    readonly property int menuIcon: _style.size.menuIcon
    readonly property int menuGap: _style.size.menuIconGap
    readonly property int menuPad: _style.size.menuPaddingVertical
    readonly property int menuDividerInset: _style.size.menuDividerInset
    readonly property int scrollThumb: _style.size.scrollThumb
    readonly property color scrollThumbColor: Lithic.paint("thumb")
    readonly property color scrollThumbActive: Lithic.paint("thumbActive")

    // Newer Lithic builds expose fixed tonal categories. Keep the sidebar's
    // category option usable with older builds through their semantic palette.
    function categoryTone(hue) {
        if (typeof Lithic.tonal === "function") return Lithic.tonal(hue);
        const fills = [Lithic.amber, Lithic.jasper, Lithic.gold];
        const index = ((hue % fills.length) + fills.length) % fills.length;
        const fill = fills[index];
        return { fill: fill, ink: Lithic.inkOn(fill) };
    }

    // quick, interruptible feedback; a new target cuts into a running move. Lithic keeps the
    // sheet's own pace; the round designs move at their style's
    readonly property int quick: Lithic.duration(engraved ? 120 : _style.motion.hoverIn)
    readonly property int move: Lithic.duration(engraved ? 240 : _style.motion.spatial)
    readonly property int unfold: Lithic.duration(engraved ? 260 : _style.motion.unfold)
    readonly property int stagger: Lithic.reduceMotion ? 0 : 18
}
