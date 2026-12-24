// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A recipe: a few steps for the chosen files, kept under a name. The steps are a
// chain of plates, below them what will happen to the files before it does, and
// at the foot the button that runs it. Nothing here touches the disk: the pane
// tells the window what the reader asked, and the window answers with the steps.
import QtQuick
import QtQuick.Templates as T
import QtQuick.Window
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/recipe.js" as Recipe
import "lib/kept.js" as Rules
import "lib/names.js" as Names
import "lib/conflict.js" as Conflict
import "lib/places.js" as Places

FocusScope {
    id: root
    objectName: "recipePane"

    // the files it is for, and the steps, each with an id of its own
    property var files: []
    property var steps: []
    property string title: ""
    property bool kept: false
    // every step says all it needs, and what is typed into the open one makes sense
    property bool whole: true
    property bool wrong: false
    // the ones to pick from on the first page
    property var keptOnes: []
    // how many steps of a kept recipe were not understood
    property int dropped: 0
    property string here: ""
    property string home: ""
    property string beside: ""
    property var pinned: []
    property bool shown: false
    property bool expandable: false
    property bool expanded: false
    // the window can run it here at all
    property bool allowed: true
    property bool outdated: false
    property bool running: false
    property int runStep: -1
    property int runDone: 0
    property real runPart: 0
    property string ended: ""
    property int fresh: -1
    readonly property bool typing: {
        const item = root.Window.window ? root.Window.window.activeFocusItem : null;
        return head.changing || root.activeFocus && !!item && item.cursorPosition !== undefined;
    }
    readonly property bool unfinished: root.steps.length === 0
    readonly property var kinds: root.outdated ? Recipe.kinds.filter(kind => kind !== "shrink") : Recipe.kinds

    signal closeWanted()
    signal expandWanted()
    signal nameWanted(string name)
    signal addWanted(string kind)
    signal changeWanted(int index, var step)
    signal removeWanted(int index)
    signal moveWanted(int from, int to)
    signal starterWanted(string key)
    signal keptWanted(int id)
    signal newWanted()
    signal runWanted()
    signal stopWanted()
    signal keepWanted()

    // ── what the files will go through, worked out as the steps change ──
    readonly property var tools: ({ names: Names, conflict: Conflict })
    property var _lists: ({})
    property var _asked: ({})
    property var _dates: ({})
    readonly property var sources: root.files.map(file => ({ path: file.path, name: file.name, kind: file.kind,
        mod: root._dates[file.path] !== undefined ? root._dates[file.path] : file.modified }))
    readonly property var planned: root.shown ? Recipe.plan(root.steps, root.sources, folder => root._lists[folder], root.tools) : null
    readonly property bool needsNew: root.outdated && root.steps.some(step => step.do === "shrink")
    // a folder it has not looked into yet, or a date it has not asked for
    readonly property bool looking: !!root.planned && (root.planned.waiting || root.planned.asked.length > 0)
    readonly property bool ready: root.allowed && !root.needsNew && !root.wrong && !root.running && !!root.planned && root.planned.ready && !root.looking
    onPlannedChanged: Qt.callLater(root._ask)
    function refresh() { root._lists = ({}); root._asked = ({}); }
    function _ask() {
        const plan = root.planned;
        if (!plan) return;
        plan.asked.forEach(folder => {
            if (root._asked[folder]) return;
            root._asked[folder] = true;
            Backend.listDir(folder, (path, entries) => {
                root._lists = Object.assign({}, root._lists, { [folder]: entries.map(entry => entry.name) });
            }, () => { root._lists = Object.assign({}, root._lists, { [folder]: null }); });
        });
        // the days, a batch at a time, until every file has one
        if (plan.waiting && !root._asked["\u0000dates"]) {
            root._asked["\u0000dates"] = true;
            const wanted = root.files.map(file => file.path).filter(path => root._dates[path] === undefined).slice(0, 2000);
            if (!wanted.length) return;
            const known = (stats, failed) => {
                const next = Object.assign({}, root._dates);
                wanted.forEach(path => { next[path] = 0; });
                if (!failed) stats.forEach(stat => { if (!stat.error) next[stat.path] = stat.modified; });
                root._dates = next;
                root._asked["\u0000dates"] = false;
            };
            Backend.stat(wanted, stats => known(stats, false), () => known([], true));
        }
    }
    onFilesChanged: root._asked["\u0000dates"] = false
    onShownChanged: {
        if (!root.shown) return;
        root.refresh();
        arrive.restart();
        scroll.contentY = 0;
    }
    property real came: 1
    NumberAnimation { id: arrive; target: root; property: "came"; from: 0; to: 1; duration: Lithic.duration(420) }

    // ── the words for each step ──
    function place(path) { return path === root.home ? I18n.tr("Home") : Places.label(path); }
    function placed(move, to, under) {
        if (to === "." && under !== "") return under === "month" ? (move ? I18n.tr("Move into a folder per month") : I18n.tr("Copy into a folder per month"))
            : move ? I18n.tr("Move into a folder per year") : I18n.tr("Copy into a folder per year");
        if (to === ".") return move ? I18n.tr("Leave them where they are") : I18n.tr("Copy beside them");
        const name = to.charAt(0) === "." ? to.slice(2) : root.place(to);
        if (under === "month") return (move ? I18n.tr("Move into %1, a folder per month") : I18n.tr("Copy into %1, a folder per month")).arg(name);
        if (under === "year") return (move ? I18n.tr("Move into %1, a folder per year") : I18n.tr("Copy into %1, a folder per year")).arg(name);
        if (to.charAt(0) === ".") return (move ? I18n.tr("Move into %1, beside them") : I18n.tr("Copy into %1, beside them")).arg(name);
        return (move ? I18n.tr("Move into %1") : I18n.tr("Copy into %1")).arg(name);
    }
    function sentence(step) {
        switch (step.do) {
        case "rename":
            if (step.find !== "" && step.into === "") return I18n.tr("Rename: take out %1").arg(step.find);
            if (step.find !== "") return I18n.tr("Rename: change %1 to %2").arg(step.find).arg(step.into || "\u2205");
            if (step.pattern.trim() === "{name}") return step.letters ? I18n.tr("Rename: change the letters") : I18n.tr("Rename: say how");
            return I18n.tr("Rename as %1").arg(step.pattern.replace(/\{name\}/g, "\u2039" + I18n.tr("Name") + "\u203a")
                .replace(/\{date\}/g, "\u2039" + I18n.tr("Date") + "\u203a").replace(/\{n\}/g, "\u2039" + I18n.tr("Number") + "\u203a"));
        case "shrink": return I18n.tr("Make smaller: at most %1 px").arg(step.longest);
        case "copy":
        case "move":
            return root.placed(step.do === "move", step.to, step.under);
        case "zip": return step.name === "" ? I18n.tr("Pack into a zip") : I18n.tr("Pack into %1").arg(step.name);
        case "extract": return I18n.tr("Unpack the archives");
        }
        return I18n.tr("Move the files you chose to the Trash");
    }
    function kindWord(kind) {
        return ({ rename: I18n.tr("Rename"), shrink: I18n.tr("Make smaller"), copy: I18n.tr("Copy"), move: I18n.tr("Move"),
            zip: I18n.tr("Pack"), extract: I18n.tr("Unpack"), trash: I18n.tr("Trash") })[kind] || kind;
    }

    // ── keys ──
    property var openId: null
    onOpenIdChanged: root.wrong = false
    // a step just added opens at once when it has settings to make
    property int _opened: -1
    function _openFresh() {
        const step = root.fresh > 0 && root.fresh !== root._opened ? root.steps.find(one => one.id === root.fresh) : null;
        if (!step) return;
        root._opened = root.fresh;
        if (["rename", "shrink", "copy", "move", "zip"].indexOf(step.do) >= 0) root.openId = step.id;
    }
    // A kept recipe opens at its button. While the preview still looks into
    // folders the button is not ready; the focus goes to it as soon as it is.
    property bool _wantRun: false
    Timer { id: wantOff; interval: 1500; onTriggered: root._wantRun = false }
    onReadyChanged: if (root.ready && root._wantRun) { root._wantRun = false; go.forceActiveFocus(Qt.TabFocusReason); }
    function enter() {
        if (go.enabled) go.forceActiveFocus(Qt.TabFocusReason);
        else {
            root._wantRun = root.files.length > 0 && root.steps.length > 0;
            if (root._wantRun) wantOff.restart();
            root.enterEdit();
        }
    }
    function stepAt(index) { return rep.itemAt(index); }
    // the plate at this place, or the one before it when it was the last
    function focusStep(index) {
        const next = rep.itemAt(Math.min(index, rep.count - 1));
        if (next) next.focusPlate(); else addButton.forceActiveFocus(Qt.TabFocusReason);
    }
    function enterEdit() {
        if (rep.count > 0) rep.itemAt(0).focusPlate();
        else if (begin.count > 0) begin.itemAt(0).forceActiveFocus(Qt.TabFocusReason);
        else addButton.forceActiveFocus(Qt.TabFocusReason);
    }
    // one thing at a time: the name, the kinds to add, the settings of a step
    function stepOut() {
        if (head.changing) { head.leaveName(false); return true; }
        if (root._adding) { root._adding = false; addButton.forceActiveFocus(Qt.TabFocusReason); return true; }
        if (root.openId !== null) {
            const at = root.steps.findIndex(step => step.id === root.openId);
            root.openId = null;
            if (at >= 0 && rep.itemAt(at)) rep.itemAt(at).focusPlate();
            return true;
        }
        if (root.typing) { root.enter(); return true; }
        return false;
    }
    // a step that went or came into being
    onStepsChanged: {
        root._openFresh();
        if (root.openId !== null && !root.steps.some(step => step.id === root.openId)) root.openId = null;
        if (!root.running) root.lit = false;
        if (root.steps.length < 1) root._adding = false;
    }
    property bool _adding: false

    // ── the end of a run: a tick passes through the chain ──
    property bool lit: false
    property real sweep: -2
    onEndedChanged: {
        if (root.ended === "") { root.lit = false; return; }
        root._lists = ({});
        root._asked = ({});
        root.lit = true;
        if (root.ended === "done") tick.restart();
        fade.restart();
    }
    NumberAnimation { id: tick; target: root; property: "sweep"; from: -1; to: root.steps.length; duration: Lithic.duration(260 + 90 * root.steps.length); easing.type: Easing.InOutSine }
    Timer { id: fade; interval: 2400; onTriggered: root.lit = false }
    function phaseOf(index) {
        if (root.running) return index < root.runDone ? "done" : index === root.runStep ? "running" : "waiting";
        return root.lit && index < root.runDone ? "done" : "";
    }

    DrawerHead {
        id: head
        objectName: "recipeHead"
        width: parent.width
        glyph: "keep"
        // back to the first page, with the kept ones and the starters
        returns: root.steps.length > 0 && !root.running
        onBackWanted: root.newWanted()
        editable: true
        hint: I18n.tr("Name this recipe")
        title: root.title
        caption: root.steps.length === 0 ? "" : (root.steps.length === 1 ? I18n.tr("1 step") : I18n.tr("%1 steps").arg(root.steps.length))
        expandable: root.expandable
        expanded: root.expanded
        onExpandWanted: root.expandWanted()
        onCloseWanted: root.closeWanted()
        onRenamed: name => root.nameWanted(name)
    }

    Item {
        id: rail
        z: 1
        anchors.right: parent.right
        anchors.top: scroll.top
        anchors.bottom: scroll.bottom
        width: 14
        visible: scroll.contentHeight > scroll.height
    }
    Flickable {
        id: scroll
        objectName: "recipeScroll"
        anchors.top: head.bottom
        anchors.bottom: foot.top
        width: parent.width
        clip: true
        contentWidth: width
        contentHeight: column.height + 24
        boundsBehavior: Flickable.StopAtBounds
        PadScroll {}
        T.ScrollBar.vertical: FileScrollBar { parent: rail; view: scroll }
        function reveal(item) {
            const top = item.mapToItem(scroll.contentItem, 0, 0).y, bottom = top + item.height;
            if (top < scroll.contentY + 8) scroll.contentY = Math.max(0, top - 8);
            else if (bottom > scroll.contentY + scroll.height - 8) scroll.contentY = Math.min(scroll.contentHeight - scroll.height, bottom - scroll.height + 8);
        }

        Column {
            id: column
            x: 16
            y: 12
            width: scroll.width - 32
            spacing: 14

            // a kept recipe that was written by hand or by a newer window
            Label {
                objectName: "recipeDropped"
                width: parent.width
                visible: root.dropped > 0
                horizontalAlignment: Text.AlignLeft
                wrapMode: Text.Wrap
                elide: Text.ElideNone
                text: root.dropped === 1 ? I18n.tr("1 step of this recipe was not understood and is left out") : I18n.tr("%1 steps of this recipe were not understood and are left out").arg(root.dropped)
                typeRole: "caption"
                ink: Lithic.jasper
            }

            // three to begin from, while there is nothing yet
            Column {
                id: starters
                objectName: "recipeStarters"
                width: parent.width
                visible: root.steps.length === 0
                spacing: 4
                Label {
                    width: parent.width
                    horizontalAlignment: Text.AlignLeft
                    text: root.keptOnes.length ? I18n.tr("Your recipes, and three to begin from") : I18n.tr("Begin with one of these")
                    typeRole: "caption"
                    inkRole: "fg2"
                    font.weight: Font.DemiBold
                }
                Repeater {
                    id: begin
                    model: root.keptOnes.map(item => {
                        const steps = Recipe.read(item.data).steps;
                        return { key: "", id: item.id, sign: "keep", name: item.name, hint: steps.map(root.sentence).join(", ") };
                    }).concat([
                        { key: "small", sign: "image", name: I18n.tr("Smaller pictures"), hint: I18n.tr("Make them smaller, into a folder called Small") },
                        { key: "pack", sign: "folder_zip", name: I18n.tr("Pack and tidy"), hint: I18n.tr("Pack them into a zip and trash the originals") },
                        { key: "month", sign: "go", name: I18n.tr("Sort by month"), hint: I18n.tr("Move them into a folder for each month") }
                    ].filter(one => !(root.outdated && one.key === "small")))
                    T.AbstractButton {
                        id: starter
                        required property var modelData
                        objectName: modelData.key ? "recipeStarter-" + modelData.key : "recipeKept-" + modelData.id
                        width: starters.width + 12
                        x: -6
                        height: 56
                        hoverEnabled: true
                        focusPolicy: Qt.TabFocus
                        Accessible.role: Accessible.Button
                        Accessible.name: modelData.name
                        Accessible.description: modelData.hint
                        Keys.onReturnPressed: click()
                        Keys.onEnterPressed: click()
                        onClicked: modelData.key ? root.starterWanted(modelData.key) : root.keptWanted(modelData.id)
                        HoverHandler { cursorShape: Qt.PointingHandCursor }
                        background: CutRect {
                            part: "row"
                            fill: starter.pressed ? Tone.press : starter.hovered ? Tone.warmed : "transparent"
                            Behavior on fill { ColorAnimation { duration: Tone.quick } }
                            FocusRing { anchors.fill: parent; anchors.margins: -outset; keyboardFocusVisible: starter.visualFocus; part: "row" }
                        }
                        contentItem: Item {
                            CutRect {
                                id: starterPlate
                                x: I18n.rtl ? parent.width - width - 10 : 10
                                anchors.verticalCenter: parent.verticalCenter
                                width: 36
                                height: 36
                                part: "button"
                                fill: Tone.raised
                                Sign { anchors.centerIn: parent; name: starter.modelData.sign; size: 20; ink: Lithic.fg }
                            }
                            Label {
                                anchors.left: starterPlate.right
                                anchors.leftMargin: 14
                                anchors.right: parent.right
                                anchors.rightMargin: 10
                                y: parent.height / 2 - height - 1
                                horizontalAlignment: Text.AlignLeft
                                text: starter.modelData.name
                                typeRole: "row"
                                inkRole: "fg"
                            }
                            Label {
                                anchors.left: starterPlate.right
                                anchors.leftMargin: 14
                                anchors.right: parent.right
                                anchors.rightMargin: 10
                                y: parent.height / 2 + 1
                                horizontalAlignment: Text.AlignLeft
                                text: starter.modelData.hint
                                typeRole: "caption"
                                inkRole: "fg3"
                            }
                        }
                    }
                }
            }

            // the chain: plates, one under the other, joined by a fine line
            Item {
                id: chain
                objectName: "recipeChain"
                x: -16
                width: scroll.width
                height: chain.topOf(root.steps.length)
                visible: root.steps.length > 0
                property var heights: ({})
                property int rev: 0
                // the step that is carried, and where its top lies
                property var carried: null
                property real carryTop: 0
                property real carryFrom: 0
                // the others make room with a move, and only just after the order changes
                property bool settling: false
                function report(id, height) { heights[id] = height; rev++; }
                function topOf(index) {
                    void chain.rev;
                    let y = 0;
                    for (let i = 0; i < index && i < root.steps.length; i++) y += chain.heights[root.steps[i].id] || 52;
                    return y;
                }
                Timer { id: still; interval: Tone.move + 60; onTriggered: chain.settling = false }
                function settle() { chain.settling = true; still.restart(); }
                Connections {
                    target: root
                    function onStepsChanged() { chain.settle(); }
                }

                Repeater {
                    id: rep
                    model: ScriptModel { values: root.steps; objectProp: "id" }
                    RecipeStep {
                        id: one
                        readonly property bool carriedNow: chain.carried === one.step.id
                        width: chain.width
                        z: carriedNow ? 5 : 0
                        y: carriedNow ? chain.carryTop : chain.topOf(index)
                        Behavior on y { enabled: chain.settling && !one.carriedNow; NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
                        onHeightChanged: chain.report(one.step.id, one.height)
                        last: index === root.steps.length - 1
                        opened: root.openId === one.step.id
                        sentence: root.sentence(one.step)
                        sign: Rules.stepSigns[one.step.do] || "check"
                        phase: root.phaseOf(index)
                        bump: Math.max(0, 1 - Math.abs(root.sweep - index))
                        held: carriedNow
                        // the ones of a starter come one after another
                        fresh: root.fresh === one.step.id || root.fresh === 0
                        delay: root.fresh === 0 ? one.index * 0.07 : 0
                        fileCount: Math.max(1, root.files.length)
                        here: root.here
                        home: root.home
                        beside: root.beside
                        pinned: root.pinned
                        Component.onCompleted: chain.report(one.step.id, one.height)
                        onWrongChanged: if (one.opened || !one.wrong) root.wrong = one.wrong
                        onToggled: {
                            root.openId = root.openId === one.step.id ? null : one.step.id;
                            if (root.openId !== null) Qt.callLater(() => scroll.reveal(one));
                        }
                        onChanged: step => root.changeWanted(one.index, step)
                        onRemoveWanted: {
                            // this plate is gone when the window has answered
                            const at = one.index, focus = root.focusStep;
                            delete chain.heights[one.step.id];
                            root.removeWanted(at);
                            Qt.callLater(focus, at);
                        }
                        onNudged: by => {
                            const to = one.index + by;
                            if (to < 0 || to >= root.steps.length) return;
                            chain.settle();
                            root.moveWanted(one.index, to);
                            Qt.callLater(root.focusStep, to);
                        }
                        onFocusWanted: by => {
                            const next = root.stepAt(one.index + by);
                            if (next) { next.focusPlate(); scroll.reveal(next); }
                            else if (by > 0) addButton.forceActiveFocus(Qt.TabFocusReason);
                        }
                        handle.onActiveFocusChanged: if (handle.activeFocus) scroll.reveal(one)
                        onGrabbed: {
                            // all closed, so that every plate is as high as the others
                            root.openId = null;
                            chain.carried = one.step.id;
                            chain.carryFrom = chain.carryTop = chain.topOf(one.index);
                        }
                        onDragged: dy => {
                            if (chain.carried !== one.step.id) return;
                            const rows = root.steps.length;
                            chain.carryTop = Math.max(0, Math.min(chain.topOf(rows) - one.height, chain.carryFrom + dy));
                            const to = Math.max(0, Math.min(rows - 1, Math.round(chain.carryTop / 52)));
                            if (to !== one.index) { chain.settle(); root.moveWanted(one.index, to); }
                        }
                        onDropped: {
                            if (chain.carried !== one.step.id) return;
                            chain.settle();
                            chain.carried = null;
                        }
                    }
                }
            }

            // one more step: the kinds unfold under the button
            Item {
                id: add
                objectName: "recipeAdd"
                width: parent.width
                height: addButton.height + kindsBox.height
                property real open: root._adding ? 1 : 0
                Behavior on open { NumberAnimation { duration: Tone.unfold; easing.type: Easing.OutCubic } }
                Plaque {
                    id: addButton
                    objectName: "recipeAddButton"
                    small: true
                    kind: root._adding ? "tonal" : "quiet"
                    glyph: "add"
                    enabled: !root.running && root.steps.length < Recipe.most
                    text: root.steps.length < Recipe.most ? I18n.tr("Add a step") : I18n.tr("A recipe holds %1 steps").arg(Recipe.most)
                    Accessible.expanded: root._adding
                    onClicked: root._adding = !root._adding
                }
                Item {
                    id: kindsBox
                    y: addButton.height
                    width: parent.width
                    height: Math.round(kindsFlow.height * add.open)
                    clip: true
                    opacity: add.open
                    visible: height > 0
                    Flow {
                        id: kindsFlow
                        y: 8
                        width: parent.width
                        spacing: 6
                        bottomPadding: 6
                        Repeater {
                            model: root.kinds
                            T.AbstractButton {
                                id: tile
                                required property string modelData
                                objectName: "recipeKind-" + modelData
                                width: 84
                                height: 62
                                hoverEnabled: true
                                focusPolicy: Qt.TabFocus
                                Accessible.role: Accessible.Button
                                Accessible.name: root.kindWord(modelData)
                                Keys.onReturnPressed: click()
                                Keys.onEnterPressed: click()
                                onClicked: { root.addWanted(modelData); root._adding = false; }
                                HoverHandler { cursorShape: Qt.PointingHandCursor }
                                scale: down && !Tone.engraved ? 0.95 : 1
                                Behavior on scale { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutBack } }
                                background: CutRect {
                                    part: "button"
                                    fill: tile.pressed ? Tone.press : tile.hovered ? Tone.plate : Tone.raised
                                    Behavior on fill { ColorAnimation { duration: Tone.quick } }
                                    FocusRing { anchors.fill: parent; anchors.margins: -outset; keyboardFocusVisible: tile.visualFocus; part: "button" }
                                }
                                contentItem: Item {
                                    Sign { anchors.horizontalCenter: parent.horizontalCenter; y: 10; name: Rules.stepSigns[tile.modelData] || "check"; size: 20; ink: Lithic.fg }
                                    Label {
                                        anchors.horizontalCenter: parent.horizontalCenter
                                        y: 38
                                        width: parent.width - 8
                                        horizontalAlignment: Text.AlignHCenter
                                        text: root.kindWord(tile.modelData)
                                        typeRole: "caption"
                                        inkRole: "fg"
                                    }
                                }
                            }
                        }
                    }
                }
            }

            Rectangle { width: parent.width; height: 1; color: Tone.line }

            RecipePlan {
                width: parent.width
                planned: root.planned
                idle: root.steps.length === 0
                files: root.files
                visibleNow: root.shown
                came: root.came
            }
        }
    }

    Item {
        id: foot
        anchors.bottom: parent.bottom
        width: parent.width
        height: 58
        Rectangle { x: 12; width: parent.width - 24; height: 1; color: Tone.line }
        PaneButton {
            id: go
            objectName: "recipeRun"
            x: I18n.rtl ? parent.width - width - 14 : 14
            anchors.verticalCenter: parent.verticalCenter
            main: root.running || root.ready
            enabled: root.running || root.ready
            opacity: enabled ? 1 : 0.5
            Behavior on opacity { NumberAnimation { duration: Tone.quick } }
            Behavior on implicitWidth { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutCubic } }
            text: root.running ? I18n.tr("Stop")
                : root.files.length === 0 ? I18n.tr("Choose files to run it on")
                : root.steps.length === 0 ? I18n.tr("Add a step to run it")
                : root.files.length === 1 ? I18n.tr("Run on 1 file") : I18n.tr("Run on %1 files").arg(root.files.length)
            onClicked: root.running ? root.stopWanted() : root.runWanted()
        }
        PaneButton {
            id: keep
            objectName: "recipeKeep"
            anchors.left: go.right
            anchors.leftMargin: 8
            anchors.verticalCenter: parent.verticalCenter
            visible: !root.running
            enabled: root.steps.length > 0 && !root.kept && root.whole && !root.wrong
            opacity: enabled || root.kept ? 1 : 0.5
            Behavior on opacity { NumberAnimation { duration: Tone.quick } }
            text: root.kept ? I18n.tr("Kept") : I18n.tr("Keep")
            Accessible.description: root.kept ? I18n.tr("This recipe is kept as it is") : I18n.tr("Keep this recipe under its name")
            onClicked: root.keepWanted()
        }
        Label {
            objectName: "recipeSays"
            anchors.left: root.running ? go.right : keep.right
            anchors.right: parent.right
            anchors.leftMargin: 12
            anchors.rightMargin: 12
            anchors.verticalCenter: parent.verticalCenter
            horizontalAlignment: Text.AlignLeft
            text: root.running ? I18n.tr("Step %1 of %2").arg(Math.max(0, root.runStep) + 1).arg(root.steps.length) + (root.runPart > 0 ? "  ·  " + Math.floor(root.runPart * 100) + "%" : "")
                : root.wrong ? I18n.tr("Say which folder first")
                : root.needsNew ? I18n.tr("Update the Ryofiles backend to make pictures smaller")
                : root.planned && root.planned.blocked ? I18n.tr("It would stop, see the words above")
                : root.looking ? I18n.tr("Looking") : ""
            typeRole: "caption"
            ink: (root.wrong || root.needsNew || root.planned && root.planned.blocked) && !root.running ? Lithic.jasper : Lithic.fg3
            numeric: true
        }
    }
}
