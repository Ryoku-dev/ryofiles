// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Home at a glance, in place of its files: the folder you were in last, the
// disk, what lies unused in Downloads, what changed lately and the folders you
// keep close. All of it is read from the disk; what is not known yet is left
// out. Each tile comes up a moment after the one before it.
import QtQuick
import QtQuick.Shapes
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/files.js" as Files
import "lib/folio.js" as Folio
import "lib/home.js" as Plan
import "lib/kept.js" as Rules
import "lib/places.js" as Places
import "lib/search.js" as FileSearch

Item {
    id: home
    objectName: "home"

    required property FileDrag transfer
    property string root: ""
    property bool live: false
    // what lies in it, for the folders beside the well known ones
    property var entries: []
    // paths that were cut and wait to be put down
    property var carried: []
    // the bar, from this item's left edge, and the room it takes at the foot
    property real barX: 0
    property real barWidth: 0
    property real depth: 0
    // while a folder grows out of it
    property real fading: 1
    signal opened(string path)
    signal menuWanted(string path, Item from, real x, real y)
    // the folder whose menu is open
    property string chosen: ""
    // a file, in the folder it lies in
    signal shown(string path)
    // what fills a folder, or the whole disk, as a map
    signal mapped(string path)
    // a search kept under a name: opened, given another name, forgotten
    signal searchOpened(int id)
    signal searchRenamed(int id, string name)
    signal searchForgotten(int id)

    opacity: Math.max(0, Math.min(1, fading))

    // ── how they come ──
    property real risen: 1
    readonly property string _run: Clock.name()
    function rise() {
        home.refresh();
        Clock.run(home._run, Clock.big, v => home.risen = v);
    }
    Component.onDestruction: { Clock.stop(_run); home._stopLooking(); }
    onLiveChanged: if (live) refresh(); else _stopLooking()

    // ── what they say ──
    property var last: ({})          // { path, title, at, file, count, files, pictures }
    property var disk: null          // { total, free }
    property real corner: 0          // the room the window's X takes of the last tile above
    property var parts: []           // [{ name, path, size, files }]
    property var old: null           // { count, size, largest: [{ path, kind, size }] }
    property bool unseen: false      // there is no Downloads to look into
    property var lately: []          // [{ entry, when }]
    property bool today: true
    property var kept: []            // [{ path, name }]
    property int _asked: 0
    property real _sized: 0
    readonly property string downloads: Backend.folders.Downloads
    readonly property var _folders: Backend.folders
    on_FoldersChanged: refresh()

    // what is the same is left alone, or every tile would load anew
    function _keep(name, value) {
        if (JSON.stringify(home[name]) !== JSON.stringify(value)) home[name] = value;
    }
    function refresh() {
        if (!home.live || !home.root) return;
        const ask = ++home._asked;
        const now = () => !!home && ask === home._asked && home.live;
        home._askLast(now);
        home._disk(now);
        home._lookLately();
        home._short = false;
        home._shelve(now);
        sizing.restart();
    }
    // the disk, and what lies unused in Downloads
    function _disk(now) {
        // the last few megabytes come and go all the time
        const disk = got => { if (got) home._keep("disk", { total: got.total, free: Math.round(got.free / 5e7) * 5e7 }); };
        // Downloads outside of Home may be on another disk than Home is
        const inHome = home.downloads.startsWith(home.root + "/");
        Backend.overview(home.downloads, (got, stopped) => {
            if (!now()) return;
            if (stopped) return again.restart();
            home.unseen = !got || !got.looked;
            home._keep("old", home.unseen ? null : got.old);
            if (inHome) disk(got);
        }, true);
        if (!inHome) Backend.overview(home.root, (got, stopped) => {
            if (!now()) return;
            if (stopped) return again.restart();
            disk(got);
        }, true);
    }
    // a look a press stopped says nothing: the shelf waits for the next round
    Timer {
        id: again
        interval: Backend.restallWait
        onTriggered: {
            if (!home.live) return;
            home._short = false;
            const ask = home._asked, now = () => ask === home._asked && home.live;
            home._disk(now);
            home._shelve(now);
            home._askLast(now);
        }
    }
    property bool _short: false
    function _shelve(now) {
        const places = Config.pinnedPlaces.concat(["Projects", "Pictures", "Downloads", "Documents", "Music", "Videos", "Desktop"].map(name => Backend.folders[name] || home.root + "/" + name));
        for (const entry of home.entries)
            if (places.length < 30 && entry.kind === "dir" && !entry.hidden && places.indexOf(entry.path) < 0) places.push(entry.path);
        const seen = [];
        let left = places.length;
        places.forEach((path, i) => Backend.cover(path, (cover, stopped) => {
            if (stopped) home._short = true;
            else if (cover !== null) seen[i] = { path: path, name: Places.label(path) };
            if (--left || !now()) return;
            if (home._short) return again.restart();
            home._keep("kept", seen.filter((place, k) => place && places.indexOf(place.path) === k));
        }));
    }
    // The search walks all of Home. Refreshes that come together share one, a
    // later one searches again after it, and it stops when the reader goes on.
    property int _search: 0
    property real _since: 0
    property bool _again: false
    function _lookLately() {
        if (home._search) {
            if (Date.now() - home._since > 1000) home._again = true;
            return;
        }
        home._again = false;
        home._since = Date.now();
        const fields = FileSearch.request("", { type: "file", date: "7d" }, false, Date.now());
        home._search = Backend.search(home.root, fields, got => {
            home._looked();
            const files = Files.decorate((got.entries || []).slice(0, 12));
            if (!files.length) return home._keep("lately", []);
            Backend.stat(files.map(file => file.path), stats => {
                if (!home || !home.live) return;
                const list = files.map((file, i) => ({ entry: file, when: stats[i] && !stats[i].error ? stats[i].modified : 0 }))
                    .filter(item => item.when > 0).sort((a, b) => b.when - a.when);
                const floor = FileSearch.dateFloor("today", Date.now());
                const fresh = list.filter(item => item.when >= floor);
                home.today = fresh.length > 0;
                home._keep("lately", fresh.length ? fresh : list);
            });
        }, () => home._looked());
    }
    function _looked() {
        home._search = 0;
        if (home._again) home._lookLately();
    }
    function _stopLooking() {
        Backend.cancel(home._search);
        home._search = 0;
        home._again = false;
    }
    function _askLast(now, there) {
        const left = Config.leftOff;
        const path = left.path || Backend.folders.Pictures;
        // the file is there still, or it is not spoken of
        if (left.file && there === undefined)
            return Backend.stat([left.file], stats => home._askLast(now, !!stats[0] && !stats[0].error), () => home._askLast(now, false));
        Backend.cover(path, (cover, stopped) => {
            if (!now()) return;
            if (stopped) return again.restart();
            if (!cover) return home.last = {};
            const show = (files, pictures) => {
                // the file it names comes first
                const first = there ? pictures.findIndex(file => file.path === left.file) : -1;
                if (first > 0) pictures.unshift(pictures.splice(first, 1)[0]);
                if (now()) home._keep("last", { path: path, title: Places.label(path), at: left.path ? left.at || 0 : 0, known: !!left.path, file: there ? left.file : "",
                    count: cover.peek.count, more: cover.peek.more, files: files, pictures: pictures });
            };
            // reading all of a huge folder for a look at it would hold the window up
            if (cover.peek.more || cover.peek.count > 3000) return show([], cover.prints.filter(print => print.kind !== "dir" && print.kind !== "image"));
            Backend.listDir(path, (at, entries) => {
                const files = Files.decorate(entries).filter(file => !file.hidden);
                const kinds = ["image", "video", "document", "text"];
                const some = kinds.reduce((all, kind) => all.concat(files.filter(file => file.kind === kind).slice(0, kind === "image" ? Backend.shapesBatch : 6)), []);
                const seen = files.find(file => file.path === left.file);
                if (there && seen && some.indexOf(seen) < 0) some.unshift(seen);
                Backend.pictureShapes(some.filter(file => file.kind === "image").map(file => file.path), () => show(files.slice(0, 40),
                    some.map(file => { const shape = file.kind === "image" ? Backend.shapes[file.path] : null; return { path: file.path, kind: file.kind, width: shape ? shape.width : 0, height: shape ? shape.height : 0, unread: file.kind === "image" && !(shape && shape.width > 0) }; })
                        .filter(picture => !picture.unread)), true);
            }, () => show([], []));
        });
    }
    // counts the covers that came, for the folders on the shelf
    property int news: 0
    Connections {
        target: Backend
        enabled: home.live
        function onCovered() { home.news++; }
        function onReopened() { for (const place of home.kept) Backend.cover(place.path, () => {}); }
    }
    // What fills the disk takes a walk through the folders: later, one by one,
    // and not again for a while.
    Timer {
        id: sizing
        interval: 900
        onTriggered: {
            if (!home.live || Date.now() - home._sized < 600000) return;
            home._sized = Date.now();
            const found = [];
            const next = list => {
                if (!list.length) return home.parts = found.filter(part => part.size > 0).sort((a, b) => b.size - a.size).slice(0, 4);
                const [path, name] = list[0];
                Backend.folderSize([path], sizes => {
                    const got = sizes && sizes[0];
                    if (got && !got.error) found.push({ name: name, path: path, size: got.size, files: got.files });
                    next(list.slice(1));
                });
            };
            // one that lies outside of Home may be on another disk than the bar tells of
            const paths = ["Videos", "Pictures", "Downloads", "Documents", "Music", "Projects"].map(name => Backend.folders[name] || home.root + "/" + name);
            next(Array.from(new Set(paths)).filter(path => path.startsWith(home.root + "/")).map(path => [path, Places.label(path)])
                .concat([[home.root + "/.local/share/Steam/steamapps/common", I18n.tr("Games")]]));
        }
    }
    readonly property var bars: {
        if (!home.disk) return [];
        const used = home.disk.total - home.disk.free;
        // the ink closest to the accent would make two parts look like one
        const inks = [Tone.accent].concat(Files.apart(Tone.accent, [Lithic.jade, Lithic.lapis, Lithic.amber, Lithic.jasper]));
        const list = home.parts.filter(part => part.size < used).map((part, i) => Object.assign({ ink: inks[i] }, part));
        const rest = Math.max(0, used - list.reduce((sum, part) => sum + part.size, 0));
        return list.concat([{ name: list.length ? I18n.tr("Rest") : I18n.tr("In use"), path: "", size: rest, ink: Lithic.mix(Tone.pane, Lithic.fg, 0.52) }]);
    }

    function _enter(path) {
        const file = (home.last.files || []).find(file => file.path === path);
        if (file) file.kind === "dir" ? home.opened(path) : home.shown(path);
    }

    // the folder on a tile, for a sheet that grows out of it
    function folder(path) {
        for (let i = 0; i < shelf.count; i++) {
            const item = shelf.itemAt(i);
            if (item && item.visible && item.modelData.path === path) return item.art;
        }
        return null;
    }

    // The keys go through the folders here, and on to the searches kept after them.
    // way: as Board.step takes it
    function _tile(i) { return i < home.fitted.folders ? shelf.itemAt(i) : finds.itemAt(i - home.fitted.folders); }
    function step(way) {
        let at = -1;
        const most = home.fitted.folders + home.fitted.searches;
        for (let i = 0; i < most; i++) if (home._tile(i) && home._tile(i).activeFocus) at = i;
        const by = { left: I18n.rtl ? 1 : -1, right: I18n.rtl ? -1 : 1, up: -keptTile.across, down: keptTile.across }[way];
        const to = way === "home" || at < 0 ? 0 : way === "end" ? most - 1 : by === undefined || at + by < 0 || at + by >= most ? at : at + by;
        if (most && home._tile(to)) home._tile(to).forceActiveFocus(Qt.TabFocusReason);
    }
    function focusFolder(path) {
        for (let i = 0; i < shelf.count; i++) if (shelf.itemAt(i).visible && shelf.itemAt(i).modelData.path === path) shelf.itemAt(i).forceActiveFocus(Qt.TabFocusReason);
    }
    // a kept search has the keys, and its name may be being changed
    property Item _held: null
    property Item _renaming: null
    readonly property bool hasKeys: home._held !== null
    readonly property bool typing: home._renaming !== null
    function stepOut() { return home._renaming !== null && home._renaming.stepOut(); }

    // ── what shares the tile of folders ──
    // the searches that were kept; none of them is run here
    readonly property var searches: Kept.searches
    readonly property var fitted: Plan.fit(home.kept.length, home.searches.length, keptTile.across * keptTile.down)

    // ── where they lie ──
    readonly property bool wide: plan.wide
    readonly property var plan: Plan.tiles(home.width, home.height, { folders: home.kept.length + Math.min(2, home.searches.length), parts: home.bars.length, bay: home.depth, tidy: home.unseen || home.old !== null && !home.old.count, none: home.unseen, bare: !(home.last.count > 0) })

    // the tile the bar and the view switch lie on
    readonly property rect foot: Qt.rect(keptTile.x, keptTile.y - scroll.contentY, keptTile.width, keptTile.height)

    component Tile: Item {
        id: tile
        property var at: [0, 0, 100, 100]
        property int turn: 0
        visible: at[2] > 0
        property var points: Folio.corners(width, height)
        readonly property var look: ({ cut: Lithic.style.shape !== "round", corner: Lithic.partCorner("pane", width, height) || 6, slope: 20 })
        default property alias content: inside.data
        x: I18n.rtl ? home.width - at[0] - at[2] : at[0]
        y: at[1]
        width: Math.max(1, at[2])
        height: Math.max(1, at[3])
        // each a moment after the one before it
        readonly property real came: home.risen >= 1 ? 1 : Math.max(0, home.risen * (1 + 0.09 * turn) - 0.09 * turn)
        opacity: Math.max(0, Math.min(1, came * 1.6))
        transform: Translate { y: (18 + 4 * tile.turn) * (1 - tile.came) }
        Shape {
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer
            transform: Scale { origin.x: tile.width / 2; xScale: I18n.rtl ? -1 : 1 }
            ShapePath {
                fillColor: Tone.pane
                strokeColor: Tone.paneStroke
                strokeWidth: 1.1
                joinStyle: ShapePath.RoundJoin
                PathSvg { path: Folio.outline(tile.points, tile.look) }
            }
        }
        Item { id: inside; anchors.fill: parent }
        RimLight { points: tile.points; look: tile.look }
    }
    component Head: Label { typeRole: "row"; font.pixelSize: 15; font.weight: Font.Bold; elide: Text.ElideRight; horizontalAlignment: Text.AlignLeft }
    component Say: Label { typeRole: "detail"; font.pixelSize: 13; inkRole: "fg3"; wrapMode: Text.Wrap; elide: Text.ElideRight; maximumLineCount: 2; lineHeight: 19; horizontalAlignment: Text.AlignLeft }

    Flickable {
        id: scroll
        anchors.fill: parent
        anchors.bottomMargin: home.wide ? 0 : home.depth
        contentHeight: home.plan.tall
        interactive: contentHeight > height
        clip: interactive
        boundsBehavior: Flickable.StopAtBounds
        PadScroll {}

        // ── where you left off ──
        Tile {
            id: left
            objectName: "home-left"
            at: home.plan.left
            readonly property real tab: Math.min(width * 0.6, 18 + title.implicitWidth + 12 + since.implicitWidth + 26)
            points: {
                const w = width, h = height, t = Math.max(120, tab);
                return look.cut ? [[0, 0], [t, 0], [t + 36, 36], [w, 36], [w, h - 54, 10], [w - 60, h - 54, 13], [w - 60, h, 10], [0, h]]
                    : [[0, 0], [t, 0], [t + 30, 36], [w, 36], [w, h - 56], [w - 66, h - 56], [w - 78, h], [0, h]];
            }
            Item {
                anchors.left: parent.left
                anchors.leftMargin: 18
                height: 40
                width: left.tab - 24
                Head { id: title; anchors.left: parent.left; anchors.verticalCenter: parent.verticalCenter; width: Math.min(implicitWidth, parent.width - since.implicitWidth - 14); font.pixelSize: 16; text: home.last.title || I18n.tr("Home") }
                Label {
                    id: since
                    anchors.left: title.right
                    anchors.leftMargin: 12
                    anchors.verticalCenter: parent.verticalCenter
                    anchors.verticalCenterOffset: 1
                    typeRole: "monoSm"
                    font.pixelSize: 11
                    inkRole: "fg3"
                    readonly property var when: home.last.at ? Files.when(home.last.at, new Date(), TimeFormat.format) : null
                    text: !when ? "" : I18n.tr("left off %1").arg(when.day === "Today" && when.time ? when.time : I18n.tr(when.day))
                }
            }
            Row {
                id: strip
                x: 14
                y: 50
                width: parent.width - 28
                height: parent.height - 122
                spacing: 8
                readonly property var _hung: Plan.hung(home.last.pictures || [], width, height, Backend.pixelRatio)
                // a new list would build them anew at every step of a resize
                on_HungChanged: if (JSON.stringify(_hung) !== JSON.stringify(prints)) prints = _hung
                property var prints: []
                property int over: -1
                HoverHandler { onHoveredChanged: if (!hovered) strip.over = -1 }
                Repeater {
                    id: flex
                    model: strip.prints
                    Item {
                        id: frame
                        required property int index
                        required property var modelData
                        // the one under the pointer takes room from the others
                        property real share: strip.over < 0 ? (index ? 1 : 1.6) : strip.over === index ? 2.6 : 0.8
                        Behavior on share { NumberAnimation { duration: Lithic.duration(450); easing.type: Easing.OutBack; easing.overshoot: 0.6 } }
                        readonly property real all: { let sum = 0; for (let i = 0; i < flex.count; i++) { const it = flex.itemAt(i); sum += it ? it.share : 1; } return sum; }
                        width: (strip.width - strip.spacing * (flex.count - 1)) * share / Math.max(0.1, all)
                        height: strip.height
                        FilePreview {
                            anchors.fill: parent
                            rich: true
                            corner: 9
                            imageSize: 128
                            // above previewMost a size counts in the picture's pixels already
                            pictureSize: frame.modelData.size > Backend.previewMost ? frame.modelData.size : Math.round(frame.modelData.size / Backend.pixelRatio)
                            modelData: ({ path: frame.modelData.path, kind: frame.modelData.kind, name: Files.basename(frame.modelData.path) })
                        }
                        MouseArea {
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onEntered: strip.over = frame.index
                            onClicked: home.shown(frame.modelData.path)
                        }
                    }
                }
            }
            // nothing in it is sharp at that size: its files as they lie there
            Item {
                x: 4
                y: 40
                width: parent.width - 8
                // whole rows only
                height: { const rows = few.plan.rows.filter(row => row.y + row.height <= left.height - 72 - y); const last = rows[rows.length - 1]; return last ? last.y + last.height : 0; }
                clip: true
                visible: strip.prints.length === 0
                Board {
                    id: few
                    objectName: "home-files"
                    width: parent.width
                    height: Math.max(1, left.height - 112)
                    fit: height
                    interactive: false
                    transfer: home.transfer
                    windowWidth: home.width
                    live: home.live
                    entries: strip.prints.length ? [] : home.last.files || []
                    onPicked: path => home._enter(path)
                    onOpened: path => home._enter(path)
                }
            }
            Column {
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.leftMargin: 18
                anchors.rightMargin: 84
                anchors.bottom: parent.bottom
                anchors.bottomMargin: 15
                spacing: 3
                readonly property int away: home.last.path ? home.carried.filter(path => Files.dirname(path) === home.last.path).length : 0
                Head {
                    width: parent.width
                    text: !home.last.known ? I18n.tr("Nothing left open yet") : parent.away ? (parent.away === 1 ? I18n.tr("You picked up a file here") : I18n.tr("You picked up %1 files here").arg(parent.away))
                        : home.last.file ? I18n.tr("You were looking at %1").arg(Files.basename(home.last.file)) : I18n.tr("You were in here last")
                }
                Say {
                    width: parent.width
                    maximumLineCount: 1
                    text: !home.last.known ? I18n.tr("The folder you were in last waits here.")
                        : parent.away ? I18n.tr("They are still carried. Open a folder to put them down.")
                        : home.last.count === 1 ? I18n.tr("1 item, where you left it.")
                        : I18n.tr("%1 items, where you left them.").arg((home.last.count || 0) + (home.last.more ? "+" : ""))
                }
            }
            T.AbstractButton {
                id: go
                objectName: "home-go"
                anchors.right: parent.right
                anchors.bottom: parent.bottom
                width: 52
                height: 46
                enabled: !!home.last.path
                hoverEnabled: true
                Accessible.name: I18n.tr("Open %1").arg(home.last.title || "")
                onClicked: home.opened(home.last.path)
                HoverHandler { cursorShape: Qt.PointingHandCursor }
                background: CutRect {
                    design: Lithic.style.shape === "round" ? "native" : ""
                    property real held: go.down ? 3 : 0
                    Behavior on held { NumberAnimation { duration: Tone.quick } }
                    cut: (Tone.engraved ? 8 : Lithic.partCorner("button", 52, 46)) + held
                    fill: go.hovered ? Lithic.mix(Tone.main, Lithic.white, 0.1) : Tone.main
                    Behavior on fill { ColorAnimation { duration: Tone.quick } }
                    FocusRing { anchors.fill: parent; anchors.margins: -outset; keyboardFocusVisible: go.visualFocus; part: "button" }
                }
                contentItem: Item {
                    Sign {
                        anchors.centerIn: parent
                        anchors.horizontalCenterOffset: (go.hovered ? 5 : 0) * (I18n.rtl ? -1 : 1)
                        Behavior on anchors.horizontalCenterOffset { NumberAnimation { duration: Tone.move; easing.type: Easing.OutBack } }
                        name: "go"
                        rotation: I18n.rtl ? 180 : 0
                        ink: Tone.accentInk
                    }
                }
            }
        }

        // ── the disk ──
        Tile {
            objectName: "home-disk"
            at: home.plan.disk
            turn: 1
            property int picked: -1
            id: diskTile
            readonly property real corner: home.plan.wide ? home.corner : 0
            PaneTool {
                objectName: "homeSpace"
                visible: home.disk !== null
                z: 1
                x: I18n.rtl ? 10 + diskTile.corner : parent.width - width - 10 - diskTile.corner
                y: diskTile.corner ? 21 - height / 2 : 9 // in one line with the window's X
                glyph: "dashboard"
                accessibleName: I18n.tr("What fills it")
                onClicked: home.mapped(home.root)
            }
            Column {
                visible: home.disk !== null
                x: 18
                y: 16
                width: parent.width - 36
                Head { width: parent.width - 32 - diskTile.corner; text: !home.disk ? "" : I18n.tr("%1 free of %2").arg(Files.formatSize(home.disk.free)).arg(Files.formatSize(home.disk.total)) }
                Item { width: 1; height: 14 }
                Item {
                    id: gauge
                    width: parent.width
                    height: 20
                    readonly property var all: home.bars.concat(home.disk ? [{ name: "", path: "", size: home.disk.free, ink: Lithic.mix(Tone.pane, Lithic.fg, 0.16) }] : [])
                    // no part so thin that it cannot be pressed
                    readonly property var spans: {
                        const total = home.disk ? home.disk.total : 1, room = width - 3 * (all.length - 1);
                        const wide = all.map(part => Math.max(8, room * part.size / Math.max(1, total)));
                        const sum = wide.reduce((a, b) => a + b, 0);
                        let x = 0;
                        return wide.map(w => { const span = { x: x, w: w * room / Math.max(1, sum) }; x += span.w + 3; return span; });
                    }
                    Repeater {
                        model: gauge.all
                        CutRect {
                            id: part
                            required property int index
                            required property var modelData
                            readonly property var span: gauge.spans[index] || ({ x: 0, w: 0 })
                            readonly property bool free: index === gauge.all.length - 1
                            property real grown: !free && (over.containsMouse || diskTile.picked === index) ? 1.45 : 1
                            Behavior on grown { NumberAnimation { duration: Lithic.duration(220); easing.type: Easing.OutBack } }
                            x: span.x
                            // it grows upwards, from its foot
                            y: 20 - height
                            width: span.w
                            height: 20 * grown
                            design: Lithic.style.shape === "round" ? "native" : ""
                            cut: Math.min(4, width / 4)
                            fill: over.containsMouse && !free ? Lithic.mix(modelData.ink, Lithic.white, 0.1) : modelData.ink
                            MouseArea {
                                id: over
                                anchors.fill: parent
                                enabled: !part.free
                                hoverEnabled: true
                                cursorShape: Qt.PointingHandCursor
                                onClicked: diskTile.picked !== part.index ? diskTile.picked = part.index : part.modelData.path ? home.opened(part.modelData.path) : home.mapped("/")
                            }
                        }
                    }
                }
                Item { width: 1; height: 10 }
                // with room for it every part has a line of its own
                Repeater {
                    model: home.plan.lines ? home.bars.slice(0, home.plan.lines) : []
                    T.AbstractButton {
                        id: share
                        required property int index
                        required property var modelData
                        x: -8
                        width: gauge.width + 16
                        height: home.plan.line
                        hoverEnabled: true
                        focusPolicy: Qt.TabFocus
                        Accessible.name: modelData.path ? I18n.tr("Open %1").arg(I18n.tr(modelData.name)) : I18n.tr("What fills it")
                        onHoveredChanged: diskTile.picked = hovered ? index : -1
                        onClicked: modelData.path ? home.opened(modelData.path) : home.mapped("/")
                        HoverHandler { cursorShape: Qt.PointingHandCursor }
                        background: CutRect { cut: 6; fill: share.hovered ? Tone.warmed : "transparent"; FocusRing { anchors.fill: parent; anchors.margins: -outset; keyboardFocusVisible: share.visualFocus; part: "row" } }
                        contentItem: Item {
                            Rectangle { anchors.left: parent.left; anchors.leftMargin: 8; width: 9; height: 9; color: share.modelData.ink; anchors.verticalCenter: parent.verticalCenter }
                            Label {
                                anchors.left: parent.left
                                anchors.leftMargin: 26
                                horizontalAlignment: Text.AlignLeft
                                width: Math.min(implicitWidth, parent.width - 26 - weight.width - 16)
                                anchors.verticalCenter: parent.verticalCenter
                                text: share.modelData.path ? I18n.tr(share.modelData.name) : home.bars.length > 1 ? I18n.tr("Apps, the system and other folders") : I18n.tr("In use")
                                typeRole: "detail"
                                font.pixelSize: 13
                                inkRole: share.hovered ? "fg" : "fg2"
                                elide: Text.ElideRight
                            }
                            Label {
                                id: weight
                                anchors.right: parent.right
                                anchors.rightMargin: 8
                                anchors.verticalCenter: parent.verticalCenter
                                text: Files.formatSize(share.modelData.size)
                                typeRole: "monoSm"
                                font.pixelSize: 11
                                inkRole: "fg3"
                            }
                        }
                    }
                }
                Flow {
                    visible: !home.plan.lines
                    width: parent.width
                    spacing: 16
                    height: 18
                    clip: true
                    Repeater {
                        model: home.bars
                        Row {
                            required property var modelData
                            spacing: 6
                            Rectangle { width: 8; height: 8; color: parent.modelData.ink; anchors.verticalCenter: parent.verticalCenter }
                            Label { text: I18n.tr(parent.modelData.name); typeRole: "detail"; font.pixelSize: 12; inkRole: "fg2" }
                        }
                    }
                }
                Item { width: 1; height: 7 }
                Say {
                    visible: !home.plan.lines
                    width: parent.width
                    readonly property var part: diskTile.picked >= 0 ? home.bars[diskTile.picked] : undefined
                    text: !part ? (home.parts.length ? I18n.tr("Press a colour to see what fills it.") : "")
                        : part.path ? I18n.tr("%1 in %2 files. Press again to open it.").arg(Files.formatSize(part.size)).arg(part.files)
                        : I18n.tr("%1 of apps, the system and other folders. Press again to see them.").arg(Files.formatSize(part.size))
                }
            }
        }

        // ── what lies unused ──
        Tile {
            objectName: "home-old"
            at: home.plan.old
            turn: 2
            readonly property bool any: home.old !== null && home.old.count > 0
            id: oldTile
            Column {
                visible: home.old !== null
                x: 18
                y: 16
                width: parent.width - 36
                spacing: 3
                Head { width: parent.width; text: !oldTile.any ? I18n.tr("Downloads is tidy") : home.old.count === 1 ? I18n.tr("1 download older than a month") : I18n.tr("%1 downloads older than a month").arg(home.old.count) }
                Say { width: parent.width; text: oldTile.any ? I18n.tr("%1 that nothing has changed since.").arg(Files.formatSize(home.old.size)) : I18n.tr("Nothing in it is older than a month.") }
            }
            // the largest of them, as many and as high as there is room for
            Row {
                id: unused
                readonly property bool beside: oldTile.height < 210
                readonly property real tall: beside ? 42 : Math.min(240, oldTile.height - 158)
                readonly property real broad: beside ? 54 : tall * 0.92
                readonly property real room: oldTile.width - 36 - (beside ? through.width + 14 : 0)
                x: I18n.rtl ? parent.width - width - 18 : 18
                y: beside ? parent.height - height - 18 : 74
                spacing: 8
                Repeater {
                    model: oldTile.any ? home.old.largest.slice(0, Math.max(0, Math.floor((unused.room + 8) / (unused.broad + 8)))) : []
                    T.AbstractButton {
                        id: stale
                        required property var modelData
                        // with few of them they share the width
                        width: unused.beside ? unused.broad : Math.min(unused.tall * 1.7, (unused.room + 8) / Math.min(home.old.largest.length, Math.floor((unused.room + 8) / (unused.broad + 8))) - 8)
                        height: unused.tall + (unused.beside ? 0 : 20)
                        hoverEnabled: true
                        focusPolicy: Qt.TabFocus
                        Accessible.name: Places.label(modelData.path)
                        onClicked: home.shown(modelData.path)
                        HoverHandler { cursorShape: Qt.PointingHandCursor }
                        Tooltip { parent: home; anchorItem: stale; text: Places.label(stale.modelData.path); visible: stale.hovered }
                        contentItem: Item {
                            FilePreview {
                                rich: true
                                corner: unused.beside ? 5 : 8
                                width: parent.width
                                height: unused.tall
                                y: -3 * lifted
                                imageSize: Math.round(Math.min(width, height))
                                pictureSize: Math.ceil(Math.max(width, height) * 1.4 / 64) * 64
                                nearViewport: home.live
                                lifted: stale.hovered ? 1 : 0
                                Behavior on lifted { NumberAnimation { duration: Tone.move; easing.type: Easing.OutBack } }
                                modelData: ({ path: stale.modelData.path, name: Places.label(stale.modelData.path), kind: stale.modelData.kind })
                            }
                            Label {
                                visible: !unused.beside && width > 30
                                y: unused.tall + 4
                                x: I18n.rtl ? heavy.width + 8 : 1
                                width: parent.width - heavy.width - 10
                                text: Places.label(stale.modelData.path)
                                typeRole: "detail"
                                font.pixelSize: 12
                                inkRole: stale.hovered ? "fg" : "fg2"
                                elide: Text.ElideMiddle
                                horizontalAlignment: Text.AlignLeft
                            }
                            Label {
                                id: heavy
                                visible: !unused.beside
                                y: unused.tall + 5
                                anchors.right: parent.right
                                anchors.rightMargin: 1
                                text: Files.formatSize(stale.modelData.size)
                                typeRole: "monoSm"
                                font.pixelSize: 11
                                inkRole: "fg3"
                            }
                        }
                    }
                }
            }
            PaneButton {
                id: through
                objectName: "home-downloads"
                visible: oldTile.any
                anchors.right: parent.right
                anchors.rightMargin: 18
                anchors.bottom: parent.bottom
                anchors.bottomMargin: 20
                text: I18n.tr("Go through them")
                onClicked: home.opened(home.downloads)
            }
        }

        // ── what changed ──
        Tile {
            objectName: "home-today"
            at: home.plan.today
            turn: 3
            id: todayTile
            Head { anchors.left: parent.left; anchors.leftMargin: 18; y: 16; text: home.today ? I18n.tr("Today") : I18n.tr("Lately") }
            Say { visible: home.lately.length === 0; x: 18; y: 42; width: parent.width - 36; text: I18n.tr("Nothing changed this week.") }
            Column {
                x: 10
                y: 44
                width: parent.width - 20
                Repeater {
                    model: home.lately.slice(0, Math.max(1, Math.floor((todayTile.height - 58) / 38)))
                    T.AbstractButton {
                        id: row
                        required property var modelData
                        readonly property string kind: Files.artKind(modelData.entry)
                        // two of one name say where they lie
                        readonly property bool twin: home.lately.filter(other => other.entry.name === modelData.entry.name).length > 1
                        width: parent.width
                        height: 38
                        hoverEnabled: true
                        focusPolicy: Qt.TabFocus
                        Accessible.name: modelData.entry.name
                        onClicked: home.shown(modelData.entry.path)
                        HoverHandler { cursorShape: Qt.PointingHandCursor }
                        background: CutRect {
                            cut: 6
                            fill: row.hovered ? Tone.warmed : "transparent"
                            Behavior on fill { ColorAnimation { duration: Tone.quick } }
                            FocusRing { anchors.fill: parent; anchors.margins: -outset; keyboardFocusVisible: row.visualFocus; part: "row" }
                        }
                        contentItem: Item {
                            CutRect {
                                anchors.left: parent.left
                                anchors.leftMargin: 8
                                anchors.verticalCenter: parent.verticalCenter
                                width: 36
                                height: 28
                                cut: 4
                                design: Lithic.style.shape === "round" ? "native" : ""
                                fill: Tone.raised
                                Sign {
                                    anchors.centerIn: parent
                                    size: 15
                                    ink: Lithic.fg3
                                    name: row.kind === "code" ? "code" : row.kind === "audio" ? "music_note" : row.kind === "video" ? "movie" : row.kind === "archive" ? "folder_zip" : "description"
                                }
                                Loader {
                                    active: row.kind === "image" || row.kind === "video"
                                    anchors.fill: parent
                                    sourceComponent: FilePreview { rich: true; corner: 4; imageSize: 36; pictureSize: 128; modelData: row.modelData.entry }
                                }
                            }
                            Label {
                                anchors.left: parent.left
                                anchors.leftMargin: 54
                                anchors.right: time.left
                                anchors.rightMargin: 8
                                anchors.verticalCenter: parent.verticalCenter
                                horizontalAlignment: Text.AlignLeft
                                text: Files.fileName(row.modelData.entry) + (row.twin ? "  ·  " + Files.basename(Files.dirname(row.modelData.entry.path)) : "")
                                typeRole: "detail"
                                font.pixelSize: 13
                                elide: Text.ElideMiddle
                                maximumLineCount: 1
                            }
                            Label {
                                id: time
                                anchors.right: parent.right
                                anchors.rightMargin: 8
                                anchors.verticalCenter: parent.verticalCenter
                                readonly property var when: Files.when(row.modelData.when, new Date(), TimeFormat.format)
                                text: home.today ? when.time : I18n.tr(when.day)
                                typeRole: "monoSm"
                                font.pixelSize: 11
                                inkRole: "fg3"
                            }
                        }
                    }
                }
            }
        }

        // ── the folders kept close, over the bar's bay ──
        Tile {
            objectName: "home-kept"
            id: keptTile
            at: home.plan.kept
            turn: 4
            readonly property real bay: home.wide ? home.depth : 0
            points: Folio.points({ width: width, height: height, tab: 0, lid: 0,
                bay: bay > 2 ? { x: (I18n.rtl ? home.width - home.barX - home.barWidth : home.barX) - at[0] - FrameMetrics.bayGap, width: home.barWidth + 2 * FrameMetrics.bayGap, depth: bay } : null }, look)
            readonly property var fits: home.plan.shelf
            readonly property real side: fits.side
            readonly property int across: fits.across
            readonly property int down: fits.down
            Head { anchors.left: parent.left; anchors.leftMargin: 18; y: 16; text: I18n.tr("Folders") }
            Grid {
                anchors.left: parent.left
                anchors.leftMargin: 18
                y: 52
                columns: keptTile.across
                columnSpacing: 12
                rowSpacing: 12
                Repeater {
                    id: shelf
                    model: home.kept
                    T.AbstractButton {
                        id: place
                        required property var modelData
                        required property int index
                        objectName: "home-folder"
                        hoverEnabled: true
                        focusPolicy: Qt.TabFocus
                        Accessible.name: modelData.name
                        onClicked: home.opened(modelData.path)
                        TapHandler { acceptedButtons: Qt.RightButton; onTapped: point => home.menuWanted(place.modelData.path, place, point.position.x, point.position.y) }
                        Keys.onMenuPressed: home.menuWanted(modelData.path, place, width / 2, height / 2)
                        HoverHandler { cursorShape: Qt.PointingHandCursor }
                        readonly property alias art: drawn
                        visible: index < home.fitted.folders
                        width: keptTile.side
                        height: width * 0.82 + 28
                        property real lift: hovered || visualFocus || drop.containsDrag ? 1 : 0
                        Behavior on lift { NumberAnimation { duration: Tone.move; easing.type: Easing.OutBack; easing.overshoot: 0.9 } }
                        FolderArt {
                            id: drawn
                            width: parent.width
                            height: parent.width * 0.82
                            y: -4 * place.lift
                            scale: place.down ? 0.97 : 1
                            Behavior on scale { NumberAnimation { duration: Tone.quick } }
                            open: place.lift
                            chosen: drop.containsDrag || home.chosen === place.modelData.path
                            readonly property var cover: { void home.news; return Backend.covers[place.modelData.path] || null; }
                            peek: cover ? cover.peek : null
                            prints: cover ? cover.prints : []
                            glyph: prints.length ? "" : Places.mark(place.modelData.path, home.root, Backend.folders)
                        }
                        Label {
                            x: 2
                            y: parent.width * 0.82 + 6
                            width: parent.width - 4
                            horizontalAlignment: Text.AlignLeft
                            text: I18n.tr(place.modelData.name)
                            typeRole: "detail"
                            font.pixelSize: 13
                            inkRole: place.lift > 0 ? "fg" : "fg2"
                            elide: Text.ElideMiddle
                            opacity: drawn.opacity
                        }
                        FocusRing { anchors.fill: parent; anchors.margins: -5; keyboardFocusVisible: place.visualFocus; part: "tile" }
                        FileDropArea { id: drop; anchors.fill: parent; transfer: home.transfer; folder: place.modelData.path }
                    }
                }
                Repeater {
                    id: finds
                    model: home.searches.slice(0, home.fitted.searches)
                    KeptTile {
                        required property var modelData
                        width: keptTile.side
                        text: modelData.name
                        signs: [Rules.sign(FileSearch.keptSearch(modelData.data))]
                        hint: Kept.card(modelData).hint
                        onActiveFocusChanged: if (activeFocus) home._held = this; else if (home._held === this) home._held = null
                        onChangingChanged: if (changing) home._renaming = this; else if (home._renaming === this) home._renaming = null
                        onClicked: home.searchOpened(modelData.id)
                        onRenamed: name => home.searchRenamed(modelData.id, name)
                        onForgetWanted: home.searchForgotten(modelData.id)
                        onWalked: way => home.step(way)
                        onMenuWanted: (x, y) => home.menuFor(this, modelData.id, x, y)
                    }
                }
            }
        }
    }

    // a right click on a kept search: open it, change its name, forget it
    function menuFor(tile, id, x, y) {
        const at = tile.mapToItem(home, x, y);
        menuCursor.x = at.x;
        menuCursor.y = at.y;
        searchMenu.id = id;
        searchMenu.tile = tile;
        searchMenu.open();
    }
    Item { id: menuCursor; width: 0; height: 0 }
    Popover {
        id: searchMenu
        objectName: "searchMenu"
        property int id: 0
        property Item tile: null
        anchorItem: menuCursor
        closePolicy: T.Popup.CloseOnEscape | T.Popup.CloseOnPressOutside
        Menu {
            items: [
                { label: I18n.tr("Open"), glyph: "arrow_forward", action: "open" },
                { label: I18n.tr("Rename"), glyph: "edit", action: "rename" },
                { label: I18n.tr("Forget"), glyph: "close", action: "forget" }
            ]
            onTriggered: index => {
                const action = items[index].action, id = searchMenu.id, tile = searchMenu.tile;
                searchMenu.close();
                if (action === "open") home.searchOpened(id);
                else if (action === "rename") Qt.callLater(() => tile.rename());
                else home.searchForgotten(id);
            }
        }
    }
}
