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
    readonly property var places: {
        const out = [];
        const add = (path, name) => { if (path && out.every(one => one.path !== path)) out.push({ path: path, name: name || Places.label(path) }); };
        add(root.here, I18n.tr("This folder"));
        add(root.beside, I18n.tr("Second folder"));
        root.pinned.slice(0, 8).forEach(path => add(path));
        return out;
    }
    signal picked(string path)

    spacing: 8

    Flow {
        width: parent.width
        spacing: 6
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
        label: I18n.tr("Folder")
        placeholderText: I18n.tr("Type a path")
        // what a typed path leads to, as far as it is a folder at all
        property string meant: ""
        errorText: text !== "" && text !== root.value && meant === "" ? I18n.tr("Not a folder path") : ""
        onTextEdited: meant = Places.typed(text.trim(), root.here || root.home, root.home).map(Recipe.folder).find(path => path !== "") || ""
        onAccepted: take()
        onActiveFocusChanged: if (!activeFocus) take()
        function take() {
            if (meant !== "" && meant !== root.value) root.picked(meant);
            else if (text === "" || meant === "") text = root.value;
        }
    }
    Binding { target: typed; property: "text"; value: root.value; when: !typed.activeFocus; restoreMode: Binding.RestoreNone }
}
