// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Where a step puts files: the open folder, a place that is pinned, the second
// folder, or a path typed in. What is chosen lies in the accent.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/places.js" as Places
import "lib/recipe.js" as Recipe

Column {
    id: root

    property string value: ""
    property string here: ""
    property string home: ""
    property string beside: ""
    property var pinned: []
    // beside the files, wherever they lie
    readonly property bool near: value.charAt(0) === "."
    readonly property var places: {
        const out = [];
        const add = (path, name) => { if (path && out.every(one => one.path !== path)) out.push({ path: path, name: name || Places.label(path) }); };
        add(root.here, I18n.tr("This folder"));
        add(root.beside, I18n.tr("Second folder"));
        root.pinned.slice(0, 8).forEach(path => add(path));
        return out;
    }
    // what is typed is no folder: the step is not to be run like that
    readonly property bool wrong: typed.errorText !== ""
    signal picked(string path)

    spacing: 8

    Flow {
        width: parent.width
        spacing: 6
        Plaque {
            objectName: "recipePlace-near"
            small: true
            kind: root.near ? "tonal" : "quiet"
            text: I18n.tr("Beside the files")
            Accessible.checkable: true
            Accessible.checked: root.near
            onClicked: if (!root.near) root.picked("./" + I18n.tr("New folder"))
        }
        Repeater {
            model: root.places
            Plaque {
                required property var modelData
                objectName: "recipePlace-" + modelData.name
                small: true
                kind: modelData.path === root.value ? "tonal" : "quiet"
                text: modelData.name
                Accessible.checkable: true
                Accessible.checked: modelData.path === root.value
                Accessible.description: modelData.path
                onClicked: root.picked(modelData.path)
            }
        }
    }
    TextField {
        id: typed
        objectName: "recipePath"
        width: parent.width
        readonly property string shown: root.near ? root.value.slice(2) : root.value
        label: root.near ? I18n.tr("Name of the folder") : I18n.tr("Folder")
        placeholderText: root.near ? I18n.tr("Straight beside them") : I18n.tr("Type a path")
        // what is typed leads to, as far as it is a folder at all
        property string meant: ""
        errorText: text !== shown && meant === "" ? I18n.tr("Not a folder") : ""
        onTextEdited: meant = root.near && !/^[~\/]/.test(text) ? Recipe.target(text.trim() === "" ? "." : "./" + text.trim())
            : Places.typed(text.trim(), root.here || root.home, root.home).map(Recipe.folder).find(path => path !== "") || ""
        onAccepted: take()
        onActiveFocusChanged: if (!activeFocus) take()
        function take() {
            if (meant !== "" && meant !== root.value) root.picked(meant);
            else text = shown;
        }
    }
    Binding { target: typed; property: "text"; value: typed.shown; when: !typed.activeFocus; restoreMode: Binding.RestoreNone }
}
