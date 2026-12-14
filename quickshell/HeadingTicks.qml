// SPDX-FileCopyrightText: Ryoku contributors
// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The masthead tick ruler, copied from the Hub's sheet/Masthead.qml: a 1 px
// tick every 8 px (every fifth tall), standing on a full-width 1 px baseline.
import QtQuick
import Lithic

Canvas {
    id: ruler

    // -1 hides the optional reading-progress marker.
    property real progress: -1
    property color ink: Lithic.vein

    width: parent ? parent.width : 0
    implicitWidth: 233
    implicitHeight: 7

    onInkChanged: requestPaint()
    onWidthChanged: requestPaint()

    onPaint: {
        var c = getContext("2d");
        c.reset();
        c.fillStyle = ruler.ink;
        for (var i = 0; i * 8 <= width; i++) {
            var tall = i % 5 === 0;
            c.fillRect(i * 8, tall ? 0 : 3, 1, tall ? 7 : 4);
        }
        c.fillRect(0, 6, width, 1);
    }
}
