// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Viewport math shared by the grid tile and the list row. A delegate is near
// the viewport when it sits within one delegate height of the visible band,
// and on screen when it overlaps the band without the margin.

function nearViewport(view, y, height) {
    if (!view) return true;
    return y + height >= view.contentY - height
        && y <= view.contentY + view.height + height;
}

function onScreen(view, y, height) {
    if (!view) return true;
    return y + height >= view.contentY
        && y <= view.contentY + view.height;
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = {
        nearViewport: nearViewport,
        onScreen: onScreen
    };
}
