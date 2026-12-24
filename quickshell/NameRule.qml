// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The rule for many new names: what the name is made of, what is found and put
// in its place, and the letters. Renaming and recipes both ask it.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/names.js" as Names

Column {
    id: root

    // how many files get a name, since only many are numbered
    property int count: 1
    property bool exact: false
    readonly property var rule: ({
        pattern: pattern.text, find: seek.text, into: into.text, exact: root.exact,
        letters: ["", "lower", "upper", "title"][letters.currentIndex], start: start.value
    })
    // the reader changed it
    signal edited()
    signal accepted()
    // says nothing about itself before it was given its first words
    property bool _loading: false
    property bool _live: false

    spacing: 10

    function reset() { root.load(Names.plain()); }
    function load(set) {
        root._loading = true;
        pattern.text = set.pattern === undefined ? "{name}" : set.pattern;
        seek.text = set.find || "";
        into.text = set.into || "";
        root.exact = !!set.exact;
        letters.currentIndex = Math.max(0, ["", "lower", "upper", "title"].indexOf(set.letters || ""));
        start.value = set.start === undefined ? 1 : set.start;
        root._loading = false;
        root._live = true;
    }
    // the first word typed takes the place of the old names
    function enter() {
        pattern.forceActiveFocus(Qt.OtherFocusReason);
        pattern.selectAll();
    }
    onRuleChanged: if (root._live && !root._loading) root.edited()

    TextField {
        id: pattern
        objectName: "namePattern"
        width: parent.width
        label: I18n.tr("New name")
        placeholderText: I18n.tr("The old name")
        onAccepted: root.accepted()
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
            visible: Names.counts(root.rule, root.count)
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
            onAccepted: root.accepted()
        }
        TextField {
            id: into
            objectName: "nameInto"
            width: parent.each
            label: I18n.tr("Replace with")
            onAccepted: root.accepted()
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
