// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// New names for many files at once: one rule at the top, and under it what
// every file will be called. Nothing on the disk changes before the button.
import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/files.js" as Files
import "lib/names.js" as Names
import "lib/reader.js" as Reader

FocusScope {
    id: root
    objectName: "renamePane"

    // in the order they are counted
    property var files: []
    property var takenIn: folder => []
    property bool shown: false
    property bool busy: false
    readonly property bool typing: activeFocus
    signal closeWanted()
    signal renameWanted(var paths, var names)

    readonly property var rule: ({
        pattern: pattern.text, find: seek.text, into: into.text, exact: root.exact,
        letters: ["", "lower", "upper", "title"][letters.currentIndex], start: start.value
    })
    property bool exact: false
    readonly property var rows: { void days.revision; return !root.visible ? [] : Names.plan(root.files, root.rule, root.takenIn, path => (days.lookup(path) || {}).modified || 0); }
    readonly property var tally: Names.tally(root.rows)
    readonly property bool ready: !root.busy && !days.sorting && root.tally.change > 0 && root.tally.wrong === 0

    property real came: 1
    NumberAnimation { id: arrive; target: root; property: "came"; from: 0; to: 1; duration: Lithic.duration(420) }
    onShownChanged: {
        if (!shown) return;
        pattern.text = "{name}";
        seek.text = into.text = "";
        root.exact = false;
        letters.currentIndex = 0;
        start.value = 1;
        list.positionViewAtBeginning();
        arrive.restart();
    }
    // the first word typed takes the place of the old names
    function enter() {
        pattern.forceActiveFocus(Qt.OtherFocusReason);
        pattern.selectAll();
    }
    function apply() {
        if (!root.ready) return;
        const wanted = root.rows.filter(row => row.state === "");
        root.renameWanted(wanted.map(row => row.path), wanted.map(row => row.next));
    }
    Keys.onReturnPressed: root.apply()
    Keys.onEnterPressed: root.apply()

    // the day each was changed, asked for once a name wants it
    DetailsModel {
        id: days
        entries: root.shown && Names.wantsDay(root.rule) ? root.files : []
        sortKey: "modified"
        ascending: true
        firstRow: 0
        visibleRows: 0
        showMetadata: false
    }

    DrawerHead {
        id: head
        width: parent.width
        glyph: "edit"
        title: root.files.length === 1 ? I18n.tr("Rename 1 item") : I18n.tr("Rename %1 items").arg(root.files.length)
        onCloseWanted: root.closeWanted()
    }

    Column {
        id: form
        x: 16
        y: head.height + 12
        width: parent.width - 32
        spacing: 10
        TextField {
            id: pattern
            objectName: "namePattern"
            width: parent.width
            label: I18n.tr("New name")
            placeholderText: I18n.tr("The old name")
            onAccepted: root.apply()
        }
        Row {
            // the same with and without the number beside it
            height: 32
            spacing: 6
            Repeater {
                model: [[I18n.tr("Name"), "{name}"], [I18n.tr("Date"), "{date}"], [I18n.tr("Number"), "{n}"]]
                PaneButton {
                    required property var modelData
                    objectName: "namePart-" + modelData[1]
                    anchors.verticalCenter: parent.verticalCenter
                    tall: 28
                    text: modelData[0]
                    Accessible.description: I18n.tr("Put it into the new name")
                    onClicked: {
                        if (pattern.selectedText) pattern.remove(pattern.selectionStart, pattern.selectionEnd);
                        pattern.insert(pattern.cursorPosition, modelData[1]);
                        pattern.forceActiveFocus(Qt.OtherFocusReason);
                    }
                }
            }
            Stepper {
                id: start
                objectName: "nameStart"
                anchors.verticalCenter: parent.verticalCenter
                visible: Names.counts(root.rule, root.files.length)
                from: 0
                to: 99999
                value: 1
                editable: true
                accessibleName: I18n.tr("The first number")
            }
        }
        Row {
            width: parent.width
            spacing: 8
            readonly property real each: (width - pick.width - spacing * 2) / 2
            TextField {
                id: seek
                objectName: "nameFind"
                width: parent.each
                label: I18n.tr("Find")
                errorText: Names.broken(root.rule) ? I18n.tr("Not a whole pattern yet") : ""
                onAccepted: root.apply()
            }
            TextField {
                id: into
                objectName: "nameInto"
                width: parent.each
                label: I18n.tr("Replace with")
                onAccepted: root.apply()
            }
            PaneTool {
                id: pick
                objectName: "nameExact"
                y: pattern.topPadding + (pattern.height - pattern.topPadding - height) / 2
                kind: root.exact ? "tonal" : "quiet"
                glyph: "regular_expression"
                accessibleName: I18n.tr("Find a pattern")
                Accessible.checkable: true
                Accessible.checked: root.exact
                onClicked: root.exact = !root.exact
            }
        }
        Segmented {
            id: letters
            objectName: "nameLetters"
            width: Math.min(parent.width, 340)
            model: [I18n.tr("As it is"), I18n.tr("small"), I18n.tr("CAPITALS"), I18n.tr("Title")]
            accessibleName: I18n.tr("Letters")
        }
    }

    Rectangle { x: 12; y: list.y; width: parent.width - 24; height: 1; color: Tone.line }
    Item {
        id: rail
        anchors.right: parent.right
        anchors.top: list.top
        anchors.bottom: list.bottom
        width: 14
        visible: list.contentHeight > list.height
    }
    FontMetrics { id: letterform; font.family: Lithic.font.sans; font.pixelSize: 13 }
    ListView {
        id: list
        objectName: "nameList"
        y: form.y + form.height + 14
        width: parent.width
        height: Math.max(0, foot.y - y)
        clip: true
        // counted, not listed: a new rule keeps every row where it is
        model: root.rows.length
        boundsBehavior: Flickable.StopAtBounds
        topMargin: 6
        bottomMargin: 8
        PadScroll {}
        T.ScrollBar.vertical: FileScrollBar { parent: rail; view: list }
        delegate: Item {
            id: row
            required property int index
            readonly property var file: root.files[index] || null
            readonly property var plan: root.rows[index] || null
            readonly property string state: plan ? plan.state : "same"
            readonly property bool wrong: state !== "" && state !== "same"
            readonly property real risen: index > 10 ? 1 : Math.max(0, Math.min(1, root.came * 2.2 - index * 0.08))
            objectName: "name-" + (plan ? plan.name : "")
            width: list.width
            height: 48
            opacity: risen
            transform: Translate { y: (1 - row.risen) * 10 }
            // how far it is from the old name to the new one
            property real turned: state === "same" ? 0 : 1
            Behavior on turned { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }

            FilePreview {
                id: art
                anchors.left: parent.left
                anchors.leftMargin: 16
                anchors.verticalCenter: parent.verticalCenter
                modelData: row.file
                iconName: row.file ? Files.iconName(row.file) : ""
                imageSize: 30
                nearViewport: root.shown
            }
            Item {
                anchors.left: art.right
                anchors.leftMargin: 12
                anchors.right: says.left
                anchors.rightMargin: 10
                height: parent.height
                Label {
                    id: fresh
                    readonly property string next: row.plan ? row.plan.next : ""
                    readonly property bool roomy: letterform.advanceWidth(next) < width
                    readonly property var part: row.plan && !row.wrong ? Names.fresh(row.plan.name, next) : [0, 0]
                    width: parent.width
                    y: (parent.height - height) / 2 - 9 * row.turned
                    horizontalAlignment: Text.AlignLeft
                    // what is new in it is marked, as long as all of it can be seen
                    textFormat: roomy ? Text.StyledText : Text.PlainText
                    text: roomy ? Reader.codeLine([" " + next.slice(0, part[0]), "+" + next.slice(part[0], part[1]), " " + next.slice(part[1])], { "+": Tone.accent }) : next
                    typeRole: "detail"
                    font.pixelSize: 13
                    ink: row.wrong ? Lithic.jasper : Lithic.mix(Lithic.fg2, Lithic.fg, row.turned)
                    elide: roomy ? Text.ElideNone : Text.ElideMiddle
                }
                Label {
                    width: parent.width
                    y: (parent.height - height) / 2 + 9
                    horizontalAlignment: Text.AlignLeft
                    text: row.plan ? row.plan.name : ""
                    textFormat: Text.PlainText
                    typeRole: "caption"
                    inkRole: "fg3"
                    elide: Text.ElideMiddle
                    opacity: row.turned
                    visible: opacity > 0
                }
            }
            Label {
                id: says
                anchors.right: parent.right
                anchors.rightMargin: 18
                anchors.verticalCenter: parent.verticalCenter
                text: ({ taken: I18n.tr("Taken"), twice: I18n.tr("Used twice"), bad: I18n.tr("Not a name") })[row.state] || ""
                typeRole: "caption"
                ink: Lithic.jasper
            }
        }
    }
    Label {
        anchors.centerIn: list
        width: parent.width - 60
        horizontalAlignment: Text.AlignHCenter
        wrapMode: Text.Wrap
        elide: Text.ElideNone
        visible: root.files.length === 0
        text: I18n.tr("Choose the files that get new names")
        typeRole: "caption"
        inkRole: "fg2"
    }

    Item {
        id: foot
        anchors.bottom: parent.bottom
        width: parent.width
        height: 58
        Rectangle { x: 12; width: parent.width - 24; height: 1; color: Tone.line }
        PaneButton {
            id: go
            objectName: "renameButton"
            x: I18n.rtl ? parent.width - width - 14 : 14
            anchors.verticalCenter: parent.verticalCenter
            main: true
            enabled: root.ready
            opacity: enabled ? 1 : 0.5
            Behavior on opacity { NumberAnimation { duration: Tone.quick } }
            Behavior on implicitWidth { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutCubic } }
            text: root.tally.change === 1 ? I18n.tr("Rename 1 item") : root.tally.change ? I18n.tr("Rename %1 items").arg(root.tally.change) : I18n.tr("Rename")
            onClicked: root.apply()
        }
        Label {
            objectName: "nameSays"
            anchors.left: I18n.rtl ? parent.left : go.right
            anchors.right: I18n.rtl ? go.left : parent.right
            anchors.leftMargin: 12
            anchors.rightMargin: 12
            anchors.verticalCenter: parent.verticalCenter
            horizontalAlignment: Text.AlignLeft
            text: root.busy ? I18n.tr("Working") : root.tally.wrong === 1 ? I18n.tr("1 name does not work") : root.tally.wrong ? I18n.tr("%1 names do not work").arg(root.tally.wrong)
                : root.files.length && !root.tally.change ? I18n.tr("Nothing changes yet") : ""
            typeRole: "caption"
            ink: root.tally.wrong ? Lithic.jasper : Lithic.fg3
        }
    }
}
