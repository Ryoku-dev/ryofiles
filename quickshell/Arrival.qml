// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// How a file comes in when another folder opens: out of the folder that was
// opened, or up from just below. A list that only refreshes stays still.
import QtQuick
import Lithic
import "Singletons"

Item {
    id: arrival

    required property Item tile
    required property var view
    required property int index
    // how much is left of the way, 0 at its place
    property real away: 0
    property real dx: 0
    property real dy: 0
    property real start: 1

    readonly property list<QtObject> moves: [
        Translate { x: arrival.dx * arrival.away; y: arrival.dy * arrival.away },
        Scale {
            origin.x: arrival.tile.width / 2
            origin.y: arrival.tile.height / 2
            xScale: 1 - (1 - arrival.start) * arrival.away
            yScale: xScale
        }
    ]

    Component.onCompleted: {
        if (!arrival.view || !arrival.view.arriving || Lithic.reduceMotion) return;
        const y = arrival.tile.y - arrival.view.contentY;
        if (y > arrival.view.height) return;
        const from = arrival.view.from;
        arrival.dx = from ? (from.x - arrival.tile.x - arrival.tile.width / 2) * 0.3 : 0;
        arrival.dy = from ? (from.y - y - arrival.tile.height / 2) * 0.3 : 16;
        arrival.start = from ? 0.8 : 1;
        arrival.away = 1;
        run.start();
    }

    SequentialAnimation {
        id: run
        PauseAnimation { duration: Math.min(arrival.index, 12) * Tone.stagger }
        NumberAnimation { target: arrival; property: "away"; to: 0; duration: Tone.move * 1.5; easing.type: Easing.OutQuint }
    }
}
