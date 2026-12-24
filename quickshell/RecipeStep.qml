// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// One step of a recipe: a plate with its sign, one sentence, and under it the
// settings, which grow out of the plate when it is pressed. The plate is also
// the handle to drag the step to another place in the chain.
import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/recipe.js" as Recipe

FocusScope {
    id: root
    objectName: "recipeStep"

    required property var modelData
    readonly property var step: modelData
    required property int index
    property bool last: false
    property bool opened: false
    property string sentence: ""
    property string sign: "check"
    // "" at rest; "waiting", "running" or "done" while a run goes on
    property string phase: ""
    // 0 to 1: how much the tick that runs through the chain at the end is on it
    property real bump: 0
    property bool held: false
    property real dragTop: 0
    property bool fresh: false
    property real delay: 0
    property int fileCount: 1
    property string here: ""
    property string home: ""
    property string beside: ""
    property var pinned: []
    readonly property alias handle: press
    readonly property real plateHeight: 52

    signal toggled()
    signal changed(var step)
    signal removeWanted()
    signal nudged(int by)
    signal focusWanted(int by)
    signal grabbed()
    signal dragged(real dy)
    signal dropped()

    // closed or open, and how far
    property real unfolded: 0
    property real leaving: 0
    readonly property bool filled: bodyLoader.item !== null
    // something typed into its settings cannot be
    readonly property bool wrong: !!bodyLoader.item && bodyLoader.item.wrong === true
    Behavior on unfolded { NumberAnimation { duration: Tone.unfold; easing.type: Easing.OutCubic } }
    NumberAnimation { id: away; target: root; property: "leaving"; to: 1; duration: Tone.move; easing.type: Easing.InCubic; onFinished: root.removeWanted() }
    onOpenedChanged: unfolded = opened ? 1 : 0

    height: (plateHeight + bodyLoader.height) * (1 - leaving)
    opacity: Math.min(1, root.came * 2.4) * (1 - root.leaving)
    // a new one drops in with a spring; a taken one folds shut and goes
    property real came: 1
    transform: Translate { y: (1 - root.came) * -14 }
    Component.onCompleted: {
        if (root.fresh) Clock.run("recipe-in-" + root.step.id, Clock.big, v => root.came = v, null, root.delay);
        else root.came = 1;
        root.unfolded = root.opened ? 1 : 0;
    }
    Component.onDestruction: Clock.stop("recipe-in-" + root.step.id)
    function leave() {
        if (leaving > 0) return;
        root.opened = false;
        away.start();
    }
    function focusPlate() { press.forceActiveFocus(Qt.TabFocusReason); }

    // the fine line to the next plate, in the accent for the part that is done
    Rectangle {
        visible: !root.last
        x: I18n.rtl ? root.width - 16 - plate.width / 2 - 0.5 : 16 + plate.width / 2 - 0.5
        y: plate.y + plate.height + 1
        width: 1.5
        height: root.height - y + 1
        color: root.phase === "done" ? Tone.accent : Tone.guideLit
        Behavior on color { ColorAnimation { duration: Tone.move } }
    }

    T.AbstractButton {
        id: press
        objectName: "recipeStepPlate"
        x: 6
        width: parent.width - 12
        height: root.plateHeight
        hoverEnabled: true
        focusPolicy: Qt.TabFocus
        activeFocusOnTab: true
        Accessible.role: Accessible.Button
        Accessible.name: root.sentence
        Accessible.description: root.opened ? I18n.tr("Press to close its settings") : I18n.tr("Press to change it")
        Accessible.expanded: root.opened
        z: 1
        onClicked: root.toggled()
        Keys.onReturnPressed: root.toggled()
        Keys.onEnterPressed: root.toggled()
        Keys.onDeletePressed: root.leave()
        Keys.onPressed: event => {
            const alt = (event.modifiers & Qt.AltModifier) !== 0;
            if (event.key === Qt.Key_Up || event.key === Qt.Key_Down) {
                const by = event.key === Qt.Key_Up ? -1 : 1;
                if (alt) root.nudged(by); else root.focusWanted(by);
                event.accepted = true;
            }
        }
        HoverHandler { cursorShape: root.held ? Qt.ClosedHandCursor : Qt.PointingHandCursor }
        DragHandler {
            id: drag
            target: null
            xAxis.enabled: false
            dragThreshold: 6
            onActiveChanged: {
                if (active) root.grabbed(); else root.dropped();
            }
            onTranslationChanged: if (active) root.dragged(translation.y)
        }
        background: CutRect {
            part: "row"
            fill: press.pressed || root.held ? Tone.press : press.hovered || root.opened ? Tone.warmed : "transparent"
            Behavior on fill { ColorAnimation { duration: Tone.quick } }
            FocusRing { anchors.fill: parent; anchors.margins: -outset; keyboardFocusVisible: press.visualFocus; part: "row" }
        }
    }

    CutRect {
        id: plate
        objectName: "recipePlate"
        x: I18n.rtl ? root.width - 16 - width : 16
        y: (root.plateHeight - height) / 2
        z: 2
        width: 36
        height: 36
        part: "button"
        enabled: false
        scale: 1 + 0.16 * root.bump + (root.phase === "running" ? 0.04 : 0)
        Behavior on scale { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutBack } }
        fill: root.phase === "running" ? Tone.main : root.phase === "done" ? Tone.chosenFill : press.hovered || root.opened ? Tone.plate : Tone.raised
        Behavior on fill { ColorAnimation { duration: Tone.move } }
        // the running one breathes, and only while it runs
        SequentialAnimation on opacity {
            running: root.phase === "running" && !Lithic.reduceMotion
            loops: Animation.Infinite
            NumberAnimation { to: 0.7; duration: Lithic.duration(900); easing.type: Easing.InOutSine }
            NumberAnimation { to: 1; duration: Lithic.duration(900); easing.type: Easing.InOutSine }
            onRunningChanged: if (!running) plate.opacity = 1
        }
        Sign {
            anchors.centerIn: parent
            name: root.phase === "done" ? "check" : root.sign
            size: 20
            ink: root.phase === "running" ? Tone.accentInk : root.phase === "done" ? Tone.accent : Lithic.fg
            Behavior on ink { ColorAnimation { duration: Tone.move } }
        }
    }

    Label {
        id: words
        objectName: "recipeSentence"
        z: 2
        anchors.left: plate.right
        anchors.leftMargin: 14
        anchors.right: cross.left
        anchors.rightMargin: 8
        y: (root.plateHeight - height) / 2
        horizontalAlignment: Text.AlignLeft
        text: root.sentence
        textFormat: Text.PlainText
        typeRole: "row"
        inkRole: "fg"
        elide: Text.ElideMiddle
    }
    PaneTool {
        id: cross
        objectName: "recipeStepRemove"
        z: 2
        anchors.right: parent.right
        anchors.rightMargin: 12
        y: (root.plateHeight - height) / 2
        width: 28
        height: 28
        focusPolicy: Qt.NoFocus
        glyph: "close"
        accessibleName: I18n.tr("Take the step out")
        opacity: root.phase === "" ? 1 : 0
        visible: opacity > 0
        Behavior on opacity { NumberAnimation { duration: Tone.quick } }
        onClicked: root.leave()
    }

    // what can be set
    Loader {
        id: bodyLoader
        x: I18n.rtl ? 16 : 64
        y: root.plateHeight
        width: root.width - 64 - 16
        clip: true
        active: root.unfolded > 0 || root.opened
        // grows with the plate pressed, and is as high as its settings are
        height: active && item ? Math.round((item.implicitHeight + 16) * root.unfolded) : 0
        opacity: root.unfolded
        sourceComponent: ({ rename: renameBody, shrink: shrinkBody, copy: placeBody, move: placeBody, zip: zipBody, extract: noteBody, trash: noteBody })[root.step.do] || null
    }
    // the settings stand clear of the cut at the edge, so a ring is not trimmed
    Component {
        id: renameBody
        Item {
            implicitHeight: form.implicitHeight + 8
            NameRule {
                id: form
                x: 4
                y: 4
                width: parent.width - 8
                count: root.fileCount
                Component.onCompleted: form.load(root.step)
                onEdited: root.changed(Object.assign({}, form.rule, { id: root.step.id, do: "rename" }))
                onAccepted: root.toggled()
            }
        }
    }
    Component {
        id: shrinkBody
        Item {
            implicitHeight: shrinkColumn.implicitHeight + 8
            Column {
                id: shrinkColumn
                x: 4
                y: 4
                width: parent.width - 8
                spacing: 10
                readonly property bool own: Recipe.sizes.indexOf(root.step.longest) < 0 || pickedOwn
                property bool pickedOwn: false
                Label { text: I18n.tr("Longest side, in pixels"); typeRole: "caption"; inkRole: "fg2"; horizontalAlignment: Text.AlignLeft; width: parent.width }
                Segmented {
                    id: sizes
                    objectName: "recipeSizes"
                    width: Math.min(parent.width, 360)
                    model: ["1280", "1920", "2560", I18n.tr("Own")]
                    currentIndex: shrinkColumn.own ? 3 : Recipe.sizes.indexOf(root.step.longest)
                    accessibleName: I18n.tr("Longest side")
                    onActivated: index => {
                        shrinkColumn.pickedOwn = index === 3;
                        if (index < 3) root.changed(Object.assign({}, root.step, { longest: Recipe.sizes[index] }));
                    }
                }
                Row {
                    visible: shrinkColumn.own
                    spacing: 10
                    Stepper {
                        id: longest
                        objectName: "recipeLongest"
                        anchors.verticalCenter: parent.verticalCenter
                        from: Recipe.range.longest[0]
                        to: Recipe.range.longest[1]
                        stepSize: 10
                        editable: true
                        accessibleName: I18n.tr("Longest side")
                        onValueModified: root.changed(Object.assign({}, root.step, { longest: value }))
                        Binding { target: longest; property: "value"; value: root.step.longest; restoreMode: Binding.RestoreNone }
                    }
                    Label { anchors.verticalCenter: parent.verticalCenter; text: I18n.tr("px"); typeRole: "caption"; inkRole: "fg2" }
                }
                Label { text: I18n.tr("Quality"); typeRole: "caption"; inkRole: "fg2"; horizontalAlignment: Text.AlignLeft; width: parent.width }
                Row {
                    spacing: 10
                    Stepper {
                        id: quality
                        objectName: "recipeQuality"
                        anchors.verticalCenter: parent.verticalCenter
                        from: Recipe.range.quality[0]
                        to: Recipe.range.quality[1]
                        stepSize: 1
                        editable: true
                        accessibleName: I18n.tr("Quality")
                        onValueModified: root.changed(Object.assign({}, root.step, { quality: value }))
                        Binding { target: quality; property: "value"; value: root.step.quality; restoreMode: Binding.RestoreNone }
                    }
                    Label { anchors.verticalCenter: parent.verticalCenter; text: "%"; typeRole: "caption"; inkRole: "fg2" }
                }
                Label {
                    width: parent.width
                    horizontalAlignment: Text.AlignLeft
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                    text: I18n.tr("A new picture is made beside each one, and the first stays as it is. Where it was taken and the camera are left out. Pictures with see-through parts stay PNG.")
                    typeRole: "caption"
                    inkRole: "fg3"
                }
            }
        }
    }
    Component {
        id: placeBody
        Item {
            readonly property bool wrong: pick.wrong
            implicitHeight: placeColumn.implicitHeight + 8
            Column {
                id: placeColumn
                x: 4
                y: 4
                width: parent.width - 8
                spacing: 12
                RecipePick {
                    id: pick
                    width: parent.width
                    value: root.step.to
                    here: root.here
                    home: root.home
                    beside: root.beside
                    pinned: root.pinned
                    onPicked: path => root.changed(Object.assign({}, root.step, { to: path }))
                }
                Label { text: I18n.tr("Put them"); typeRole: "caption"; inkRole: "fg2"; horizontalAlignment: Text.AlignLeft; width: parent.width }
                Segmented {
                    objectName: "recipeUnder"
                    width: parent.width
                    model: [I18n.tr("Straight in"), I18n.tr("Folder per month"), I18n.tr("Folder per year")]
                    currentIndex: Math.max(0, Recipe.unders.indexOf(root.step.under))
                    accessibleName: I18n.tr("Folders inside")
                    onActivated: index => root.changed(Object.assign({}, root.step, { under: Recipe.unders[index] }))
                }
                Label {
                    width: parent.width
                    horizontalAlignment: Text.AlignLeft
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                    text: I18n.tr("A file whose name is taken there keeps both. Nothing is written over.")
                    typeRole: "caption"
                    inkRole: "fg3"
                }
            }
        }
    }
    Component {
        id: zipBody
        Item {
            implicitHeight: zipColumn.implicitHeight + 8
            Column {
                id: zipColumn
                x: 4
                y: 4
                width: parent.width - 8
                spacing: 8
                TextField {
                    id: zipName
                    objectName: "recipeZipName"
                    width: parent.width
                    label: I18n.tr("Name of the archive")
                    placeholderText: I18n.tr("Named after the files")
                    errorText: text !== "" && !Recipe.nameOf(text) ? I18n.tr("Not a name") : ""
                    onTextEdited: if (text === "" || Recipe.nameOf(text)) root.changed(Object.assign({}, root.step, { name: text }))
                    onAccepted: root.toggled()
                    Binding { target: zipName; property: "text"; value: root.step.name; when: !zipName.activeFocus; restoreMode: Binding.RestoreNone }
                }
                Label {
                    width: parent.width
                    horizontalAlignment: Text.AlignLeft
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                    text: I18n.tr("It lies beside the first file. The files stay as they are.")
                    typeRole: "caption"
                    inkRole: "fg3"
                }
            }
        }
    }
    Component {
        id: noteBody
        Item {
            implicitHeight: note.implicitHeight + 8
            Label {
                id: note
                x: 4
                y: 4
                width: parent.width - 8
                horizontalAlignment: Text.AlignLeft
                wrapMode: Text.Wrap
                elide: Text.ElideNone
                text: root.step.do === "extract" ? I18n.tr("Each archive opens into a folder beside it, named after it. Files that are not archives pass by.")
                    : I18n.tr("The files you chose go to the Trash, wherever the steps before left them. What those steps made stays.")
                typeRole: "caption"
                inkRole: "fg2"
            }
        }
    }
}
