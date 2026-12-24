// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A text file beside the files: a page to read, or its words to change. It keeps
// what was typed until the reader saved it or said that it may go.
import QtQuick
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/files.js" as Files
import "lib/reader.js" as Reader

FocusScope {
    id: root
    objectName: "textPane"

    property var entry: null
    // the archive it lies in, { path, name }, while it is only looked at
    property var within: null
    readonly property string path: entry ? entry.path : ""
    // the whole width of the window belongs to it
    property bool expanded: false
    property int refreshTick: 0

    // the file as the editor takes it, and as a page
    property var file: null
    property var page: null
    property bool source: false
    property string problem: ""
    property bool _revealed: false
    property var _ticket: null
    readonly property bool covered: page !== null && page.form === "secret"
    // Markdown and data on one line can be read as a page and changed as text
    readonly property bool twofold: file !== null && (file.form === "markdown" || file.tidy)
    readonly property bool writing: file !== null && file.form !== "secret" && (!twofold || source)
    // a press on the page brings the keys here too, so no word goes elsewhere
    readonly property bool typing: editor.typing || finder.activeFocus || reading.activeFocus
    readonly property bool dirty: file !== null && editor.path === path && editor.dirty
    readonly property bool loaded: file !== null || page !== null

    signal exited()
    signal closeWanted()
    signal expandWanted()
    signal opened(string path)
    signal backWanted()
    signal extractWanted()
    // it is no text after all
    signal refused(string path)

    // ── a file comes ──
    function show(entry, within = null) {
        if (!entry || entry.path === root.path) return;
        root.within = within;
        root.source = false;
        root._revealed = false;
        root.asking = "";
        root._load(entry, false);
        arrive.restart();
    }
    function clear() {
        if (root._ticket) root._ticket.dead = true;
        root.entry = root.within = root.file = root.page = null;
        root.asking = root.problem = "";
        root.finding = false;
    }
    function _load(entry, reveal) {
        if (root._ticket) root._ticket.dead = true;
        const ticket = root._ticket = { dead: false };
        const fresh = entry.path !== root.path;
        Backend.editText(entry.path, file => {
            if (ticket.dead) return;
            root.entry = entry;
            root.problem = "";
            root.file = file;
            if (file.form === "secret") {
                root.page = { form: "secret", lines: [], language: "" };
                editor.path = "";
                return;
            }
            editor.path = file.path;
            editor.load(file.text, !fresh);
            if (file.form === "markdown" || file.tidy) root._read(entry, ticket, reveal);
            else root.page = null;
        }, () => {
            // what cannot be changed here can often be read
            if (!ticket.dead) root._read(entry, ticket, reveal, true);
        }, reveal);
    }
    function _read(entry, ticket, reveal, only) {
        Backend.readText(entry.path, 0, page => {
            if (ticket.dead) return;
            if (only) root.file = null;
            root.entry = entry;
            root.problem = "";
            root.page = page;
        }, message => {
            if (ticket.dead) return;
            root.entry = entry;
            root.file = root.page = null;
            root.problem = message || I18n.tr("Could not read that file");
            root.refused(entry.path);
        }, reveal);
    }
    function reveal() {
        root._revealed = true;
        root._load(root.entry, true);
    }

    // The file may have changed behind the window: words nobody touched are read
    // again, changed ones are never thrown away without a question.
    onRefreshTickChanged: {
        if (!root.file || root.covered || root.saving) return;
        const at = root.path;
        Backend.editText(at, now => {
            if (at !== root.path || !root.file || root.saving || now.stamp === root.file.stamp || now.form === "secret" && !root._revealed) return;
            if (root.dirty) root.asking = "clash";
            else root._load(root.entry, root._revealed);
        }, () => {}, root._revealed);
    }

    // ── and is written ──
    property bool saving: false
    property bool _force: false
    property string told: ""
    property string trouble: ""
    property var _then: null
    Timer { id: toldFor; interval: 1800; onTriggered: root.told = "" }
    function save() {
        if (!root.dirty || root.saving) return;
        root.saving = true;
        const text = editor.words, at = root.path;
        Backend.saveText(at, text, root.file.stamp, root._force, done => {
            root.saving = false;
            if (at !== root.path) return;
            root._force = false;
            root.file = Object.assign({}, root.file, { stamp: done.stamp, text: text });
            editor.saved = text;
            root.told = I18n.tr("Saved");
            toldFor.restart();
            root.asking = "";
            if (root.twofold) root._read(root.entry, root._ticket = { dead: false }, root._revealed);
            const then = root._then;
            root._then = null;
            if (then && !root.dirty) then();
        }, (message, code) => {
            root.saving = false;
            root.trouble = message;
            root.asking = code === "changed" ? "clash" : code === "bad_source" ? "gone" : "trouble";
        });
    }

    // ── a question at its foot ──
    // leave, clash, gone or trouble
    property string asking: ""
    // Runs then at once when nothing would be lost, or after the answer.
    function leave(then) {
        if (!root.dirty) return then();
        root._then = then;
        root.asking = "leave";
    }
    function answer(kind) {
        const then = root._then;
        switch (kind) {
        case "save": root.save(); break;
        case "mine": root._force = true; root.asking = ""; root.save(); break;
        case "theirs": root._then = null; root.asking = ""; root._load(root.entry, root._revealed); break;
        case "discard":
            root._then = null;
            root.asking = "";
            editor.load(editor.saved, true);
            if (then) then();
            break;
        default:
            root._then = null;
            root.asking = "";
            root.write();
        }
    }
    readonly property var questions: ({
        leave: [I18n.tr("Save what you changed in %1?").arg(root.entry ? Files.fileName(root.entry) : ""), [["save", I18n.tr("Save")], ["discard", I18n.tr("Discard")], ["", I18n.tr("Keep editing")]]],
        clash: [I18n.tr("Another program changed this file while you were writing."), [["mine", I18n.tr("Save mine")], ["theirs", I18n.tr("Load theirs")], ["", I18n.tr("Not now")]]],
        gone: [I18n.tr("This file is no longer there."), [["mine", I18n.tr("Save it again")], ["", I18n.tr("Not now")]]],
        trouble: [I18n.tr(root.trouble), [["save", I18n.tr("Try again")], ["", I18n.tr("Not now")]]]
    })

    // ── by hand ──
    function write() {
        if (root.twofold && !root.source) root.source = true;
        if (root.writing) editor.focusText();
    }
    // the item of the page that was pressed last: words go in behind it
    property int _pressed: -1
    onPageChanged: root._pressed = -1
    function _writeThere(words) {
        if (!root.twofold) return;
        root.source = true;
        editor.writeAt(root._pressed < 0 ? 0 : Reader.placeOf(reading.items, root._pressed, editor.words), words);
    }
    function _pageKey(event) {
        const far = { [Qt.Key_Down]: 0.12, [Qt.Key_Up]: -0.12, [Qt.Key_PageDown]: 0.9, [Qt.Key_PageUp]: -0.9, [Qt.Key_Space]: 0.9 }[event.key];
        event.accepted = true;
        if (event.key === Qt.Key_C && event.modifiers === Qt.ControlModifier) root.copyAll();
        else if (event.modifiers & (Qt.ControlModifier | Qt.AltModifier | Qt.MetaModifier)) event.accepted = false;
        else if (far) reading.scrollBy(far);
        else if (event.key === Qt.Key_Home || event.key === Qt.Key_End) reading.toEdge(event.key === Qt.Key_End);
        else if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter) root._writeThere("");
        else if (event.text.length === 1 && event.text > " " && event.key !== Qt.Key_Delete) root._writeThere(event.text);
        else event.accepted = false;
    }
    property bool finding: false
    function find() {
        if (root.twofold) root.source = true;
        if (!root.writing) return;
        root.finding = true;
        const words = editor.selection();
        if (words && !words.includes("\n")) finder.text = words;
        finder.forceActiveFocus();
        finder.selectAll();
        editor.seek(finder.text);
    }
    function endFind() {
        root.finding = false;
        editor.seek("");
        editor.focusText();
    }
    // one step out; false when there is none left in here
    function stepOut() {
        if (root.finding) { root.endFind(); return true; }
        if (root.asking !== "") { root.answer(""); return true; }
        if (root.within) { root.backWanted(); return true; }
        if (root.typing) { root.exited(); return true; }
        return false;
    }
    property real textScale: 1
    function zoom(by) { root.textScale = Math.max(0.7, Math.min(2, root.textScale + by * 0.1)); }
    property bool copied: false
    Timer { id: copiedFor; interval: 1400; onTriggered: root.copied = false }
    function copyAll() {
        Quickshell.clipboardText = root.writing ? editor.words : Reader.plainText(root.page.lines);
        root.copied = true;
        copiedFor.restart();
    }

    Keys.onPressed: event => {
        const ctrl = event.modifiers & Qt.ControlModifier;
        event.accepted = true;
        if (ctrl && event.key === Qt.Key_S) root.save();
        else if (ctrl && (event.key === Qt.Key_Plus || event.key === Qt.Key_Equal)) root.zoom(1);
        else if (ctrl && event.key === Qt.Key_Minus) root.zoom(-1);
        else if (ctrl && event.key === Qt.Key_0) root.textScale = 1;
        else event.accepted = false;
    }

    property real came: 1
    NumberAnimation { id: arrive; target: root; property: "came"; from: 0; to: 1; duration: Tone.move; easing.type: Easing.OutCubic }

    DrawerHead {
        id: head
        width: parent.width
        glyph: root.entry ? root.covered ? "visibility_off" : Files.glyphFor(root.entry.kind) : ""
        title: root.entry ? Files.fileName(root.entry) : ""
        marked: root.dirty
        caption: {
            if (reading.visible && reading.hoveredLink !== "") return reading.hoveredLink;
            if (root.saving) return I18n.tr("Saving");
            if (root.told !== "") return root.told;
            if (root.covered) return I18n.tr("Covered");
            const facts = [(root.file || root.page || {}).language || I18n.tr("Text")];
            if (root.within) return facts.concat(I18n.tr("in %1").arg(Files.basename(root.within.path))).join("  ·  ");
            if (root.writing) {
                if (!root.file.writable) facts.push(I18n.tr("read only"));
                facts.push(editor.typing ? I18n.tr("line %1, column %2").arg(editor.line + 1).arg(editor.column + 1)
                    : editor.lines === 1 ? I18n.tr("1 line") : I18n.tr("%1 lines").arg(editor.lines));
            } else if (root.page) {
                if (root.page.tidied) facts.push(I18n.tr("laid out to read"));
                if (!root.file) facts.push(root.page.partial ? I18n.tr("only the start is shown") : I18n.tr("read only"));
            }
            return facts.join("  ·  ");
        }
        returns: root.within !== null
        onBackWanted: root.backWanted()
        expandable: true
        expanded: root.expanded
        onExpandWanted: root.expandWanted()
        onCloseWanted: root.closeWanted()

        PaneButton {
            objectName: "saveButton"
            anchors.verticalCenter: parent.verticalCenter
            main: true
            visible: root.dirty
            text: I18n.tr("Save")
            onClicked: root.save()
            transform: Translate { x: (1 - head.shownSave) * 12 }
            opacity: head.shownSave
        }
        PaneButton {
            objectName: "takeOut"
            visible: root.within !== null
            anchors.verticalCenter: parent.verticalCenter
            main: true
            text: I18n.tr("Extract")
            onClicked: root.extractWanted()
        }
        property real shownSave: root.dirty ? 1 : 0
        Behavior on shownSave { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
        Item { width: 4; height: 1; visible: root.dirty }
        Segmented {
            objectName: "lookSource"
            visible: root.twofold && !root.covered && root.page !== null
            anchors.verticalCenter: parent.verticalCenter
            model: [I18n.tr("Page"), I18n.tr("Text")]
            // the control writes its own index when it is pressed, which would end a plain binding
            Binding on currentIndex { value: root.source ? 1 : 0 }
            accessibleName: I18n.tr("Show as")
            onActivated: index => { root.source = index === 1; if (root.source) editor.focusText(); }
        }
        PaneTool {
            objectName: "findInText"
            visible: root.writing && root.width > 460
            glyph: "search"
            accessibleName: I18n.tr("Find in this file")
            onClicked: root.finding ? root.endFind() : root.find()
        }
        PaneTool {
            visible: root.loaded && !root.covered && root.width > 560
            glyph: root.copied ? "check" : "content_copy"
            accessibleName: root.copied ? I18n.tr("Copied") : I18n.tr("Copy all")
            onClicked: root.copyAll()
        }
        PaneTool {
            visible: root.width > 520
            glyph: "open_in_new"
            accessibleName: I18n.tr("Open in its app")
            onClicked: root.opened(root.path)
        }
    }

    Item {
        id: body
        anchors.top: head.bottom
        anchors.bottom: foot.top
        width: parent.width
        // a line longer than this is hard to follow
        readonly property real spare: Math.max(0, (width - 1060) / 2)
        opacity: 0.15 + 0.85 * root.came
        transform: Translate { y: (1 - root.came) * 10 }

        TextPage {
            id: reading
            anchors.fill: parent
            visible: root.page !== null && !root.writing
            page: root.page
            scale: root.textScale
            sideInset: body.spare + (root.width < 520 ? 20 : 28)
            changeable: root.twofold && root.file !== null && root.file.writable
            onPressed: (index, times) => {
                root._pressed = index;
                if (times === 2 && root.twofold) root._writeThere("");
                else reading.forceActiveFocus();
            }
            Keys.onPressed: event => root._pageKey(event)
            onRevealed: root.reveal()
            onLinkOpened: link => { if (Reader.webAddress(link)) Qt.openUrlExternally(link); }
        }
        Editor {
            id: editor
            anchors.fill: parent
            visible: root.writing
            focus: true
            numbers: root.file !== null && root.file.language !== ""
            readOnly: root.file === null || !root.file.writable
            scale: root.textScale
            sideInset: body.spare
            onExited: root.stepOut()
            onSaveWanted: root.save()
            onFindWanted: Qt.callLater(root.find)
        }
        Label {
            anchors.centerIn: parent
            visible: root.problem !== ""
            text: I18n.tr(root.problem)
            inkRole: "fg2"
        }

        // ── looking for words ──
        CutRect {
            objectName: "finderCard"
            visible: opacity > 0
            opacity: root.finding ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: Tone.quick } }
            anchors.right: parent.right
            anchors.rightMargin: 16
            y: root.finding ? 8 : -6
            Behavior on y { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
            width: Math.min(parent.width - 32, 330)
            height: 44
            part: "menu"
            shadow: "menu"
            fill: Lithic.paint("menu")
            strokeWidth: 1
            strokeColor: Lithic.paint("menuStroke")
            Glyph { x: 12; anchors.verticalCenter: parent.verticalCenter; name: "search"; size: 18; ink: Lithic.fg3 }
            TextInput {
                id: finder
                objectName: "finder"
                anchors.left: parent.left
                anchors.leftMargin: 38
                anchors.right: count.left
                anchors.rightMargin: 8
                anchors.verticalCenter: parent.verticalCenter
                clip: true
                color: Lithic.fg
                selectionColor: Lithic.sel
                selectedTextColor: Lithic.onSel
                selectByMouse: true
                font.family: Lithic.font.mono
                font.pixelSize: 12
                Accessible.name: I18n.tr("Find in this file")
                onTextEdited: editor.seek(text)
                Keys.onPressed: event => {
                    event.accepted = true;
                    if (event.key === Qt.Key_Escape) root.endFind();
                    else if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter) editor.go(editor.at + (event.modifiers & Qt.ShiftModifier ? -1 : 1));
                    else if (event.key === Qt.Key_Down) editor.go(editor.at + 1);
                    else if (event.key === Qt.Key_Up) editor.go(editor.at - 1);
                    else event.accepted = false;
                }
                Label { visible: finder.text === ""; text: I18n.tr("Find in this file"); typeRole: "detail"; inkRole: "fg3" }
            }
            Label {
                id: count
                anchors.right: ways.left
                anchors.rightMargin: 4
                anchors.verticalCenter: parent.verticalCenter
                text: finder.text === "" ? "" : editor.hits ? I18n.tr("%1 of %2").arg(editor.at + 1).arg(editor.hits) : I18n.tr("none")
                typeRole: "caption"
                inkRole: "fg3"
                numeric: true
            }
            Row {
                id: ways
                anchors.right: parent.right
                anchors.rightMargin: 5
                anchors.verticalCenter: parent.verticalCenter
                PaneTool { width: 30; height: 30; glyph: "keyboard_arrow_up"; accessibleName: I18n.tr("Previous"); enabled: editor.hits > 0; onClicked: editor.go(editor.at - 1) }
                PaneTool { width: 30; height: 30; glyph: "keyboard_arrow_down"; accessibleName: I18n.tr("Next"); enabled: editor.hits > 0; onClicked: editor.go(editor.at + 1) }
                PaneTool { width: 30; height: 30; glyph: "close"; accessibleName: I18n.tr("Close"); onClicked: root.endFind() }
            }
        }
    }

    // ── the question ──
    Item {
        id: foot
        objectName: "textQuestion"
        property var shown: null
        readonly property var now: root.questions[root.asking] || null
        onNowChanged: if (now) shown = now
        property real up: now ? 1 : 0
        Behavior on up { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
        anchors.bottom: parent.bottom
        width: parent.width
        height: up * (plate.height + 12)
        visible: up > 0
        clip: true
        CutRect {
            id: plate
            x: 10
            y: 2
            width: parent.width - 20
            height: words.height + choices.height + 36
            part: "card"
            fill: Tone.side
            Label {
                id: words
                x: 14
                y: 12
                width: parent.width - 28
                horizontalAlignment: Text.AlignLeft
                text: foot.shown ? foot.shown[0] : ""
                typeRole: "detail"
                font.pixelSize: 13
                wrapMode: Text.Wrap
            }
            Flow {
                id: choices
                x: 14
                y: words.y + words.height + 10
                width: parent.width - 28
                spacing: 6
                Repeater {
                    model: foot.shown ? foot.shown[1] : []
                    PaneButton {
                        required property var modelData
                        required property int index
                        objectName: "answer-" + (modelData[0] || "keep")
                        main: index === 0
                        text: modelData[1]
                        onClicked: root.answer(modelData[0])
                    }
                }
            }
        }
    }
}
