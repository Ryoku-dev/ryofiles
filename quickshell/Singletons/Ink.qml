// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

pragma Singleton
import QtQuick
import Quickshell
import Lithic

// The colours of read text, from the desktop's own palette. The letters are the
// backend's piece kinds (backend/highlight.go).
Singleton {
    readonly property var code: ({
        k: String(Ink._on(Lithic.gold)),
        t: String(Ink._on(Lithic.amber)),
        s: String(Ink._on(Lithic.jade)),
        c: String(Lithic.fg3),
        n: String(Ink._on(Lithic.jasper)),
        f: String(Ink._on(Lithic.lapis)),
        p: String(Ink._on(Lithic.lapis)),
        v: String(Ink._on(Lithic.amber)),
        m: String(Ink._on(Lithic.jasper)),
        "+": String(Ink._on(Lithic.jade)),
        "-": String(Ink._on(Lithic.jasper))
    })
    readonly property var words: ({
        link: String(Ink._on(Lithic.lapis)),
        code: String(Lithic.fg),
        plate: String(Lithic.mix(Tone.pane, Lithic.fg, 0.09)),
        mono: Lithic.font.mono
    })

    // A palette colour made for small marks can be too faint for small text:
    // it moves towards the text colour until it reads (4.5 to 1).
    function _on(ink) {
        for (let share = 0; share < 1; share += 0.15) {
            const tried = Lithic.mix(ink, Lithic.fg, share);
            if (Lithic.contrastRatio(tried, Tone.pane) >= 4.5) return tried;
        }
        return Lithic.fg;
    }
}
