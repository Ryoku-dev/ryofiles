// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Pure view sizing. QML owns the token-derived base; this module owns one
// shared icon ladder for every view.
var modes = ["compact", "normal", "large", "xlarge", "huge", "jumbo", "maximum"];
var icons = [32, 75, 117, 160, 203, 245, 288];

function indexOf(mode) {
    var at = modes.indexOf(mode);
    return at < 0 ? 1 : at;
}

// The slider and the menu both show one-based steps. Stop at either end.
function modeForStep(step) {
    return modes[Math.max(1, Math.min(modes.length, Math.round(step))) - 1];
}

// Keep a little breathing room for small text, then add a pixel per 32 px
// of preview. Extra space from a wide column stays outside the highlight.
function itemInset(icon, base) {
    return base.rowGap + Math.round(icon / 32);
}

// Leave a usable strip for starting a selection box at every size.
// The space inside a highlight and the icon-to-name gap stay independent.
function itemGap(base) {
    return Math.max(10, base.rowGap);
}

// Names grow slower than the pictures over them.
function labelFor(index, base) { return base.label - 1 + Math.floor(index / 2); }

function metrics(mode, base) {
    var index = indexOf(mode);
    // One icon size drives both the list row and the grid preview.
    var icon = icons[index];
    // Preserve the type token's leading as multiline grid labels grow.
    var labelSize = labelFor(index, base);
    var labelLine = Math.ceil(base.labelLine * labelSize / base.label);
    var captionLine = base.captionLine + Math.floor(index / 2);
    var inset = itemInset(icon, base);
    var spacing = itemGap(base);
    return {
        rowHeight: icon + inset * 2 + spacing,
        itemGap: spacing,
        imageSize: icon,
        gap: base.gap,
        gridNameGap: base.gap,
        inset: inset,
        labelSize: labelSize,
        captionSize: base.caption + Math.floor(index / 2),
        labelLine: labelLine,
        captionLine: captionLine
    };
}

// Details uses the smaller table preview when computing the same inset.
function detailsMetrics(mode, base) {
    var index = indexOf(mode);
    var iconSize = Math.round(icons[index] / 4) + base.menuIcon;
    var inset = itemInset(iconSize, base);
    return {
        iconSize: iconSize,
        inset: inset,
        rowHeight: iconSize + inset * 2 + itemGap(base),
        labelSize: labelFor(index, base),
        detailSize: base.detail + Math.floor(index / 2)
    };
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = {
        modes: modes, indexOf: indexOf, modeForStep: modeForStep,
        metrics: metrics,
        detailsMetrics: detailsMetrics
    };
}
