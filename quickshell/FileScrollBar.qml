// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Qt keeps the thumb linked to its Flickable, including wheel scrolling
// and programmatic jumps. The pane supplies a separate right-hand track.
import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/rail.js" as Rail
import "lib/board.js" as Plan
import "lib/files.js" as Files

T.ScrollBar {
    id: bar
    required property Flickable view

    // In a long folder it says where the reader is, and where the letters or the
    // years begin. files: in their order, sorted by the key order; "" for one
    // that no key tells.   placeOf(index): how far down the sheet a file lies
    property var files: []
    property string order: ""
    property var facts: null
    property var placeOf: null
    readonly property bool long: files.length > 1 && view.contentHeight > view.height * 4
    // the pointer on it asks, a drag or a long way down tells
    readonly property bool telling: long && (hovered || pressed || _far)
    property bool _far: false
    property real _from: 0
    // Where the list goes when the bar is pressed at y, 0 to 1. On the thumb it
    // is where the list already stands.
    function shareAt(y) {
        const free = Math.max(1, availableHeight * (1 - visualSize)), top = y - topPadding;
        const at = visualPosition * availableHeight;
        return top >= at && top <= at + visualSize * availableHeight ? position / Math.max(0.0001, 1 - size)
            : Math.max(0, Math.min(1, (top - visualSize * availableHeight / 2) / free));
    }
    readonly property int told: !telling ? -1
        : Rail.indexAt(hovered && !pressed ? shareAt(pointer.point.position.y) : position / Math.max(0.0001, 1 - size), files.length)
    onPositionChanged: {
        if (!long || pressed) return;
        if (!rest.running) _from = view.contentY;
        rest.restart();
        if (Math.abs(view.contentY - _from) > view.height * 1.2) _far = true;
    }
    onFilesChanged: { rest.stop(); _far = false; }
    Timer { id: rest; interval: 600; onTriggered: bar._far = false }
    HoverHandler { id: pointer }

    // files of two years or less are told by their months
    readonly property bool monthly: {
        if (!telling || order !== "modified" || !facts) return false;
        let first = Infinity, last = 0;
        for (const file of files) {
            const when = facts.dateOf(file) || 0;
            if (when > 0) { first = Math.min(first, when); last = Math.max(last, when); }
        }
        return last - first < 2 * 366 * 86400;
    }
    readonly property var _months: Array.from({ length: 12 }, (_, i) => Qt.locale().standaloneMonthName(i, Locale.ShortFormat).slice(0, 3))
    readonly property var _signs: letters.active ? files.map(sign) : []
    function sign(file) {
        if (order === "name") return Rail.letter(file.name);
        const when = order === "modified" && facts ? facts.dateOf(file) : 0;
        if (!(when > 0)) return "";
        const date = new Date(when * 1000);
        return monthly ? _months[date.getMonth()] : String(date.getFullYear() % 100).padStart(2, "0");
    }
    // what is at a place, in the words of the order the files stand in
    function words(file) {
        if (order === "name") return Files.fileName(file);
        if (order === "type") return I18n.tr(file.detail || "");
        const stat = facts ? order === "modified" ? { modified: facts.dateOf(file) } : facts.lookup(file.path) : undefined;
        if (!stat || stat.error) return "";
        if (order === "size") return file.kind === "dir" ? I18n.tr("Folders") : Files.formatSize(stat.size);
        if (order !== "modified") return stat[order] || "";
        const day = Plan.day(stat.modified, new Date());
        return day.kind === "today" ? I18n.tr("Today") : day.kind === "yesterday" ? I18n.tr("Yesterday")
            : day.when ? day.when.toLocaleDateString(Qt.locale(), day.kind === "day" ? "dddd d MMMM" : day.kind === "month" ? "MMMM" : "MMMM yyyy") : "";
    }
    visible: view.visible
    anchors.fill: parent
    Accessible.name: I18n.tr("Scroll files")
    orientation: Qt.Vertical
    hoverEnabled: true
    // The track shows under the pointer only, so a resting window has no grey
    // column beside its files.
    padding: Tone.engraved ? 5 : Math.max(0, (width - Tone.scrollThumb) / 2)
    minimumSize: Math.min(1, FrameMetrics.fieldHeight / Math.max(1, availableHeight))

    // The track sits beside the viewport, so wheel events here would
    // otherwise miss the view.
    PadScroll { view: bar.view }
    WheelHandler {
        target: null
        acceptedDevices: PointerDevice.Mouse
        acceptedModifiers: Qt.NoModifier
        onWheel: event => {
            const list = bar.view;
            const delta = event.pixelDelta.y || event.angleDelta.y / 120 * 2 * FrameMetrics.fieldHeight;
            if (!delta || bar.pressed) return;
            list.cancelFlick();
            const end = list.originY + Math.max(0, list.contentHeight - list.height);
            list.contentY = Math.max(list.originY, Math.min(end, list.contentY - delta));
        }
    }

    background: Item {
        Rectangle {
            anchors.fill: parent
            // the months are wider than the bar
            anchors.leftMargin: bar.monthly && !I18n.rtl ? -6 : 0
            anchors.rightMargin: bar.monthly && I18n.rtl ? -6 : 0
            color: Tone.engraved && (bar.hovered || bar.pressed) ? Tone.hover : "transparent"
        }
    }
    contentItem: Item {
      CutRect {
        // it makes room for the letters while they are there
        width: bar.telling ? 4 : parent.width
        Behavior on width { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutCubic } }
        x: I18n.rtl ? 0 : parent.width - width + (bar.telling ? Math.max(0, bar.rightPadding - 1) : 0)
        height: parent.height
        // the style's corner, capped to the thumb's own width: a pill when round
        cut: Tone.engraved ? Math.min(Tone.rowCut, width / 4) : 99
        fill: Tone.engraved
            ? (bar.pressed ? Tone.accent : bar.hovered || bar.active ? Lithic.fg2 : Tone.guideLit)
            : (bar.pressed || bar.hovered || bar.active ? Tone.scrollThumbActive : Tone.scrollThumbColor)
      }
    }

    Loader {
        id: letters
        active: opacity > 0
        opacity: bar.telling ? 1 : 0
        Behavior on opacity { NumberAnimation { duration: Tone.quick } }
        x: I18n.rtl ? bar.width - width : 0
        y: bar.topPadding
        width: bar.width - 4
        height: bar.availableHeight
        sourceComponent: Item {
            Repeater {
                model: bar.placeOf ? Rail.marks(bar._signs, i => ((Math.min(1, bar.placeOf(i) / Math.max(1, bar.view.contentHeight - bar.view.height))) * (1 - bar.visualSize) + bar.visualSize / 2) - 5 / Math.max(1, letters.height), letters.height, 14) : []
                Label {
                    required property var modelData
                    readonly property bool here: bar.told >= 0 && bar.sign(bar.files[bar.told]) === modelData.text
                    width: parent.width
                    y: modelData.y
                    x: !bar.monthly ? 0 : I18n.rtl ? 1 : -1
                    // a word ends beside the thumb and not under it
                    horizontalAlignment: !bar.monthly ? Text.AlignHCenter : I18n.rtl ? Text.AlignLeft : Text.AlignRight
                    elide: Text.ElideNone
                    typeRole: "monoSm"
                    font.pixelSize: 9
                    font.family: bar.monthly ? Lithic.font.sans : Lithic.font.mono
                    font.weight: here ? Font.Bold : Font.Normal
                    ink: here ? Lithic.goldInk : Lithic.fg3
                    text: modelData.text
                }
            }
        }
    }

    Loader {
        id: tag
        active: opacity > 0
        opacity: bar.telling && bar.told >= 0 ? 1 : 0
        Behavior on opacity { NumberAnimation { duration: Tone.quick } }
        readonly property real at: bar.hovered && !bar.pressed ? pointer.point.position.y : bar.topPadding + (bar.visualPosition + bar.visualSize / 2) * bar.availableHeight
        readonly property int off: bar.monthly ? 16 : 10
        x: I18n.rtl ? bar.width + off : -width - off
        y: Math.max(0, Math.min(bar.height - height, at - height / 2))
        sourceComponent: CutRect {
            id: sheet
            objectName: "railTag"
            readonly property var file: bar.files[Math.max(0, bar.told)]
            readonly property string title: file ? bar.words(file) : ""
            readonly property string count: I18n.tr("%1 of %2").arg((bar.told + 1).toLocaleString(Qt.locale(), "f", 0)).arg(bar.files.length.toLocaleString(Qt.locale(), "f", 0))
            // it keeps its width while the numbers run
            readonly property bool named: bar.order === "name"
            readonly property real asks: named ? 190 : Math.max(what.implicitWidth, which.implicitWidth) + 24
            onAsksChanged: width = Math.max(width, asks)
            width: 0
            height: lines.implicitHeight + 14
            design: Lithic.style.shape === "round" ? "native" : ""
            cut: 8
            fill: Tone.menuFill
            strokeColor: Tone.menuStroke
            strokeWidth: 1
            Column {
                id: lines
                anchors.centerIn: parent
                Label { id: what; visible: text !== ""; width: sheet.named ? sheet.width - 24 : implicitWidth; horizontalAlignment: Text.AlignHCenter; elide: Text.ElideRight; textFormat: Text.PlainText; anchors.horizontalCenter: parent.horizontalCenter; text: sheet.title; typeRole: "row"; font.weight: Font.Bold; ink: Lithic.goldInk }
                Label { id: which; anchors.horizontalCenter: parent.horizontalCenter; text: sheet.count; typeRole: "monoSm"; font.pixelSize: 11; ink: Lithic.fg2 }
            }
        }
    }
}
