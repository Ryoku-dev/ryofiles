// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// What a recipe will do to the files that are chosen, before it does it: the
// first of them before and after, and words about anything that is not plain.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/files.js" as Files
import "lib/places.js" as Places

Column {
    id: root
    objectName: "recipePlan"

    // the answer of Recipe.plan, or null when there is nothing to tell
    property var planned: null
    property var files: []
    property bool visibleNow: true
    property real came: 1
    readonly property int most: 5
    property bool idle: false
    readonly property var rows: planned && !idle ? planned.rows : []
    // every file that is there already is one word, not one line
    readonly property var all: {
        const out = [], there = {};
        for (const note of planned && files.length ? planned.notes : []) {
            if (note.code !== "there") { out.push(note); continue; }
            if (there[note.step]) there[note.step].count++;
            else out.push(there[note.step] = Object.assign({ count: 1 }, note));
        }
        return out;
    }
    readonly property var notes: all.filter(note => note.code !== "made" || all.length < 6).slice(0, 6)
    readonly property int silent: Math.max(0, all.length - notes.length)

    spacing: 6

    function _label(folder) { return folder === "/" ? "/" : Places.label(folder); }
    function _parent(path) { return path.slice(0, path.lastIndexOf("/")) || "/"; }
    function _title(row) { return row.trashed || row.fate === "packed" || row.after === "" ? row.name : row.after; }
    function _says(row) {
        if (row.trashed) return I18n.tr("Goes to the Trash");
        if (row.fate === "packed") return I18n.tr("Packed into %1").arg(row.via);
        if (row.made) return I18n.tr("New, in %1").arg(root._label(row.folder));
        const bits = [];
        if (row.after !== "" && row.after !== row.name) bits.push(I18n.tr("Was %1").arg(row.name));
        if (row.folder !== root._parent(row.path)) bits.push(I18n.tr("Moves to %1").arg(root._label(row.folder)));
        return bits.length ? bits.join("  ·  ") : I18n.tr("Stays as it is");
    }
    function _blocks(note) { return note.code === "rename-clash" || note.code === "stuck" || note.code === "incomplete"; }
    function _note(note) {
        const at = note.step + 1;
        switch (note.code) {
        case "made": return I18n.tr("Makes the folder %1").arg(root._label(note.folder));
        case "no-picture": return I18n.tr("Step %1 finds no picture to make smaller").arg(at);
        case "passes": return note.count === 1 ? I18n.tr("1 file is not for step %1 and goes by").arg(at) : I18n.tr("%1 files are not for step %2 and go by").arg(note.count).arg(at);
        case "no-archive": return I18n.tr("Step %1 finds no archive to unpack").arg(at);
        case "taken": return I18n.tr("%1 is taken there, so it becomes %2").arg(note.from).arg(note.to);
        case "there": return note.count === 1 ? I18n.tr("%1 is in that folder already").arg(note.name) : I18n.tr("%1 files are in that folder already").arg(note.count);
        case "undated": return note.count === 1 ? I18n.tr("1 file has no date and goes straight in") : I18n.tr("%1 files have no date and go straight in").arg(note.count);
        case "rename-clash": return I18n.tr("The new names of step %1 do not fit").arg(at);
        case "rename-same": return I18n.tr("Step %1 changes no name").arg(at);
        case "nothing": return I18n.tr("Step %1 has nothing left to work on").arg(at);
        case "incomplete": return I18n.tr("Step %1 is not finished").arg(at);
        case "stuck": return I18n.tr("Step %1 would stop: %2").arg(at).arg(I18n.tr(note.message || "It would not work"));
        }
        return "";
    }

    Label {
        width: parent.width
        horizontalAlignment: Text.AlignLeft
        text: I18n.tr("What will happen")
        typeRole: "caption"
        inkRole: "fg2"
        font.weight: Font.DemiBold
    }
    Label {
        objectName: "recipeNothing"
        width: parent.width
        visible: root.files.length === 0 || root.idle
        horizontalAlignment: Text.AlignLeft
        wrapMode: Text.Wrap
        elide: Text.ElideNone
        text: root.files.length === 0 ? I18n.tr("Choose the files it is for, and what happens to them shows here") : I18n.tr("Add a step, and what happens to the files shows here")
        typeRole: "caption"
        inkRole: "fg3"
    }
    Repeater {
        model: Math.min(root.most, root.rows.length)
        Item {
            id: line
            required property int index
            readonly property var row: root.rows[index] || null
            readonly property var file: root.files[index] || null
            width: root.width
            height: 42
            opacity: Math.max(0, Math.min(1, root.came * 2 - index * 0.12))
            FilePreview {
                id: art
                anchors.left: parent.left
                anchors.verticalCenter: parent.verticalCenter
                modelData: line.file
                iconName: line.file ? Files.iconName(line.file) : ""
                imageSize: 30
                nearViewport: root.visibleNow
            }
            Label {
                id: top
                anchors.left: art.right
                anchors.leftMargin: 12
                anchors.right: parent.right
                y: line.height / 2 - height - 1
                horizontalAlignment: Text.AlignLeft
                text: line.row ? root._title(line.row) : ""
                textFormat: Text.PlainText
                typeRole: "detail"
                font.pixelSize: 13
                inkRole: line.row && (line.row.trashed || line.row.fate === "packed") ? "fg2" : "fg"
                elide: Text.ElideMiddle
            }
            Label {
                anchors.left: top.left
                anchors.right: parent.right
                y: line.height / 2 + 1
                horizontalAlignment: Text.AlignLeft
                text: line.row ? root._says(line.row) : ""
                textFormat: Text.PlainText
                typeRole: "caption"
                inkRole: "fg3"
                elide: Text.ElideMiddle
            }
        }
    }
    Label {
        objectName: "recipeMore"
        width: parent.width
        visible: root.rows.length > root.most
        horizontalAlignment: Text.AlignLeft
        text: I18n.tr("and %1 more").arg(root.rows.length - root.most)
        typeRole: "caption"
        inkRole: "fg3"
    }
    Item { width: 1; height: 2; visible: root.notes.length > 0 }
    Repeater {
        model: root.notes
        Label {
            required property var modelData
            width: root.width
            horizontalAlignment: Text.AlignLeft
            wrapMode: Text.Wrap
            elide: Text.ElideNone
            text: root._note(modelData)
            textFormat: Text.PlainText
            typeRole: "caption"
            ink: root._blocks(modelData) ? Lithic.jasper : Lithic.fg2
        }
    }
    Label {
        width: parent.width
        visible: root.silent > 0
        horizontalAlignment: Text.AlignLeft
        text: root.silent === 1 ? I18n.tr("and 1 more note") : I18n.tr("and %1 more notes").arg(root.silent)
        typeRole: "caption"
        inkRole: "fg3"
    }
}
