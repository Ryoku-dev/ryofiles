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
    readonly property var _style: Lithic.style
    // Ornaments (the registration sheet, the tick ruler, the number and kanji gloss,
    // the barcode) belong to the engraved style alone.
    readonly property bool engraved: _style.look.engraved
    // how the style builds its lists: ruled, segmented, boxed or cards
    readonly property string rows: _style.look.rows
    // Material's rows are segmented; its tab strip closes up
    readonly property bool segmented: _style.look.rows === "segmented"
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
    // the round designs take their state layers from the style (Material: 0.08, 0.10)
    readonly property color hover: engraved ? Lithic.alpha(Lithic.fg, Lithic.dark ? 0.06 : 0.07)
        : Lithic.alpha(Lithic.fg, _style.alpha.hoverPlane)
    readonly property color press: engraved ? Lithic.alpha(Lithic.fg, Lithic.dark ? 0.1 : 0.12)
        : Lithic.alpha(Lithic.fg, _style.alpha.pressRow)
    readonly property color accent: Lithic.sel
    readonly property color focus: Lithic.paint("focus")

    // the roles a chosen line and a row of a list wear: the style names their face and
    // its ink, so a round design's selection is its own container rather than a wash
    readonly property color navInk: Lithic.paint("navInk")
    readonly property color navOn: Lithic.paint("navOn")
    readonly property color navOnInk: Lithic.paint("navOnInk")
    readonly property color rowInk: Lithic.paint("rowInk")
    readonly property color rowOn: Lithic.paint("rowOn")
    readonly property color rowOnInk: Lithic.paint("rowOnInk")
    readonly property color rowPlane: Lithic.paint("rowPlane")
    readonly property color rowLine: Lithic.paint("rowLine")
    readonly property color menuOn: Lithic.paint("menuOn")
    readonly property color menuOnInk: Lithic.paint("menuOnInk")

    // the rule between a pane and its foot strip
    readonly property color divider: engraved ? guide : rowLine
    readonly property bool hasDivider: engraved || rowLine.a > 0

    // A file item's selection and hover. Lithic keeps its faint washes; a round
    // design lays the role's ink over the page, as its list rows do.
    readonly property color selectionWash: engraved ? Lithic.alpha(Lithic.sel, 0.32) : rowOn
    readonly property color selectionHoverWash: engraved ? Lithic.alpha(Lithic.sel, 0.40)
        : Lithic.mix(rowOn, rowOnInk, _style.alpha.hoverPlane)
    // Adwaita's and Fluent's own grey is as faint as hover, lost among photos,
    // so a chosen tile wears a ring as well.
    readonly property bool ringedTiles: _style.id === "adwaita" || _style.id === "fluent"
    readonly property color boxWash: engraved ? Lithic.alpha(Lithic.sel, 0.12)
        : Lithic.alpha(accent, _style.look.layer ? 0.16 : 0.12)
    readonly property color hoverWash: engraved ? Lithic.alpha(Lithic.fg, 0.06)
        : Lithic.alpha(rowInk, _style.alpha.hoverPlane)
    readonly property color accentInk: Lithic.onSel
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
    readonly property int paneCut: LithicTokens.cut.large
    readonly property int cardCut: LithicTokens.cut.mid
    readonly property int rowCut: LithicTokens.cut.small

    // One vocabulary for the nav tree and its folded rail: every row, glyph
    // and inset reads these, so repeated items cannot drift apart.
    readonly property int navInset: engraved ? LithicTokens.space.s2 : _style.size.navInset
    readonly property int navGlyph: engraved ? LithicTokens.size.menuIcon : _style.size.navIcon
    readonly property int navRow: engraved ? 34 : _style.size.navHeight
    readonly property int navLeaf: engraved ? 30 : _style.size.navHeight
    readonly property int navHeader: engraved ? 34 : Math.min(_style.size.navHeight, 32)
    readonly property int navSubIndent: engraved ? 0 : 8
    readonly property int navGap: _style.size.navGap
    readonly property int navBar: _style.size.navBar
    // Material's sidebar icon discs
    readonly property int iconPlaqueSmall: _style.size.iconPlaqueSmall
    readonly property int iconPlaqueIconSmall: _style.size.iconPlaqueIconSmall
    // how far a nav line stands from the edge of the tree
    readonly property int navEdge: engraved ? 4 : 8
    // where a nav line's words start, level with the end of its mark
    readonly property int navText: navEdge + navInset + navGlyph + navGap
    // from the Hub's HubSidebar: head x:12 + mark leftMargin:2, body x:4
    readonly property int navMarkX: 14
    readonly property int treeInset: 4

    // the toolbar fields follow the style's own field height
    readonly property int fieldHeight: engraved ? FrameMetrics.fieldHeight : _style.size.textFieldHeight
    readonly property int searchHeight: engraved ? 36 : _style.size.searchHeight
    // the file header is the Hub's plain title bar outside the engraved style
    readonly property int topBarHeight: 48
    // the folder tab strip follows the style's tab measure and indicator
    readonly property int tabsHeight: _style.size.tabsHeight
    readonly property int tabsBlade: _style.size.tabsBlade
    readonly property string tabMark: _style.look.tabMark

    // the floating planes and the scroll rail, from the style's own parts
    readonly property color menuFill: Lithic.paint("menu")
    readonly property color menuStroke: Lithic.paint("menuStroke")
    readonly property color menuHover: Lithic.hoverPlane(menuFill, 1)
    readonly property color menuPress: Lithic.pressRow(menuFill, 1)
    readonly property color dialogFill: Lithic.paint("dialog")
    readonly property color dialogStroke: Lithic.paint("dialogStroke")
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
    readonly property int slow: Lithic.duration(engraved ? 200 : _style.motion.navigate)
    readonly property int stagger: Lithic.reduceMotion ? 0 : 18
}
