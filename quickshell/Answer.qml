// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// What the find bar found. The bar grows into this sheet and lies at its foot:
// what the line was read as, the first files with their pictures, and where to
// look. It goes back into the bar it came from.
import QtQuick
import QtQuick.Shapes
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/files.js" as Files
import "lib/folio.js" as Folio

Item {
    id: root
    objectName: "answer"

    property bool open: false
    // the bar at rest, in the parent's pixels
    property rect bar: Qt.rect(0, 0, 340, 34)
    property real middle: 0
    property real floor: 0
    property real room: 640
    property string line: ""
    // the line is a path
    property bool goes: false
    // [{ kind, label, words }], what the line was read as
    property var asked: []
    // [{ key, label }], what the filter popup asks for as well
    property var filters: []
    property var hits: []
    property bool active: false
    property bool pending: false
    property bool truncated: false
    property int skipped: 0
    property string scope: "here"
    // what was kept under a name and fits the line, and what can be kept now
    property var kept: []
    property var offers: []
    // the kept one Enter opens instead of the first file
    property int marked: -1
    // the workspace that is open, and whether this very search is kept already
    property int workspace: 0
    property bool keptNow: false
    // why one more cannot be kept, for a moment
    property string note: ""
    property alias tuner: filterButton
    signal chosen(var entry)
    signal named(string words)
    signal suggested(string line)
    signal scopeRequested(string scope)
    signal tuned()
    signal allWanted()
    signal keepWanted()
    signal keptChosen(int id)
    signal keptRenamed(int id, string name)
    signal keptEdit(int id)
    signal keptForget(int id)
    signal offered(string key)
    signal askWanted()
    // the keys go back into the field
    signal released()

    readonly property bool hasKeys: shelf.activeFocus || keep.activeFocus
    readonly property bool typing: shelf.activeFocus && shelf.typing
    // Keep is the one button of the sheet the keys can reach, with Tab from the field
    readonly property bool keepable: root.visible && keep.visible
    function focusKeep() { keep.forceActiveFocus(Qt.TabFocusReason); }
    function stepOut() {
        if (!keep.activeFocus) return shelf.stepOut();
        root.released();
        return true;
    }
    // a card that was just made, ready for its reader to name it
    function renameKept(id) {
        Qt.callLater(() => shelf.rename(id));
    }
    function enterKept() {
        if (!shelf.visible) return false;
        shelf.enter();
        return true;
    }

    readonly property real wide: Math.min(640, room)
    readonly property int columns: Math.max(1, Math.floor((wide - 44 + 10) / 148))
    readonly property int most: columns * (columns > 2 ? 2 : 1)
    readonly property bool found: active && !pending && hits.length > 0
    // Closing empties the line, the rows and the cards at once, so the sheet draws
    // from what it was last told while open: it closes over that, not over nothing.
    readonly property var _told: ({
        said: line.trim() !== "" || filters.length > 0, goes: goes, asked: asked, filters: filters,
        kept: kept, offers: offers, hits: hits, found: found, active: active, pending: pending,
        truncated: truncated, skipped: skipped, marked: marked, keptNow: keptNow
    })
    readonly property bool _out: !open && visible
    property var drawn: _empty
    readonly property var _empty: ({ said: false, goes: false, asked: [], filters: [], kept: [], offers: [], hits: [],
        found: false, active: false, pending: false, truncated: false, skipped: 0, marked: -1, keptNow: false })
    on_ToldChanged: if (!_out) drawn = _told
    readonly property bool said: drawn.said
    // the last hits stay while the next ones are looked for
    property var shown: []
    onHitsChanged: if (!pending && !_out) shown = hits.slice(0, most)
    onPendingChanged: if (!pending && !_out) shown = hits.slice(0, most)
    onSaidChanged: if (!said && !_out) shown = []

    readonly property var kinds: ({ type: I18n.tr("Kind"), place: I18n.tr("Place"), date: I18n.tr("Changed"), min: I18n.tr("Larger than"), max: I18n.tr("Smaller than"), content: "" })
    // typed queries: the line reader (lib/ask.js) understands English only
    readonly property var ideas: ["photos this week", "documents today", "videos over 100 MB", "folders in pictures"]

    // ── the way out of the bar and back ──
    property var pose: ({ w: bar.width, h: bar.height, x: middle })
    property real bow: 0
    property real settled: 0
    readonly property string _go: Clock.name()
    readonly property string _run: Clock.name()
    visible: false
    function _travel() {
        const from = root.open || root.visible ? Object.assign({}, root.pose) : { w: root.bar.width, h: root.bar.height, x: root.middle };
        if (root.open && !root.visible) {
            Object.assign(from, { w: root.bar.width, h: root.bar.height, x: root.middle });
            root.visible = true;
        }
        const to = root.open ? { w: root.wide, h: Math.round(words.height), x: root.middle } : { w: root.bar.width, h: root.bar.height, x: root.middle };
        const swell = Lithic.style.shape === "round" ? 0 : Folio.clamp((to.h - from.h) / 300, -1, 1) * 15;
        Clock.run(root._go, root.open ? Clock.big : [1, 26], v => {
            root.pose = { w: from.w + (to.w - from.w) * v, h: from.h + (to.h - from.h) * v, x: from.x + (to.x - from.x) * v };
            root.bow = Math.sin(Math.PI * Folio.clamp(v, 0, 1)) * swell;
            if (!root.open) root.settled = Math.min(root.settled, 1 - Math.min(1, v * 1.8));
        }, () => { root.bow = 0; if (!root.open) { root.visible = false; root.shown = []; root.drawn = root._told; } });
    }
    function rise(delay) { Clock.run(root._run, [1, 11], v => { if (root.open) root.settled = v; }, null, delay); }
    function came(i) { return Math.max(0, Math.min(1, root.settled * (1 + 0.1 * i) - 0.1 * i)); }
    onOpenChanged: {
        if (open) {
            // what changed while the sheet was on its way out was not taken then
            drawn = _told;
            shown = said ? hits.slice(0, most) : [];
            settled = 0;
            rise(0.07);
        }
        _travel();
    }
    onShownChanged: if (open && shown.length) rise(0)
    // Eight cards take longer than a frame, so the sheet makes one each frame while
    // it is up, as many as have a file. A card that is made is kept: an answer that
    // comes next changes what it stands for and does not throw it away.
    property int made: 0
    readonly property int _wanted: Math.min(most, shown.length)
    FrameAnimation {
        id: build
        running: root.open && root.made < root._wanted
        onTriggered: if (root.made < root._wanted) root.made++
    }
    onWideChanged: if (open) Qt.callLater(_travel)
    onMiddleChanged: if (open) Qt.callLater(_travel)
    Component.onDestruction: { Clock.stop(_go); Clock.stop(_run); }

    x: pose.x - pose.w / 2
    y: floor - pose.h
    width: pose.w
    height: pose.h

    Shape {
        anchors.fill: parent
        preferredRendererType: Shape.CurveRenderer
        ShapePath {
            fillColor: Lithic.mix(Tone.pane, Lithic.fg, 0.06)
            strokeColor: Tone.folderLine
            strokeWidth: 1.1
            joinStyle: ShapePath.RoundJoin
            PathSvg {
                path: Folio.outline([[0, 0, undefined, root.bow], [root.width, 0], [root.width, root.height], [0, root.height]],
                    { cut: Lithic.style.shape !== "round", corner: Lithic.partCorner("pane", root.width, root.height) || 6, slope: 0 })
            }
        }
    }
    MouseArea { anchors.fill: parent; acceptedButtons: Qt.AllButtons; hoverEnabled: true; onWheel: event => event.accepted = true }

    component Chip: T.AbstractButton {
        id: chip
        property string head: ""
        property bool plain: false
        implicitWidth: inside.width + 22
        implicitHeight: 30
        hoverEnabled: true
        focusPolicy: Qt.NoFocus
        HoverHandler { cursorShape: Qt.PointingHandCursor }
        scale: down ? 0.96 : 1
        Behavior on scale { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutBack } }
        background: CutRect {
            part: "chip"
            fill: chip.plain && !chip.hovered ? Tone.raised : chip.hovered && !chip.plain ? Lithic.mix(Tone.chosenFill, Lithic.fg, 0.1) : Tone.chosenFill
            Behavior on fill { ColorAnimation { duration: Tone.quick } }
        }
        contentItem: Item {
            Row {
                id: inside
                anchors.centerIn: parent
                spacing: 7
                Label { visible: chip.head !== ""; text: chip.head; typeRole: "detail"; font.pixelSize: 13; opacity: 0.65 }
                Label { text: chip.text; typeRole: "detail"; font.pixelSize: 13 }
            }
        }
    }

    Item {
        anchors.fill: parent
        clip: true
        Column {
            id: words
            anchors.bottom: parent.bottom
            anchors.horizontalCenter: parent.horizontalCenter
            width: root.wide
            topPadding: 20
            leftPadding: 22
            rightPadding: 22
            bottomPadding: root.bar.height + 26
            opacity: root.open ? 1 : root.settled
            spacing: 14
            readonly property real inner: width - 44
            onHeightChanged: if (root.open) Qt.callLater(root._travel)

            Label {
                visible: !root.said || root.drawn.goes || (root.drawn.active && !root.drawn.pending && !root.drawn.hits.length)
                width: words.inner
                wrapMode: Text.Wrap
                opacity: root.came(0)
                text: root.drawn.goes ? I18n.tr("Enter goes there.")
                    : !root.said ? I18n.tr("Type a name, or say what you want.") : I18n.tr("Nothing has that name. Try fewer letters, or look everywhere.")
                typeRole: "detail"
                font.pixelSize: 14
                inkRole: "fg2"
            }
            Plaque {
                objectName: "searchAsk"
                visible: root.said && !root.drawn.goes && root.drawn.active && !root.drawn.pending && !root.drawn.hits.length && root.line.trim() !== ""
                small: true
                glyph: "chat_bubble"
                text: I18n.tr("Ask")
                opacity: root.came(1)
                focusPolicy: Qt.NoFocus
                onClicked: root.askWanted()
            }
            Flow {
                // enough of the reader's own takes the place of the examples
                visible: !root.said && !root.drawn.goes && root.drawn.kept.length < 4
                width: words.inner
                spacing: 7
                Repeater {
                    model: root.ideas
                    Chip {
                        required property string modelData
                        required property int index
                        plain: true
                        text: modelData
                        opacity: root.came(1 + index)
                        transform: Translate { y: 12 * (1 - root.came(1 + index)) }
                        onClicked: root.suggested(modelData)
                    }
                }
            }
            KeptShelf {
                id: shelf
                visible: !root.drawn.goes && count > 0
                width: words.inner
                list: root.drawn.kept
                offers: root.said ? [] : root.drawn.offers
                marked: root.drawn.marked
                current: root.workspace
                came: i => root.came(2 + i)
                onChosen: id => root.keptChosen(id)
                onOffered: key => root.offered(key)
                onRenamed: (id, name) => root.keptRenamed(id, name)
                onEditWanted: id => root.keptEdit(id)
                onForgetWanted: id => root.keptForget(id)
                onReleased: root.released()
            }
            Flow {
                visible: root.said && !root.drawn.goes && root.drawn.asked.length + root.drawn.filters.length > 0
                width: words.inner
                spacing: 7
                Repeater {
                    model: root.drawn.asked
                    Chip {
                        required property var modelData
                        head: root.kinds[modelData.kind] || ""
                        text: modelData.kind === "place" ? modelData.label : I18n.tr(modelData.label)
                        Accessible.description: I18n.tr("Press to take it as part of a name")
                        onClicked: root.named(modelData.words)
                    }
                }
                Repeater {
                    model: root.drawn.filters
                    Chip {
                        required property var modelData
                        objectName: "searchChip-" + modelData.key
                        text: modelData.label
                        onClicked: root.tuned()
                    }
                }
            }
            Grid {
                objectName: "hitGrid"
                visible: root.shown.length > 0 && root.said && !root.drawn.goes
                columns: root.columns
                spacing: 10
                opacity: root.drawn.pending ? 0.6 : 1
                Behavior on opacity { NumberAnimation { duration: Tone.quick } }
                Repeater {
                    // a number, not the list: every answer keeps these cards
                    model: root.most
                    Loader {
                        id: slot
                        required property int index
                        readonly property var file: index < root.shown.length ? root.shown[index] : null
                        readonly property bool here: active && file !== null
                        // the last file it stood for, so nothing is drawn anew when it goes
                        property var held: null
                        onFileChanged: if (file !== null) held = file
                        Component.onCompleted: if (file !== null) held = file
                        active: index < root.made && held !== null
                        visible: here
                        width: (words.inner - 10 * (root.columns - 1)) / root.columns
                        height: 134
                        sourceComponent: Component {
                            T.AbstractButton {
                                id: hit
                                property var modelData: slot.held
                                property int index: slot.index
                                objectName: "hit-" + index
                                visible: slot.here
                                width: slot.width
                                height: slot.height
                                opacity: root.came(index)
                                transform: Translate { y: 12 * (1 - root.came(hit.index)) }
                                hoverEnabled: true
                                focusPolicy: Qt.NoFocus
                                Accessible.name: modelData.name
                                // the card can get another file while it is held: that one was not pressed
                                property string aim: ""
                                onPressed: aim = modelData.path
                                onClicked: if (modelData.path === aim) root.chosen(modelData)
                                HoverHandler { cursorShape: Qt.PointingHandCursor }
                                contentItem: Item {
                                    CutRect {
                                        width: parent.width
                                        height: 92
                                        design: Lithic.style.shape === "round" ? "native" : ""
                                        cut: 7
                                        fill: Tone.plate
                                        strokeWidth: hit.index === 0 && root.drawn.marked < 0 ? 1.5 : 0
                                        strokeColor: Tone.accent
                                        FilePreview {
                                            objectName: "hitArt-" + hit.index
                                            readonly property bool whole: artKind === "image" || artKind === "video"
                                            readonly property real shape: artKind === "dir" ? 1.22 : 0.8
                                            anchors.centerIn: parent
                                            rich: true
                                            corner: 7
                                            height: whole ? 92 : 74
                                            width: whole ? hit.width : height * shape
                                            imageSize: 92
                                            pictureSize: 180
                                            modelData: hit.modelData
                                            nearViewport: slot.here
                                            iconName: Files.iconFor(hit.modelData.kind)
                                            lifted: hit.hovered ? 1 : 0
                                            Behavior on lifted { NumberAnimation { duration: Tone.move; easing.type: Easing.OutBack } }
                                        }
                                    }
                                    Label {
                                        y: 97
                                        width: parent.width
                                        text: Files.fileName(hit.modelData)
                                        typeRole: "detail"
                                        font.pixelSize: 13
                                        font.weight: Font.Medium
                                        ink: hit.index === 0 || hit.hovered ? Lithic.fg : Lithic.fg2
                                        elide: Text.ElideMiddle
                                        maximumLineCount: 1
                                    }
                                    Label {
                                        y: 115
                                        width: parent.width
                                        text: Files.basename(Files.dirname(hit.modelData.path)) || "/"
                                        typeRole: "caption"
                                        font.pixelSize: 11
                                        inkRole: "fg3"
                                        elide: Text.ElideMiddle
                                        maximumLineCount: 1
                                    }
                                }
                            }
                        }
                    }
                }
            }
            Label {
                objectName: "foundAbove"
                text: scopeRow.told
                inkRole: root.note !== "" ? "jasper" : "fg3"
                typeRole: "detail"
                font.pixelSize: 12
                elide: Text.ElideRight
                width: words.inner
                visible: root.said && scopeRow.tight && !root.drawn.goes
            }
            Item {
                id: scopeRow
                width: words.inner
                height: narrow ? 68 : 32
                visible: !root.drawn.goes
                // what to do with the answer goes under where to look, or it would lie on it
                readonly property bool narrow: root.said && width < scopes.width + filterButton.width + 6 + keep.width + (every.visible ? every.width + 6 : 0) + 8
                // the words of what was found, on a line of their own where the row would cut them
                readonly property real room: width - filterButton.x - filterButton.width - 20 - (keep.visible ? width - keep.x : every.visible ? every.width : 0)
                readonly property string told: root.note !== "" ? root.note : root.drawn.pending ? I18n.tr("Searching...")
                    : !root.drawn.hits.length ? "" : root.drawn.marked >= 0 ? I18n.tr("%1 found").arg(root.drawn.hits.length + (root.drawn.truncated ? "+" : ""))
                    : (root.drawn.hits.length === 1 ? I18n.tr("1 found. Enter opens it.") : I18n.tr("%1 found. Enter opens the first.").arg(root.drawn.hits.length + (root.drawn.truncated ? "+" : "")))
                        + (root.drawn.skipped > 0 ? "  " + I18n.tr("Skipped %1 large files for content").arg(root.drawn.skipped) : "")
                readonly property bool tight: narrow || room < 210
                Segmented {
                    id: scopes
                    objectName: "searchScope"
                    anchors.left: parent.left
                    y: Math.round((32 - height) / 2)
                    model: [I18n.tr("Here"), I18n.tr("Everywhere")]
                    Binding on currentIndex { value: root.scope === "everywhere" ? 1 : 0 }
                    accessibleName: I18n.tr("Search scope")
                    onActivated: index => root.scopeRequested(index === 0 ? "here" : "everywhere")
                }
                Plaque {
                    id: filterButton
                    objectName: "searchFilterButton"
                    anchors.left: scopes.right
                    anchors.leftMargin: 6
                    anchors.verticalCenter: scopes.verticalCenter
                    part: "iconButton"
                    kind: root.drawn.filters.length ? "gold" : "quiet"
                    width: 30
                    height: 30
                    glyph: "tune"
                    focusPolicy: Qt.NoFocus
                    accessibleName: I18n.tr("Search filters")
                    onClicked: root.tuned()
                }
                Label {
                    objectName: "foundInRow"
                    text: scopeRow.told
                    inkRole: root.note !== "" ? "jasper" : "fg3"
                    typeRole: "detail"
                    font.pixelSize: 12
                    elide: Text.ElideRight
                    anchors.left: filterButton.right
                    anchors.leftMargin: 12
                    anchors.right: keep.visible ? keep.left : every.left
                    anchors.rightMargin: 8
                    anchors.verticalCenter: scopes.verticalCenter
                    visible: root.said && !scopeRow.tight
                }
                KeepButton {
                    id: keep
                    objectName: "keepSearch"
                    y: scopeRow.narrow ? 36 : 0
                    anchors.right: parent.right
                    anchors.rightMargin: every.visible ? every.width + 6 : 0
                    Behavior on anchors.rightMargin { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutCubic } }
                    visible: root.said
                    kept: root.drawn.keptNow
                    onClicked: root.keepWanted()
                    Keys.onBacktabPressed: root.released()
                }
                PaneButton {
                    id: every
                    objectName: "showAll"
                    y: keep.y
                    anchors.right: parent.right
                    visible: root.drawn.found
                    text: I18n.tr("Show all")
                    focusPolicy: Qt.NoFocus
                    onClicked: root.allWanted()
                }
            }
        }
    }
}
