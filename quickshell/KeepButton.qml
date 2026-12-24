// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Keeps the search on show under a name. Once it is kept the button says so, and
// says what the next press does as soon as the pointer comes back to it.
import QtQuick
import Ryoku.Ui.Singletons

PaneButton {
    property bool kept: false
    property bool _left: false
    onKeptChanged: _left = !hovered
    onHoveredChanged: if (!hovered) _left = true
    sign: "keep"
    signFilled: kept
    text: !kept ? I18n.tr("Keep") : hovered && _left ? I18n.tr("Forget") : I18n.tr("Kept")
    Accessible.description: kept ? I18n.tr("Press to forget this search") : I18n.tr("Press to keep this search under a name")
}
