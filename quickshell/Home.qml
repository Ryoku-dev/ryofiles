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
import "lib/places.js" as Places
import "lib/search.js" as FileSearch
import "lib/urls.js" as Urls

Item {
    id: home
    objectName: "home"

    required property FileDrag transfer
    property string root: ""
    property bool live: false
    // paths that were cut and wait to be put down
    property var carried: []
    // the bar, from this item's left edge, and the room it takes at the foot
    property real barX: 0
    property real barWidth: 0
    property real depth: 0
    // while a folder grows out of it
    property real fading: 1
    signal opened(string path)
    // a file, in the folder it lies in
    signal shown(string path)

    opacity: Math.max(0, Math.min(1, fading))

    // ── how they come ──
    property real risen: 1
    readonly property string _run: Clock.name()
    function rise() {
        home.refresh();
        Clock.run(home._run, Clock.big, v => home.risen = v);
    }
    Component.onDestruction: Clock.stop(_run)
    onLiveChanged: if (live) refresh()

    // ── what they say ──
    property var last: ({})          // { path, title, at, file, count, prints }
    property var disk: null          // { total, free }
    property var parts: []           // [{ name, path, size, files }]
    property var old: null           // { count, size, pictures }
    property var lately: []          // [{ entry, when }]
    property bool today: true
    property var kept: []            // [{ path, name }]
    property int _asked: 0
    property real _sized: 0
    readonly property string downloads: home.root + "/Downloads"

    // what is the same is left alone, or every tile would load anew
    function _keep(name, value) {
        if (JSON.stringify(home[name]) !== JSON.stringify(value)) home[name] = value;
    }
    function refresh() {
        if (!home.live || !home.root) return;
        const ask = ++home._asked;
        const now = () => ask === home._asked && home.live;
        home._askLast(now);
        Backend.overview(home.downloads, got => {
            if (!now() || !got) return;
            home.disk = { total: got.total, free: got.free };
            home.old = got.old;
        });
        const fields = FileSearch.request("", { type: "file", date: "7d" }, false, Date.now());
        Backend.search(home.root, fields, got => {
            if (!now()) return;
            const files = Files.decorate((got.entries || []).slice(0, 12));
            if (!files.length) return home._keep("lately", []);
            Backend.stat(files.map(file => file.path), stats => {
                if (!now()) return;
                const list = files.map((file, i) => ({ entry: file, when: stats[i] && !stats[i].error ? stats[i].modified : 0 }))
                    .filter(item => item.when > 0).sort((a, b) => b.when - a.when);
                const floor = FileSearch.dateFloor("today", Date.now());
                const fresh = list.filter(item => item.when >= floor);
                home.today = fresh.length > 0;
                home._keep("lately", fresh.length ? fresh : list);
            });
        }, () => {});
        const places = Config.pinnedPlaces.concat(["Projects", "Pictures", "Downloads", "Documents", "Music", "Videos", "Desktop"].map(name => home.root + "/" + name));
        const seen = [];
        let left = places.length;
        places.forEach((path, i) => Backend.cover(path, cover => {
            if (cover !== null) seen[i] = { path: path, name: Places.label(path) };
            if (--left === 0 && now()) home._keep("kept", seen.filter((place, k) => place && places.indexOf(place.path) === k));
        }));
        sizing.restart();
    }
    function _askLast(now) {
        const left = Config.leftOff;
        const path = left.path || home.root + "/Pictures";
        Backend.cover(path, cover => {
            if (!now()) return;
            if (!cover) return home.last = {};
            const next = { path: path, title: Places.label(path), at: left.path ? left.at || 0 : 0, known: !!left.path, file: left.file || "",
                count: cover.peek.count, more: cover.peek.more, prints: cover.prints };
            home._keep("last", next);
            // the small ones stand in until the right size is made
            cover.prints.filter(print => print.file).forEach(print => Backend.thumbnail(print.path, 512, 0, file => {
                if (!file || home.last.path !== path) return;
                home.sharper = Object.assign({}, home.sharper, { [print.path]: file });
            }));
        });
    }
    property var sharper: ({})
    // counts the covers that came, for the folders on the shelf
    property int news: 0
    Connections { target: Backend; enabled: home.live; function onCovered() { home.news++; } }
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
                if (!list.length) return home.parts = found.filter(part => part.size > 0).sort((a, b) => b.size - a.size).slice(0, 3);
                const [path, name] = list[0];
                Backend.folderSize([path], sizes => {
                    const got = sizes && sizes[0];
                    if (got && !got.error) found.push({ name: name, path: path, size: got.size, files: got.files });
                    next(list.slice(1));
                });
            };
            next(["Videos", "Pictures", "Downloads", "Documents", "Music", "Projects"].map(name => [home.root + "/" + name, name])
                .concat([[home.root + "/.local/share/Steam/steamapps/common", I18n.tr("Games")]]));
        }
    }
    readonly property var bars: {
        if (!home.disk) return [];
        const used = home.disk.total - home.disk.free;
        // the ink closest to the accent would make two parts look like one
        const inks = [Tone.accent].concat(Files.apart(Tone.accent, [Lithic.jade, Lithic.lapis, Lithic.amber]));
        const list = home.parts.filter(part => part.size < used).map((part, i) => Object.assign({ ink: inks[i] }, part));
        const rest = Math.max(0, used - list.reduce((sum, part) => sum + part.size, 0));
        return list.concat([{ name: list.length ? I18n.tr("Rest") : I18n.tr("In use"), path: "", size: rest, ink: Lithic.mix(Tone.pane, Lithic.fg, 0.52) }]);
    }

    // the folder on a tile, for a sheet that grows out of it
    function folder(path) {
        for (let i = 0; i < shelf.count; i++) {
            const item = shelf.itemAt(i);
            if (item && item.visible && item.modelData.path === path) return item.art;
        }
        return null;
    }

    // ── where they lie ──
    readonly property bool wide: width >= 700 && height >= 540
    readonly property int gap: 8
    readonly property var plan: {
        const W = home.width, H = home.height, g = home.gap;
        if (home.wide) {
            const w = Math.round(W * 0.585), h = Math.round(H * 0.516), t = Math.round(Math.max(215, Math.min(320, W * 0.258))), r = Math.round(h * 0.47);
            return { left: [0, 0, w, h], disk: [w + g, 0, W - w - g, r], old: [w + g, r + g, W - w - g, h - r - g], today: [0, h + g, t, H - h - g], kept: [t + g, h + g, W - t - g, H - h - g], tall: H };
        }
        const half = W >= 500 ? Math.floor((W - g) / 2) : W, two = half < W;
        const y = 300 + g, below = y + (two ? 158 : 2 * 158 + g) + g;
        return { left: [0, 0, W, 300], disk: [0, y, half, 158], old: [two ? half + g : 0, two ? y : y + 158 + g, half, 158],
            today: [0, below, W, 250], kept: [0, below + 250 + g, W, 210], tall: below + 250 + g + 210 };
    }

    // the tile the bar and the view switch lie on
    readonly property rect foot: Qt.rect(keptTile.x, keptTile.y - scroll.contentY, keptTile.width, keptTile.height)

    component Tile: Item {
        id: tile
        property var at: [0, 0, 100, 100]
        property int turn: 0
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
                    readonly property var when: home.last.at ? Files.when(home.last.at, new Date()) : null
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
                readonly property var prints: (home.last.prints || []).filter(print => print.kind !== "dir")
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
                        Loader {
                            active: frame.modelData.file !== ""
                            anchors.fill: parent
                            sourceComponent: Print {
                                corner: 9
                                backing: Tone.plate
                                source: Urls.fileUrl(home.sharper[frame.modelData.path] || frame.modelData.file)
                            }
                        }
                        Loader {
                            active: frame.modelData.file === ""
                            anchors.fill: parent
                            sourceComponent: FilePreview {
                                rich: true
                                corner: 9
                                imageSize: 128
                                modelData: ({ path: frame.modelData.path, kind: frame.modelData.kind, name: Files.basename(frame.modelData.path) })
                            }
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
            FolderArt {
                visible: strip.prints.length === 0 && !!home.last.path
                anchors.centerIn: strip
                height: Math.min(150, strip.height)
                width: height * 1.22
                peek: home.last.count !== undefined ? { count: home.last.count, more: home.last.more } : null
                glyph: Places.mark(home.last.path || "", home.root) || "folder"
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
            Column {
                visible: home.disk !== null
                x: 18
                y: 16
                width: parent.width - 36
                Head { width: parent.width; text: !home.disk ? "" : I18n.tr("%1 free of %2").arg(Files.formatSize(home.disk.free)).arg(Files.formatSize(home.disk.total)) }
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
                                onClicked: diskTile.picked === part.index && part.modelData.path ? home.opened(part.modelData.path) : diskTile.picked = part.index
                            }
                        }
                    }
                }
                Item { width: 1; height: 10 }
                Flow {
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
                    width: parent.width
                    readonly property var part: diskTile.picked >= 0 ? home.bars[diskTile.picked] : undefined
                    text: !part ? (home.parts.length ? I18n.tr("Press a colour to see what fills it.") : "")
                        : part.path ? I18n.tr("%1 in %2 files. Press again to open it.").arg(Files.formatSize(part.size)).arg(part.files)
                        : I18n.tr("%1 of apps, the system and other folders.").arg(Files.formatSize(part.size))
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
            Row {
                x: 18
                anchors.bottom: parent.bottom
                anchors.bottomMargin: 18
                spacing: 8
                Repeater {
                    model: oldTile.any ? home.old.pictures.map(path => ({ path: path, name: Places.label(path), kind: "image" })) : []
                    FilePreview {
                        rich: true
                        corner: 5
                        width: 54
                        height: 42
                        imageSize: 54
                        pictureSize: 128
                        nearViewport: home.live
                    }
                }
            }
            PaneButton {
                objectName: "home-downloads"
                visible: oldTile.any
                anchors.right: parent.right
                anchors.rightMargin: 18
                anchors.bottom: parent.bottom
                anchors.bottomMargin: 22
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
            Head { x: 18; y: 16; text: home.today ? I18n.tr("Today") : I18n.tr("Lately") }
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
                            FocusRing { keyboardFocusVisible: row.visualFocus; part: "row" }
                        }
                        contentItem: Item {
                            CutRect {
                                x: 8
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
                                text: Files.fileName(row.modelData.entry)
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
                                readonly property var when: Files.when(row.modelData.when, new Date())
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
            readonly property real side: Math.max(96, Math.min(150, (width - 72) / 4))
            readonly property int across: Math.max(1, Math.floor((width - 36 + 12) / (side + 12)))
            readonly property int down: Math.max(1, Math.floor((height - 52 - bay) / (side * 0.82 + 40)))
            Head { x: 18; y: 16; text: I18n.tr("Kept close") }
            Grid {
                x: 18
                y: 52
                columns: keptTile.across
                columnSpacing: 12
                rowSpacing: 12
                Repeater {
                    id: shelf
                    model: home.kept
                    Item {
                        id: place
                        required property var modelData
                        required property int index
                        readonly property alias art: drawn
                        visible: index < keptTile.across * keptTile.down
                        width: keptTile.side
                        height: width * 0.82 + 28
                        property real lift: touch.containsMouse || drop.containsDrag ? 1 : 0
                        Behavior on lift { NumberAnimation { duration: Tone.move; easing.type: Easing.OutBack; easing.overshoot: 0.9 } }
                        FolderArt {
                            id: drawn
                            width: parent.width
                            height: parent.width * 0.82
                            y: -4 * place.lift
                            scale: touch.pressed ? 0.97 : 1
                            Behavior on scale { NumberAnimation { duration: Tone.quick } }
                            open: place.lift
                            chosen: drop.containsDrag
                            readonly property var cover: { void home.news; return Backend.covers[place.modelData.path] || null; }
                            peek: cover ? cover.peek : null
                            prints: cover ? cover.prints : []
                            glyph: prints.length ? "" : Places.mark(place.modelData.path, home.root)
                        }
                        Label {
                            x: 2
                            y: parent.width * 0.82 + 6
                            width: parent.width - 4
                            horizontalAlignment: Text.AlignLeft
                            text: I18n.tr(place.modelData.name)
                            typeRole: "detail"
                            font.pixelSize: 13
                            inkRole: touch.containsMouse ? "fg" : "fg2"
                            elide: Text.ElideMiddle
                            opacity: drawn.opacity
                        }
                        MouseArea {
                            id: touch
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            Accessible.role: Accessible.Button
                            Accessible.name: place.modelData.name
                            onClicked: home.opened(place.modelData.path)
                        }
                        FileDropArea { id: drop; anchors.fill: parent; transfer: home.transfer; folder: place.modelData.path }
                    }
                }
            }
        }
    }
}
