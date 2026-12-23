// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A number that goes to its target on the style's big spring, in step with the
// sheets. While the frame itself changes, by a drag at the window's edge, it
// keeps up at once.
import QtQuick
import "Singletons"

QtObject {
    id: root
    property real target: 0
    property real frame: 0
    property real value: 0
    readonly property string _name: Clock.name()
    property real _was: 0
    property bool _set: false
    onTargetChanged: Qt.callLater(_go)
    onFrameChanged: Qt.callLater(_go)
    Component.onCompleted: { value = target; _was = frame; _set = true; }
    Component.onDestruction: Clock.stop(_name)
    function _go() {
        if (!root._set) return;
        const still = root._was !== root.frame;
        root._was = root.frame;
        if (still) Clock.stop(root._name);
        if (still || Math.abs(root.target - root.value) < 0.3) { if (!Clock.busy(root._name)) root.value = root.target; return; }
        const from = root.value, to = root.target;
        Clock.run(root._name, Clock.big, v => root.value = from + (to - from) * v);
    }
}
