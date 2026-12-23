// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Where the pointer is in the window, for the light it throws on the outlines
// around it. The window says so; Lithic alone lights up.
pragma Singleton
import QtQuick
import Lithic

QtObject {
    property point at
    property bool inside: false
    property real glow: inside && Tone.engraved ? 1 : 0
    Behavior on glow { NumberAnimation { duration: Lithic.duration(180) } }
}
