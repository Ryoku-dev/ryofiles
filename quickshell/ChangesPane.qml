// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// What changed in the open repository since its last commit. A tick puts a file
// into the next one, a click shows what is different in it, and a few words
// make the commit. In the full width the difference stands beside the list.
import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/files.js" as Files
import "lib/git.js" as Git
import "lib/reader.js" as Reader

FocusScope {
    id: root
    objectName: "changesPane"

    required property Repository repo
    property bool shown: false
    property bool expanded: false
    // the file that is chosen in the folder, by its name in the repository
    property string follows: ""
    signal closeWanted()
    signal expandWanted()
    signal opened(string path)
    signal exited()
    signal committed(string root, string commit, string words, int count)

    readonly property var rows: root.repo.rows
    readonly property int count: rows.length
    readonly property int pickedCount: root.repo.picked.length
    property string chosen: ""
    readonly property var row: root.rows.find(row => row.name === root.chosen) || null
    readonly property bool typing: words.activeFocus
    readonly property bool dirty: words.text.trim() !== ""

    function choose(name) {
        if (name !== root.chosen) root.diff = null;
        root.chosen = name;
    }
    onRowsChanged: if (root.chosen !== "" && !root.row) root.choose("")
    onFollowsChanged: if (root.shown && root.rows.some(row => row.name === root.follows)) root.choose(root.follows)
    onShownChanged: {
        if (!shown) return;
        if (root.rows.some(row => row.name === root.follows)) root.choose(root.follows);
        arrive.restart();
    }

    // ── the difference in the chosen file ──
    property var diff: null
    property string problem: ""
    property var edits: ({})
    property int _asked: 0
    readonly property string _wanted: root.shown && root.row && root.row.kind !== "dir" ? root.repo.tick + " " + root.row.known + " " + root.chosen : ""
    on_WantedChanged: Qt.callLater(root._look)
    function _look() {
        Backend.cancel(root._asked);
        if (root._wanted === "") return;
        const at = root.chosen;
        root._asked = root.repo.diff(root.row, diff => {
            if (at !== root.chosen) return;
            const same = root.diff !== null && root.diff.name === diff.name;
            root.problem = "";
            // the place is kept while the file is written in
            const y = page.contentY;
            root.edits = Git.edits(diff.lines);
            root.diff = diff;
            page.contentY = same ? Math.min(y, Math.max(0, page.contentHeight - page.height)) : 0;
            if (!same) unroll.restart();
        }, message => { if (at === root.chosen) { root.diff = null; root.problem = message; } });
    }
    Component.onDestruction: Backend.cancel(root._asked)

    // words that were begun belong to their repository
    property var _begun: ({})
    property string _at: ""
    readonly property string at: root.repo.path
    onAtChanged: {
        root._begun[root._at] = words.text;
        words.text = root._begun[root.at] || "";
        root._at = root.at;
    }

    function commit() {
        if (!root.pickedCount || !root.dirty || root.repo.busy) return;
        const text = words.text.trim(), count = root.pickedCount;
        root.repo.commit(text, (at, commit) => {
            words.text = "";
            root.committed(at, commit, text, count);
        });
    }
    // one step out; false when there is none left in here
    function stepOut() {
        if (words.activeFocus) { list.forceActiveFocus(); return true; }
        if (root.chosen !== "" && !root.expanded) { root.choose(""); return true; }
        return false;
    }
    function enter() {
        if (list.currentIndex < 0) list.currentIndex = 0;
        list.forceActiveFocus();
    }
    function _step(by) {
        const at = Math.max(0, Math.min(root.count - 1, root.rows.findIndex(row => row.name === root.chosen) + by));
        if (!root.rows[at]) return;
        root.choose(root.rows[at].name);
        list.currentIndex = at;
        list.keyed = true;
        list.positionViewAtIndex(at, ListView.Contain);
    }

    component Count: Text {
        horizontalAlignment: Text.AlignRight
        font.family: Lithic.font.mono
        font.pixelSize: 11
        lineHeightMode: Text.FixedHeight
        lineHeight: 20
        renderType: Text.NativeRendering
    }

    property real came: 1
    NumberAnimation { id: arrive; target: root; property: "came"; from: 0; to: 1; duration: Lithic.duration(420) }
    property real rolled: 1
    NumberAnimation { id: unroll; target: root; property: "rolled"; from: 0; to: 1; duration: Tone.move; easing.type: Easing.OutCubic }

    DrawerHead {
        id: head
        width: parent.width
        glyph: "branch"
        title: root.repo.status && root.repo.status.detached ? I18n.tr("No branch, at %1").arg(root.repo.branch) : root.repo.branch
        caption: {
            const status = root.repo.status;
            const facts = [root.count === 0 ? I18n.tr("nothing changed") : root.count === 1 ? I18n.tr("1 changed file") : I18n.tr("%1 changed files").arg(root.count + (status && status.partial ? "+" : ""))];
            if (status && status.ahead > 0) facts.push(status.ahead === 1 ? I18n.tr("1 commit to send") : I18n.tr("%1 commits to send").arg(status.ahead));
            if (status && status.behind > 0) facts.push(status.behind === 1 ? I18n.tr("1 commit to fetch") : I18n.tr("%1 commits to fetch").arg(status.behind));
            return facts.join("  ·  ");
        }
        expandable: true
        expanded: root.expanded
        onExpandWanted: root.expandWanted()
        onCloseWanted: root.closeWanted()
    }

    // ── the files ──
    Item {
        id: side
        anchors.top: head.bottom
        anchors.bottom: parent.bottom
        width: root.expanded ? Math.min(420, parent.width * 0.4) : parent.width
        x: I18n.rtl ? parent.width - width : 0

        Item {
            id: all
            width: parent.width
            height: root.count > 1 ? 40 : 6
            visible: root.count > 1
            TickBox {
                id: allBox
                objectName: "pickAll"
                x: I18n.rtl ? parent.width - width - 14 : 14
                anchors.verticalCenter: parent.verticalCenter
                ticked: root.pickedCount === 0 ? "none" : root.pickedCount === root.count && root.rows.every(row => row.picked === "all") ? "all" : "part"
                text: ticked === "all" ? I18n.tr("Take all files out") : I18n.tr("Choose all files")
                onClicked: root.repo.pick(root.rows, ticked !== "all")
            }
            Label {
                anchors.left: I18n.rtl ? parent.left : allBox.right
                anchors.right: I18n.rtl ? allBox.left : parent.right
                anchors.leftMargin: 8
                anchors.rightMargin: 8
                anchors.verticalCenter: parent.verticalCenter
                horizontalAlignment: Text.AlignLeft
                text: root.pickedCount === 0 ? I18n.tr("Tick what belongs together") : I18n.tr("%1 of %2 for the next commit").arg(root.pickedCount).arg(root.count)
                typeRole: "caption"
                inkRole: "fg3"
                numeric: true
            }
        }
        Item {
            id: listRail
            anchors.right: list.right
            anchors.top: list.top
            anchors.bottom: list.bottom
            width: 14
            visible: list.contentHeight > list.height
        }
        ListView {
            id: list
            objectName: "changesList"
            anchors.top: all.bottom
            width: parent.width
            // the list gives way to the difference under it
            readonly property real room: write.y - y
            height: !root.expanded && root.row ? Math.min(contentHeight + bottomMargin, Math.max(116, room * 0.38)) : room
            Behavior on height { enabled: root.shown; NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
            clip: true
            model: root.rows
            currentIndex: -1
            boundsBehavior: Flickable.StopAtBounds
            reuseItems: true
            bottomMargin: 6
            activeFocusOnTab: true
            // the ring is for the keys, a click has shown where it is
            property bool keyed: true
            onActiveFocusChanged: if (activeFocus) keyed = true
            PadScroll {}
            T.ScrollBar.vertical: FileScrollBar { parent: listRail; view: list }
            Keys.onUpPressed: root._step(-1)
            Keys.onDownPressed: root._step(1)
            Keys.onSpacePressed: if (root.row) root.repo.pick([root.row], root.row.picked !== "all")
            Keys.onReturnPressed: if (root.row) root.opened(root.repo.path + "/" + root.row.name)
            Keys.onEscapePressed: if (!root.stepOut()) root.exited()
            delegate: T.AbstractButton {
                id: line
                required property var modelData
                required property int index
                objectName: "change-" + modelData.name
                readonly property bool chosen: root.chosen === modelData.name
                readonly property color ink: chosen ? Tone.selectInk : Lithic.fg
                readonly property real risen: index > 14 ? 1 : Math.max(0, Math.min(1, root.came * 2.2 - index * 0.08))
                width: list.width
                height: 38
                opacity: risen
                transform: Translate { y: (1 - line.risen) * 10 }
                hoverEnabled: true
                Accessible.name: modelData.title + ", " + sign.word
                onClicked: { list.currentIndex = index; list.forceActiveFocus(); list.keyed = false; root.choose(chosen && !root.expanded ? "" : modelData.name); }
                onDoubleClicked: root.opened(root.repo.path + "/" + modelData.name)
                background: Item {
                    CutRect {
                        id: plate
                        anchors.fill: parent
                        anchors.leftMargin: 8
                        anchors.rightMargin: 8
                        anchors.topMargin: 1
                        anchors.bottomMargin: 1
                        part: "row"
                        fill: line.chosen ? Tone.select : line.hovered ? Tone.warmed : "transparent"
                        Behavior on fill { ColorAnimation { duration: Tone.quick } }
                    }
                    FocusRing { anchors.fill: plate; anchors.margins: -outset; keyboardFocusVisible: line.chosen && list.activeFocus && list.keyed; part: "row" }
                }
                contentItem: Item {
                    TickBox {
                        id: box
                        x: I18n.rtl ? parent.width - width - 14 : 14
                        anchors.verticalCenter: parent.verticalCenter
                        focusPolicy: Qt.NoFocus
                        ink: line.chosen ? Tone.selectInk : Lithic.fg3
                        ticked: line.modelData.picked
                        text: line.modelData.title
                        onClicked: root.repo.pick([line.modelData], ticked !== "all")
                    }
                    Label {
                        id: title
                        anchors.left: I18n.rtl ? undefined : box.right
                        anchors.right: I18n.rtl ? box.left : undefined
                        anchors.leftMargin: 8
                        anchors.rightMargin: 8
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.min(implicitWidth, parent.width - 100)
                        text: line.modelData.title
                        textFormat: Text.PlainText
                        typeRole: "detail"
                        font.pixelSize: 13
                        font.strikeout: line.modelData.state === "gone"
                        ink: line.ink
                        elide: Text.ElideMiddle
                    }
                    Label {
                        anchors.left: I18n.rtl ? sign.right : title.right
                        anchors.right: I18n.rtl ? title.left : sign.left
                        anchors.leftMargin: 10
                        anchors.rightMargin: 10
                        anchors.verticalCenter: parent.verticalCenter
                        horizontalAlignment: Text.AlignLeft
                        text: line.modelData.from ? I18n.tr("was %1").arg(line.modelData.from) : line.modelData.folder
                        textFormat: Text.PlainText
                        typeRole: "caption"
                        ink: line.chosen ? Lithic.alpha(Tone.selectInk, 0.75) : Lithic.fg3
                        elide: Text.ElideMiddle
                    }
                    GitSign {
                        id: sign
                        x: I18n.rtl ? 22 : parent.width - width - 22
                        anchors.verticalCenter: parent.verticalCenter
                        state_: line.modelData.state
                    }
                }
                Tooltip {
                    parent: root
                    anchorItem: sign
                    text: sign.word
                    visible: line.hovered && line.width > 0 && pointer.point.position.x * (I18n.rtl ? -1 : 1) > (I18n.rtl ? -44 : line.width - 44)
                }
                HoverHandler { id: pointer }
            }
        }
        Column {
            visible: root.count === 0
            anchors.centerIn: list
            spacing: 10
            Sign { anchors.horizontalCenter: parent.horizontalCenter; name: "check"; size: 34; ink: Lithic.jade }
            Label { anchors.horizontalCenter: parent.horizontalCenter; text: I18n.tr("Everything is committed"); inkRole: "fg2" }
        }

        // ── the words of the commit ──
        Item {
            id: write
            anchors.bottom: parent.bottom
            width: parent.width
            height: root.count === 0 ? 0 : sheet.height + 66 + refusal.height
            visible: root.count > 0
            Rectangle { x: 12; width: parent.width - 24; height: 1; color: Tone.line }

            // a check of the repository said no: in its own words
            Item {
                id: refusal
                objectName: "refusal"
                width: parent.width
                height: up * (said.height + 26)
                property real up: root.repo.said !== "" ? 1 : 0
                Behavior on up { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
                visible: up > 0
                clip: true
                CutRect {
                    x: 12
                    y: 12
                    width: parent.width - 24
                    height: said.height + 14
                    part: "card"
                    fill: Lithic.mix(Tone.pane, Lithic.jasper, 0.14)
                    Flickable {
                        id: said
                        x: 12
                        y: 7
                        width: parent.width - 48
                        height: Math.min(150, saidText.height)
                        contentHeight: saidText.height
                        clip: true
                        boundsBehavior: Flickable.StopAtBounds
                        PadScroll {}
                        Column {
                            id: saidText
                            property string last: ""
                            readonly property string now: root.repo.said
                            onNowChanged: if (now !== "") last = now
                            width: parent.width
                            spacing: 4
                            Label { width: parent.width; horizontalAlignment: Text.AlignLeft; text: I18n.tr("Not committed. The repository answered:"); typeRole: "detail"; font.weight: Font.DemiBold; wrapMode: Text.Wrap }
                            Text {
                                width: parent.width
                                text: saidText.last
                                textFormat: Text.PlainText
                                color: Lithic.fg2
                                font.family: Lithic.font.mono
                                font.pixelSize: 11
                                wrapMode: Text.Wrap
                                renderType: Text.NativeRendering
                            }
                        }
                    }
                    PaneTool { width: 28; height: 28; x: I18n.rtl ? 5 : parent.width - 33; y: 5; glyph: "close"; accessibleName: I18n.tr("Close"); onClicked: root.repo.said = "" }
                }
            }
            CutRect {
                id: sheet
                part: "field"
                fill: Lithic.paint("field")
                strokeWidth: words.activeFocus ? 1.5 : 1
                strokeColor: words.activeFocus ? Lithic.paint("fieldFocus") : over.hovered ? Lithic.fg3 : Lithic.mix(Tone.pane, Lithic.fg, 0.2)
                Behavior on strokeColor { ColorAnimation { duration: Tone.quick } }
                x: 12
                y: refusal.height + 12
                width: parent.width - 24
                height: Math.min(132, Math.max(38, words.contentHeight + 20))
                Behavior on height { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutCubic } }
                HoverHandler { id: over; cursorShape: Qt.IBeamCursor }
                TapHandler { onTapped: words.forceActiveFocus() }
                Flickable {
                    id: roll
                    anchors.fill: parent
                    anchors.margins: 10
                    contentHeight: words.height
                    clip: true
                    interactive: contentHeight > height
                    boundsBehavior: Flickable.StopAtBounds
                    TextEdit {
                        id: words
                        objectName: "commitWords"
                        width: roll.width
                        color: Lithic.fg
                        selectionColor: Lithic.sel
                        selectedTextColor: Lithic.onSel
                        selectByMouse: true
                        textFormat: TextEdit.PlainText
                        wrapMode: TextEdit.Wrap
                        font.family: Lithic.font.sans
                        font.pixelSize: 13
                        renderType: TextEdit.NativeRendering
                        activeFocusOnTab: true
                        Accessible.name: I18n.tr("What did you change?")
                        onCursorRectangleChanged: {
                            const at = cursorRectangle;
                            if (at.y < roll.contentY) roll.contentY = at.y;
                            else if (at.y + at.height > roll.contentY + roll.height) roll.contentY = at.y + at.height - roll.height;
                        }
                        Keys.onPressed: event => {
                            event.accepted = true;
                            if ((event.key === Qt.Key_Return || event.key === Qt.Key_Enter) && event.modifiers & Qt.ControlModifier) root.commit();
                            else if (event.key === Qt.Key_Escape) root.stepOut();
                            else if (event.key === Qt.Key_Tab) commitButton.forceActiveFocus(Qt.TabFocusReason);
                            else event.accepted = false;
                        }
                    }
                }
                Label {
                    x: I18n.rtl ? parent.width - width - 11 : 11
                    y: 10
                    visible: words.text === "" && words.preeditText === ""
                    text: I18n.tr("What did you change?")
                    typeRole: "detail"
                    font.pixelSize: 13
                    inkRole: "fg3"
                }
            }
            PaneButton {
                id: commitButton
                objectName: "commitButton"
                x: I18n.rtl ? parent.width - width - 12 : 12
                anchors.bottom: parent.bottom
                anchors.bottomMargin: 12
                main: true
                enabled: root.pickedCount > 0 && root.dirty && !root.repo.busy
                opacity: enabled ? 1 : 0.5
                Behavior on opacity { NumberAnimation { duration: Tone.quick } }
                Behavior on implicitWidth { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutCubic } }
                text: root.pickedCount > 1 ? I18n.tr("Commit %1 files").arg(root.pickedCount) : root.pickedCount ? I18n.tr("Commit 1 file") : I18n.tr("Commit")
                onClicked: root.commit()
            }
            Label {
                anchors.left: I18n.rtl ? parent.left : commitButton.right
                anchors.right: I18n.rtl ? commitButton.left : parent.right
                anchors.leftMargin: 12
                anchors.rightMargin: 12
                anchors.verticalCenter: commitButton.verticalCenter
                horizontalAlignment: Text.AlignLeft
                text: root.repo.busy ? I18n.tr("Working") : root.pickedCount === 0 ? I18n.tr("Tick a file first") : words.activeFocus ? "Ctrl+Enter" : ""
                typeRole: "caption"
                inkRole: "fg3"
            }
        }
    }

    // ── the difference ──
    Item {
        id: beside
        objectName: "changesDiff"
        readonly property bool open: root.row !== null
        visible: open || root.expanded && root.count > 0
        x: root.expanded && !I18n.rtl ? side.width : 0
        y: root.expanded ? head.height : side.y + list.y + list.height
        width: root.expanded ? parent.width - side.width : parent.width
        height: (root.expanded ? parent.height : side.y + write.y) - y
        clip: true
        Rectangle { visible: root.expanded; x: I18n.rtl ? parent.width - 1 : 0; y: 12; width: 1; height: parent.height - 24; color: Tone.line }
        Rectangle { visible: !root.expanded; x: 12; width: parent.width - 24; height: 1; color: Tone.line }

        Item {
            id: about
            width: parent.width
            height: 38
            visible: beside.open
            Label {
                anchors.left: I18n.rtl ? numbers.right : parent.left
                anchors.right: I18n.rtl ? parent.right : numbers.left
                anchors.leftMargin: 22
                anchors.rightMargin: 22
                anchors.verticalCenter: parent.verticalCenter
                horizontalAlignment: Text.AlignLeft
                text: root.row ? root.row.name : ""
                textFormat: Text.PlainText
                typeRole: "caption"
                inkRole: "fg2"
                elide: Text.ElideMiddle
            }
            Row {
                id: numbers
                x: I18n.rtl ? 16 : parent.width - width - 12
                anchors.verticalCenter: parent.verticalCenter
                spacing: 8
                Label { visible: text !== ""; anchors.verticalCenter: parent.verticalCenter; text: root.diff && root.diff.added ? "+" + root.diff.added : ""; typeRole: "monoSm"; font.pixelSize: 12; ink: Ink.code["+"] }
                Label { visible: text !== ""; anchors.verticalCenter: parent.verticalCenter; text: root.diff && root.diff.removed ? "−" + root.diff.removed : ""; typeRole: "monoSm"; font.pixelSize: 12; ink: Ink.code["-"] }
                PaneTool {
                    visible: root.row !== null && root.row.state !== "gone"
                    width: 30
                    height: 30
                    glyph: "edit"
                    accessibleName: I18n.tr("Open the file")
                    onClicked: root.opened(root.repo.path + "/" + root.chosen)
                }
            }
        }
        Item {
            id: pageRail
            anchors.right: page.right
            anchors.top: page.top
            anchors.bottom: page.bottom
            width: 14
            visible: page.contentHeight > page.height
        }
        FontMetrics { id: codeFont; font.family: Lithic.font.mono; font.pixelSize: page.wordSize }
        ListView {
            id: page
            objectName: "diffLines"
            readonly property int wordSize: 12
            readonly property int tall: 20
            readonly property int digits: root.diff ? String(root.diff.lines.reduce((most, line) => Math.max(most, line.old, line.now), 0)).length : 1
            readonly property real column: Math.ceil(codeFont.averageCharacterWidth * digits) + 8
            readonly property real gutter: column * 2 + 26
            anchors.top: about.bottom
            anchors.bottom: parent.bottom
            width: parent.width
            clip: true
            boundsBehavior: Flickable.StopAtBounds
            bottomMargin: 12
            cacheBuffer: 300
            model: root.diff ? root.diff.lines : []
            opacity: 0.2 + 0.8 * root.rolled
            transform: Translate { y: (1 - root.rolled) * 12 }
            PadScroll {}
            T.ScrollBar.vertical: FileScrollBar { parent: pageRail; view: page }
            // code reads from the left in every language
            LayoutMirroring.enabled: false
            LayoutMirroring.childrenInherit: true
            delegate: Item {
                id: bit
                required property var modelData
                required property int index
                readonly property string sign: modelData.sign
                readonly property color tone: sign === "+" ? Lithic.jade : Lithic.jasper
                readonly property bool changed: sign === "+" || sign === "-"
                readonly property var part: root.edits[index] || null
                width: page.width
                height: sign === "@" ? (index === 0 ? 4 : 26) : code.height
                // where lines were left out
                Rectangle { visible: bit.sign === "@" && bit.index > 0; x: 12; width: parent.width - 24; height: 1; y: 13; color: Tone.line }
                Rectangle { visible: bit.changed; anchors.fill: parent; color: Lithic.alpha(bit.tone, Lithic.dark ? 0.13 : 0.15) }
                Rectangle {
                    // only the signs that differ, while the line is not folded
                    visible: bit.part !== null && bit.part[1] > bit.part[0] && code.height <= page.tall
                    x: code.x + (bit.part ? codeFont.advanceWidth("0") * bit.part[0] : 0)
                    y: 1
                    width: bit.part ? codeFont.advanceWidth("0") * (bit.part[1] - bit.part[0]) : 0
                    height: page.tall - 2
                    radius: 3
                    color: Lithic.alpha(bit.tone, Lithic.dark ? 0.3 : 0.32)
                }
                readonly property color faint: bit.changed ? Lithic.mix(Lithic.fg3, bit.tone, 0.45) : Lithic.fg3
                Count { x: 4; width: page.column; color: bit.faint; text: bit.modelData.old && bit.sign !== "@" ? bit.modelData.old : "" }
                Count { x: 4 + page.column; width: page.column; color: bit.faint; text: bit.modelData.now && bit.sign !== "@" ? bit.modelData.now : "" }
                Text {
                    x: page.gutter - 16
                    text: bit.sign === "-" ? "−" : bit.sign === "+" ? "+" : ""
                    color: Ink.code[bit.sign] || "transparent"
                    font.family: Lithic.font.mono
                    font.pixelSize: page.wordSize
                    font.weight: Font.Bold
                    lineHeightMode: Text.FixedHeight
                    lineHeight: page.tall
                    renderType: Text.NativeRendering
                }
                Text {
                    id: code
                    x: page.gutter
                    width: bit.width - x - 16
                    height: Math.max(page.tall, implicitHeight)
                    text: bit.sign === "@" ? "" : Reader.codeLine(bit.modelData.pieces, Ink.code)
                    textFormat: Text.StyledText
                    color: Lithic.fg
                    font.family: Lithic.font.mono
                    font.pixelSize: page.wordSize
                    lineHeightMode: Text.FixedHeight
                    lineHeight: page.tall
                    wrapMode: Text.Wrap
                    renderType: Text.NativeRendering
                }
            }
            footer: Label {
                visible: root.diff !== null && root.diff.partial
                width: page.width
                height: visible ? 34 : 0
                horizontalAlignment: Text.AlignHCenter
                verticalAlignment: Text.AlignVCenter
                text: I18n.tr("Only the start is shown")
                typeRole: "caption"
                inkRole: "fg3"
            }
        }
        Label {
            anchors.centerIn: page
            width: parent.width - 60
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.Wrap
            elide: Text.ElideNone
            inkRole: "fg3"
            visible: text !== ""
            text: !root.row ? root.expanded ? I18n.tr("Click a file to see what changed in it") : ""
                : root.row.kind === "dir" ? I18n.tr("A new folder. All that is in it goes along.")
                : root.problem !== "" ? I18n.tr(root.problem)
                : !root.diff ? "" : root.diff.binary ? I18n.tr("No text, so there are no lines to compare")
                : root.diff.lines.length ? "" : root.row.state === "new" ? I18n.tr("This file is empty") : I18n.tr("The words are the same")
        }
    }
}
