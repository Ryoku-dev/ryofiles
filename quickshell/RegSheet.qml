// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The Hub sheet misses repaints for its grid properties, so this one stays
// here with those triggers in place.
import QtQuick
import Lithic

Canvas {
    id: root

    property int cell: 24
    property int every: 4
    property int margin: 14
    property color ink: Lithic.fg
    property bool dark: Lithic.dark

    onWidthChanged: requestPaint()
    onHeightChanged: requestPaint()
    onInkChanged: requestPaint()
    onDarkChanged: requestPaint()
    onCellChanged: requestPaint()
    onEveryChanged: requestPaint()
    onMarginChanged: requestPaint()

    onPaint: {
        var c = getContext("2d");
        c.reset();
        var dot = Lithic.alpha(root.ink, root.dark ? 0.07 : 0.1);
        var plus = Lithic.alpha(root.ink, root.dark ? 0.13 : 0.16);
        for (var gy = 1; gy * root.cell < root.height; gy++) {
            for (var gx = 1; gx * root.cell < root.width; gx++) {
                var x = gx * root.cell, y = gy * root.cell;
                if (gx % root.every === 0 && gy % root.every === 0) {
                    c.fillStyle = plus;
                    c.fillRect(x - 3, y, 7, 1);
                    c.fillRect(x, y - 3, 1, 7);
                } else {
                    c.fillStyle = dot;
                    c.fillRect(x, y, 1, 1);
                }
            }
        }
        c.fillStyle = Lithic.alpha(root.ink, root.dark ? 0.32 : 0.36);
        var m = root.margin;
        // the close button stands in the top right corner
        [[m, m], [m, root.height - m], [root.width - m, root.height - m]].forEach(function (p) {
            c.fillRect(p[0] - 6, p[1], 13, 1);
            c.fillRect(p[0], p[1] - 6, 1, 13);
        });
    }
}
