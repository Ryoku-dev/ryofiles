// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A light text editor. Qt's own field holds the words, the caret, the selection
// and the undo steps, and draws none of the letters: the rows on screen are laid
// over it in the backend's colours, each exactly where Qt has it. The field's own
// letters are a little larger and closer together, so that the lines get air:
// Qt has no other way to set them apart in a field.
import QtQuick
import Lithic
import Ryoku.Ui as Ui
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/editor.js" as Lines

FocusScope {
    id: root

    property string path: ""
    property bool numbers: false
    property bool readOnly: false
    property real scale: 1
    // empty room at both sides of a wide window
    property real sideInset: 0
    // the words as they are on the disk
    property string saved: ""
    readonly property bool dirty: root.words !== root.saved
    readonly property bool typing: edit.activeFocus || menu.visible
    readonly property int line: Lines.lineAt(root._starts, edit.cursorPosition)
    readonly property int column: edit.cursorPosition - root._starts[root.line]
    readonly property int lines: root._starts.length

    signal exited()
    signal saveWanted()
    signal findWanted()

    // ── the text ──
    property string words: ""
    property var _starts: [0]
    property var _paint: []
    property int _version: 0
    property string _step: "    "

    // keep: the same file read again stays where the reader was
    function load(text, keep) {
        const at = edit.cursorPosition, y = view.contentY;
        root._loading = true;
        edit.text = text;
        root._loading = false;
        root.words = root.saved = text;
        root._starts = Lines.starts(text);
        root._paint = root._starts.map(() => null);
        root._step = Lines.step(text);
        root._version++;
        root.seek("");
        edit.cursorPosition = keep ? Math.min(at, text.length) : 0;
        view.contentY = keep ? Math.min(y, Math.max(0, view.contentHeight - view.height)) : 0;
        root.replan();
        root._ink();
    }
    property bool _loading: false
    function _changed() {
        if (root._loading) return;
        const next = Lines.whole(root.words, edit.text, edit.cursorPosition), now = next.words;
        if (now === root.words) return;
        root._paint = Lines.repaint(root._paint, root._starts, now, next.change);
        root._starts = Lines.starts(now);
        root.words = now;
        root._version++;
        root.replan();
        inkSoon.restart();
        if (root.sought !== "") root._found = Lines.find(now, root.sought);
    }

    // ── its colours ──
    Timer { id: inkSoon; interval: root.words.length > 100000 ? 260 : 90; onTriggered: root._ink() }
    function _ink() {
        if (!root.numbers || root.path === "") return;
        const version = root._version, from = Math.max(0, root._first - 200);
        Backend.inkText(root.path, root.words, from, root._last - from + 200, result => {
            if (version !== root._version) return;
            const paint = root._paint.slice();
            for (let i = 0; i < result.lines.length && result.from + i < paint.length; i++) paint[result.from + i] = result.lines[i];
            root._paint = paint;
            root.replan();
        });
    }

    // ── the rows on screen ──
    property var rows: []
    property int _first: 0
    property int _last: 0
    property real _top: 0
    property real _bottom: 0
    readonly property real _spare: 160
    function replan() {
        const top = view.contentY - root._spare, bottom = view.contentY + view.height + root._spare;
        const starts = root._starts, out = [];
        const first = Lines.lineAt(starts, edit.positionAt(0, Math.max(0, top)));
        let line = first;
        for (; line < starts.length; line++) {
            const start = starts[line], end = line + 1 < starts.length ? starts[line + 1] - 1 : root.words.length;
            const last = edit.positionToRectangle(end);
            let from = start, box = edit.positionToRectangle(start);
            if (box.y > bottom) break;
            const pieces = root._paint[line] || (end > start ? [" " + root.words.slice(start, end)] : []);
            // a line that is folded is several rows
            while (box.y < last.y - 1) {
                const next = edit.positionAt(0, box.y + box.height + 2);
                if (next <= from) break;
                out.push({ y: box.y, number: from === start ? line + 1 : 0, pieces: Lines.part(pieces, from - start, next - start) });
                from = next;
                box = edit.positionToRectangle(next);
            }
            out.push({ y: box.y, number: from === start ? line + 1 : 0, pieces: from === start ? pieces : Lines.part(pieces, from - start, end - start) });
        }
        root._first = first;
        root._last = line;
        root._top = top;
        root._bottom = bottom;
        // a row keeps its item while the text moves by
        const pool = Math.max(ink.count, Math.ceil(out.length / 20) * 20);
        const slots = Array(pool).fill(null);
        for (let i = 0; i < out.length; i++) slots[(first + i) % pool] = out[i];
        root.rows = slots;
        ink.count = pool;
        if (!root._paint[line - 1] || !root._paint[first]) inkSoon.restart();
    }
    function _moved() { if (view.contentY - 40 < root._top && root._top > 0 || view.contentY + view.height + 40 > root._bottom) root.replan(); }

    // ── looking for words ──
    property string sought: ""
    property var _found: []
    property int at: -1
    readonly property int hits: root._found.length
    function seek(words) {
        root.sought = words;
        root._found = Lines.find(root.words, words);
        const from = Math.min(edit.selectionStart, edit.cursorPosition);
        const next = root._found.findIndex(place => place >= from);
        root.go(root._found.length ? Math.max(0, next) : -1);
    }
    function go(index) {
        const count = root._found.length;
        root.at = count ? (index + count) % count : -1;
        if (root.at < 0) return;
        edit.select(root._found[root.at], root._found[root.at] + root.sought.length);
        root._reveal();
    }

    function focusText() { edit.forceActiveFocus(); }
    function writeAt(place, words) {
        edit.cursorPosition = Math.min(place, edit.length);
        root.focusText();
        if (words !== "" && !root.readOnly) edit.insert(edit.cursorPosition, words);
        root._reveal();
    }
    // a press on the page this stands in for, in this item's pixels
    function placeAt(x, y) { const p = edit.mapFromItem(root, x, y); edit.cursorPosition = edit.positionAt(p.x, p.y); }
    function selection() { return edit.selectedText.replace(/\u2029/g, "\n"); }
    function scrollBy(share) { view.contentY = Math.max(0, Math.min(Math.max(0, view.contentHeight - view.height), view.contentY + view.height * share)); }
    function toEdge(last) { view.contentY = last ? Math.max(0, view.contentHeight - view.height) : 0; }

    function _reveal() {
        const box = edit.cursorRectangle, room = box.height * 2;
        if (box.y + edit.y < view.contentY + room) view.contentY = Math.max(0, box.y + edit.y - room);
        else if (box.y + edit.y + box.height + room > view.contentY + view.height)
            view.contentY = Math.min(Math.max(0, view.contentHeight - view.height), box.y + edit.y + box.height + room - view.height);
    }

    function _put(from, to, text) {
        edit.remove(from, to);
        edit.insert(from, text);
    }
    function _shift(out) {
        const from = edit.selectionStart, to = edit.selectionEnd;
        const next = Lines.shift(root.words, from, to, root._step, out);
        if (next.text === root.words.slice(next.from, next.to)) return;
        root._put(next.from, next.to, next.text);
        if (from !== to) edit.select(next.from, next.from + next.text.length);
    }
    function _key(event) {
        const ctrl = event.modifiers & Qt.ControlModifier;
        event.accepted = true;
        if (event.key === Qt.Key_Escape) root.exited();
        else if (event.key === Qt.Key_S && ctrl) root.saveWanted();
        else if (root.readOnly) event.accepted = false;
        else if ((event.key === Qt.Key_Return || event.key === Qt.Key_Enter) && !ctrl) {
            // the next line starts where this one does
            const before = root.words.slice(root._starts[root.line], edit.selectionStart);
            const more = /[{(\[:]\s*$/.test(before) && root.numbers ? root._step : "";
            edit.remove(edit.selectionStart, edit.selectionEnd);
            edit.insert(edit.cursorPosition, "\n" + Lines.indent(before) + more);
        } else if (event.key === Qt.Key_Tab && !ctrl) {
            if (edit.selectedText.includes("\u2029")) root._shift(false);
            else {
                edit.remove(edit.selectionStart, edit.selectionEnd);
                edit.insert(edit.cursorPosition, root._step);
            }
        } else if (event.key === Qt.Key_Backtab) root._shift(true);
        else event.accepted = false;
    }

    readonly property int size: Math.round(12 * root.scale)
    readonly property int _fieldSize: Math.round(root.size * 1.18)
    FontMetrics { id: letters; font.family: Lithic.font.mono; font.pixelSize: root.size }
    FontMetrics { id: fieldLetters; font.family: Lithic.font.mono; font.pixelSize: root._fieldSize }
    // the font is as wide everywhere, so one letter measures a column
    function _wide(metrics) { return metrics.height > 0 ? metrics.advanceWidth("0000000000") / 10 : 8; }
    readonly property real _letter: root._wide(letters)
    // a sign the font does not have comes from another one, as wide as that likes
    readonly property var _own: /^[\t\x20-\x7e\u00a0-\u017f\u0400-\u045f\u2010-\u2026]*$/
    readonly property real gutter: root.numbers ? Math.ceil(root._letter * Math.max(2, String(root._starts.length).length)) + 34 : 24

    Flickable {
        id: view
        objectName: "editorView"
        anchors.fill: parent
        clip: true
        boundsBehavior: Flickable.StopAtBounds
        contentHeight: edit.height + 60
        onContentYChanged: root._moved()
        onHeightChanged: root.replan()
        Ui.WheelScroll { acceptedDevices: PointerDevice.Mouse }
        PadScroll {}

        // under the last line is still the page
        TapHandler { onTapped: point => { if (point.position.y > edit.height) { root.focusText(); edit.cursorPosition = edit.length; } } }

        // the line the caret is in
        Rectangle {
            x: root.sideInset + 6
            width: view.width - 2 * root.sideInset - 16
            y: edit.y + edit.cursorRectangle.y - 1
            height: edit.cursorRectangle.height + 2
            radius: Math.min(4, Lithic.partCorner("row", width, height))
            visible: root.typing && edit.selectedText === ""
            color: Tone.line
        }

        // what is looked for
        Repeater {
            model: root.sought === "" ? 0 : root.rows.length && root._found.length
            Item {
                id: hit
                required property int index
                readonly property int place: root._found[index] ?? 0
                readonly property bool near: { const line = Lines.lineAt(root._starts, place); return line >= root._first && line <= root._last; }
                readonly property rect box: near && edit.width > 0 && root.rows ? edit.positionToRectangle(place) : Qt.rect(0, 0, 0, 0)
                Rectangle {
                    visible: hit.near
                    x: edit.x + hit.box.x - 1
                    y: edit.y + hit.box.y
                    width: root.sought.length * root._letter + 2
                    height: hit.box.height
                    radius: 2
                    color: Lithic.alpha(Tone.accent, hit.index === root.at ? 0.4 : 0.18)
                }
            }
        }

        TextEdit {
            id: edit
            objectName: "editorText"
            x: root.sideInset + root.gutter
            y: 16
            width: view.width - x - root.sideInset - 18
            LayoutMirroring.enabled: false
            horizontalAlignment: TextEdit.AlignLeft
            focus: true
            activeFocusOnTab: false
            readOnly: root.readOnly
            selectByMouse: true
            persistentSelection: true
            textFormat: TextEdit.PlainText
            wrapMode: TextEdit.Wrap
            font.family: Lithic.font.mono
            font.pixelSize: root._fieldSize
            font.letterSpacing: root._letter - root._wide(fieldLetters)
            tabStopDistance: root._letter * 4
            renderType: TextEdit.NativeRendering
            // words on their way through an input method are Qt's to draw
            readonly property bool plain: inputMethodComposing
            color: plain ? Lithic.fg : "transparent"
            selectedTextColor: color
            selectionColor: Lithic.alpha(Tone.accent, activeFocus ? 0.34 : 0.2)
            Accessible.name: I18n.tr("Text of the file")
            onTextChanged: root._changed()
            onWidthChanged: Qt.callLater(root.replan)
            onContentHeightChanged: Qt.callLater(root.replan)
            onCursorRectangleChanged: { caret.rest(); if (activeFocus) root._reveal(); }
            Keys.onPressed: event => root._key(event)
            cursorDelegate: Item {}
            HoverHandler { cursorShape: Qt.IBeamCursor }
            TapHandler {
                acceptedButtons: Qt.RightButton
                onTapped: point => {
                    const at = edit.positionAt(point.position.x, point.position.y);
                    if (at < edit.selectionStart || at > edit.selectionEnd) edit.cursorPosition = at;
                    root.focusText();
                    spot.x = edit.x + point.position.x;
                    spot.y = edit.y + point.position.y;
                    menu.open();
                }
            }
        }
        Item { id: spot }
        Popover {
            id: menu
            objectName: "textMenu"
            anchorItem: spot
            onClosed: root.focusText()
            Menu {
                objectName: "textMenuItems"
                readonly property bool some: edit.selectedText !== ""
                items: [
                    { label: I18n.tr("Cut"), shortcut: "Ctrl+X", does: "cut", disabled: !some || root.readOnly },
                    { label: I18n.tr("Copy"), shortcut: "Ctrl+C", does: "copy", disabled: !some },
                    { label: I18n.tr("Paste"), shortcut: "Ctrl+V", does: "paste", disabled: !edit.canPaste },
                    { divider: true },
                    { label: I18n.tr("Undo"), shortcut: "Ctrl+Z", does: "undo", disabled: !edit.canUndo },
                    { label: I18n.tr("Redo"), shortcut: "Ctrl+Shift+Z", does: "redo", disabled: !edit.canRedo },
                    { divider: true },
                    { label: I18n.tr("Select All"), shortcut: "Ctrl+A", does: "selectAll" },
                    { label: I18n.tr("Find"), shortcut: "Ctrl+F", does: "" }
                ]
                onTriggered: index => {
                    const does = items[index].does;
                    menu.close();
                    if (does) edit[does]();
                    else root.findWanted();
                }
            }
        }

        Item {
            x: edit.x
            y: edit.y
            visible: !edit.plain
            Repeater {
                id: ink
                property int count: 0
                model: count
                Item {
                    id: slot
                    required property int index
                    readonly property var row: root.rows[index] || null
                    visible: row !== null
                    y: row ? row.y : 0
                    Text {
                        readonly property bool own: !slot.row || slot.row.pieces.every(piece => root._own.test(piece))
                        y: own ? fieldLetters.ascent - letters.ascent : 0
                        text: slot.row ? Lines.row(slot.row.pieces, Ink.code, 4) : ""
                        textFormat: Text.StyledText
                        color: Lithic.fg
                        font: own ? letters.font : edit.font
                        renderType: Text.NativeRendering
                    }
                    Text {
                        visible: root.numbers && slot.row && slot.row.number > 0
                        x: -root.gutter + 10
                        width: root.gutter - 28
                        horizontalAlignment: Text.AlignRight
                        text: slot.row ? slot.row.number : ""
                        color: slot.row && slot.row.number === root.line + 1 && root.typing ? Lithic.fg2 : Lithic.fg3
                        opacity: 0.8
                        y: fieldLetters.ascent - letters.ascent
                        font: letters.font
                        renderType: Text.NativeRendering
                    }
                }
            }
        }

        // the caret glides to its next place
        Rectangle {
            id: caret
            property bool lit: true
            property int blinks: 0
            function rest() { lit = true; blinks = 0; }
            visible: root.typing && !root.readOnly
            x: edit.x + edit.cursorRectangle.x - 0.5
            y: edit.y + edit.cursorRectangle.y
            width: 2
            height: edit.cursorRectangle.height
            radius: 1
            color: Tone.accent
            opacity: lit ? 1 : 0
            Behavior on x { NumberAnimation { duration: Lithic.duration(70); easing.type: Easing.OutCubic } }
            Behavior on y { NumberAnimation { duration: Lithic.duration(70); easing.type: Easing.OutCubic } }
            Behavior on opacity { NumberAnimation { duration: Lithic.duration(90) } }
            Timer {
                // it stops after a while: nothing draws at rest
                running: caret.visible && caret.blinks < 40
                repeat: true
                interval: 530
                onTriggered: { caret.lit = !caret.lit; caret.blinks++; if (caret.blinks >= 40) caret.lit = true; }
            }
        }
    }

    ScrollRail {
        flickable: view
        anchors.top: parent.top
        anchors.bottom: parent.bottom
        anchors.right: parent.right
        anchors.rightMargin: 4
    }
}
