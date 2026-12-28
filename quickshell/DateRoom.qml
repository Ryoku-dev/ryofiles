// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Never seen: it only measures how wide a date with its time gets, in the type
// it is written in. "5:14 PM" is wider than "17:14", and how much is up to the language.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "lib/files.js" as Files

Label {
    id: root
    // what can stand before the time
    property var words: []
    readonly property real room: {
        const type = letters.font;
        const wide = text => letters.advanceWidth(text);
        return Math.ceil(Math.max(...words.map(wide)) + Files.widestTime(wide, TimeFormat.format)) + 1;
    }
    visible: false
    FontMetrics { id: letters; font: root.font }
}
