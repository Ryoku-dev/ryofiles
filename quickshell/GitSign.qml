// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// How a file differs from the last commit, as a small sign: a dot for changed,
// plus and minus for new and gone, an arrow for moved. A folder with changes
// somewhere below has only the dot.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "lib/git.js" as Git
import "Singletons"

Item {
    id: root
    property string state_: ""
    property int size: 16
    // stands on a picture, so the sheet shows around it
    property bool ringed: false
    readonly property string word: ({
        changed: I18n.tr("Changed"), "new": I18n.tr("New"), gone: I18n.tr("Deleted"), moved: I18n.tr("Moved"),
        clash: I18n.tr("In conflict"), inside: I18n.tr("Changes inside"), trash: I18n.tr("To the Trash")
    })[root.state_] || ""
    // it keeps its look while it goes
    property string _shown: ""
    onState_Changed: if (state_ !== "") _shown = state_
    Component.onCompleted: _shown = state_
    readonly property bool dot: _shown === "inside"
    readonly property color tone: _shown === "new" ? Lithic.jade : _shown === "gone" || _shown === "clash" || _shown === "trash" ? Lithic.jasper
        : _shown === "moved" ? Lithic.lapis : Lithic.amber

    implicitWidth: size
    implicitHeight: size
    Accessible.role: Accessible.StaticText
    Accessible.name: word
    scale: state_ === "" ? 0 : 1
    Behavior on scale { NumberAnimation { duration: Tone.move; easing.type: Easing.OutBack; easing.overshoot: 2 } }

    CutRect {
        visible: root.ringed
        anchors.centerIn: plate
        width: plate.width + 4
        height: width
        cut: plate.cut + 1
        fill: Tone.pane
    }
    CutRect {
        id: plate
        anchors.centerIn: parent
        width: root.dot ? Math.round(root.size * 0.5) : root.size
        height: width
        cut: Math.round(width * 0.3)
        fill: root.tone
    }
    Rectangle {
        visible: root._shown === "changed"
        anchors.centerIn: parent
        width: Math.round(root.size * 0.36)
        height: width
        radius: width / 2
        color: ink.ink
    }
    Glyph {
        id: ink
        visible: !root.dot && root._shown !== "changed" && root._shown !== ""
        anchors.centerIn: parent
        name: root._shown === "trash" ? "delete" : Git.signs[root._shown] || ""
        size: Math.round(root.size * 0.82)
        font.weight: Font.Bold
        ink: Lithic.inkOn(root.tone)
    }
}
